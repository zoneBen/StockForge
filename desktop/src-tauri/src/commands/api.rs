use std::collections::HashMap;

use base64::{engine::general_purpose::STANDARD, Engine as _};
use bytes::Bytes;
use serde_json::Value;
use tauri::State;

use crate::auth;
use crate::http::{self, ClientError, ClientResult};
use crate::state::ClientState;

/// Mirrors the server's per-file ceiling. The WebView also checks the limit per
/// kind (15 MB image, 300 MB video, 50 MB attachment) before reading the file.
const MAX_UPLOAD_BYTES: usize = 300 * 1024 * 1024;
/// Base64 inflates the payload by 4/3; reject oversized strings before they
/// are decoded so a bad call cannot allocate hundreds of megabytes first.
const MAX_UPLOAD_BASE64_CHARS: usize = MAX_UPLOAD_BYTES / 3 * 4 + 8;
const UPLOAD_PATH: &str = "/api/v1/files";

/// Generic REST proxy. The Rust side owns refresh-token rotation and retries a
/// request exactly once after a 401. Path and method are validated in
/// `http::request`; arbitrary hosts cannot be reached from the WebView.
#[tauri::command]
pub async fn api_request(
    state: State<'_, ClientState>,
    method: String,
    path: String,
    body: Option<Value>,
    query: Option<HashMap<String, String>>,
    idempotency_key: Option<String>,
) -> ClientResult<Value> {
    let token = match state.access_token() {
        Some(token) => token,
        None => auth::refresh_access_token(state.inner(), true).await?,
    };

    let retry_body = body.clone();
    let retry_query = query.clone();
    let retry_key = idempotency_key.clone();

    let result = http::request(
        state.inner(),
        &method,
        &path,
        body,
        query,
        idempotency_key,
        Some(token),
    )
    .await;

    match result {
        Err(error) if error.code == "UNAUTHORIZED" => {
            let token = auth::refresh_access_token(state.inner(), true).await?;
            http::request(
                state.inner(),
                &method,
                &path,
                retry_body,
                retry_query,
                retry_key,
                Some(token),
            )
            .await
        }
        other => other,
    }
}

/// Downloads an authenticated binary response (for example a backup zip) and
/// returns it as base64 for the WebView to save. The access token stays in
/// Rust, and a 401 retries once after refresh like `api_request`.
#[tauri::command]
pub async fn api_download(state: State<'_, ClientState>, path: String) -> ClientResult<String> {
    let token = match state.access_token() {
        Some(token) => token,
        None => auth::refresh_access_token(state.inner(), true).await?,
    };

    let result = http::download(state.inner(), &path, Some(token)).await;
    let bytes = match result {
        Err(error) if error.code == "UNAUTHORIZED" => {
            let token = auth::refresh_access_token(state.inner(), true).await?;
            http::download(state.inner(), &path, Some(token)).await?
        }
        other => other?,
    };
    Ok(STANDARD.encode(bytes))
}

/// Uploads one product file through Rust so the access token never enters the
/// WebView and multipart encoding is done natively. The payload arrives as
/// base64; only the decoded bytes are kept, and a 401 retry reuses them by
/// reference instead of copying the buffer.
#[tauri::command]
pub async fn api_upload_file(
    state: State<'_, ClientState>,
    file_base64: String,
    file_name: String,
    content_type: Option<String>,
    kind: Option<String>,
) -> ClientResult<Value> {
    if file_base64.len() > MAX_UPLOAD_BASE64_CHARS {
        return Err(ClientError::validation("文件超过 300 MB 上限"));
    }
    let data = decode_upload(&file_base64)?;
    drop(file_base64);

    if data.is_empty() {
        return Err(ClientError::validation("文件内容为空"));
    }
    if data.len() > MAX_UPLOAD_BYTES {
        return Err(ClientError::validation("文件超过 300 MB 上限"));
    }
    let data = Bytes::from(data);
    let content_type = content_type.unwrap_or_default();

    let token = match state.access_token() {
        Some(token) => token,
        None => auth::refresh_access_token(state.inner(), true).await?,
    };

    let result = http::upload_file(
        state.inner(),
        UPLOAD_PATH,
        &file_name,
        &content_type,
        kind.as_deref(),
        &data,
        Some(token),
    )
    .await;

    match result {
        Err(error) if error.code == "UNAUTHORIZED" => {
            let token = auth::refresh_access_token(state.inner(), true).await?;
            http::upload_file(
                state.inner(),
                UPLOAD_PATH,
                &file_name,
                &content_type,
                kind.as_deref(),
                &data,
                Some(token),
            )
            .await
        }
        other => other,
    }
}

fn decode_upload(raw: &str) -> ClientResult<Vec<u8>> {
    STANDARD
        .decode(raw.trim().as_bytes())
        .map_err(|_| ClientError::validation("文件数据不是有效的 Base64"))
}

#[cfg(test)]
mod tests {
    use super::decode_upload;

    #[test]
    fn decodes_plain_base64() {
        let decoded = decode_upload("aGVsbG8=").expect("valid base64");
        assert_eq!(decoded, b"hello");
    }

    #[test]
    fn rejects_invalid_base64() {
        assert!(decode_upload("not base64!").is_err());
        assert!(decode_upload("").is_ok());
    }
}
