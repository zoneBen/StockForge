use std::path::{Path, PathBuf};

use base64::{engine::general_purpose::STANDARD, Engine as _};
use bytes::Bytes;
use serde_json::Value;
use tauri::State;

use crate::auth;
use crate::http::{self, ClientError, ClientResult};
use crate::state::ClientState;

/// Server-side restore upload endpoint. The access token stays in Rust.
const RESTORE_UPLOAD_PATH: &str = "/api/v1/system/backups/restore-upload";
const BACKUP_PATH_PREFIX: &str = "/api/v1/system/backups";
/// Mirrors the server's default restore cap (2 GiB).
const MAX_RESTORE_BYTES: u64 = 2 * 1024 * 1024 * 1024;
/// Base64 inflates by 4/3; reject oversized strings before decoding them.
const MAX_RESTORE_BASE64_CHARS: u64 = MAX_RESTORE_BYTES / 3 * 4 + 8;
const DEFAULT_DIRECTORY: &str = "StockForge Backups";

/// Streams one server archive into a local folder and returns its absolute path.
///
/// The WebView only supplies the already-validated download path, the archive
/// name and an optional target directory; Rust re-checks everything, creates
/// the directory, avoids overwriting an existing file and reuses the refresh
/// token flow used by `api_download`.
#[tauri::command(rename_all = "snake_case")]
pub async fn save_backup_to_file(
    state: State<'_, ClientState>,
    path: String,
    file_name: String,
    directory: Option<String>,
) -> ClientResult<Option<String>> {
    let name = file_name.trim();
    http::validate_path(&path)?;
    if !is_backup_file_name(name) {
        return Err(ClientError::validation("备份文件名无效"));
    }
    if path.trim() != download_path_for(name) {
        return Err(ClientError::validation("备份下载路径与文件名不匹配"));
    }

    let target_directory = resolve_directory(directory);
    let destination = unique_destination(&target_directory, name);

    let token = match state.access_token() {
        Some(token) => token,
        None => auth::refresh_access_token(state.inner(), true).await?,
    };

    let result = http::download_to_path(
        state.inner(),
        path.trim(),
        Some(token),
        &destination,
    )
    .await;

    match result {
        Err(error) if error.code == "UNAUTHORIZED" => {
            let token = auth::refresh_access_token(state.inner(), true).await?;
            http::download_to_path(state.inner(), path.trim(), Some(token), &destination).await?;
        }
        other => {
            other?;
        }
    }

    Ok(Some(destination.to_string_lossy().into_owned()))
}

/// Uploads a local backup zip for restore. The WebView reads the file as base64
/// (the same transport used for product media) and Rust owns the multipart
/// request so the app CSP and bearer token stay out of the way.
#[tauri::command]
pub async fn restore_backup_upload(
    state: State<'_, ClientState>,
    file_base64: String,
    file_name: String,
    confirm: String,
) -> ClientResult<Value> {
    if confirm != "RESTORE" {
        return Err(ClientError::validation("请输入 RESTORE 以确认还原"));
    }
    if file_name.trim().is_empty() {
        return Err(ClientError::validation("请选择要恢复的备份文件"));
    }
    if file_base64.len() as u64 > MAX_RESTORE_BASE64_CHARS {
        return Err(ClientError::validation("备份文件超过 2 GB 上限"));
    }

    let data = STANDARD
        .decode(file_base64.trim().as_bytes())
        .map_err(|_| ClientError::validation("备份文件不是有效的 Base64"))?;
    drop(file_base64);
    if data.is_empty() {
        return Err(ClientError::validation("备份文件内容为空"));
    }
    if data.len() as u64 > MAX_RESTORE_BYTES {
        return Err(ClientError::validation("备份文件超过 2 GB 上限"));
    }
    let data = Bytes::from(data);

    let token = match state.access_token() {
        Some(token) => token,
        None => auth::refresh_access_token(state.inner(), true).await?,
    };

    let result = http::upload_restore(
        state.inner(),
        RESTORE_UPLOAD_PATH,
        file_name.trim(),
        &confirm,
        &data,
        Some(token),
    )
    .await;

    match result {
        Err(error) if error.code == "UNAUTHORIZED" => {
            let token = auth::refresh_access_token(state.inner(), true).await?;
            http::upload_restore(
                state.inner(),
                RESTORE_UPLOAD_PATH,
                file_name.trim(),
                &confirm,
                &data,
                Some(token),
            )
            .await
        }
        other => other,
    }
}

fn download_path_for(name: &str) -> String {
    format!("{BACKUP_PATH_PREFIX}/{name}/download")
}

/// Accepts exactly the names the server generates:
/// `stockforge-(db|files|backup)-YYYYMMDD-HHMMSS.zip`.
fn is_backup_file_name(name: &str) -> bool {
    let trimmed = name.trim();
    let Some(stem) = trimmed.strip_suffix(".zip") else {
        return false;
    };
    let Some(rest) = stem.strip_prefix("stockforge-") else {
        return false;
    };
    let Some((kind, stamp)) = rest.split_once('-') else {
        return false;
    };
    matches!(kind, "db" | "files" | "backup") && is_archive_timestamp(stamp)
}

fn is_archive_timestamp(value: &str) -> bool {
    let bytes = value.as_bytes();
    bytes.len() == 15
        && bytes[8] == b'-'
        && bytes[..8].iter().all(u8::is_ascii_digit)
        && bytes[9..].iter().all(u8::is_ascii_digit)
}

fn home_directory() -> Option<PathBuf> {
    std::env::var_os("USERPROFILE")
        .or_else(|| std::env::var_os("HOME"))
        .map(PathBuf::from)
}

fn default_directory() -> PathBuf {
    if let Some(home) = home_directory() {
        let downloads = home.join("Downloads");
        let base = if downloads.is_dir() { downloads } else { home };
        return base.join(DEFAULT_DIRECTORY);
    }
    std::env::temp_dir().join(DEFAULT_DIRECTORY)
}

/// Resolves the panel directory. Empty means `Downloads/StockForge Backups`;
/// relative values (including `~/...`) are anchored under the user's home.
fn resolve_directory(raw: Option<String>) -> PathBuf {
    let trimmed = raw.unwrap_or_default();
    let trimmed = trimmed.trim();
    if trimmed.is_empty() {
        return default_directory();
    }
    if let Some(home_relative) = trimmed
        .strip_prefix("~/")
        .or_else(|| trimmed.strip_prefix("~\\"))
    {
        if let Some(home) = home_directory() {
            return home.join(home_relative);
        }
    }
    let candidate = PathBuf::from(trimmed);
    if candidate.is_absolute() {
        return candidate;
    }
    match home_directory() {
        Some(home) => home.join(candidate),
        None => std::env::temp_dir().join(candidate),
    }
}

/// Avoids overwriting an earlier download by appending `-1`, `-2`, ... before
/// the `.zip` extension.
fn unique_destination(directory: &Path, file_name: &str) -> PathBuf {
    let candidate = directory.join(file_name);
    if !candidate.exists() {
        return candidate;
    }
    let stem = file_name
        .strip_suffix(".zip")
        .unwrap_or(file_name);
    for index in 1..10_000u32 {
        let next = directory.join(format!("{stem}-{index}.zip"));
        if !next.exists() {
            return next;
        }
    }
    let stamp = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|duration| duration.as_millis())
        .unwrap_or(0);
    directory.join(format!("{stem}-{stamp}.zip"))
}

#[cfg(test)]
mod tests {
    use super::{download_path_for, is_archive_timestamp, is_backup_file_name};

    #[test]
    fn accepts_generated_archive_names() {
        assert!(is_backup_file_name("stockforge-db-20260110-120000.zip"));
        assert!(is_backup_file_name("stockforge-files-20260110-120000.zip"));
        assert!(is_backup_file_name(
            "  stockforge-backup-20260110-120000.zip  "
        ));
    }

    #[test]
    fn rejects_traversal_and_foreign_names() {
        assert!(!is_backup_file_name("../stockforge-db-20260110-120000.zip"));
        assert!(!is_backup_file_name("stockforge-db-2026-01-10.zip"));
        assert!(!is_backup_file_name("stockforge-db-20260110-120000.zip.exe"));
        assert!(!is_backup_file_name("notes.txt"));
        assert!(!is_backup_file_name("stockforge-other-20260110-120000.zip"));
        assert!(!is_backup_file_name(
            "stockforge-db-2026011-0120000.zip"
        ));
    }

    #[test]
    fn validates_timestamps() {
        assert!(is_archive_timestamp("20260110-120000"));
        assert!(!is_archive_timestamp("20260110_120000"));
        assert!(!is_archive_timestamp("20260110-12000"));
        assert!(!is_archive_timestamp("2026011a-120000"));
    }

    #[test]
    fn builds_the_server_download_path() {
        assert_eq!(
            download_path_for("stockforge-db-20260110-120000.zip"),
            "/api/v1/system/backups/stockforge-db-20260110-120000.zip/download"
        );
    }
}
