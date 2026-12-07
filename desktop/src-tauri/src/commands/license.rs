//! Saves license exports and machine profiles through a native save dialog.
//!
//! The WebView only provides a validated file name and base64 content; Rust
//! owns the filesystem write so the app CSP and browser download quirks do not
//! matter.

use base64::{engine::general_purpose::STANDARD, Engine as _};
use tauri_plugin_dialog::DialogExt;

#[tauri::command]
pub fn save_license_artifact(
    app: tauri::AppHandle,
    suggested_name: String,
    content_base64: String,
) -> Result<Option<String>, String> {
    let name = sanitize_name(&suggested_name)?;
    let (sender, receiver) = std::sync::mpsc::channel();
    app.dialog()
        .file()
        .set_file_name(&name)
        .save_file(move |path| {
            let _ = sender.send(path);
        });
    let Some(path) = receiver
        .recv()
        .map_err(|_| "保存对话框已关闭".to_string())?
    else {
        return Ok(None);
    };
    let path = path
        .into_path()
        .map_err(|error| format!("保存路径无效: {error}"))?;
    let bytes = STANDARD
        .decode(content_base64)
        .map_err(|_| "文件内容编码不正确".to_string())?;
    std::fs::write(&path, bytes).map_err(|error| format!("写入文件失败: {error}"))?;
    Ok(Some(path.display().to_string()))
}

fn sanitize_name(raw: &str) -> Result<String, String> {
    let value = raw.trim();
    if value.is_empty() || value.len() > 120 {
        return Err("文件名无效".to_string());
    }
    if value.contains(['/', '\\']) || value.contains("..") {
        return Err("文件名不能包含路径".to_string());
    }
    if !value.chars().all(|character| {
        character.is_ascii_alphanumeric() || matches!(character, '.' | '_' | '-' | ' ')
    }) {
        return Err("文件名包含不支持的字符".to_string());
    }
    Ok(value.to_string())
}

#[cfg(test)]
mod tests {
    use super::sanitize_name;

    #[test]
    fn accepts_license_names() {
        assert_eq!(
            sanitize_name("SF-2026-0001.sigil").unwrap(),
            "SF-2026-0001.sigil"
        );
        assert_eq!(
            sanitize_name("stockforge-machine.json").unwrap(),
            "stockforge-machine.json"
        );
    }

    #[test]
    fn rejects_paths_and_separators() {
        for value in [
            "../license.sigil",
            "a/b.sigil",
            "a\\b.sigil",
            "",
            "bad?.sigil",
        ] {
            assert!(sanitize_name(value).is_err(), "{value} should be rejected");
        }
    }
}
