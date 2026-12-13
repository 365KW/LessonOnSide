import type { DeviceInfo } from '../../shared/types';
import { useStudentStore } from './store';

function isDeviceInfo(value: unknown): value is DeviceInfo {
  if (!value || typeof value !== 'object') return false;
  const device = value as Partial<DeviceInfo>;
  return typeof device.hostname === 'string' && typeof device.fingerprint === 'string';
}

async function loadDeviceInfo(): Promise<DeviceInfo> {
  try {
    const tauri = window.__TAURI__;
    if (tauri && tauri.core && tauri.core.invoke) {
      const info = await tauri.core.invoke('device_fingerprint');
      if (isDeviceInfo(info)) {
        return { id: info.id || '', hostname: info.hostname, fingerprint: info.fingerprint, previous: Array.isArray(info.previous) ? info.previous : [], changed: Boolean(info.changed) };
      }
    }
  } catch (_) {}
  try {
    const saved: unknown = JSON.parse(localStorage.getItem('los-device-v1') || 'null');
    if (isDeviceInfo(saved)) return saved;
  } catch (_) {}
  const id = typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : String(Date.now()) + '-' + Math.random().toString(16).slice(2);
  const fallback: DeviceInfo = {
    id,
    hostname: 'browser-' + id.slice(0, 8),
    fingerprint: 'browser-' + id.replace(/-/g, '').slice(0, 48),
    previous: [],
    changed: false
  };
  try { localStorage.setItem('los-device-v1', JSON.stringify(fallback)); } catch (_) {}
  return fallback;
}

export async function ensureDevice(): Promise<DeviceInfo> {
  const current = useStudentStore.getState().device;
  if (current) return current;
  const device = await loadDeviceInfo();
  useStudentStore.setState({ device });
  return device;
}
