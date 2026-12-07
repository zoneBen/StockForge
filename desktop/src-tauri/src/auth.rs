use serde::{Deserialize, Serialize};
use serde_json::{json, Value};

use crate::http::{self, ClientError, ClientResult};
use crate::keychain;
use crate::state::ClientState;

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct LoginResult {
    pub access_token: String,
    pub expires_in: u64,
    pub token_type: String,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct RefreshResult {
    pub access_token: String,
    pub expires_in: u64,
    pub token_type: String,
}

#[derive(Debug, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct AuthStatus {
    pub authenticated: bool,
    pub server_url: String,
}

#[derive(Debug, Deserialize)]
struct TokenPayload {
    access_token: Option<String>,
    refresh_token: Option<String>,
    expires_in: Option<u64>,
    token_type: Option<String>,
}

pub async fn login(
    state: &ClientState,
    server_url: &str,
    username: &str,
    password: &str,
) -> ClientResult<LoginResult> {
    if username.trim().is_empty() {
        return Err(ClientError::validation("请输入账号"));
    }
    if password.is_empty() {
        return Err(ClientError::validation("请输入密码"));
    }

    state.set_base_url(server_url)?;

    let body = json!({
        "login_name": username.trim(),
        "password": password,
        "device_id": state.client_id(),
        "device_name": "StockForge Desktop",
    });
    let response = http::request(
        state,
        "POST",
        "/api/v1/auth/login",
        Some(body),
        None,
        None,
        None,
    )
    .await?;
    let payload = parse_token_payload(response)?;
    let access_token = payload
        .access_token
        .filter(|token| !token.trim().is_empty())
        .ok_or_else(|| invalid_token_response("登录响应缺少 access_token"))?;

    // A desktop session is only useful across restarts if the refresh token is
    // in the OS keychain. Servers that do not return one still work for the
    // current process, but auth_status will report a logged-out state later.
    if let Some(refresh_token) = payload
        .refresh_token
        .filter(|token| !token.trim().is_empty())
    {
        keychain::save_refresh_token(&refresh_token).await?;
    }

    state.set_access_token(Some(access_token.clone()));

    Ok(LoginResult {
        access_token,
        expires_in: payload.expires_in.unwrap_or(0),
        token_type: payload.token_type.unwrap_or_else(|| "Bearer".to_string()),
    })
}

/// Rotates the refresh token and stores the new pair. The refresh token is
/// never returned to the WebView.
pub async fn refresh_access_token(state: &ClientState, force: bool) -> ClientResult<String> {
    let _refresh_guard = state.refresh_lock.lock().await;

    if !force {
        if let Some(token) = state.access_token() {
            return Ok(token);
        }
    }

    let refresh_token = keychain::load_refresh_token()
        .await?
        .ok_or_else(ClientError::unauthorized)?;

    let body = json!({
        "refresh_token": refresh_token,
        "device_id": state.client_id(),
        "device_name": "StockForge Desktop",
    });
    let response = match http::request(
        state,
        "POST",
        "/api/v1/auth/refresh",
        Some(body),
        None,
        None,
        None,
    )
    .await
    {
        Ok(response) => response,
        Err(error) => {
            if error.code == "UNAUTHORIZED" {
                state.clear_access_token();
                // Best effort: the refresh token is already unusable. The
                // original error is the one worth surfacing.
                let _ = keychain::delete_refresh_token().await;
            }
            return Err(error);
        }
    };

    let payload = parse_token_payload(response)?;
    let access_token = payload
        .access_token
        .filter(|token| !token.trim().is_empty())
        .ok_or_else(|| invalid_token_response("刷新响应缺少 access_token"))?;

    if let Some(rotated_refresh_token) = payload
        .refresh_token
        .filter(|token| !token.trim().is_empty())
    {
        keychain::save_refresh_token(&rotated_refresh_token).await?;
    }

    state.set_access_token(Some(access_token.clone()));

    Ok(access_token)
}

pub async fn logout(state: &ClientState) -> ClientResult<()> {
    state.clear_access_token();

    let refresh_token = keychain::load_refresh_token().await?;

    if let Some(refresh_token) = refresh_token {
        if state.base_url().is_ok() {
            let body = json!({ "refresh_token": refresh_token });
            // Revocation is best effort. Local credentials are removed below
            // even if the server is unreachable.
            let _ = http::request(
                state,
                "POST",
                "/api/v1/auth/logout",
                Some(body),
                None,
                None,
                None,
            )
            .await;
        }
    }

    keychain::delete_refresh_token().await
}

pub async fn status(state: &ClientState, server_url: &str) -> ClientResult<AuthStatus> {
    if !server_url.trim().is_empty() {
        state.set_base_url(server_url)?;
    }

    let configured = state.base_url().unwrap_or_default();
    let authenticated = !configured.is_empty() && keychain::load_refresh_token().await?.is_some();

    Ok(AuthStatus {
        authenticated,
        server_url: configured,
    })
}

fn parse_token_payload(value: Value) -> ClientResult<TokenPayload> {
    let data = value.get("data").cloned().unwrap_or(value);
    serde_json::from_value(data).map_err(|_| invalid_token_response("认证响应格式不正确"))
}

fn invalid_token_response(message: &str) -> ClientError {
    ClientError::new("INVALID_RESPONSE", message)
}
