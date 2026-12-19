fn main() {
    let config = vbuild_go::Config::new("serein_server", None);
    vbuild_go::build_desktop(&config);
    tauri_build::build();
}
