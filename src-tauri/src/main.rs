#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use vdesktop::ShellConfig;

fn main() {
    let config = ShellConfig {
        app_name: "Serein".to_string(),
        sidecar_binary: "serein_server".to_string(),
        sidecar_env: "SEREIN_SIDECAR".to_string(),
        addr_prefix: "SEREIN_ADDR=".to_string(),
        error_prefix: "SEREIN_ERROR=".to_string(),
        window_size: (1050.0, 700.0),
        min_window_size: (900.0, 600.0),
        init_script: Some("window.__SEREIN_DESKTOP__ = true;".to_string()),
        ..Default::default()
    };
    vdesktop::run::<tauri::Wry>(tauri::generate_context!(), config);
}
