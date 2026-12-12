import type { ApiError } from '../../shared/errors';

const TOKEN_KEY = 'los-teacher-token-v1';
let token = '';

function base() {
  return 'http://127.0.0.1:8787';
}

async function request<T = any>(path: string, options: { method?: string; body?: unknown; timeout?: number } = {}): Promise<T> {
  const { method = 'GET', body, timeout = 5000 } = options;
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
  base,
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
  request,
  login(username: string, password: string) {
    return request('/api/auth/login', { method: 'POST', body: { role: 'teacher', username, password } });
  },
  me() { return request('/api/me'); },
  logout() { return request('/api/auth/logout', { method: 'POST' }); },
  classroom() { return request('/api/classroom'); },
  update(body: unknown) { return request('/api/classroom', { method: 'PUT', body }); },
  startLesson() { return request('/api/classroom/lesson/start', { method: 'POST' }); },
  endLesson() { return request('/api/classroom/lesson/end', { method: 'POST' }); },
  createCode(ttlMinutes: number) { return request('/api/codes', { method: 'POST', body: { ttlMinutes } }); },
  revokeCode(id: number) { return request(`/api/codes/${id}/revoke`, { method: 'POST' }); },
  createClass(body: unknown) { return request('/api/classes', { method: 'POST', body }); },
  updateClass(id: number, body: unknown) { return request(`/api/classes/${id}`, { method: 'PUT', body }); },
  deleteClass(id: number, moveTo?: number) { return request(`/api/classes/${id}${moveTo ? '?moveTo=' + moveTo : ''}`, { method: 'DELETE' }); },
  moveStudent(id: number, classId: number, seat: number) { return request(`/api/students/${id}/placement`, { method: 'PUT', body: { classId, seat } }); },
  deleteStudent(id: number) { return request(`/api/students/${id}`, { method: 'DELETE' }); },
  exportData() { return request('/api/export'); },
  machines() { return request('/api/machines'); },
  approveEnrollment(id: number, seat: number) { return request(`/api/enrollment/requests/${id}/approve`, { method: 'POST', body: { seat } }); },
  rejectEnrollment(id: number) { return request(`/api/enrollment/requests/${id}/reject`, { method: 'POST' }); },
  setMachineHostname(seat: number, hostname: string) { return request(`/api/machines/${seat}`, { method: 'PUT', body: { hostname } }); },
  resetMachineFingerprint(seat: number) { return request(`/api/machines/${seat}/fingerprint/reset`, { method: 'POST' }); },
  saveRoster(hostnames: string[]) { return request('/api/machines/roster', { method: 'PUT', body: { hostnames } }); },
  students() { return request('/api/students'); },
  listGuides() { return request('/api/guides'); },
  createGuide(body: unknown) { return request('/api/guides', { method: 'POST', body }); },
  getGuide(id: number) { return request(`/api/guides/${id}`); },
  updateGuide(id: number, body: unknown) { return request(`/api/guides/${id}`, { method: 'PUT', body }); },
  deleteGuide(id: number) { return request(`/api/guides/${id}`, { method: 'DELETE' }); },
  cloneGuide(id: number) { return request(`/api/guides/${id}/clone`, { method: 'POST' }); },
  publishGuide(id: number, studentIds: number[]) { return request(`/api/guides/${id}/publish`, { method: 'POST', body: { studentIds } }); },
  listQuizzes() { return request('/api/quizzes'); },
  createQuiz(body: unknown) { return request('/api/quizzes', { method: 'POST', body }); },
  getQuiz(id: number) { return request(`/api/quizzes/${id}`); },
  updateQuiz(id: number, body: unknown) { return request(`/api/quizzes/${id}`, { method: 'PUT', body }); },
  deleteQuiz(id: number) { return request(`/api/quizzes/${id}`, { method: 'DELETE' }); },
  cloneQuiz(id: number) { return request(`/api/quizzes/${id}/clone`, { method: 'POST' }); },
  publishQuiz(id: number, studentIds: number[]) { return request(`/api/quizzes/${id}/publish`, { method: 'POST', body: { studentIds } }); },
  typingArticles() { return request('/api/typing/articles'); },
  createTypingArticle(body: unknown) { return request('/api/typing/articles', { method: 'POST', body }); },
  deleteTypingArticle(id: number) { return request(`/api/typing/articles/${id}`, { method: 'DELETE' }); },
  typingSessions() { return request('/api/typing/sessions'); },
  startTyping(body: unknown) { return request('/api/typing/sessions', { method: 'POST', body }); },
  stopTyping(id: number) { return request(`/api/typing/sessions/${id}/stop`, { method: 'POST' }); },
  allowTyping(id: number, allowed: boolean) { return request(`/api/typing/sessions/${id}/allow`, { method: 'PUT', body: { allowed } }); },
  typingResults(id: number) { return request(`/api/typing/sessions/${id}/results`); },
  quickResponse() { return request('/api/quick-response'); },
  startQuickResponse(body: unknown) { return request('/api/quick-response', { method: 'POST', body }); },
  endQuickResponse(id: number) { return request(`/api/quick-response/${id}/end`, { method: 'POST' }); },
  messageThreads() { return request('/api/messages'); },
  messages(studentId: number) { return request(`/api/messages?studentId=${studentId}`); },
  sendMessage(body: unknown) { return request('/api/messages', { method: 'POST', body }); },
  muteStudent(id: number, minutes: number, reason: string) { return request(`/api/students/${id}/mute`, { method: 'PUT', body: { minutes, reason } }); },
  unmuteStudent(id: number) { return request(`/api/students/${id}/mute`, { method: 'DELETE' }); },
  updateStudent(id: number, name: string) { return request(`/api/students/${id}`, { method: 'PUT', body: { name } }); }
};
