use std::net::{TcpStream, ToSocketAddrs};
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::Mutex;
use std::time::Duration;

use tauri::{AppHandle, Manager};

pub mod device;

/// Owns the optional daemon child process.
pub struct Daemon(pub Mutex<Option<Child>>);

impl Daemon {
    /// Stops the daemon if this shell started it.
    pub fn shutdown(&self) {
        if let Ok(mut slot) = self.0.lock() {
            if let Some(mut child) = slot.take() {
                let _ = child.kill();
                let _ = child.wait();
            }
        }
    }
}

pub fn spawn(app: &AppHandle) -> Option<Child> {
    let binary = find_binary()?;
    let data_dir = app.path().app_data_dir().ok()?;
    std::fs::create_dir_all(&data_dir).ok()?;

    let addr = "0.0.0.0:8787".to_string();
    if daemon_listening(&addr) {
        println!("[shell] daemon already listening on {addr}; not starting another one");
        return None;
    }
    let db = data_dir.join("losd.db");

    println!(
        "[shell] starting daemon {} on {} (db {})",
        binary.display(),
        addr,
        db.display()
    );
    Command::new(&binary)
        .arg("-addr")
        .arg(&addr)
        .arg("-db")
        .arg(&db)
        .stdin(Stdio::null())
        .stdout(Stdio::inherit())
        .stderr(Stdio::inherit())
        .spawn()
        .map_err(|err| eprintln!("[shell] could not start {}: {err}", binary.display()))
        .ok()
}

fn daemon_listening(addr: &str) -> bool {
    let probe = match addr.rsplit_once(':') {
        Some(("0.0.0.0", port)) => format!("127.0.0.1:{port}"),
        Some(("[::]", port)) => format!("127.0.0.1:{port}"),
        _ => addr.to_string(),
    };
    probe
        .to_socket_addrs()
        .ok()
        .and_then(|mut addrs| addrs.next())
        .and_then(|socket| TcpStream::connect_timeout(&socket, Duration::from_millis(250)).ok())
        .is_some()
}

fn find_binary() -> Option<PathBuf> {
    if let Some(path) = std::env::var_os("LOSD_BIN") {
        let path = PathBuf::from(path);
        if path.is_file() {
            return Some(path);
        }
        eprintln!("[shell] LOSD_BIN is not a file: {}", path.display());
    }

    let mut candidates = Vec::new();
    if let Ok(exe) = std::env::current_exe() {
        if let Some(dir) = exe.parent() {
            candidates.push(dir.join("losd"));
            // src/target/debug/teacher -> src/server/bin/losd
            candidates.push(dir.join("../../server/bin/losd"));
        }
    }
    // src/shell -> src/server/bin/losd
    candidates.push(PathBuf::from(env!("CARGO_MANIFEST_DIR")).join("../server/bin/losd"));

    let found = candidates.into_iter().find(|path| path.is_file());
    if found.is_none() {
        eprintln!("[shell] losd not found; set LOSD_BIN or build src/server");
    }
    found
}

#[tauri::command]
async fn open_software_info(app: tauri::AppHandle, query: String) -> Result<(), String> {
    if let Some(window) = app.get_webview_window("software") {
        let _ = window.show();
        let _ = window.set_focus();
        return Ok(());
    }

    let query = query.trim().trim_start_matches('?');
    let target = if query.is_empty() {
        "software.html".to_string()
    } else {
        format!("software.html?{query}")
    };

    tauri::WebviewWindowBuilder::new(&app, "software", tauri::WebviewUrl::App(target.into()))
        .title("Software information")
        .inner_size(560.0, 460.0)
        .center()
        .build()
        .map_err(|err| err.to_string())?;

    Ok(())
}

/// Builds and runs a client window.
///
/// `spawn_sidecar` is true for the teacher client: it may start a local
/// daemon. The student client only connects to an existing classroom daemon.
pub fn run(context: tauri::Context<tauri::Wry>, spawn_sidecar: bool) -> tauri::Result<()> {
    let app = tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            device::device_fingerprint,
            open_software_info
        ])
        .setup(move |app| {
            let child = if spawn_sidecar {
                spawn(app.handle())
            } else {
                None
            };
            app.manage(Daemon(std::sync::Mutex::new(child)));
            Ok(())
        })
        .build(context)?;

    app.run(|app_handle, event| {
        if let tauri::RunEvent::Exit = event {
            if let Some(daemon) = app_handle.try_state::<Daemon>() {
                daemon.shutdown();
            }
        }
    });
    Ok(())
}
