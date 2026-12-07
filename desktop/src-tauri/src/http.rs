use std::collections::HashMap;
use std::fmt;
use std::io::Write as _;
use std::path::Path;
use std::time::Duration;

use bytes::Bytes;
use reqwest::multipart::{Form, Part};
use reqwest::{Method, StatusCode};
use serde::Serialize;
use serde_json::Value;

use crate::state::ClientState;

pub type ClientResult<T> = Result<T, ClientError>;

/// Structured error returned to the WebView. Never contains tokens or raw
/// sensitive response bodies.
#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ClientError {
    pub code: String,
    pub message: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub trace_id: Option<String>,
    pub retryable: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub status: Option<u16>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub details: Option<Value>,
}

impl ClientError {
    pub fn new(code: impl Into<String>, message: impl Into<String>) -> Self {
        Self {
            code: code.into(),
            message: message.into(),
            trace_id: None,
            retryable: false,
            status: None,
            details: None,
        }
    }

    pub fn with_status(mut self, status: StatusCode) -> Self {
        self.status = Some(status.as_u16());
        self
    }

    pub fn validation(message: impl Into<String>) -> Self {
        Self::new("VALIDATION_FAILED", message)
    }

    pub fn unauthorized() -> Self {
        Self::new("UNAUTHORIZED", "登录状态已失效，请重新登录")
            .with_status(StatusCode::UNAUTHORIZED)
    }
}

impl fmt::Display for ClientError {
    fn fmt(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(formatter, "{}: {}", self.code, self.message)
    }
}

impl std::error::Error for ClientError {}

/// Proxies one REST call through Rust. Only relative `/api/...` paths are
/// accepted; handlers cannot turn this into an arbitrary URL fetch.
pub async fn request(
    state: &ClientState,
    method: &str,
    path: &str,
    body: Option<Value>,
    query: Option<HashMap<String, String>>,
    idempotency_key: Option<String>,
    access_token: Option<String>,
) -> ClientResult<Value> {
    validate_path(path)?;

    let http_method = Method::from_bytes(method.trim().to_ascii_uppercase().as_bytes())
        .map_err(|_| ClientError::validation("不支持的 HTTP 方法"))?;
    let supported = http_method == Method::GET
        || http_method == Method::POST
        || http_method == Method::PUT
        || http_method == Method::PATCH
        || http_method == Method::DELETE;
    if !supported {
        return Err(ClientError::validation("不支持的 HTTP 方法"));
    }

    let base_url = state.base_url()?;
    let url = format!("{base_url}{path}");
    let attempts = if http_method == Method::GET { 2 } else { 1 };
    let mut last_error: Option<ClientError> = None;

    for attempt in 0..attempts {
        match send_once(
            state,
            &http_method,
            &url,
            &body,
            &query,
            &idempotency_key,
            &access_token,
        )
        .await
        {
            Ok(value) => return Ok(value),
            Err(error) => {
                let can_retry = attempt + 1 < attempts && error.retryable;
                last_error = Some(error);
                if !can_retry {
                    break;
                }
                tokio::time::sleep(Duration::from_millis(180)).await;
            }
        }
    }

    Err(last_error.unwrap_or_else(|| ClientError::new("NETWORK_ERROR", "网络请求失败")))
}

/// Uploads one file as `multipart/form-data` to a relative `/api/...` path.
///
/// `data` is a reference-counted byte buffer: the caller can hand the same
/// payload to a second attempt after a 401 without copying it, which keeps the
/// 300 MB video ceiling to a single in-memory copy.
pub async fn upload_file(
    state: &ClientState,
    path: &str,
    file_name: &str,
    content_type: &str,
    kind: Option<&str>,
    data: &Bytes,
    access_token: Option<String>,
) -> ClientResult<Value> {
    validate_path(path)?;
    let base_url = state.base_url()?;
    let url = format!("{base_url}{path}");
    upload_once(
        state,
        &url,
        file_name,
        content_type,
        kind,
        data,
        &access_token,
    )
    .await
}

async fn upload_once(
    state: &ClientState,
    url: &str,
    file_name: &str,
    content_type: &str,
    kind: Option<&str>,
    data: &Bytes,
    access_token: &Option<String>,
) -> ClientResult<Value> {
    let mime = sanitize_content_type(content_type);
    let part = Part::stream_with_length(reqwest::Body::from(Bytes::clone(data)), data.len() as u64)
        .file_name(sanitize_upload_name(file_name))
        .mime_str(&mime)
        .map_err(|_| ClientError::validation("文件类型不正确"))?;
    let mut form = Form::new().part("file", part);
    if let Some(kind) = kind.map(str::trim).filter(|value| !value.is_empty()) {
        form = form.text("kind", kind.to_string());
    }

    let mut builder = state
        .http
        .post(url)
        // The shared client timeout is tuned for JSON calls. Large video
        // uploads need a longer budget on slow links.
        .timeout(Duration::from_secs(600))
        .header(reqwest::header::ACCEPT, "application/json");
    builder = apply_client_headers(builder, state).multipart(form);
    if let Some(token) = access_token.as_deref() {
        builder = builder.bearer_auth(token);
    }

    let response = builder.send().await.map_err(transport_failure)?;
    let status = response.status();
    let text = response.text().await.map_err(|error| {
        let mut failure = transport_failure(error);
        failure.retryable = true;
        failure
    })?;

    if status.is_success() {
        if text.trim().is_empty() {
            return Ok(Value::Null);
        }
        return serde_json::from_str(&text).map_err(|_| {
            ClientError::new("INVALID_RESPONSE", "服务器返回了无法解析的响应").with_status(status)
        });
    }

    let payload = serde_json::from_str::<Value>(&text).unwrap_or(Value::Null);
    Err(error_from_response(status, payload))
}

/// Drops any directory component and characters that must not appear in a
/// multipart `filename` parameter. The server validates the real type.
fn sanitize_upload_name(raw: &str) -> String {
    let base = raw
        .trim()
        .rsplit(|character| character == '/' || character == '\\')
        .next()
        .unwrap_or("");
    let cleaned: String = base
        .chars()
        .filter(|character| !character.is_control())
        .map(|character| match character {
            '"' => '_',
            other => other,
        })
        .collect();
    let trimmed = cleaned.trim();
    if trimmed.is_empty() {
        return "upload".to_string();
    }
    trimmed.chars().take(200).collect()
}

fn sanitize_content_type(raw: &str) -> String {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return "application/octet-stream".to_string();
    }
    trimmed
        .chars()
        .filter(|character| !character.is_control())
        .collect()
}

/// Downloads raw bytes from a relative `/api/...` path. Used for backup zips,
/// which are intentionally outside the JSON envelope.
pub async fn download(
    state: &ClientState,
    path: &str,
    access_token: Option<String>,
) -> ClientResult<Vec<u8>> {
    validate_path(path)?;
    let base_url = state.base_url()?;
    let url = format!("{base_url}{path}");
    download_once(state, &url, &access_token).await
}

async fn download_once(
    state: &ClientState,
    url: &str,
    access_token: &Option<String>,
) -> ClientResult<Vec<u8>> {
    let mut builder = apply_client_headers(state.http.get(url), state);
    if let Some(token) = access_token.as_deref() {
        builder = builder.bearer_auth(token);
    }

    let response = builder.send().await.map_err(transport_failure)?;
    let status = response.status();
    let bytes = response.bytes().await.map_err(|error| {
        let mut failure = transport_failure(error);
        failure.retryable = true;
        failure
    })?;

    if status.is_success() {
        return Ok(bytes.to_vec());
    }

    let text = String::from_utf8_lossy(&bytes);
    let payload = serde_json::from_str::<Value>(&text).unwrap_or(Value::Null);
    Err(error_from_response(status, payload))
}

/// Streams a binary response straight into `destination`.
///
/// Backup archives can be several gigabytes, so this bypasses the base64
/// round-trip used by `download` and the shared 45-second client timeout. The
/// destination is written through a `.part` sibling and renamed only after the
/// whole body arrived, so a failed transfer never leaves a truncated archive.
pub async fn download_to_path(
    state: &ClientState,
    path: &str,
    access_token: Option<String>,
    destination: &Path,
) -> ClientResult<u64> {
    validate_path(path)?;
    let base_url = state.base_url()?;
    let url = format!("{base_url}{path}");

    if let Some(parent) = destination.parent() {
        std::fs::create_dir_all(parent).map_err(io_failure)?;
    }

    let mut temp_name = destination.as_os_str().to_os_string();
    temp_name.push(".part");
    let temp_path = std::path::PathBuf::from(temp_name);
    let _ = std::fs::remove_file(&temp_path);
    let mut file = std::fs::File::create(&temp_path).map_err(io_failure)?;

    let mut builder = state
        .http
        .get(&url)
        // Overrides the shared 45s JSON timeout for multi-gigabyte archives.
        .timeout(Duration::from_secs(3600));
    builder = apply_client_headers(builder, state);
    if let Some(token) = access_token.as_deref() {
        builder = builder.bearer_auth(token);
    }

    let mut response = match builder.send().await {
        Ok(response) => response,
        Err(error) => {
            let _ = std::fs::remove_file(&temp_path);
            return Err(transport_failure(error));
        }
    };

    let status = response.status();
    if !status.is_success() {
        let bytes = response.bytes().await.unwrap_or_default();
        let payload = serde_json::from_slice(&bytes).unwrap_or(Value::Null);
        let _ = std::fs::remove_file(&temp_path);
        return Err(error_from_response(status, payload));
    }

    let mut written: u64 = 0;
    loop {
        let chunk = match response.chunk().await {
            Ok(Some(chunk)) => chunk,
            Ok(None) => break,
            Err(error) => {
                let _ = std::fs::remove_file(&temp_path);
                let mut failure = transport_failure(error);
                failure.retryable = true;
                return Err(failure);
            }
        };
        if let Err(error) = file.write_all(&chunk) {
            let _ = std::fs::remove_file(&temp_path);
            return Err(io_failure(error));
        }
        written = written.saturating_add(chunk.len() as u64);
    }

    if let Err(error) = file.flush() {
        let _ = std::fs::remove_file(&temp_path);
        return Err(io_failure(error));
    }
    drop(file);

    if let Err(error) = std::fs::rename(&temp_path, destination) {
        let _ = std::fs::remove_file(&temp_path);
        return Err(io_failure(error));
    }
    Ok(written)
}

/// Uploads a restore zip as `multipart/form-data` with the `confirm` field the
/// server requires. `data` is reference-counted so the caller can retry after a
/// 401 without copying the archive again.
pub async fn upload_restore(
    state: &ClientState,
    path: &str,
    file_name: &str,
    confirm: &str,
    data: &Bytes,
    access_token: Option<String>,
) -> ClientResult<Value> {
    validate_path(path)?;
    let base_url = state.base_url()?;
    let url = format!("{base_url}{path}");

    let part = Part::stream_with_length(reqwest::Body::from(Bytes::clone(data)), data.len() as u64)
        .file_name(sanitize_upload_name(file_name))
        .mime_str("application/zip")
        .map_err(|_| ClientError::validation("备份文件类型不正确"))?;
    let form = Form::new()
        .part("file", part)
        .text("confirm", confirm.to_string());

    let mut builder = state
        .http
        .post(url)
        .timeout(Duration::from_secs(3600))
        .header(reqwest::header::ACCEPT, "application/json");
    builder = apply_client_headers(builder, state).multipart(form);
    if let Some(token) = access_token.as_deref() {
        builder = builder.bearer_auth(token);
    }

    let response = builder.send().await.map_err(transport_failure)?;
    let status = response.status();
    let text = response.text().await.map_err(|error| {
        let mut failure = transport_failure(error);
        failure.retryable = true;
        failure
    })?;

    if status.is_success() {
        if text.trim().is_empty() {
            return Ok(Value::Null);
        }
        return serde_json::from_str(&text).map_err(|_| {
            ClientError::new("INVALID_RESPONSE", "服务器返回了无法解析的响应").with_status(status)
        });
    }

    let payload = serde_json::from_str::<Value>(&text).unwrap_or(Value::Null);
    Err(error_from_response(status, payload))
}

/// Adds the stable installation headers the server's client registry uses to
/// approve, track and revoke this desktop.
fn apply_client_headers(
    builder: reqwest::RequestBuilder,
    state: &ClientState,
) -> reqwest::RequestBuilder {
    builder
        .header("X-Client", "stockforge-desktop")
        .header("X-Client-ID", state.client_id())
        .header("X-Client-Type", "desktop")
        .header("X-Client-Name", "StockForge Desktop")
        .header("X-Client-Version", env!("CARGO_PKG_VERSION"))
        .header("X-Client-OS", std::env::consts::OS)
}

fn io_failure(error: std::io::Error) -> ClientError {
    ClientError::new("IO_ERROR", format!("本地文件写入失败：{error}"))
}

async fn send_once(
    state: &ClientState,
    method: &Method,
    url: &str,
    body: &Option<Value>,
    query: &Option<HashMap<String, String>>,
    idempotency_key: &Option<String>,
    access_token: &Option<String>,
) -> ClientResult<Value> {
    let mut builder = state
        .http
        .request(method.clone(), url)
        .header(reqwest::header::ACCEPT, "application/json");
    builder = apply_client_headers(builder, state);

    if let Some(token) = access_token.as_deref() {
        builder = builder.bearer_auth(token);
    }
    if let Some(key) = idempotency_key.as_deref() {
        builder = builder.header("Idempotency-Key", key);
    }
    if let Some(params) = query.as_ref() {
        builder = builder.query(params);
    }
    if let Some(payload) = body.as_ref() {
        builder = builder.json(payload);
    }

    let response = builder.send().await.map_err(transport_failure)?;
    let status = response.status();
    let text = response.text().await.map_err(|error| {
        let mut failure = transport_failure(error);
        failure.retryable = true;
        failure
    })?;

    if status.is_success() {
        if text.trim().is_empty() {
            return Ok(Value::Null);
        }
        return serde_json::from_str(&text).map_err(|_| {
            ClientError::new("INVALID_RESPONSE", "服务器返回了无法解析的响应").with_status(status)
        });
    }

    let payload = serde_json::from_str::<Value>(&text).unwrap_or(Value::Null);
    Err(error_from_response(status, payload))
}

pub(crate) fn validate_path(path: &str) -> ClientResult<()> {
    let invalid = !path.starts_with("/api/")
        || path.starts_with("//")
        || path.contains("://")
        || path.contains('\\')
        || path.contains('?')
        || path.contains('#')
        || path.chars().any(char::is_whitespace)
        || path.chars().any(char::is_control);

    if invalid {
        return Err(ClientError::validation("非法 API 路径"));
    }
    Ok(())
}

fn transport_failure(error: reqwest::Error) -> ClientError {
    let message = if error.is_timeout() {
        "请求超时，请检查服务器状态"
    } else if error.is_connect() {
        "无法连接服务器，请检查地址与网络"
    } else {
        "网络请求失败"
    };
    let mut failure = ClientError::new("NETWORK_ERROR", message);
    failure.retryable = true;
    failure
}

fn error_from_response(status: StatusCode, payload: Value) -> ClientError {
    let error_object = payload.get("error").cloned().unwrap_or(Value::Null);
    let fallback = default_error(status);

    let code = error_object
        .get("code")
        .and_then(Value::as_str)
        .unwrap_or(fallback.0)
        .to_string();
    let message = error_object
        .get("message")
        .and_then(Value::as_str)
        .unwrap_or(fallback.1)
        .to_string();
    let trace_id = error_object
        .get("trace_id")
        .or_else(|| payload.get("meta").and_then(|meta| meta.get("trace_id")))
        .and_then(Value::as_str)
        .map(ToString::to_string);
    let details = error_object.get("details").cloned();

    ClientError {
        code,
        message,
        trace_id,
        retryable: status == StatusCode::TOO_MANY_REQUESTS || status.is_server_error(),
        status: Some(status.as_u16()),
        details,
    }
}

fn default_error(status: StatusCode) -> (&'static str, &'static str) {
    match status.as_u16() {
        400 | 422 => ("VALIDATION_FAILED", "请求参数不合法"),
        401 => ("UNAUTHORIZED", "登录状态已失效，请重新登录"),
        403 => ("FORBIDDEN", "没有执行该操作的权限"),
        404 => ("NOT_FOUND", "请求的资源不存在或超出数据范围"),
        409 => ("CONFLICT", "数据已被修改，请刷新后重试"),
        429 => ("RATE_LIMITED", "操作过于频繁，请稍后再试"),
        500..=599 => ("INTERNAL", "服务器内部错误，请稍后重试"),
        _ => ("HTTP_ERROR", "请求失败"),
    }
}

#[cfg(test)]
mod tests {
    use super::{sanitize_content_type, sanitize_upload_name, validate_path};

    #[test]
    fn rejects_absolute_urls() {
        assert!(validate_path("https://example.com/api/v1/me").is_err());
    }

    #[test]
    fn rejects_query_in_path() {
        assert!(validate_path("/api/v1/me?debug=1").is_err());
    }

    #[test]
    fn accepts_api_paths() {
        assert!(validate_path("/api/v1/me/capabilities").is_ok());
    }

    #[test]
    fn strips_paths_and_control_characters_from_upload_names() {
        assert_eq!(sanitize_upload_name("C:\\temp\\图片.png"), "图片.png");
        assert_eq!(sanitize_upload_name("a\"b\nc.png"), "a_b_c.png");
        assert_eq!(sanitize_upload_name("   "), "upload");
    }

    #[test]
    fn defaults_empty_content_types() {
        assert_eq!(sanitize_content_type(""), "application/octet-stream");
        assert_eq!(sanitize_content_type(" image/png "), "image/png");
    }
}
