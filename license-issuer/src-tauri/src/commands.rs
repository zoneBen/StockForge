use base64::engine::general_purpose::STANDARD as BASE64;
use base64::Engine;
use serde::{Deserialize, Serialize};
use std::sync::Mutex;
use tauri::State;
use tauri_plugin_dialog::DialogExt;

use crate::license::{
    self, GeneratedKey, InspectResult, IssueOptions, KeyInfo, MachineBinding, MachineProfile,
};
use crate::store::{Customer, Dashboard, LicenseRecord, Settings, Store};

#[tauri::command]
pub fn load_key(private_key_hex: String) -> Result<KeyInfo, String> {
    let secret = license::parse_private_key(&private_key_hex)?;
    license::key_info(&secret)
}

#[tauri::command]
pub fn generate_key() -> Result<GeneratedKey, String> {
    license::generate_key()
}

#[tauri::command]
pub fn parse_machine(profile_json: String, machine_code: String) -> Result<MachineProfile, String> {
    license::parse_machine(&profile_json, &machine_code)
}

#[tauri::command]
pub fn inspect_license(
    license_base64: String,
    public_key_hex: String,
) -> Result<InspectResult, String> {
    license::inspect(&license_base64, &public_key_hex)
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct IssueRequest {
    #[serde(default)]
    pub private_key_hex: String,
    #[serde(default)]
    pub license_id: String,
    #[serde(default)]
    pub product: String,
    #[serde(default)]
    pub edition: String,
    #[serde(default)]
    pub mobile: bool,
    #[serde(default)]
    pub desktop_clients: i64,
    #[serde(default)]
    pub mobile_clients: i64,
    #[serde(default)]
    pub not_before: Option<i64>,
    #[serde(default)]
    pub expires_at: Option<i64>,
    #[serde(default)]
    pub validity: String,
    #[serde(default)]
    pub machine_mode: String,
    #[serde(default)]
    pub machine_profile: Option<MachineProfile>,
    #[serde(default)]
    pub machine_id: String,
    #[serde(default)]
    pub note: String,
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
    pub save_customer: bool,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct IssueCommandResult {
    pub record: LicenseRecord,
    pub file_name: String,
    pub license_base64: String,
    pub license_id: String,
    pub key_id: String,
    pub size: usize,
    pub payload: license::LicensePayload,
    pub modules: Vec<String>,
    pub edition: String,
    pub not_before: i64,
    pub expires_at: Option<i64>,
}

#[tauri::command]
pub fn issue_license(
    state: State<'_, Mutex<Store>>,
    request: IssueRequest,
) -> Result<IssueCommandResult, String> {
    let mut store = state
        .lock()
        .map_err(|_| "数据状态已损坏，请重启工具".to_string())?;

    let settings = store.settings();
    let customer = resolve_customer(&mut store, &request)?;
    let edition = {
        let requested = request.edition.trim().to_ascii_lowercase();
        if requested == "single" || requested == "multi" {
            requested
        } else {
            settings.default_edition.clone()
        }
    };
    let desktop_clients = if request.desktop_clients > 0 {
        request.desktop_clients
    } else {
        settings.default_desktop_clients
    };
    let mobile = edition == "multi" && request.mobile;
    let mobile_clients = if mobile {
        if request.mobile_clients > 0 {
            request.mobile_clients
        } else {
            settings.default_mobile_clients
        }
    } else {
        0
    };
    let machine_mode = if request.machine_mode.trim().is_empty() {
        settings.default_machine_mode.clone()
    } else {
        request.machine_mode.clone()
    };
    let (machine, machine_id) = build_machine(&request, &machine_mode)?;
    let (not_before, expires_at) = resolve_window(&request, &settings);
    let private_key_hex = if request.private_key_hex.trim().is_empty() {
        settings.default_private_key_hex.clone()
    } else {
        request.private_key_hex.clone()
    };

    let options = IssueOptions {
        private_key_hex,
        license_id: request.license_id.trim().to_string(),
        product: if request.product.trim().is_empty() {
            "stockforge".to_string()
        } else {
            request.product.trim().to_string()
        },
        customer: customer.name.clone(),
        edition: edition.clone(),
        mobile,
        desktop_clients,
        mobile_clients,
        not_before,
        expires_at,
        machine: Some(machine.clone()),
        note: request.note.clone(),
    };
    let issued = license::issue(&options)?;

    let record = LicenseRecord {
        id: String::new(),
        license_id: issued.license_id.clone(),
        customer_id: customer.id.clone(),
        customer_name: customer.name.clone(),
        contact: customer.contact.clone(),
        phone: customer.phone.clone(),
        email: customer.email.clone(),
        product: if request.product.trim().is_empty() {
            "stockforge".to_string()
        } else {
            request.product.trim().to_string()
        },
        edition: issued.edition.clone(),
        modules: issued.modules.clone(),
        desktop_clients,
        mobile_clients,
        not_before: issued.not_before,
        expires_at: issued.expires_at,
        issued_at: issued.payload.issued_at,
        machine_mode: machine.mode.as_str().to_string(),
        machine_id,
        key_id: issued.key_id.clone(),
        file_name: issued.file_name.clone(),
        size: issued.size,
        note: request.note.trim().to_string(),
        created_at: 0,
    };
    let record = store.add_license(record)?;

    Ok(IssueCommandResult {
        record,
        file_name: issued.file_name,
        license_base64: issued.license_base64,
        license_id: issued.license_id,
        key_id: issued.key_id,
        size: issued.size,
        payload: issued.payload,
        modules: issued.modules,
        edition: issued.edition,
        not_before: issued.not_before,
        expires_at: issued.expires_at,
    })
}

fn resolve_customer(store: &mut Store, request: &IssueRequest) -> Result<Customer, String> {
    let customer_id = request.customer_id.trim();
    if !customer_id.is_empty() {
        return store
            .find_customer(customer_id)
            .ok_or_else(|| "所选客户档案不存在，请刷新后重试".to_string());
    }
    let name = request.customer_name.trim();
    if name.is_empty() {
        return Err("请填写或选择客户名称".to_string());
    }
    let customer = Customer {
        id: String::new(),
        name: name.to_string(),
        contact: request.contact.trim().to_string(),
        phone: request.phone.trim().to_string(),
        email: request.email.trim().to_string(),
        note: String::new(),
        created_at: 0,
        updated_at: 0,
    };
    if request.save_customer {
        return store.upsert_customer(customer);
    }
    Ok(customer)
}

fn build_machine(
    request: &IssueRequest,
    mode: &str,
) -> Result<(MachineBinding, String), String> {
    let mode = mode.trim().to_ascii_lowercase();
    if mode.is_empty() || mode == "none" {
        return Ok((MachineBinding::default(), String::new()));
    }
    let mut profile = request.machine_profile.clone().unwrap_or_default();
    if profile.machine_id.trim().is_empty() && !request.machine_id.trim().is_empty() {
        profile = license::parse_machine("", &request.machine_id)?;
    }
    if profile.machine_id.trim().is_empty() {
        return Err("已选择硬件绑定，但服务器机器码为空".to_string());
    }
    match mode.as_str() {
        "strict" => {
            let binding = profile
                .strict_binding()
                .ok_or_else(|| "机器码格式不正确，无法严格绑定".to_string())?;
            let machine_id = profile.machine_id.trim().to_ascii_lowercase();
            Ok((binding, machine_id))
        }
        "flexible" => {
            let binding = profile
                .flexible_binding(7000)
                .ok_or_else(|| "机器档案没有可用的硬件组件，无法弹性绑定".to_string())?;
            let machine_id = profile.machine_id.trim().to_ascii_lowercase();
            Ok((binding, machine_id))
        }
        other => Err(format!("不支持的绑定方式: {other}")),
    }
}

fn resolve_window(request: &IssueRequest, settings: &Settings) -> (Option<i64>, Option<i64>) {
    let now = chrono::Utc::now().timestamp();
    let offset_days = settings.default_start_offset_days.max(0);
    let validity = match request.validity.as_str() {
        "1y" | "6m" | "3m" | "permanent" => request.validity.as_str(),
        _ => settings.default_validity.as_str(),
    };
    let not_before = request.not_before.or(Some(now - offset_days * 86_400));
    let expires_at = request.expires_at.or_else(|| {
        if validity == "permanent" {
            return None;
        }
        let start = not_before.unwrap_or(now);
        let days = match validity {
            "6m" => 183,
            "3m" => 91,
            _ => 365,
        };
        Some(start + days * 86_400)
    });
    (not_before, expires_at)
}

#[tauri::command]
pub fn parse_machine_file(content_base64: String) -> Result<MachineProfile, String> {
    license::parse_machine_file(&content_base64)
}

#[tauri::command]
pub fn get_settings(state: State<'_, Mutex<Store>>) -> Result<Settings, String> {
    let store = state
        .lock()
        .map_err(|_| "数据状态已损坏".to_string())?;
    Ok(store.settings())
}

#[tauri::command]
pub fn save_settings(
    state: State<'_, Mutex<Store>>,
    settings: Settings,
) -> Result<Settings, String> {
    let mut store = state
        .lock()
        .map_err(|_| "数据状态已损坏".to_string())?;
    store.save_settings(settings)
}

#[tauri::command]
pub fn list_customers(state: State<'_, Mutex<Store>>) -> Result<Vec<Customer>, String> {
    let store = state.lock().map_err(|_| "数据状态已损坏".to_string())?;
    Ok(store.list_customers())
}

#[tauri::command]
pub fn save_customer(
    state: State<'_, Mutex<Store>>,
    customer: Customer,
) -> Result<Customer, String> {
    let mut store = state.lock().map_err(|_| "数据状态已损坏".to_string())?;
    store.upsert_customer(customer)
}

#[tauri::command]
pub fn delete_customer(state: State<'_, Mutex<Store>>, id: String) -> Result<(), String> {
    let mut store = state.lock().map_err(|_| "数据状态已损坏".to_string())?;
    store.delete_customer(&id)
}

#[tauri::command]
pub fn list_licenses(state: State<'_, Mutex<Store>>) -> Result<Vec<LicenseRecord>, String> {
    let store = state.lock().map_err(|_| "数据状态已损坏".to_string())?;
    Ok(store.list_licenses())
}

#[tauri::command]
pub fn delete_license(state: State<'_, Mutex<Store>>, id: String) -> Result<(), String> {
    let mut store = state.lock().map_err(|_| "数据状态已损坏".to_string())?;
    store.delete_license(&id)
}

#[tauri::command]
pub fn dashboard(state: State<'_, Mutex<Store>>) -> Result<Dashboard, String> {
    let store = state.lock().map_err(|_| "数据状态已损坏".to_string())?;
    Ok(store.build_dashboard(30))
}

#[tauri::command]
pub fn save_file(
    app: tauri::AppHandle,
    suggested_name: String,
    content_base64: String,
) -> Result<Option<String>, String> {
    let (sender, receiver) = std::sync::mpsc::channel();
    app.dialog()
        .file()
        .set_file_name(&suggested_name)
        .save_file(move |path| {
            let _ = sender.send(path);
        });
    let Some(path) = receiver
        .recv()
        .map_err(|_| "保存对话框已关闭".to_string())?
    else {
        return Ok(None);
    };
    let path = path
        .into_path()
        .map_err(|error| format!("保存路径无效: {error}"))?;
    let bytes = BASE64
        .decode(content_base64)
        .map_err(|_| "文件内容编码不正确".to_string())?;
    std::fs::write(&path, bytes).map_err(|error| format!("写入文件失败: {error}"))?;
    Ok(Some(path.display().to_string()))
}
