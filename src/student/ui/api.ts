import { createApiClient } from '../../shared/client';
import { useStudentStore } from './store';

let sessionBase = '';

export function setSessionBase(value: string) { sessionBase = value; }
export function getSessionBase() { return sessionBase; }

export function teacherBase(raw: string) {
  const value = raw.trim().replace(/\/+$/, '');
  if (!value) return '';
  if (/^https?:\/\//i.test(value)) return value;
  return value.includes(':') ? `http://${value}` : `http://${value}:8787`;
}

export function apiBase() {
  return teacherBase(useStudentStore.getState().teacherIp || '127.0.0.1');
}

const client = createApiClient({
  base: apiBase,
  tokenKey: 'los-student-token-v1',
  onUnauthorized: () => window.dispatchEvent(new Event('los:session-expired'))
});
const request = client.request;

export const API = {
  get token() { return client.token; },
  base: apiBase,
  request: client.request,
  restore: client.restore,
  store: client.store,
  clear: client.clear,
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
