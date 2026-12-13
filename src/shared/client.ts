import type { ApiError } from './errors';

export type RequestOptions = { method?: string; body?: unknown; timeout?: number };

function errorDetail(data: unknown): { message: string; code: string } {
  if (!data || typeof data !== 'object' || !('error' in data)) return { message: '', code: '' };
  const error = data.error;
  if (!error || typeof error !== 'object') return { message: '', code: '' };
  const message = 'message' in error && typeof error.message === 'string' ? error.message : '';
  const code = 'code' in error && typeof error.code === 'string' ? error.code : '';
  return { message, code };
}

export function createApiClient(options: { base: () => string; tokenKey: string; onUnauthorized?: () => void }) {
  const { base, tokenKey } = options;
  let token = '';

  async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
    const { method = 'GET', body, timeout = 5000 } = opts;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), timeout);
    try {
      const headers: Record<string, string> = {};
      const form = body instanceof FormData;
      if (body !== undefined && !form) headers['Content-Type'] = 'application/json';
      if (token) headers['Authorization'] = `Bearer ${token}`;
      const init: RequestInit = { method, headers, signal: controller.signal };
      if (body !== undefined) init.body = form ? body : JSON.stringify(body);
      const res = await fetch(base() + path, init);
      const data: unknown = await res.json().catch(() => null);
      if (res.status === 401 && token) options.onUnauthorized?.();
      if (!res.ok) {
        const detail = errorDetail(data);
        const error = new Error(detail.message || `Request failed (${res.status})`) as ApiError;
        error.code = detail.code;
        error.status = res.status;
        throw error;
      }
      return data as T;
    } finally {
      clearTimeout(timer);
    }
  }

  async function download(path: string, opts: { timeout?: number } = {}): Promise<Blob> {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), opts.timeout || 30000);
    try {
      const headers: Record<string, string> = {};
      if (token) headers['Authorization'] = `Bearer ${token}`;
      const res = await fetch(base() + path, { headers, signal: controller.signal });
      if (res.status === 401 && token) options.onUnauthorized?.();
      if (!res.ok) {
        const detail = errorDetail(await res.json().catch(() => null));
        const error = new Error(detail.message || `Request failed (${res.status})`) as ApiError;
        error.code = detail.code;
        error.status = res.status;
        throw error;
      }
      return await res.blob();
    } finally {
      clearTimeout(timer);
    }
  }

  return {
    get token() { return token; },
    base,
    request,
    download,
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
