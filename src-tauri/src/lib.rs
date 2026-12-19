use std::path::PathBuf;
use vdesktop::{LocaleCatalog, LocaleConfig, ShellConfig};

const LOCALES: &[LocaleCatalog] = &[
    LocaleCatalog {
        code: "zh-CN",
        json: include_str!("../../locales/zh-CN.json"),
    },
    LocaleCatalog {
        code: "en-US",
        json: include_str!("../../locales/en-US.json"),
    },
];

fn preferences_path() -> Option<PathBuf> {
    let home = match std::env::var_os("SEREIN_HOME") {
        Some(v) => PathBuf::from(v),
        None => {
            #[cfg(target_os = "windows")]
            let base = std::env::var_os("USERPROFILE")?;
            #[cfg(not(target_os = "windows"))]
            let base = std::env::var_os("HOME")?;
            PathBuf::from(base).join(".vSoft").join("Serein")
        }
    };
    Some(
        home.join("user")
            .join("settings")
            .join("preferences.json"),
    )
}

#[cfg(any(target_os = "android", target_os = "ios"))]
mod ffi {
    unsafe extern "C" {
        pub fn StartSerein() -> i32;
        pub fn StopSerein();
    }
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    #[allow(unused_mut)]
    let mut config = ShellConfig {
        app_name: "Serein".to_string(),
        sidecar_binary: "serein_server".to_string(),
        sidecar_env: "SEREIN_SIDECAR".to_string(),
        addr_prefix: "SEREIN_ADDR=".to_string(),
        error_prefix: "SEREIN_ERROR=".to_string(),
        window_size: (1050.0, 700.0),
        min_window_size: (900.0, 600.0),
        init_script: Some("window.__SEREIN_DESKTOP__ = true;".to_string()),
        locales: LocaleConfig {
            default: "zh-CN",
            catalogs: LOCALES,
        },
        locale_preference_path: preferences_path(),
        locale_preference_key: "language".to_string(),
        ..Default::default()
    };
    #[cfg(any(target_os = "android", target_os = "ios"))]
    {
        config.mobile_start = Some(ffi::StartSerein);
        config.mobile_stop = Some(ffi::StopSerein);
    }
    vdesktop::run::<tauri::Wry>(tauri::generate_context!(), config);
}
