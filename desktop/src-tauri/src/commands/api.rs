use std::collections::HashMap;

use serde_json::Value;
use tauri::State;

use crate::auth;
use crate::http::{self, ClientResult};
use crate::state::ClientState;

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
