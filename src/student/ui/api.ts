import type { ApiError } from '../../shared/errors';
import { useStudentStore } from './store';

const TOKEN_KEY = 'los-student-token-v1';
let token = '';
let sessionBase = '';

export function setSessionBase(value: string) { sessionBase = value; }
export function getSessionBase() { return sessionBase; }

export function apiBase() {
  const raw = String(useStudentStore.getState().teacherIp || '127.0.0.1').trim().replace(/\/+$/, '');
  if (/^https?:\/\//i.test(raw)) return raw;
  return raw.includes(':') ? `http://${raw}` : `http://${raw}:8787`;
}

export function teacherBase(raw: string) {
  const value = raw.trim().replace(/\/+$/, '');
  if (!value) return '';
  if (/^https?:\/\//i.test(value)) return value;
  return value.includes(':') ? `http://${value}` : `http://${value}:8787`;
}

async function request<T = any>(path: string, options: { method?: string; body?: unknown; timeout?: number } = {}): Promise<T> {
  const { method = 'GET', body, timeout = 5000 } = options;
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeout);
  try {
    const headers: Record<string, string> = {};
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    if (token) headers.Authorization = `Bearer ${token}`;
    const res = await fetch(apiBase() + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: controller.signal
    });
    const data = await res.json().catch(() => null);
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

export const API = {
  get token() { return token; },
  base: apiBase,
  request,
  restore() {
    try { token = sessionStorage.getItem(TOKEN_KEY) || ''; } catch (_) { token = ''; }
  },
  store(value: string) {
    token = value;
    try { sessionStorage.setItem(TOKEN_KEY, value); } catch (_) {}
  },
  clear() {
    token = '';
    try { sessionStorage.removeItem(TOKEN_KEY); } catch (_) {}
  },
  status() { return request('/api/status'); },
  login(name: string, password: string, device: any) {
    return request('/api/auth/login', {
      method: 'POST',
      body: {
        role: 'student', class: '', name, password,
        hostname: device ? device.hostname : '',
        fingerprint: device ? device.fingerprint : '',
        previous: device && Array.isArray(device.previous) ? device.previous : []
      }
    });
  },
  register(code: string, name: string, password: string, device: any) {
    return request('/api/auth/register', {
      method: 'POST',
      body: {
        code, name, password,
        hostname: device ? device.hostname : '',
        fingerprint: device ? device.fingerprint : '',
        previous: device && Array.isArray(device.previous) ? device.previous : []
      }
    });
  },
  me() { return request('/api/me'); },
  requestEnrollment(body: unknown) { return request('/api/enrollment/request', { method: 'POST', body }); },
  guides() { return request('/api/guides'); },
  guideAssignment(id: number) { return request(`/api/guides/assignments/${id}`); },
  guideAnswer(id: number, blockIndex: number, answer: unknown) { return request(`/api/guides/assignments/${id}/answer`, { method: 'POST', body: { blockIndex, answer } }); },
  guideSubmit(id: number) { return request(`/api/guides/assignments/${id}/submit`, { method: 'POST' }); },
  quizzes() { return request('/api/quizzes'); },
  quizAssignment(id: number) { return request(`/api/quizzes/assignments/${id}`); },
  quizProgress(id: number, answers: unknown) { return request(`/api/quizzes/assignments/${id}/progress`, { method: 'POST', body: { answers } }); },
  quizSubmit(id: number) { return request(`/api/quizzes/assignments/${id}/submit`, { method: 'POST' }); },
  typingCurrent() { return request('/api/typing'); },
  typingArticles() { return request('/api/typing/articles'); },
  typingResult(body: unknown) { return request('/api/typing/results', { method: 'POST', body }); },
  quickResponse() { return request('/api/quick-response'); },
  answerQuickResponse(id: number, optionIndex: number) { return request(`/api/quick-response/${id}/answer`, { method: 'POST', body: { optionIndex } }); },
  messages() { return request('/api/messages'); },
  sendMessage(body: unknown) { return request('/api/messages', { method: 'POST', body }); },
  logout() { return request('/api/auth/logout', { method: 'POST' }); },
  classroom() { return request('/api/classroom'); }
};
