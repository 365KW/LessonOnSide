const MAX_AGE_MS = 24 * 60 * 60 * 1000;

export function loadDraft<T>(key: string): T | null {
  try {
    const raw = localStorage.getItem(key);
    if (!raw) return null;
    const saved = JSON.parse(raw);
    if (!saved || saved.value == null || Date.now() - Number(saved.at || 0) > MAX_AGE_MS) {
      localStorage.removeItem(key);
      return null;
    }
    return saved.value as T;
  } catch (_) {
    return null;
  }
}

export function saveDraft(key: string, value: unknown) {
  try {
    if (value == null) localStorage.removeItem(key);
    else localStorage.setItem(key, JSON.stringify({ at: Date.now(), value }));
  } catch (_) {}
}
