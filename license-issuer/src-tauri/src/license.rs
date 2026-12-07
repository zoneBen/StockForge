//! Sigil-compatible .sigil license format, SM2 signing and machine binding.
//!
//! This mirrors the Go `licensekit` package and Sigil's sign/format crates so
//! licenses generated here are accepted by the StockForge server and by the
//! stock Sigil tools.

use base64::engine::general_purpose::STANDARD as BASE64;
use base64::Engine;
use serde::{Deserialize, Serialize};

use crate::envelope;
use sm2::dsa::signature::{Signer, Verifier};
use sm2::dsa::{Signature, SigningKey, VerifyingKey};
use sm3::{Digest, Sm3};

pub const DIST_ID: &str = "1234567812345678";
const MAGIC: &[u8; 6] = b"SIGIL1";
const FORMAT_VERSION: u8 = 1;
const HEADER_SIZE: usize = 13;
const SIGNATURE_SIZE: usize = 64;
const KEY_ID_SIZE: usize = 8;
const MAX_PAYLOAD_SIZE: usize = 1 << 20;

pub fn sm3_bytes(data: &[u8]) -> [u8; 32] {
    let mut hasher = Sm3::new();
    hasher.update(data);
    let out = hasher.finalize();
    let mut digest = [0u8; 32];
    digest.copy_from_slice(&out);
    digest
}

#[derive(Debug, Clone, Serialize, Deserialize, Default, PartialEq, Eq)]
#[serde(rename_all = "lowercase")]
pub enum MachineMode {
    #[default]
    None,
    Strict,
    Flexible,
}

impl MachineMode {
    pub fn as_str(&self) -> &'static str {
        match self {
            MachineMode::None => "none",
            MachineMode::Strict => "strict",
            MachineMode::Flexible => "flexible",
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct MachineComponent {
    pub kind: String,
    pub value: String,
    #[serde(default)]
    pub weight: u32,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MachineBinding {
    pub mode: MachineMode,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub threshold_bp: Option<u32>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub machine_id: Option<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub components: Vec<MachineComponent>,
}

impl Default for MachineBinding {
    fn default() -> Self {
        Self {
            mode: MachineMode::None,
            threshold_bp: None,
            machine_id: None,
            components: Vec::new(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Limits {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub max_resets: Option<u32>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub max_clock_skew_secs: Option<i64>,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct MetadataLimits {
    #[serde(default)]
    pub desktop_clients: i64,
    #[serde(default)]
    pub mobile_clients: i64,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Metadata {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub customer: String,
    #[serde(default)]
    pub edition: String,
    #[serde(default)]
    pub limits: MetadataLimits,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub note: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct LicensePayload {
    pub fmt: u32,
    pub license_id: String,
    pub product: String,
    pub issued_at: i64,
    pub not_before: i64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub expires_at: Option<i64>,
    #[serde(default)]
    pub modules: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub quotas: Option<serde_json::Value>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub machine: Option<MachineBinding>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub limits: Option<Limits>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub metadata: Option<Metadata>,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct ProfileComponent {
    pub kind: String,
    pub value: String,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct MachineProfile {
    pub machine_id: String,
    #[serde(default)]
    pub os: String,
    #[serde(default)]
    pub arch: String,
    #[serde(default)]
    pub collected_at: i64,
    #[serde(default)]
    pub components: Vec<ProfileComponent>,
}

impl MachineProfile {
    pub fn strict_binding(&self) -> Option<MachineBinding> {
        let machine_id = self.machine_id.trim().to_ascii_lowercase();
        if !is_hex64(&machine_id) {
            return None;
        }
        Some(MachineBinding {
            mode: MachineMode::Strict,
            machine_id: Some(machine_id),
            ..MachineBinding::default()
        })
    }

    pub fn flexible_binding(&self, threshold_bp: u32) -> Option<MachineBinding> {
        let components: Vec<MachineComponent> = self
            .components
            .iter()
            .filter_map(|component| {
                let weight = component_weight(&component.kind);
                if weight == 0 {
                    return None;
                }
                Some(MachineComponent {
                    kind: component.kind.to_ascii_lowercase(),
                    value: component.value.to_ascii_lowercase(),
                    weight,
                })
            })
            .collect();
        if components.is_empty() {
            return None;
        }
        Some(MachineBinding {
            mode: MachineMode::Flexible,
            threshold_bp: Some(threshold_bp.min(10000)),
            components,
            ..MachineBinding::default()
        })
    }
}

fn component_weight(kind: &str) -> u32 {
    match kind.trim().to_ascii_lowercase().as_str() {
        "machine_id" | "cpu" => 100,
        "mac" | "disk" => 30,
        _ => 0,
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct KeyInfo {
    pub public_key_hex: String,
    pub key_id: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct GeneratedKey {
    pub private_key_hex: String,
    pub public_key_hex: String,
    pub key_id: String,
}

pub fn parse_private_key(raw: &str) -> Result<[u8; 32], String> {
    let cleaned = raw
        .trim()
        .trim_start_matches("0x")
        .trim_start_matches("0X")
        .chars()
        .filter(|character| !character.is_whitespace())
        .collect::<String>();
    let bytes = hex::decode(&cleaned).map_err(|error| format!("私钥不是十六进制: {error}"))?;
    if bytes.len() != 32 {
        return Err("私钥必须是 32 字节（64 位十六进制）".to_string());
    }
    let mut secret = [0u8; 32];
    secret.copy_from_slice(&bytes);
    SigningKey::from_slice(DIST_ID, &secret).map_err(|_| "SM2 私钥无效".to_string())?;
    Ok(secret)
}

pub fn parse_public_key(raw: &str) -> Result<Vec<u8>, String> {
    let cleaned = raw
        .trim()
        .trim_start_matches("0x")
        .trim_start_matches("0X")
        .chars()
        .filter(|character| !character.is_whitespace())
        .collect::<String>();
    let bytes = hex::decode(&cleaned).map_err(|error| format!("公钥不是十六进制: {error}"))?;
    if bytes.len() != 65 || bytes[0] != 0x04 {
        return Err("公钥必须是 65 字节 SEC1 未压缩编码".to_string());
    }
    VerifyingKey::from_sec1_bytes(DIST_ID, &bytes).map_err(|_| "SM2 公钥无效".to_string())?;
    Ok(bytes)
}

pub fn key_info(secret: &[u8; 32]) -> Result<KeyInfo, String> {
    let key = SigningKey::from_slice(DIST_ID, secret).map_err(|_| "SM2 私钥无效".to_string())?;
    let public = key.verifying_key().to_sec1_bytes().to_vec();
    let key_id = key_id_hex(&public);
    Ok(KeyInfo {
        public_key_hex: hex::encode(&public),
        key_id,
    })
}

pub fn generate_key() -> Result<GeneratedKey, String> {
    let mut secret = [0u8; 32];
    for _ in 0..64 {
        getrandom::fill(&mut secret).map_err(|error| format!("随机数失败: {error}"))?;
        if let Ok(key) = SigningKey::from_slice(DIST_ID, &secret) {
            let public = key.verifying_key().to_sec1_bytes().to_vec();
            return Ok(GeneratedKey {
                private_key_hex: hex::encode(secret),
                public_key_hex: hex::encode(&public),
                key_id: key_id_hex(&public),
            });
        }
    }
    Err("无法生成有效的 SM2 私钥".to_string())
}

pub fn key_id_hex(public_sec1: &[u8]) -> String {
    let digest = sm3_bytes(public_sec1);
    hex::encode(&digest[..KEY_ID_SIZE])
}

fn sign_payload(secret: &[u8; 32], payload: &[u8]) -> Result<(Vec<u8>, [u8; 64]), String> {
    let key = SigningKey::from_slice(DIST_ID, secret).map_err(|_| "SM2 私钥无效".to_string())?;
    let signature: Signature = key.sign(payload);
    let mut out = [0u8; SIGNATURE_SIZE];
    out.copy_from_slice(&signature.to_bytes());
    Ok((key.verifying_key().to_sec1_bytes().to_vec(), out))
}

pub fn verify_payload(public_sec1: &[u8], payload: &[u8], signature: &[u8]) -> bool {
    if signature.len() != SIGNATURE_SIZE {
        return false;
    }
    let Ok(key) = VerifyingKey::from_sec1_bytes(DIST_ID, public_sec1) else {
        return false;
    };
    let Ok(signature) = Signature::from_slice(signature) else {
        return false;
    };
    key.verify(payload, &signature).is_ok()
}

#[derive(Debug, Clone)]
pub struct ParsedFile {
    pub payload: Vec<u8>,
    pub signature: Vec<u8>,
    pub key_id: [u8; KEY_ID_SIZE],
}

pub fn parse_file(bytes: &[u8]) -> Result<ParsedFile, String> {
    let minimum = HEADER_SIZE + SIGNATURE_SIZE + KEY_ID_SIZE;
    if bytes.len() < minimum {
        return Err("授权文件过短".to_string());
    }
    if &bytes[0..6] != MAGIC {
        return Err("授权文件标识不正确".to_string());
    }
    if bytes[6] != FORMAT_VERSION {
        return Err(format!("不支持的授权文件版本 {}", bytes[6]));
    }
    let payload_len = u32::from_le_bytes([bytes[9], bytes[10], bytes[11], bytes[12]]) as usize;
    if payload_len == 0 || payload_len > MAX_PAYLOAD_SIZE {
        return Err("授权载荷长度不正确".to_string());
    }
    let expected = HEADER_SIZE + payload_len + SIGNATURE_SIZE + KEY_ID_SIZE;
    if bytes.len() != expected {
        return Err(format!(
            "授权文件长度不匹配：期望 {expected}，实际 {}",
            bytes.len()
        ));
    }
    let payload = bytes[HEADER_SIZE..HEADER_SIZE + payload_len].to_vec();
    let sig_start = HEADER_SIZE + payload_len;
    let signature = bytes[sig_start..sig_start + SIGNATURE_SIZE].to_vec();
    let mut key_id = [0u8; KEY_ID_SIZE];
    key_id.copy_from_slice(
        &bytes[sig_start + SIGNATURE_SIZE..sig_start + SIGNATURE_SIZE + KEY_ID_SIZE],
    );
    Ok(ParsedFile {
        payload,
        signature,
        key_id,
    })
}

pub fn decode_payload(raw: &[u8]) -> Result<LicensePayload, String> {
    let payload: LicensePayload =
        serde_json::from_slice(raw).map_err(|error| format!("授权载荷解析失败: {error}"))?;
    validate_payload(&payload)?;
    Ok(payload)
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct IssueOptions {
    pub private_key_hex: String,
    pub license_id: String,
    pub product: String,
    pub customer: String,
    pub edition: String,
    pub mobile: bool,
    pub desktop_clients: i64,
    pub mobile_clients: i64,
    pub not_before: Option<i64>,
    pub expires_at: Option<i64>,
    #[serde(default)]
    pub machine: Option<MachineBinding>,
    pub note: String,
}

#[derive(Debug, Clone, Serialize)]
pub struct IssueResult {
    pub file_name: String,
    pub license_base64: String,
    pub license_id: String,
    pub key_id: String,
    pub size: usize,
    pub payload: LicensePayload,
    pub modules: Vec<String>,
    pub edition: String,
    pub not_before: i64,
    pub expires_at: Option<i64>,
}

pub fn issue(options: &IssueOptions) -> Result<IssueResult, String> {
    let secret = parse_private_key(&options.private_key_hex)?;
    let payload = build_payload(options)?;
    let payload_bytes =
        serde_json::to_vec(&payload).map_err(|error| format!("序列化授权载荷失败: {error}"))?;
    let (public, signature) = sign_payload(&secret, &payload_bytes)?;
    let key_id = key_id_hex(&public);
    let file_bytes = encode_file(&payload_bytes, &signature, &key_id)?;
    let sealed = envelope::seal(&file_bytes)?;
    let size = sealed.len();
    let customer = payload
        .metadata
        .as_ref()
        .map(|metadata| metadata.customer.as_str())
        .unwrap_or("");
    let prefix = if customer.trim().is_empty() {
        "stockforge-license".to_string()
    } else {
        safe_file_name(customer)
    };
    let date = chrono::Local::now().format("%Y%m%d");
    Ok(IssueResult {
        file_name: format!("{prefix}-{date}.sigil"),
        license_base64: BASE64.encode(&sealed),
        license_id: payload.license_id.clone(),
        key_id,
        size,
        modules: payload.modules.clone(),
        edition: payload
            .metadata
            .as_ref()
            .map(|metadata| metadata.edition.clone())
            .unwrap_or_default(),
        not_before: payload.not_before,
        expires_at: payload.expires_at,
        payload,
    })
}

pub fn build_payload(options: &IssueOptions) -> Result<LicensePayload, String> {
    let now = chrono::Utc::now();
    let now_unix = now.timestamp();
    let edition = {
        let value = options.edition.trim().to_ascii_lowercase();
        if value.is_empty() {
            "single".to_string()
        } else {
            value
        }
    };
    if edition != "single" && edition != "multi" {
        return Err("版本必须是 single 或 multi".to_string());
    }
    if options.desktop_clients < 1 {
        return Err("桌面客户端上限至少为 1".to_string());
    }
    if options.mobile_clients < 0 {
        return Err("客户端数量不能为负数".to_string());
    }
    let mobile_clients = if options.mobile {
        options.mobile_clients
    } else {
        0
    };
    let product = {
        let value = options.product.trim();
        if value.is_empty() {
            "stockforge".to_string()
        } else {
            value.to_string()
        }
    };
    let license_id = {
        let value = options.license_id.trim();
        if value.is_empty() {
            format!("SF-{}-{}", now.format("%Y%m%d"), random_hex(4))
        } else {
            value.to_string()
        }
    };
    let mut modules = vec!["core".to_string()];
    if edition == "multi" {
        modules.push("multi_machine".to_string());
    }
    if options.mobile {
        modules.push("mobile_app".to_string());
    }
    let not_before = options.not_before.unwrap_or(now_unix);
    if let Some(expires) = options.expires_at {
        if expires <= not_before {
            return Err("到期时间必须晚于生效时间".to_string());
        }
    }
    let machine = options
        .machine
        .clone()
        .filter(|binding| !matches!(binding.mode, MachineMode::None))
        .unwrap_or_default();
    let payload = LicensePayload {
        fmt: FORMAT_VERSION as u32,
        license_id,
        product,
        issued_at: now_unix,
        not_before,
        expires_at: options.expires_at,
        modules,
        quotas: None,
        machine: Some(machine),
        limits: Some(Limits {
            max_resets: Some(3),
            max_clock_skew_secs: Some(300),
        }),
        metadata: Some(Metadata {
            customer: options.customer.trim().to_string(),
            edition,
            limits: MetadataLimits {
                desktop_clients: options.desktop_clients,
                mobile_clients,
            },
            note: options.note.trim().to_string(),
        }),
    };
    validate_payload(&payload)?;
    Ok(payload)
}

fn validate_payload(payload: &LicensePayload) -> Result<(), String> {
    if payload.fmt != FORMAT_VERSION as u32 {
        return Err(format!("不支持的载荷版本 {}", payload.fmt));
    }
    if !is_valid_name(&payload.license_id) {
        return Err("授权编号必须是 1..=128 位 [A-Za-z0-9._-]".to_string());
    }
    if payload.product.is_empty() || payload.product.len() > 128 {
        return Err("产品标识长度不正确".to_string());
    }
    if payload.issued_at < 0 || payload.not_before < 0 {
        return Err("时间戳不能为负数".to_string());
    }
    if let Some(expires) = payload.expires_at {
        if expires <= payload.not_before {
            return Err("到期时间必须晚于生效时间".to_string());
        }
    }
    let mut seen = std::collections::HashSet::new();
    for module in &payload.modules {
        if !is_valid_name(module) {
            return Err(format!("模块名不合法: {module}"));
        }
        if !seen.insert(module) {
            return Err(format!("模块重复: {module}"));
        }
    }
    if let Some(machine) = &payload.machine {
        match machine.mode {
            MachineMode::None => {}
            MachineMode::Strict => {
                let Some(id) = machine.machine_id.as_deref() else {
                    return Err("严格绑定缺少 machine_id".to_string());
                };
                if !is_hex64(id) {
                    return Err("machine_id 必须是 64 位十六进制".to_string());
                }
            }
            MachineMode::Flexible => {
                if machine.components.is_empty() {
                    return Err("弹性绑定缺少硬件组件".to_string());
                }
                let positive = machine
                    .components
                    .iter()
                    .any(|component| component.weight > 0);
                if !positive {
                    return Err("弹性绑定至少需要一个正权重组件".to_string());
                }
                for component in &machine.components {
                    if !is_valid_name(&component.kind) {
                        return Err("硬件组件类型不合法".to_string());
                    }
                    if component.value.is_empty() || component.value.len() > 256 {
                        return Err("硬件组件值不合法".to_string());
                    }
                }
                if let Some(threshold) = machine.threshold_bp {
                    if threshold > 10000 {
                        return Err("threshold_bp 不能超过 10000".to_string());
                    }
                }
            }
        }
    }
    Ok(())
}

fn encode_file(payload: &[u8], signature: &[u8; 64], key_id: &str) -> Result<Vec<u8>, String> {
    if payload.is_empty() || payload.len() > MAX_PAYLOAD_SIZE {
        return Err("授权载荷长度超限".to_string());
    }
    let key_id_bytes = hex::decode(key_id).map_err(|_| "key id 编码失败".to_string())?;
    if key_id_bytes.len() != KEY_ID_SIZE {
        return Err("key id 长度不正确".to_string());
    }
    let mut out = Vec::with_capacity(HEADER_SIZE + payload.len() + SIGNATURE_SIZE + KEY_ID_SIZE);
    out.extend_from_slice(MAGIC);
    out.push(FORMAT_VERSION);
    out.extend_from_slice(&0u16.to_le_bytes());
    out.extend_from_slice(&(payload.len() as u32).to_le_bytes());
    out.extend_from_slice(payload);
    out.extend_from_slice(signature);
    out.extend_from_slice(&key_id_bytes);
    Ok(out)
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct InspectResult {
    pub key_id: String,
    pub signature_valid: bool,
    pub size: usize,
    pub payload: LicensePayload,
}

pub fn inspect(license_base64: &str, public_key_hex: &str) -> Result<InspectResult, String> {
    let bytes = BASE64
        .decode(license_base64.trim())
        .map_err(|_| "授权文件编码不正确".to_string())?;
    let plain = if envelope::is_sealed(&bytes) {
        envelope::open(&bytes)?
    } else {
        bytes.clone()
    };
    let file = parse_file(&plain)?;
    let payload = decode_payload(&file.payload)?;
    let mut signature_valid = false;
    if !public_key_hex.trim().is_empty() {
        let public = parse_public_key(public_key_hex)?;
        signature_valid = verify_payload(&public, &file.payload, &file.signature);
    }
    Ok(InspectResult {
        key_id: hex::encode(file.key_id),
        signature_valid,
        size: bytes.len(),
        payload,
    })
}

pub fn parse_machine(profile_json: &str, machine_code: &str) -> Result<MachineProfile, String> {
    let code = machine_code.trim().to_ascii_lowercase();
    if !code.is_empty() {
        if !is_hex64(&code) {
            return Err("机器码必须是 64 个十六进制字符".to_string());
        }
        return Ok(MachineProfile {
            machine_id: code.clone(),
            components: vec![ProfileComponent {
                kind: "machine_id".to_string(),
                value: code,
            }],
            ..MachineProfile::default()
        });
    }
    let raw = profile_json.trim();
    if raw.is_empty() {
        return Err("请粘贴机器码或机器档案 JSON".to_string());
    }
    if is_hex64(raw) {
        let code = raw.to_ascii_lowercase();
        return Ok(MachineProfile {
            machine_id: code.clone(),
            components: vec![ProfileComponent {
                kind: "machine_id".to_string(),
                value: code,
            }],
            ..MachineProfile::default()
        });
    }
    let mut profile: MachineProfile =
        serde_json::from_str(raw).map_err(|error| format!("机器档案解析失败: {error}"))?;
    profile.machine_id = profile.machine_id.trim().to_ascii_lowercase();
    if !is_hex64(&profile.machine_id) {
        return Err("机器档案缺少有效的 machine_id".to_string());
    }
    Ok(profile)
}

/// Parses an encrypted `.sfm` machine file produced by the StockForge server.
pub fn parse_machine_file(content_base64: &str) -> Result<MachineProfile, String> {
    let bytes = BASE64
        .decode(content_base64.trim())
        .map_err(|_| "机器码文件编码不正确".to_string())?;
    let plain = if envelope::is_sealed(&bytes) {
        envelope::open(&bytes)?
    } else {
        bytes
    };
    let mut profile: MachineProfile = serde_json::from_slice(&plain)
        .map_err(|error| format!("机器档案解析失败: {error}"))?;
    profile.machine_id = profile.machine_id.trim().to_ascii_lowercase();
    if !is_hex64(&profile.machine_id) {
        return Err("机器档案缺少有效的 machine_id".to_string());
    }
    Ok(profile)
}

fn random_hex(bytes: usize) -> String {
    let mut buffer = vec![0u8; bytes];
    let _ = getrandom::fill(&mut buffer);
    hex::encode(buffer)
}

fn safe_file_name(value: &str) -> String {
    let mut out = String::with_capacity(value.len());
    for character in value.chars() {
        if character.is_control()
            || matches!(
                character,
                '/' | '\\' | ':' | '*' | '?' | '"' | '<' | '>' | '|'
            )
        {
            out.push('_');
        } else {
            out.push(character);
        }
        if out.chars().count() >= 80 {
            break;
        }
    }
    let trimmed = out.trim().trim_matches('.').to_string();
    if trimmed.is_empty() {
        "stockforge-license".to_string()
    } else {
        trimmed
    }
}

fn is_valid_name(value: &str) -> bool {
    if value.is_empty() || value.len() > 128 {
        return false;
    }
    value
        .bytes()
        .all(|byte| byte.is_ascii_alphanumeric() || matches!(byte, b'_' | b'-' | b'.'))
}

fn is_hex64(value: &str) -> bool {
    value.len() == 64 && value.bytes().all(|byte| byte.is_ascii_hexdigit())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn options(secret: &[u8; 32]) -> IssueOptions {
        IssueOptions {
            private_key_hex: hex::encode(secret),
            license_id: "SF-TEST-0001".to_string(),
            product: "stockforge".to_string(),
            customer: "测试客户".to_string(),
            edition: "multi".to_string(),
            mobile: true,
            desktop_clients: 5,
            mobile_clients: 3,
            not_before: Some(1_765_000_000),
            expires_at: Some(1_800_000_000),
            machine: None,
            note: "unit test".to_string(),
        }
    }

    #[test]
    fn sign_and_verify_roundtrip() {
        let generated = generate_key().unwrap();
        let secret = parse_private_key(&generated.private_key_hex).unwrap();
        let result = issue(&options(&secret)).unwrap();
        let sealed = BASE64.decode(&result.license_base64).unwrap();
        assert!(envelope::is_sealed(&sealed));
        let bytes = envelope::open(&sealed).unwrap();
        let file = parse_file(&bytes).unwrap();
        let public = parse_public_key(&generated.public_key_hex).unwrap();
        assert!(verify_payload(&public, &file.payload, &file.signature));
        let payload = decode_payload(&file.payload).unwrap();
        assert_eq!(payload.license_id, "SF-TEST-0001");
        assert!(payload.modules.contains(&"multi_machine".to_string()));
        assert!(payload.modules.contains(&"mobile_app".to_string()));
        assert!(result.file_name.contains("测试客户-"));
        assert!(result.file_name.ends_with(".sigil"));
    }

    #[test]
    fn tampered_payload_fails() {
        let generated = generate_key().unwrap();
        let secret = parse_private_key(&generated.private_key_hex).unwrap();
        let result = issue(&options(&secret)).unwrap();
        let sealed = BASE64.decode(&result.license_base64).unwrap();
        let mut bytes = envelope::open(&sealed).unwrap();
        bytes[HEADER_SIZE] ^= 0x01;
        let file = parse_file(&bytes).unwrap();
        let public = parse_public_key(&generated.public_key_hex).unwrap();
        assert!(!verify_payload(&public, &file.payload, &file.signature));
    }

    #[test]
    fn inspect_accepts_sealed_license() {
        let generated = generate_key().unwrap();
        let secret = parse_private_key(&generated.private_key_hex).unwrap();
        let result = issue(&options(&secret)).unwrap();
        let inspected = inspect(&result.license_base64, &generated.public_key_hex).unwrap();
        assert!(inspected.signature_valid);
        assert_eq!(inspected.payload.license_id, "SF-TEST-0001");
    }

    #[test]
    fn parses_encrypted_machine_file() {
        let profile = MachineProfile {
            machine_id: "ab".repeat(32),
            os: "windows".into(),
            arch: "x86_64".into(),
            components: vec![ProfileComponent {
                kind: "machine_id".into(),
                value: "ab".repeat(32),
            }],
            ..MachineProfile::default()
        };
        let raw = serde_json::to_vec(&profile).unwrap();
        let sealed = envelope::seal(&raw).unwrap();
        let parsed = parse_machine_file(&BASE64.encode(sealed)).unwrap();
        assert_eq!(parsed.machine_id, profile.machine_id);
    }

    #[test]
    fn metadata_contains_no_contact_fields() {
        let generated = generate_key().unwrap();
        let secret = parse_private_key(&generated.private_key_hex).unwrap();
        let result = issue(&options(&secret)).unwrap();
        let json = serde_json::to_string(&result.payload).unwrap();
        assert!(json.contains("测试客户"));
        assert!(!json.contains("phone"));
        assert!(!json.contains("email"));
        assert!(!json.contains("contact"));
    }

    #[test]
    fn strict_binding_is_serialized() {
        let generated = generate_key().unwrap();
        let secret = parse_private_key(&generated.private_key_hex).unwrap();
        let machine_id = "ab".repeat(32);
        let mut opts = options(&secret);
        opts.machine = Some(MachineBinding {
            mode: MachineMode::Strict,
            machine_id: Some(machine_id.clone()),
            ..MachineBinding::default()
        });
        let result = issue(&opts).unwrap();
        assert!(result.payload.machine.is_some());
        assert_eq!(
            result.payload.machine.unwrap().machine_id.as_deref(),
            Some(machine_id.as_str())
        );
    }

    #[test]
    fn flexible_binding_uses_weights() {
        let profile = MachineProfile {
            machine_id: "ab".repeat(32),
            components: vec![
                ProfileComponent {
                    kind: "machine_id".into(),
                    value: "ab".repeat(32),
                },
                ProfileComponent {
                    kind: "cpu".into(),
                    value: "cd".repeat(32),
                },
                ProfileComponent {
                    kind: "mac".into(),
                    value: "ef".repeat(32),
                },
            ],
            ..MachineProfile::default()
        };
        let binding = profile.flexible_binding(7000).unwrap();
        assert_eq!(binding.mode, MachineMode::Flexible);
        assert_eq!(binding.components.len(), 3);
    }

    #[test]
    fn parses_bare_machine_code() {
        let code = "ab".repeat(32);
        let profile = parse_machine("", &code).unwrap();
        assert_eq!(profile.machine_id, code);
        assert_eq!(profile.components.len(), 1);
    }
}
