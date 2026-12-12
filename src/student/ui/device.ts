import { useStudentStore } from './store';

async function loadDeviceInfo() {
  try {
    const tauri = (window as any).__TAURI__;
    if (tauri && tauri.core && tauri.core.invoke) {
      const info = await tauri.core.invoke('device_fingerprint');
      if (info && info.hostname && info.fingerprint) return info;
    }
  } catch (_) {}
  try {
    const saved = JSON.parse(localStorage.getItem('los-device-v1') || 'null');
    if (saved && saved.hostname && saved.fingerprint) return saved;
  } catch (_) {}
  const id = (crypto as any).randomUUID
    ? (crypto as any).randomUUID()
    : String(Date.now()) + '-' + Math.random().toString(16).slice(2);
  const fallback = {
    id,
    hostname: 'browser-' + id.slice(0, 8),
    fingerprint: 'browser-' + id.replace(/-/g, '').slice(0, 48),
    previous: [],
    changed: false
  };
  try { localStorage.setItem('los-device-v1', JSON.stringify(fallback)); } catch (_) {}
  return fallback;
}

export async function ensureDevice() {
  const store = useStudentStore.getState();
  if (!store.device) useStudentStore.setState({ device: await loadDeviceInfo() });
  return useStudentStore.getState().device;
}
