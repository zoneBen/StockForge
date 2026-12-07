//! StockForge standalone license issuer.
//!
//! The app is deliberately offline: it reads the vendor's SM2 private key from
//! the local file selected by the operator, signs licenses in memory and keeps
//! customer/expiry records under the per-user app data directory.

mod commands;
mod envelope;
mod license;
mod store;

use std::sync::Mutex;
use tauri::Manager;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .setup(|app| {
            let dir = app
                .path()
                .app_data_dir()
                .map_err(|error| error.to_string())?;
            let store = store::Store::open(dir.join("issuer-data.json"))?;
            app.manage(Mutex::new(store));
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::load_key,
            commands::generate_key,
            commands::parse_machine,
            commands::parse_machine_file,
            commands::inspect_license,
            commands::issue_license,
            commands::get_settings,
            commands::save_settings,
            commands::list_customers,
            commands::save_customer,
            commands::delete_customer,
            commands::list_licenses,
            commands::delete_license,
            commands::dashboard,
            commands::save_file,
        ])
        .run(tauri::generate_context!())
        .expect("failed to run StockForge License Issuer");
}
