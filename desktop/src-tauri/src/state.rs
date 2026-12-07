use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::RwLock;
use std::time::Duration;

use reqwest::Client;

use crate::http::{ClientError, ClientResult};

/// Cancellation handle for the one native notification WebSocket. The
/// generation counter invalidates a background task after stop/start, and the
/// active flag prevents duplicate sockets.
pub struct NotificationStreamControl {
    active: AtomicBool,
    generation: AtomicU64,
}

impl NotificationStreamControl {
    fn new() -> Self {
        Self {
            active: AtomicBool::new(false),
            generation: AtomicU64::new(0),
        }
    }

    pub fn is_active(&self) -> bool {
        self.active.load(Ordering::SeqCst)
    }

    /// Claims the stream. Returns `None` when another task already owns it.
    pub fn begin(&self) -> Option<u64> {
        if self.active.swap(true, Ordering::SeqCst) {
            return None;
        }
        Some(self.generation.fetch_add(1, Ordering::SeqCst) + 1)
    }

    pub fn stop(&self) {
        self.active.store(false, Ordering::SeqCst);
        self.generation.fetch_add(1, Ordering::SeqCst);
    }

    pub fn is_current(&self, generation: u64) -> bool {
        self.generation.load(Ordering::SeqCst) == generation
    }

    /// Releases the stream only if this task is still the owner.
    pub fn finish(&self, generation: u64) {
        if self.is_current(generation) {
            self.active.store(false, Ordering::SeqCst);
        }
    }
}

/// Shared desktop client state.
///
/// The refresh token intentionally lives only in the OS keychain. The access
/// token is held in this process memory (never in the WebView) and is cleared
/// when the client logs out or the application exits.
pub struct ClientState {
    base_url: RwLock<Option<String>>,
    access_token: RwLock<Option<String>>,
    client_id: String,
    pub http: Client,
    pub refresh_lock: tokio::sync::Mutex<()>,
    notification_stream: NotificationStreamControl,
}

impl ClientState {
    pub fn new() -> ClientResult<Self> {
        let http = Client::builder()
            .connect_timeout(Duration::from_secs(10))
            .timeout(Duration::from_secs(45))
            .user_agent(format!("StockForge-Desktop/{}", env!("CARGO_PKG_VERSION")))
            .build()
            .map_err(|error| {
                ClientError::new(
                    "HTTP_INIT_FAILED",
                    format!("HTTP 客户端初始化失败：{error}"),
                )
            })?;

        let client_id = crate::clientid::load_or_create().map_err(|message| {
            ClientError::new(
                "CLIENT_ID_FAILED",
                format!("客户端标识初始化失败：{message}"),
            )
        })?;

        Ok(Self {
            base_url: RwLock::new(None),
            access_token: RwLock::new(None),
            client_id,
            http,
            refresh_lock: tokio::sync::Mutex::new(()),
            notification_stream: NotificationStreamControl::new(),
        })
    }

    /// Stable per-installation id sent to the server.
    pub fn client_id(&self) -> &str {
        &self.client_id
    }

    pub fn notification_stream(&self) -> &NotificationStreamControl {
        &self.notification_stream
    }

    pub fn set_base_url(&self, raw: &str) -> ClientResult<String> {
        let normalized = normalize_base_url(raw)?;
        let mut guard = self
            .base_url
            .write()
            .map_err(|_| ClientError::new("STATE_POISONED", "客户端配置状态已损坏，请重启应用"))?;
        *guard = Some(normalized.clone());
        Ok(normalized)
    }

    pub fn base_url(&self) -> ClientResult<String> {
        let guard = self
            .base_url
            .read()
            .map_err(|_| ClientError::new("STATE_POISONED", "客户端配置状态已损坏，请重启应用"))?;
        guard
            .clone()
            .ok_or_else(|| ClientError::new("SERVER_NOT_CONFIGURED", "尚未配置服务器地址"))
    }

    pub fn set_access_token(&self, token: Option<String>) {
        if let Ok(mut guard) = self.access_token.write() {
            *guard = token;
        }
    }

    pub fn access_token(&self) -> Option<String> {
        self.access_token
            .read()
            .ok()
            .and_then(|guard| guard.clone())
    }

    pub fn clear_access_token(&self) {
        self.set_access_token(None);
    }
}

/// Normalizes a user-entered server URL. The API prefix is intentionally not
/// part of the base URL: `http://host:8080/api/v1` becomes `http://host:8080`.
pub fn normalize_base_url(raw: &str) -> ClientResult<String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Err(ClientError::new(
            "SERVER_NOT_CONFIGURED",
            "请填写服务器地址",
        ));
    }

    let lower = trimmed.to_ascii_lowercase();
    let with_scheme = if lower.starts_with("http://") || lower.starts_with("https://") {
        trimmed.to_string()
    } else {
        format!("http://{trimmed}")
    };

    if with_scheme
        .chars()
        .any(|character| character.is_whitespace() || matches!(character, '?' | '#'))
    {
        return Err(ClientError::new(
            "INVALID_SERVER_URL",
            "服务器地址格式不正确",
        ));
    }

    let without_trailing = with_scheme.trim_end_matches('/');
    let without_api = without_trailing
        .strip_suffix("/api/v1")
        .unwrap_or(without_trailing)
        .trim_end_matches('/');

    let Some((scheme, authority)) = without_api.split_once("://") else {
        return Err(ClientError::new(
            "INVALID_SERVER_URL",
            "服务器地址必须使用 http:// 或 https://",
        ));
    };

    let scheme_lower = scheme.to_ascii_lowercase();
    let host = authority.split('/').next().unwrap_or_default();
    if !matches!(scheme_lower.as_str(), "http" | "https") || host.is_empty() {
        return Err(ClientError::new(
            "INVALID_SERVER_URL",
            "服务器地址必须包含有效主机",
        ));
    }
    if authority.contains('@') || authority.contains('\\') || authority.contains("://") {
        return Err(ClientError::new(
            "INVALID_SERVER_URL",
            "服务器地址不允许包含凭据或非法字符",
        ));
    }

    Ok(format!("{}{}", scheme_lower, &without_api[scheme.len()..]))
}

#[cfg(test)]
mod tests {
    use super::normalize_base_url;

    #[test]
    fn strips_trailing_slash_and_api_prefix() {
        assert_eq!(
            normalize_base_url("http://127.0.0.1:8080/api/v1/").unwrap(),
            "http://127.0.0.1:8080"
        );
    }

    #[test]
    fn adds_http_scheme() {
        assert_eq!(
            normalize_base_url("192.168.1.10:8080").unwrap(),
            "http://192.168.1.10:8080"
        );
    }

    #[test]
    fn rejects_embedded_credentials() {
        assert!(normalize_base_url("http://user:pass@example.com").is_err());
    }
}
