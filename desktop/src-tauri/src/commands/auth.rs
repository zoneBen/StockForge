use tauri::State;

use crate::auth::{self, AuthStatus, LoginResult, RefreshResult};
use crate::http::ClientResult;
use crate::state::ClientState;

#[tauri::command]
pub async fn auth_login(
    state: State<'_, ClientState>,
    server_url: String,
    username: String,
    password: String,
) -> ClientResult<LoginResult> {
    auth::login(state.inner(), &server_url, &username, &password).await
}

#[tauri::command]
pub async fn auth_logout(state: State<'_, ClientState>) -> ClientResult<()> {
    auth::logout(state.inner()).await
}

#[tauri::command]
pub async fn auth_status(
    state: State<'_, ClientState>,
    server_url: String,
) -> ClientResult<AuthStatus> {
    auth::status(state.inner(), &server_url).await
}

#[tauri::command]
pub async fn auth_refresh(state: State<'_, ClientState>) -> ClientResult<RefreshResult> {
    let access_token = auth::refresh_access_token(state.inner(), true).await?;
    Ok(RefreshResult {
        access_token,
        expires_in: 0,
        token_type: "Bearer".to_string(),
    })
}
