import type { ApiError } from './errors';

export type RequestOptions = { method?: string; body?: unknown; timeout?: number };

export function createApiClient(options: { base: () => string; tokenKey: string; onUnauthorized?: () => void }) {
  const { base, tokenKey } = options;
  let token = '';

  async function request<T = any>(path: string, opts: RequestOptions = {}): Promise<T> {
    const { method = 'GET', body, timeout = 5000 } = opts;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), timeout);
    try {
      const headers: Record<string, string> = {};
      if (body !== undefined) headers['Content-Type'] = 'application/json';
      if (token) headers.Authorization = `Bearer ${token}`;
      const res = await fetch(base() + path, {
        method,
        headers,
        body: body === undefined ? undefined : JSON.stringify(body),
        signal: controller.signal
      });
      const data = await res.json().catch(() => null);
      if (res.status === 401 && token) options.onUnauthorized?.();
      if (!res.ok) {
        const error = new Error((data && data.error && data.error.message) || `Request failed (${res.status})`) as ApiError;
        error.code = (data && data.error && data.error.code) || '';
        error.status = res.status;
        throw error;
      }
      return data;
    } finally {
      clearTimeout(timer);
    }
  }

  return {
    get token() { return token; },
    base,
    request,
    restore() {
      try { token = sessionStorage.getItem(tokenKey) || ''; } catch (_) { token = ''; }
    },
    store(value: string) {
      token = value;
      try { sessionStorage.setItem(tokenKey, value); } catch (_) {}
    },
    clear() {
      token = '';
      try { sessionStorage.removeItem(tokenKey); } catch (_) {}
    }
  };
}
