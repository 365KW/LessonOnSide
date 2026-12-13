import { createApiClient } from '../../shared/client';

let apiBase = String((window as any).__LOSD_BASE__ || 'http://127.0.0.1:8787').replace(/\/+$/, '');

export function setApiBase(value: string) {
  const clean = value.trim().replace(/\/+$/, '');
  if (clean) apiBase = clean;
}

export async function initApiBase() {
  const tauri = (window as any).__TAURI__;
  if (!tauri || !tauri.core || typeof tauri.core.invoke !== 'function') return;
  try {
    setApiBase(String(await tauri.core.invoke('daemon_url')));
  } catch (_) {}
}

const client = createApiClient({
  base: () => apiBase,
  tokenKey: 'los-teacher-token-v1',
  onUnauthorized: () => window.dispatchEvent(new Event('los:session-expired'))
});
const request = client.request;

export const API = {
  get token() { return client.token; },
  base: client.base,
  request: client.request,
  restore: client.restore,
  store: client.store,
  clear: client.clear,
  login(username: string, password: string) {
    return request('/api/auth/login', { method: 'POST', body: { role: 'teacher', username, password } });
  },
  me() { return request('/api/me'); },
  logout() { return request('/api/auth/logout', { method: 'POST' }); },
  changePassword(currentPassword: string, newPassword: string) { return request('/api/auth/password', { method: 'PUT', body: { currentPassword, newPassword } }); },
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
  releaseStudent(id: number) { return request(`/api/students/${id}/session`, { method: 'DELETE' }); },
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
  guideResults(id: number) { return request(`/api/guides/results/${id}`); },
  updateGuide(id: number, body: unknown) { return request(`/api/guides/${id}`, { method: 'PUT', body }); },
  deleteGuide(id: number) { return request(`/api/guides/${id}`, { method: 'DELETE' }); },
  cloneGuide(id: number) { return request(`/api/guides/${id}/clone`, { method: 'POST' }); },
  publishGuide(id: number, studentIds: number[]) { return request(`/api/guides/${id}/publish`, { method: 'POST', body: { studentIds } }); },
  listQuizzes() { return request('/api/quizzes'); },
  createQuiz(body: unknown) { return request('/api/quizzes', { method: 'POST', body }); },
  getQuiz(id: number) { return request(`/api/quizzes/${id}`); },
  quizResults(id: number) { return request(`/api/quizzes/results/${id}`); },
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
