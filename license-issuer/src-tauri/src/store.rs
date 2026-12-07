//! Local customer and issued-license records.
//!
//! The file lives under the per-user app data directory and is rewritten
//! atomically after every mutation. Contact details stay in this file only and
//! are never embedded into a .sigil license.

use serde::{Deserialize, Serialize};
use std::fs;
use std::path::{Path, PathBuf};
use std::time::{SystemTime, UNIX_EPOCH};

fn now_unix() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|duration| duration.as_secs() as i64)
        .unwrap_or(0)
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
#[serde(rename_all = "camelCase")]
pub struct Customer {
    #[serde(default)]
    pub id: String,
    #[serde(default)]
    pub name: String,
    #[serde(default)]
    pub contact: String,
    #[serde(default)]
    pub phone: String,
    #[serde(default)]
    pub email: String,
    #[serde(default)]
    pub note: String,
    #[serde(default)]
    pub created_at: i64,
    #[serde(default)]
    pub updated_at: i64,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
#[serde(rename_all = "camelCase")]
pub struct LicenseRecord {
    #[serde(default)]
    pub id: String,
    #[serde(default)]
    pub license_id: String,
    #[serde(default)]
    pub customer_id: String,
    #[serde(default)]
    pub customer_name: String,
    #[serde(default)]
    pub contact: String,
    #[serde(default)]
    pub phone: String,
    #[serde(default)]
    pub email: String,
    #[serde(default)]
    pub product: String,
    #[serde(default)]
    pub edition: String,
    #[serde(default)]
    pub modules: Vec<String>,
    #[serde(default)]
    pub desktop_clients: i64,
    #[serde(default)]
    pub mobile_clients: i64,
    #[serde(default)]
    pub not_before: i64,
    #[serde(default)]
    pub expires_at: Option<i64>,
    #[serde(default)]
    pub issued_at: i64,
    #[serde(default)]
    pub machine_mode: String,
    #[serde(default)]
    pub machine_id: String,
    #[serde(default)]
    pub key_id: String,
    #[serde(default)]
    pub file_name: String,
    #[serde(default)]
    pub size: usize,
    #[serde(default)]
    pub note: String,
    #[serde(default)]
    pub created_at: i64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Settings {
    #[serde(default)]
    pub default_private_key_hex: String,
    #[serde(default = "default_edition")]
    pub default_edition: String,
    #[serde(default = "default_desktop_clients")]
    pub default_desktop_clients: i64,
    #[serde(default)]
    pub default_mobile: bool,
    #[serde(default)]
    pub default_mobile_clients: i64,
    #[serde(default = "default_validity")]
    pub default_validity: String,
    #[serde(default = "default_start_offset_days")]
    pub default_start_offset_days: i64,
    #[serde(default = "default_machine_mode")]
    pub default_machine_mode: String,
}

fn default_edition() -> String {
    "single".to_string()
}
fn default_desktop_clients() -> i64 {
    1
}
fn default_validity() -> String {
    "1y".to_string()
}
fn default_start_offset_days() -> i64 {
    1
}
fn default_machine_mode() -> String {
    "none".to_string()
}

impl Default for Settings {
    fn default() -> Self {
        Self {
            default_private_key_hex: String::new(),
            default_edition: default_edition(),
            default_desktop_clients: default_desktop_clients(),
            default_mobile: false,
            default_mobile_clients: 0,
            default_validity: default_validity(),
            default_start_offset_days: default_start_offset_days(),
            default_machine_mode: default_machine_mode(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
#[serde(rename_all = "camelCase")]
struct StoredData {
    #[serde(default)]
    version: u32,
    #[serde(default)]
    customers: Vec<Customer>,
    #[serde(default)]
    licenses: Vec<LicenseRecord>,
    #[serde(default)]
    settings: Settings,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Dashboard {
    pub total: usize,
    pub expiring_in_30_days: usize,
    pub expired: usize,
    pub permanent: usize,
    pub expiring: Vec<LicenseRecord>,
    pub recent: Vec<LicenseRecord>,
    pub horizon_days: i64,
    pub data_path: String,
    pub generated_at: i64,
}

pub struct Store {
    path: PathBuf,
    data: StoredData,
}

impl Store {
    pub fn open(path: PathBuf) -> Result<Self, String> {
        if let Some(parent) = path.parent() {
            fs::create_dir_all(parent).map_err(|error| format!("创建数据目录失败: {error}"))?;
        }
        let mut data = StoredData::default();
        if path.exists() {
            let raw = fs::read(&path).map_err(|error| format!("读取数据文件失败: {error}"))?;
            if !raw.is_empty() {
                data = serde_json::from_slice(&raw)
                    .map_err(|error| format!("解析数据文件失败: {error}"))?;
            }
        }
        data.version = 1;
        Ok(Self { path, data })
    }

    pub fn path(&self) -> &Path {
        &self.path
    }

    pub fn settings(&self) -> Settings {
        self.data.settings.clone()
    }

    pub fn save_settings(&mut self, settings: Settings) -> Result<Settings, String> {
        let mut settings = settings;
        settings.default_private_key_hex = settings.default_private_key_hex.trim().to_string();
        if settings.default_edition != "multi" {
            settings.default_edition = "single".to_string();
        }
        if settings.default_desktop_clients < 1 {
            settings.default_desktop_clients = 1;
        }
        if settings.default_mobile_clients < 0 {
            settings.default_mobile_clients = 0;
        }
        if !matches!(
            settings.default_validity.as_str(),
            "1y" | "6m" | "3m" | "permanent"
        ) {
            settings.default_validity = "1y".to_string();
        }
        if settings.default_start_offset_days < 0 {
            settings.default_start_offset_days = 0;
        }
        if !matches!(
            settings.default_machine_mode.as_str(),
            "none" | "strict" | "flexible"
        ) {
            settings.default_machine_mode = "none".to_string();
        }
        if settings.default_private_key_hex.is_empty() {
            // Keep the previous key when the settings form left it blank.
            settings.default_private_key_hex = self.data.settings.default_private_key_hex.clone();
        }
        self.data.settings = settings.clone();
        self.save()?;
        Ok(settings)
    }

    pub fn list_customers(&self) -> Vec<Customer> {
        let mut out = self.data.customers.clone();
        out.sort_by(|left, right| {
            left.name
                .to_ascii_lowercase()
                .cmp(&right.name.to_ascii_lowercase())
        });
        out
    }

    pub fn find_customer(&self, id: &str) -> Option<Customer> {
        self.data
            .customers
            .iter()
            .find(|customer| customer.id == id)
            .cloned()
    }

    pub fn upsert_customer(&mut self, mut customer: Customer) -> Result<Customer, String> {
        customer.name = customer.name.trim().to_string();
        if customer.name.is_empty() {
            return Err("客户名称不能为空".to_string());
        }
        customer.contact = customer.contact.trim().to_string();
        customer.phone = customer.phone.trim().to_string();
        customer.email = customer.email.trim().to_string();
        customer.note = customer.note.trim().to_string();
        let now = now_unix();
        if customer.id.trim().is_empty() {
            customer.id = new_id("cus");
            customer.created_at = now;
            customer.updated_at = now;
            self.data.customers.push(customer.clone());
        } else {
            let Some(existing) = self
                .data
                .customers
                .iter_mut()
                .find(|item| item.id == customer.id)
            else {
                return Err("客户不存在".to_string());
            };
            customer.created_at = existing.created_at;
            customer.updated_at = now;
            *existing = customer.clone();
        }
        self.save()?;
        Ok(customer)
    }

    pub fn delete_customer(&mut self, id: &str) -> Result<(), String> {
        let before = self.data.customers.len();
        self.data.customers.retain(|customer| customer.id != id);
        if self.data.customers.len() == before {
            return Err("客户不存在".to_string());
        }
        self.save()
    }

    pub fn add_license(&mut self, mut record: LicenseRecord) -> Result<LicenseRecord, String> {
        if record.license_id.trim().is_empty() {
            return Err("授权编号不能为空".to_string());
        }
        record.id = new_id("lic");
        record.created_at = now_unix();
        self.data.licenses.push(record.clone());
        self.save()?;
        Ok(record)
    }

    pub fn delete_license(&mut self, id: &str) -> Result<(), String> {
        let before = self.data.licenses.len();
        self.data.licenses.retain(|record| record.id != id);
        if self.data.licenses.len() == before {
            return Err("授权记录不存在".to_string());
        }
        self.save()
    }

    pub fn list_licenses(&self) -> Vec<LicenseRecord> {
        let mut out = self.data.licenses.clone();
        for record in &mut out {
            self.enrich(record);
        }
        out.sort_by(|left, right| match (left.expires_at, right.expires_at) {
            (None, None) => right.created_at.cmp(&left.created_at),
            (None, Some(_)) => std::cmp::Ordering::Greater,
            (Some(_), None) => std::cmp::Ordering::Less,
            (Some(left_expiry), Some(right_expiry)) => left_expiry
                .cmp(&right_expiry)
                .then_with(|| right.created_at.cmp(&left.created_at)),
        });
        out
    }

    pub fn build_dashboard(&self, horizon_days: i64) -> Dashboard {
        let horizon_days = if horizon_days <= 0 { 30 } else { horizon_days };
        let now = now_unix();
        let horizon = now + horizon_days * 24 * 60 * 60;
        let all = self.list_licenses();
        let mut dashboard = Dashboard {
            total: all.len(),
            expiring_in_30_days: 0,
            expired: 0,
            permanent: 0,
            expiring: Vec::new(),
            recent: Vec::new(),
            horizon_days,
            data_path: self.path().display().to_string(),
            generated_at: now,
        };
        for record in &all {
            match record.expires_at {
                None => dashboard.permanent += 1,
                Some(expires) if expires < now => dashboard.expired += 1,
                Some(expires) if expires <= horizon => {
                    dashboard.expiring_in_30_days += 1;
                    dashboard.expiring.push(record.clone());
                }
                Some(_) => {}
            }
        }
        let mut recent = all;
        recent.sort_by(|left, right| right.created_at.cmp(&left.created_at));
        recent.truncate(10);
        dashboard.recent = recent;
        dashboard
    }

    fn enrich(&self, record: &mut LicenseRecord) {
        if record.customer_id.is_empty() {
            return;
        }
        if let Some(customer) = self.find_customer(&record.customer_id) {
            record.customer_name = customer.name;
            record.contact = customer.contact;
            record.phone = customer.phone;
            record.email = customer.email;
        }
    }

    fn save(&self) -> Result<(), String> {
        let mut data = self.data.clone();
        data.version = 1;
        let raw = serde_json::to_vec_pretty(&data)
            .map_err(|error| format!("序列化数据文件失败: {error}"))?;
        let parent = self.path.parent().ok_or("数据文件路径无效")?;
        fs::create_dir_all(parent).map_err(|error| format!("创建数据目录失败: {error}"))?;
        let temp = parent.join(format!(".issuer-data-{}.tmp", new_id("tmp")));
        fs::write(&temp, raw).map_err(|error| format!("写入数据文件失败: {error}"))?;
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let _ = fs::set_permissions(&temp, fs::Permissions::from_mode(0o600));
        }
        fs::rename(&temp, &self.path).map_err(|error| {
            let _ = fs::remove_file(&temp);
            format!("保存数据文件失败: {error}")
        })
    }
}

fn new_id(prefix: &str) -> String {
    let mut raw = [0u8; 6];
    let _ = getrandom::fill(&mut raw);
    format!("{prefix}-{}", hex::encode(raw))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn temp_path() -> PathBuf {
        let mut raw = [0u8; 6];
        let _ = getrandom::fill(&mut raw);
        std::env::temp_dir().join(format!("stockforge-issuer-test-{}.json", hex::encode(raw)))
    }

    #[test]
    fn persists_settings() {
        let path = temp_path();
        let mut store = Store::open(path.clone()).unwrap();
        let mut settings = Settings::default();
        settings.default_edition = "multi".to_string();
        settings.default_desktop_clients = 8;
        settings.default_validity = "6m".to_string();
        settings.default_machine_mode = "strict".to_string();
        settings.default_private_key_hex = "ab".repeat(32);
        let saved = store.save_settings(settings).unwrap();
        assert_eq!(saved.default_edition, "multi");
        assert_eq!(saved.default_desktop_clients, 8);

        let reloaded = Store::open(path.clone()).unwrap();
        let loaded = reloaded.settings();
        assert_eq!(loaded.default_validity, "6m");
        assert_eq!(loaded.default_machine_mode, "strict");
        assert_eq!(loaded.default_private_key_hex, "ab".repeat(32));

        let _ = std::fs::remove_file(path);
    }

    #[test]
    fn stores_customers_and_expiry_records() {
        let path = temp_path();
        let mut store = Store::open(path.clone()).unwrap();
        let customer = store
            .upsert_customer(Customer {
                name: "测试客户".into(),
                contact: "张三".into(),
                phone: "13800000000".into(),
                email: "zhang@example.com".into(),
                ..Customer::default()
            })
            .unwrap();

        let now = now_unix();
        store
            .add_license(LicenseRecord {
                license_id: "SF-TEST-1".into(),
                customer_id: customer.id.clone(),
                customer_name: customer.name.clone(),
                edition: "multi".into(),
                desktop_clients: 5,
                mobile_clients: 2,
                not_before: now - 100,
                expires_at: Some(now + 10 * 86400),
                machine_mode: "strict".into(),
                file_name: "SF-TEST-1.sigil".into(),
                modules: vec!["core".into(), "multi_machine".into()],
                ..LicenseRecord::default()
            })
            .unwrap();

        let dashboard = store.build_dashboard(30);
        assert_eq!(dashboard.total, 1);
        assert_eq!(dashboard.expiring_in_30_days, 1);
        assert_eq!(dashboard.expired, 0);
        assert_eq!(dashboard.expiring.len(), 1);
        assert_eq!(dashboard.expiring[0].phone, "13800000000");

        let reloaded = Store::open(path.clone()).unwrap();
        assert_eq!(reloaded.list_customers().len(), 1);
        assert_eq!(reloaded.list_licenses().len(), 1);

        let id = reloaded.list_licenses()[0].id.clone();
        let mut reloaded = reloaded;
        reloaded.delete_license(&id).unwrap();
        assert_eq!(reloaded.list_licenses().len(), 0);
        reloaded.delete_customer(&customer.id).unwrap();
        assert_eq!(reloaded.list_customers().len(), 0);

        let _ = fs::remove_file(path);
    }
}
