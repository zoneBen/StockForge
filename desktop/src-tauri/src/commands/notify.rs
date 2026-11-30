//! Native notification WebSocket.
//!
//! The production CSP intentionally blocks WebView WebSocket connections, and
//! the WebSocket URL carries a short-lived ticket rather than the access token.
//! Rust therefore owns the socket: it fetches a ticket through the normal
//! authenticated HTTP path (refreshing once on 401), connects, reconnects with
//! exponential backoff, and emits each notification frame to the WebView as a
//! `notification` Tauri event.

use std::time::Duration;

use futures_util::{SinkExt, StreamExt};
use serde_json::Value;
use tauri::{AppHandle, Emitter, Manager, State};
use tokio_tungstenite::tungstenite::Message;

use crate::auth;
use crate::http::{self, ClientError, ClientResult};
use crate::state::ClientState;

const CONNECT_TIMEOUT: Duration = Duration::from_secs(15);
const PING_INTERVAL: Duration = Duration::from_secs(25);
const STOP_CHECK_INTERVAL: Duration = Duration::from_secs(1);
const RECONNECT_MIN: Duration = Duration::from_secs(1);
const RECONNECT_MAX: Duration = Duration::from_secs(30);

/// Starts the notification stream. Returns `true` when a stream is running.
///
/// A ticket is fetched before the command returns so an unauthenticated or
/// unreachable server surfaces as a normal command error instead of silently
/// failing in the background. The background task fetches a fresh ticket for
/// every (re)connect.
#[tauri::command]
pub async fn start_notification_stream(
    app: AppHandle,
    state: State<'_, ClientState>,
) -> ClientResult<bool> {
    if state.notification_stream().is_active() {
        return Ok(true);
    }
    let first_ticket = issue_ticket(state.inner()).await?;
    let Some(generation) = state.notification_stream().begin() else {
        return Ok(true);
    };

    let handle = app.clone();
    tauri::async_runtime::spawn(async move {
        run_stream(handle, generation, first_ticket).await;
    });
    Ok(true)
}

/// Stops the background stream. Idempotent; a later start begins a new task.
#[tauri::command]
pub async fn stop_notification_stream(
    state: State<'_, ClientState>,
) -> ClientResult<bool> {
    state.notification_stream().stop();
    Ok(true)
}

fn is_current(app: &AppHandle, generation: u64) -> bool {
    app.state::<ClientState>()
        .notification_stream()
        .is_current(generation)
}

async fn run_stream(app: AppHandle, generation: u64, first_ticket: String) {
    let mut ticket = Some(first_ticket);
    let mut backoff = RECONNECT_MIN;

    while is_current(&app, generation) {
        match stream_once(&app, generation, ticket.take()).await {
            Ok(connected) => {
                if connected {
                    backoff = RECONNECT_MIN;
                }
            }
            Err(error) => {
                // Never log the ticket or token. The message is local text.
                eprintln!("notification stream: {error}");
            }
        }
        if !is_current(&app, generation) {
            break;
        }
        tokio::time::sleep(backoff).await;
        backoff = (backoff * 2).min(RECONNECT_MAX);
    }

    // Only release the stream if this task is still the current one; a new
    // start may already own it after stop + start.
    app.state::<ClientState>()
        .notification_stream()
        .finish(generation);
}

async fn stream_once(
    app: &AppHandle,
    generation: u64,
    ticket: Option<String>,
) -> ClientResult<bool> {
    let state = app.state::<ClientState>();
    let ticket = match ticket {
        Some(ticket) => ticket,
        None => issue_ticket(state.inner()).await?,
    };
    let base_url = state.base_url()?;
    let url = ws_url(&base_url, &ticket);

    let connected = tokio::time::timeout(
        CONNECT_TIMEOUT,
        tokio_tungstenite::connect_async(url.as_str()),
    )
    .await;
    let (socket, _) = match connected {
        Ok(Ok(pair)) => pair,
        Ok(Err(error)) => {
            return Err(ClientError::new(
                "WS_CONNECT_FAILED",
                format!("通知连接失败：{error}"),
            ))
        }
        Err(_) => {
            return Err(ClientError::new("WS_CONNECT_TIMEOUT", "通知连接超时"))
        }
    };

    let (mut write, mut read) = socket.split();
    let mut ticker = tokio::time::interval(PING_INTERVAL);
    ticker.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Delay);
    // The first tick resolves immediately; consume it so the first app-level
    // ping is sent one interval after connecting.
    ticker.tick().await;
    let mut stop_check = tokio::time::interval(STOP_CHECK_INTERVAL);
    stop_check.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Delay);

    loop {
        if !state.notification_stream().is_current(generation) {
            break;
        }
        tokio::select! {
            // Wakes the read loop so stop_notification_stream closes promptly
            // even when the server is idle.
            _ = stop_check.tick() => {}
            _ = ticker.tick() => {
                if write.send(Message::Text("{\"type\":\"ping\"}".to_string().into())).await.is_err() {
                    break;
                }
            }
            frame = read.next() => {
                match frame {
                    Some(Ok(Message::Text(text))) => emit_frame(app, text.as_str()),
                    Some(Ok(Message::Ping(payload))) => {
                        if write.send(Message::Pong(payload)).await.is_err() {
                            break;
                        }
                    }
                    Some(Ok(Message::Close(_))) | None => break,
                    Some(Ok(_)) => {}
                    Some(Err(_)) => break,
                }
            }
        }
    }

    Ok(true)
}

/// Forwards one text frame to the WebView as a `notification` event. The Vue
/// store accepts both `{"type":"notification","data":...}` envelopes and a
/// bare DTO, and ignores control frames such as pong.
fn emit_frame(app: &AppHandle, text: &str) {
    let Ok(payload) = serde_json::from_str::<Value>(text) else {
        return;
    };
    let _ = app.emit("notification", payload);
}

/// Fetches a WebSocket ticket through the authenticated HTTP path and retries
/// once after refreshing an expired access token.
async fn issue_ticket(state: &ClientState) -> ClientResult<String> {
    let token = match state.access_token() {
        Some(token) => token,
        None => auth::refresh_access_token(state, true).await?,
    };

    let result = http::request(
        state,
        "POST",
        "/api/v1/ws-ticket",
        None,
        None,
        None,
        Some(token),
    )
    .await;

    let response = match result {
        Err(error) if error.code == "UNAUTHORIZED" => {
            let token = auth::refresh_access_token(state, true).await?;
            http::request(
                state,
                "POST",
                "/api/v1/ws-ticket",
                None,
                None,
                None,
                Some(token),
            )
            .await?
        }
        other => other?,
    };

    let data = match response.get("data") {
        Some(data) => data.clone(),
        None => response,
    };
    data.get("ticket")
        .and_then(Value::as_str)
        .filter(|ticket| !ticket.trim().is_empty())
        .map(ToString::to_string)
        .ok_or_else(|| {
            ClientError::new("INVALID_RESPONSE", "WebSocket 票据响应缺少 ticket")
        })
}

/// Converts the configured base URL to a WebSocket URL. The ticket is base64url
/// plus `.`, but it is still percent-encoded defensively.
fn ws_url(base_url: &str, ticket: &str) -> String {
    let trimmed = base_url.trim_end_matches('/');
    let ws_base = if let Some(rest) = trimmed.strip_prefix("https://") {
        format!("wss://{rest}")
    } else if let Some(rest) = trimmed.strip_prefix("http://") {
        format!("ws://{rest}")
    } else {
        trimmed.to_string()
    };
    format!(
        "{}/api/v1/ws?ticket={}",
        ws_base.trim_end_matches('/'),
        encode_query(ticket)
    )
}

fn encode_query(value: &str) -> String {
    let mut out = String::with_capacity(value.len());
    for byte in value.bytes() {
        match byte {
            b'A'..=b'Z' | b'a'..=b'z' | b'0'..=b'9' | b'-' | b'_' | b'.' | b'~' => {
                out.push(byte as char);
            }
            other => out.push_str(&format!("%{other:02X}")),
        }
    }
    out
}

#[cfg(test)]
mod tests {
    use super::{encode_query, ws_url};

    #[test]
    fn converts_http_to_ws_and_strips_trailing_slash() {
        assert_eq!(
            ws_url("http://127.0.0.1:8080/", "abc.def"),
            "ws://127.0.0.1:8080/api/v1/ws?ticket=abc.def"
        );
    }

    #[test]
    fn converts_https_to_wss() {
        assert_eq!(
            ws_url("https://erp.example.com", "abc"),
            "wss://erp.example.com/api/v1/ws?ticket=abc"
        );
    }

    #[test]
    fn encodes_reserved_query_characters() {
        assert_eq!(encode_query("a+b/c=="), "a%2Bb%2Fc%3D%3D");
    }
}
