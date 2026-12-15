use std::net::{TcpStream, ToSocketAddrs};
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Mutex;
use std::time::Duration;

use tauri::{AppHandle, Manager};

pub mod device;

/// Owns the optional daemon child process.
pub struct Daemon {
    pub child: Mutex<Option<Child>>,
    stop: AtomicBool,
}

impl Daemon {
    fn new(child: Option<Child>) -> Self {
        Self {
            child: Mutex::new(child),
            stop: AtomicBool::new(false),
        }
    }

    /// Stops the daemon if this shell started it.
    pub fn shutdown(&self) {
        self.stop.store(true, Ordering::SeqCst);
        if let Ok(mut slot) = self.child.lock() {
            if let Some(mut child) = slot.take() {
                let _ = child.kill();
                let _ = child.wait();
            }
        }
    }
}

fn daemon_addr() -> String {
    std::env::var("LOSD_ADDR")
        .ok()
        .filter(|value| !value.trim().is_empty())
        .unwrap_or_else(|| "0.0.0.0:8787".to_string())
}

pub fn spawn(app: &AppHandle) -> Option<Child> {
    if std::env::var("LOSD_URL")
        .map(|value| !value.trim().is_empty())
        .unwrap_or(false)
    {
        return None;
    }
    let binary = find_binary()?;
    let data_dir = app.path().app_data_dir().ok()?;
    std::fs::create_dir_all(&data_dir).ok()?;

    let addr = daemon_addr();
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

fn connect_addr(addr: &str) -> String {
    match addr.trim().rsplit_once(':') {
        Some(("", port)) | Some(("0.0.0.0", port)) | Some(("[::]", port)) => {
            format!("127.0.0.1:{port}")
        }
        _ => addr.trim().to_string(),
    }
}

fn daemon_base() -> String {
    if let Ok(value) = std::env::var("LOSD_URL") {
        let value = value.trim().trim_end_matches('/');
        if !value.is_empty() {
            return if value.starts_with("http://") || value.starts_with("https://") {
                value.to_string()
            } else {
                format!("http://{value}")
            };
        }
    }
    let addr = daemon_addr();
    format!("http://{}", connect_addr(addr.trim()))
}

#[tauri::command]
fn daemon_url() -> String {
    daemon_base()
}

fn daemon_listening(addr: &str) -> bool {
    connect_addr(addr)
        .to_socket_addrs()
        .ok()
        .and_then(|mut addrs| addrs.next())
        .and_then(|socket| TcpStream::connect_timeout(&socket, Duration::from_millis(250)).ok())
        .is_some()
}

/// Watches the daemon this shell started and brings it back when it exits.
///
/// The teacher window stays open while `losd` runs. If the daemon crashes, is
/// killed from the task manager, or quits on its own, the client would be left
/// without a server and could not sign in again until the whole app restarted.
fn watch_daemon(app: AppHandle) {
    loop {
        std::thread::sleep(Duration::from_secs(2));
        let Some(daemon) = app.try_state::<Daemon>() else {
            return;
        };
        if daemon.stop.load(Ordering::SeqCst) {
            return;
        }
        let needs_restart = {
            let mut slot = match daemon.child.lock() {
                Ok(slot) => slot,
                Err(_) => return,
            };
            match slot.as_mut() {
                Some(child) => !matches!(child.try_wait(), Ok(None)),
                None => true,
            }
        };
        if !needs_restart {
            continue;
        }
        if let Ok(mut slot) = daemon.child.lock() {
            *slot = None;
        }
        if daemon_listening(&daemon_addr()) {
            // Another process (for example a manually started losd) already
            // serves the port; do not start a second daemon on top of it.
            continue;
        }
        println!("[shell] daemon exited; restarting it");
        let mut restarted = spawn(&app);
        if daemon.stop.load(Ordering::SeqCst) {
            if let Some(mut child) = restarted.take() {
                let _ = child.kill();
                let _ = child.wait();
            }
            return;
        }
        let slot = daemon.child.lock();
        if let Ok(mut slot) = slot {
            *slot = restarted;
        }
    }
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
            candidates.push(dir.join("losd.exe"));
            // src/target/debug/teacher -> src/server/bin/losd
            candidates.push(dir.join("../../server/bin/losd"));
            candidates.push(dir.join("../../server/bin/losd.exe"));
        }
    }
    // src/shell -> src/server/bin/losd
    candidates.push(PathBuf::from(env!("CARGO_MANIFEST_DIR")).join("../server/bin/losd"));
    candidates.push(PathBuf::from(env!("CARGO_MANIFEST_DIR")).join("../server/bin/losd.exe"));

    let found = candidates.into_iter().find(|path| path.is_file());
    if found.is_none() {
        eprintln!("[shell] losd not found; set LOSD_BIN or build src/server");
    }
    found
}

/// Builds and runs a client window.
///
/// `spawn_sidecar` is true for the teacher client: it may start a local
/// daemon. The student client only connects to an existing classroom daemon.
pub fn run(context: tauri::Context<tauri::Wry>, spawn_sidecar: bool) -> tauri::Result<()> {
    let app = tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            device::device_fingerprint,
            daemon_url
        ])
        .setup(move |app| {
            let child = if spawn_sidecar {
                spawn(app.handle())
            } else {
                None
            };
            // Keep a local daemon alive for the teacher client. A daemon that
            // was started outside the app is left alone, but it is replaced if
            // it disappears.
            let supervised = spawn_sidecar
                && std::env::var("LOSD_URL")
                    .map(|value| value.trim().is_empty())
                    .unwrap_or(true);
            app.manage(Daemon::new(child));
            if supervised {
                let handle = app.handle().clone();
                std::thread::spawn(move || watch_daemon(handle));
            }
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
