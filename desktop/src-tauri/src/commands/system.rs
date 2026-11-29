use serde::Serialize;
#[cfg(any(windows, unix))]
use std::process::Command;

const MAX_URL_CHARS: usize = 4096;

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct SystemInfo {
    pub name: String,
    pub version: String,
    pub tauri_version: String,
    pub os: String,
    pub arch: String,
    pub debug: bool,
}

#[tauri::command]
pub fn system_info() -> SystemInfo {
    SystemInfo {
        name: "StockForge".to_string(),
        version: env!("CARGO_PKG_VERSION").to_string(),
        tauri_version: tauri::VERSION.to_string(),
        os: std::env::consts::OS.to_string(),
        arch: std::env::consts::ARCH.to_string(),
        debug: cfg!(debug_assertions),
    }
}

/// Opens an http(s) link with the operating system's default handler.
///
/// Tauri's WebView does not reliably honor `window.open` for external URLs, so
/// product media and attachment downloads are handed to the OS instead. Only
/// absolute http/https URLs are accepted; anything else is rejected before a
/// process is spawned.
#[tauri::command]
pub async fn open_external_url(url: String) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || {
        let target = url.trim();
        validate_external_url(target)?;
        open_url(target)
    })
    .await
    .map_err(|error| format!("打开链接任务执行失败：{error}"))?
}

fn validate_external_url(url: &str) -> Result<(), String> {
    if url.is_empty() {
        return Err("链接为空".to_string());
    }
    if url.chars().count() > MAX_URL_CHARS {
        return Err("链接过长".to_string());
    }
    let lower = url.to_ascii_lowercase();
    if !(lower.starts_with("http://") || lower.starts_with("https://")) {
        return Err("仅支持打开 http/https 链接".to_string());
    }
    if url
        .chars()
        .any(|character| character.is_control() || character.is_whitespace())
    {
        return Err("链接包含非法字符".to_string());
    }
    Ok(())
}

#[cfg(windows)]
fn open_url(url: &str) -> Result<(), String> {
    use std::os::windows::process::CommandExt;

    const CREATE_NO_WINDOW: u32 = 0x0800_0000;
    let script = format!(
        "$ErrorActionPreference = 'Stop'; \
         try {{ Start-Process -FilePath {} -ErrorAction Stop }} \
         catch {{ [Console]::Error.WriteLine($_.Exception.Message); exit 1 }}",
        ps_quote(url)
    );
    let output = Command::new("powershell.exe")
        .args([
            "-NoLogo",
            "-NoProfile",
            "-NonInteractive",
            "-ExecutionPolicy",
            "Bypass",
            "-Command",
        ])
        .arg(&script)
        .creation_flags(CREATE_NO_WINDOW)
        .output()
        .map_err(|error| format!("无法调用系统浏览器：{error}"))?;
    if output.status.success() {
        return Ok(());
    }
    let detail = String::from_utf8_lossy(&output.stderr);
    let detail = detail.trim();
    Err(format!(
        "无法打开链接：{}",
        if detail.is_empty() {
            "系统浏览器启动失败"
        } else {
            detail
        }
    ))
}

#[cfg(windows)]
fn ps_quote(value: &str) -> String {
    format!("'{}'", value.replace('\'', "''"))
}

#[cfg(target_os = "macos")]
const OPEN_COMMAND: &str = "open";
#[cfg(all(unix, not(target_os = "macos")))]
const OPEN_COMMAND: &str = "xdg-open";

#[cfg(unix)]
fn open_url(url: &str) -> Result<(), String> {
    Command::new(OPEN_COMMAND)
        .arg(url)
        .stdin(std::process::Stdio::null())
        .stdout(std::process::Stdio::null())
        .stderr(std::process::Stdio::null())
        .spawn()
        .map(|_| ())
        .map_err(|error| format!("无法打开链接：{error}"))
}

#[cfg(not(any(windows, unix)))]
fn open_url(_url: &str) -> Result<(), String> {
    Err("当前操作系统不支持打开外部链接".to_string())
}

#[cfg(test)]
mod tests {
    use super::validate_external_url;

    #[test]
    fn accepts_http_and_https_urls() {
        assert!(validate_external_url("http://127.0.0.1:8080/api/v1/files/1").is_ok());
        assert!(validate_external_url("https://example.com/a?b=1").is_ok());
    }

    #[test]
    fn rejects_non_http_and_embedded_whitespace() {
        assert!(validate_external_url("file:///C:/Windows/System32").is_err());
        assert!(validate_external_url("javascript:alert(1)").is_err());
        assert!(validate_external_url("https://example.com/a b").is_err());
        assert!(validate_external_url("").is_err());
    }
}
