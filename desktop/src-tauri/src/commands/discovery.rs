//! LAN discovery over UDP broadcast.
//!
//! Clients broadcast `STOCKFORGE_DISCOVER_V1 <nonce>` to port 47777 and collect
//! unicast JSON replies from StockForge servers. Manual server entry still
//! works for WAN, port-forwarded and reverse-proxied deployments.

use std::collections::BTreeMap;
use std::net::{Ipv4Addr, SocketAddr, SocketAddrV4, UdpSocket};
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

use serde::{Deserialize, Serialize};

const DISCOVERY_PORT: u16 = 47777;
const PROBE_PREFIX: &str = "STOCKFORGE_DISCOVER_V1";
const SERVICE: &str = "stockforge";
const PROTOCOL: &str = "stockforge-discovery";
const PROTOCOL_VERSION: u32 = 1;
const READ_SLICE: Duration = Duration::from_millis(200);

/// A server announced on the local network.
#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct DiscoveredServer {
    pub name: String,
    pub url: String,
    pub urls: Vec<String>,
    pub server_version: String,
    pub address: String,
}

#[derive(Debug, Deserialize)]
struct Reply {
    service: String,
    protocol: String,
    protocol_version: u32,
    #[serde(default)]
    name: String,
    #[serde(default)]
    server_version: String,
    #[serde(default)]
    url: String,
    #[serde(default)]
    urls: Vec<String>,
    #[serde(default)]
    nonce: String,
}

/// Scans the LAN for StockForge servers.
#[tauri::command]
pub async fn discover_servers(timeout_ms: Option<u64>) -> Result<Vec<DiscoveredServer>, String> {
    let timeout = Duration::from_millis(timeout_ms.unwrap_or(2500).clamp(300, 10_000));
    tauri::async_runtime::spawn_blocking(move || scan(timeout))
        .await
        .map_err(|error| format!("局域网扫描失败：{error}"))?
}

fn scan(timeout: Duration) -> Result<Vec<DiscoveredServer>, String> {
    let socket = UdpSocket::bind(SocketAddrV4::new(Ipv4Addr::UNSPECIFIED, 0))
        .map_err(|error| format!("无法创建 UDP 套接字：{error}"))?;
    socket
        .set_broadcast(true)
        .map_err(|error| format!("无法启用广播：{error}"))?;

    let nonce = new_nonce();
    let probe = build_probe(&nonce);
    let targets = [
        SocketAddrV4::new(Ipv4Addr::BROADCAST, DISCOVERY_PORT),
        SocketAddrV4::new(Ipv4Addr::LOCALHOST, DISCOVERY_PORT),
    ];
    for target in targets {
        // A missing route for one target must not abort the whole scan.
        let _ = socket.send_to(&probe, SocketAddr::V4(target));
    }

    let deadline = Instant::now() + timeout;
    let mut buf = [0u8; 2048];
    let mut found: BTreeMap<String, DiscoveredServer> = BTreeMap::new();
    while Instant::now() < deadline {
        let remaining = deadline.saturating_duration_since(Instant::now());
        let slice = remaining.min(READ_SLICE);
        if slice.is_zero() {
            break;
        }
        let _ = socket.set_read_timeout(Some(slice));
        let (len, from) = match socket.recv_from(&mut buf) {
            Ok(value) => value,
            Err(error)
                if error.kind() == std::io::ErrorKind::WouldBlock
                    || error.kind() == std::io::ErrorKind::TimedOut =>
            {
                continue;
            }
            Err(error) => return Err(format!("接收局域网广播失败：{error}")),
        };
        let Some(server) = parse_reply(&buf[..len], &nonce, from) else {
            continue;
        };
        found.entry(server.url.clone()).or_insert(server);
    }
    Ok(found.into_values().collect())
}

fn new_nonce() -> String {
    let nanos = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|duration| duration.as_nanos())
        .unwrap_or(0);
    format!("{nanos:x}{:x}", std::process::id())
}

fn build_probe(nonce: &str) -> Vec<u8> {
    format!("{PROBE_PREFIX} {nonce}").into_bytes()
}

fn parse_reply(payload: &[u8], nonce: &str, from: SocketAddr) -> Option<DiscoveredServer> {
    let reply: Reply = serde_json::from_slice(payload).ok()?;
    if reply.service != SERVICE
        || reply.protocol != PROTOCOL
        || reply.protocol_version != PROTOCOL_VERSION
    {
        return None;
    }
    if reply.nonce != nonce {
        return None;
    }
    let url = reply.url.trim();
    if !(url.starts_with("http://") || url.starts_with("https://")) {
        return None;
    }
    let name = if reply.name.trim().is_empty() {
        "StockForge".to_string()
    } else {
        reply.name.trim().to_string()
    };
    let mut urls: Vec<String> = reply
        .urls
        .into_iter()
        .filter(|value| value.starts_with("http://") || value.starts_with("https://"))
        .collect();
    if !urls.iter().any(|value| value == url) {
        urls.insert(0, url.to_string());
    }
    Some(DiscoveredServer {
        name,
        url: url.to_string(),
        urls,
        server_version: reply.server_version,
        address: from.ip().to_string(),
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    fn sample(nonce: &str) -> Vec<u8> {
        format!(
            r#"{{"service":"stockforge","protocol":"stockforge-discovery","protocol_version":1,"name":"Main","server_version":"1.2.3","url":"http://192.168.1.5:8080","urls":["http://192.168.1.5:8080"],"api_prefix":"/api/v1","nonce":"{nonce}"}}"#
        )
        .into_bytes()
    }

    #[test]
    fn parses_valid_reply() {
        let from: SocketAddr = "192.168.1.5:47777".parse().expect("addr");
        let server = parse_reply(&sample("abc"), "abc", from).expect("server");
        assert_eq!(server.name, "Main");
        assert_eq!(server.url, "http://192.168.1.5:8080");
        assert_eq!(server.server_version, "1.2.3");
        assert_eq!(server.address, "192.168.1.5");
    }

    #[test]
    fn rejects_wrong_nonce() {
        let from: SocketAddr = SocketAddr::from((Ipv4Addr::LOCALHOST, 47777));
        assert!(parse_reply(&sample("abc"), "other", from).is_none());
    }

    #[test]
    fn rejects_foreign_payload() {
        let from: SocketAddr = SocketAddr::from((Ipv4Addr::LOCALHOST, 47777));
        let payload = br#"{"service":"other","protocol":"x","protocol_version":1,"nonce":"abc"}"#;
        assert!(parse_reply(payload, "abc", from).is_none());
    }

    #[test]
    fn probe_contains_magic_and_nonce() {
        let probe = build_probe("deadbeef");
        let text = String::from_utf8(probe).expect("utf8");
        assert!(text.starts_with(PROBE_PREFIX));
        assert!(text.ends_with("deadbeef"));
    }
}
