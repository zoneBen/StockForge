//! StockForge desktop core.
//!
//! Rust tooling is not installed in the current development environment; this
//! crate is written to be reviewed and then compiled elsewhere with:
//! `cargo fmt --check`, `cargo clippy -- -D warnings`, `cargo test`.

mod auth;
mod clientid;
mod commands;
mod http;
mod keychain;
mod state;

use tauri::Manager;

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .setup(|app| {
            let client = state::ClientState::new().map_err(|error| error.to_string())?;
            app.manage(client);
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::auth::auth_login,
            commands::auth::auth_logout,
            commands::auth::auth_status,
            commands::auth::auth_refresh,
            commands::api::api_request,
            commands::api::api_download,
            commands::api::api_upload_file,
            commands::backup::save_backup_to_file,
            commands::backup::restore_backup_upload,
            commands::license::save_license_artifact,
            commands::discovery::discover_servers,
            commands::notify::start_notification_stream,
            commands::notify::stop_notification_stream,
            commands::print::list_printers,
            commands::print::open_pdf,
            commands::print::print_pdf,
            commands::print::save_pdf,
            commands::system::open_external_url,
            commands::system::system_info,
        ])
        .run(tauri::generate_context!())
        .expect("failed to run StockForge desktop application");
}
