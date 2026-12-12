fn main() {
    tauri_build::try_build(
        tauri_build::Attributes::new()
            .app_manifest(tauri_build::AppManifest::new().commands(&["open_software_info"])),
    )
    .expect("failed to run tauri-build");
}
