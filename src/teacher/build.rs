use std::env;
use std::path::PathBuf;
use std::process::Command;

fn main() {
    if let Err(err) = build_external_bin() {
        panic!("{}", err);
    }
    tauri_build::try_build(
        tauri_build::Attributes::new()
            .app_manifest(tauri_build::AppManifest::new().commands(&["daemon_url"])),
    )
    .expect("failed to run tauri-build");
}

fn build_external_bin() -> Result<(), String> {
    let manifest_dir = PathBuf::from(env::var("CARGO_MANIFEST_DIR").expect("CARGO_MANIFEST_DIR"));
    let target = env::var("TARGET").unwrap_or_else(|_| "x86_64-unknown-linux-gnu".to_string());
    let dest = manifest_dir.join("binaries").join(format!("losd-{}", target));

    // Build the Go losd binary from the sibling server module.
    let server_dir = manifest_dir.join("..").join("server");
    let status = Command::new("go")
        .current_dir(&server_dir)
        .args(["build", "-o", "bin/losd", "./cmd/losd"])
        .status()
        .map_err(|err| format!("failed to spawn go: {}", err))?;
    if !status.success() {
        return Err("go build failed".to_string());
    }
    let src = server_dir.join("bin").join("losd");
    if !src.exists() {
        return Err(format!("expected binary {} not found", src.display()));
    }

    if let Some(parent) = dest.parent() {
        std::fs::create_dir_all(parent)
            .map_err(|err| format!("failed to create {}: {}", parent.display(), err))?;
    }
    std::fs::copy(&src, &dest)
        .map_err(|err| format!("failed to copy {} to {}: {}", src.display(), dest.display(), err))?;
    Ok(())
}
