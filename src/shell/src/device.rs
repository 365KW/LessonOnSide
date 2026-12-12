use std::fs;
use std::path::PathBuf;
use std::time::{SystemTime, UNIX_EPOCH};

use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use tauri::{AppHandle, Manager};

const DEVICE_FILE: &str = "device.json";
const FINGERPRINT_VERSION: &str = "lessononside-device-v1";

#[derive(Debug, Clone, Serialize, Deserialize)]
struct DeviceState {
    version: u32,
    id: String,
    hostname: String,
    fingerprint: String,
    #[serde(default)]
    previous: Vec<String>,
    updated_at: String,
}

#[derive(Debug, Clone, Serialize)]
pub struct DeviceInfo {
    pub id: String,
    pub hostname: String,
    pub fingerprint: String,
    pub previous: Vec<String>,
    pub changed: bool,
}

#[tauri::command]
pub fn device_fingerprint(app: AppHandle) -> Result<DeviceInfo, String> {
    let dir = app
        .path()
        .app_data_dir()
        .map_err(|err| format!("app data dir: {err}"))?;
    fs::create_dir_all(&dir).map_err(|err| format!("create app data dir: {err}"))?;

    let hostname = hostname::get()
        .ok()
        .and_then(|value| value.into_string().ok())
        .filter(|value| !value.trim().is_empty())
        .unwrap_or_else(|| "unknown-host".to_string());
    let fingerprint = compute_fingerprint(&hostname);
    let path = dir.join(DEVICE_FILE);

    let mut state = read_state(&path).unwrap_or_else(|| DeviceState {
        version: 1,
        id: uuid::Uuid::new_v4().to_string(),
        hostname: hostname.clone(),
        fingerprint: fingerprint.clone(),
        previous: Vec::new(),
        updated_at: timestamp(),
    });

    if state.id.trim().is_empty() {
        state.id = uuid::Uuid::new_v4().to_string();
    }

    let changed = !state.fingerprint.is_empty() && state.fingerprint != fingerprint;
    if changed {
        if !state.previous.iter().any(|item| item == &state.fingerprint) {
            state.previous.push(state.fingerprint.clone());
            if state.previous.len() > 10 {
                state.previous.remove(0);
            }
        }
    }
    state.version = 1;
    state.hostname = hostname.clone();
    state.fingerprint = fingerprint.clone();
    state.updated_at = timestamp();

    write_state(&path, &state)?;

    Ok(DeviceInfo {
        id: state.id,
        hostname,
        fingerprint,
        previous: state.previous,
        changed,
    })
}

fn read_state(path: &PathBuf) -> Option<DeviceState> {
    let raw = fs::read_to_string(path).ok()?;
    serde_json::from_str(&raw).ok()
}

fn write_state(path: &PathBuf, state: &DeviceState) -> Result<(), String> {
    let raw = serde_json::to_vec_pretty(state).map_err(|err| format!("serialize device: {err}"))?;
    let tmp = path.with_extension("json.tmp");
    fs::write(&tmp, raw).map_err(|err| format!("write device: {err}"))?;
    fs::rename(&tmp, path).map_err(|err| format!("replace device: {err}"))?;
    Ok(())
}

fn compute_fingerprint(hostname: &str) -> String {
    let machine_id = machine_uid::get().unwrap_or_default();
    let mac = mac_address::get_mac_address()
        .ok()
        .flatten()
        .map(|value| value.to_string())
        .unwrap_or_default();

    let mut parts: Vec<String> = vec![machine_id, mac];
    if parts.iter().all(|part| part.trim().is_empty()) {
        parts.push(hostname.to_string());
    }

    let mut hasher = Sha256::new();
    hasher.update(FINGERPRINT_VERSION.as_bytes());
    hasher.update(b"|");
    for part in parts {
        hasher.update(part.trim().to_ascii_lowercase().as_bytes());
        hasher.update(b"|");
    }
    hex::encode(hasher.finalize())
}

fn timestamp() -> String {
    let seconds = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|value| value.as_secs())
        .unwrap_or(0);
    seconds.to_string()
}
