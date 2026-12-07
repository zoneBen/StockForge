// Hide the console window in release builds; the tool is a desktop GUI.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

fn main() {
    stockforge_license_issuer_lib::run()
}
