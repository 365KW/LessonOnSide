import { createApiClient } from '../../shared/client';
import type {
  AccessCode,
  ChatMessage,
  ClassInfo,
  ClassroomSnapshot,
  ExportData,
  GuideBlock,
  GuideInfo,
  GuideResultRow,
  GuideSummary,
  HomeworkDetailResponse,
  HomeworkInfo,
  MachineInfo,
  MessageListResponse,
  MessageThread,
  QuickResponsePayload,
  QuizInfo,
  QuizModule,
  QuizResultRow,
  QuizSummary,
  SendMessageBody,
  SettingsInfo,
  StudentHistory,
  StudentInfo,
  TeacherHomeworkResponse,
  TeacherLoginResponse,
  TeacherUser,
  TypingArticle,
  TypingResultRow,
  TypingSessionConfig,
  TypingSessionInfo
} from '../../shared/types';

let apiBase = String(window.__LOSD_BASE__ || 'http://127.0.0.1:8787').replace(/\/+$/, '');

export function setApiBase(value: string) {
  const clean = value.trim().replace(/\/+$/, '');
  if (clean) apiBase = clean;
}

export async function initApiBase() {
  const tauri = window.__TAURI__;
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

export type ClassInput = { name: string; grade?: string; room?: string };
export type ClassroomUpdate = { classId?: number; className?: string; lessonTopic?: string; seatColumns?: number; seatRows?: number };
export type GuideInput = { title: string; blocks: GuideBlock[] };
export type QuizInput = { title: string; modules: QuizModule[] };
export type TypingArticleInput = { title: string; body: string; language: string };
export type QuickResponseInput = { question: string; options: string[]; correctIndex: number; durationSeconds: number };
export type HomeworkInput = { title: string };
export type HomeworkUpdate = { title?: string; status?: string };

export const API = {
  get token() { return client.token; },
  base: client.base,
  request: client.request,
  restore: client.restore,
  store: client.store,
  clear: client.clear,
  login(username: string, password: string) {
    return request<TeacherLoginResponse>('/api/auth/login', { method: 'POST', body: { role: 'teacher', username, password } });
  },
  me() { return request<{ role: string; user: TeacherUser }>('/api/me'); },
  logout() { return request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }); },
  changePassword(currentPassword: string, newPassword: string) {
    return request<{ ok: boolean }>('/api/auth/password', { method: 'PUT', body: { currentPassword, newPassword } });
  },
  classroom() { return request<ClassroomSnapshot>('/api/classroom'); },
  update(body: ClassroomUpdate) { return request<ClassroomSnapshot>('/api/classroom', { method: 'PUT', body }); },
  settings() { return request<SettingsInfo>('/api/settings'); },
  updateSettings(body: Partial<SettingsInfo>) { return request<SettingsInfo>('/api/settings', { method: 'PUT', body }); },
  startLesson() { return request<ClassroomSnapshot>('/api/classroom/lesson/start', { method: 'POST' }); },
  endLesson() { return request<ClassroomSnapshot>('/api/classroom/lesson/end', { method: 'POST' }); },
  createCode(ttlMinutes: number) { return request<AccessCode>('/api/codes', { method: 'POST', body: { ttlMinutes } }); },
  revokeCode(id: number) { return request<{ ok: boolean; id: number }>(`/api/codes/${id}/revoke`, { method: 'POST' }); },
  createClass(body: ClassInput) { return request<ClassInfo>('/api/classes', { method: 'POST', body }); },
  updateClass(id: number, body: ClassInput) { return request<ClassInfo>(`/api/classes/${id}`, { method: 'PUT', body }); },
  deleteClass(id: number, moveTo?: number) {
    return request<{ ok: boolean; id: number; movedTo: number }>(`/api/classes/${id}${moveTo ? '?moveTo=' + moveTo : ''}`, { method: 'DELETE' });
  },
  moveStudent(id: number, classId: number, seat: number) {
    return request<{ ok: boolean; id: number; classId: number; seat: number }>(`/api/students/${id}/placement`, { method: 'PUT', body: { classId, seat } });
  },
  deleteStudent(id: number) { return request<{ ok: boolean; id: number }>(`/api/students/${id}`, { method: 'DELETE' }); },
  releaseStudent(id: number) { return request<{ ok: boolean; id: number }>(`/api/students/${id}/session`, { method: 'DELETE' }); },
  exportData() { return request<ExportData>('/api/export'); },
  machines() { return request<{ machines: MachineInfo[] }>('/api/machines'); },
  approveEnrollment(id: number, seat: number) {
    return request<MachineInfo>(`/api/enrollment/requests/${id}/approve`, { method: 'POST', body: { seat } });
  },
  rejectEnrollment(id: number) { return request<{ ok: boolean; id: number }>(`/api/enrollment/requests/${id}/reject`, { method: 'POST' }); },
  setMachineHostname(seat: number, hostname: string) {
    return request<{ ok: boolean; seat: number; hostname: string }>(`/api/machines/${seat}`, { method: 'PUT', body: { hostname } });
  },
  resetMachineFingerprint(seat: number) {
    return request<{ ok: boolean; seat: number }>(`/api/machines/${seat}/fingerprint/reset`, { method: 'POST' });
  },
  saveRoster(hostnames: string[]) {
    return request<{ ok: boolean; count: number }>('/api/machines/roster', { method: 'PUT', body: { hostnames } });
  },
  students(classId?: number) {
    return request<{ students: StudentInfo[] }>(`/api/students${classId ? `?classId=${classId}` : ''}`);
  },
  studentHistory(id: number) { return request<StudentHistory>(`/api/students/${id}/history`); },
  listGuides() { return request<{ guides: GuideSummary[] }>('/api/guides'); },
  createGuide(body: GuideInput) { return request<GuideInfo>('/api/guides', { method: 'POST', body }); },
  getGuide(id: number) { return request<GuideInfo>(`/api/guides/${id}`); },
  guideResults(id: number) { return request<{ results: GuideResultRow[] }>(`/api/guides/results/${id}`); },
  updateGuide(id: number, body: GuideInput) { return request<GuideInfo>(`/api/guides/${id}`, { method: 'PUT', body }); },
  deleteGuide(id: number) { return request<{ ok: boolean; id: number }>(`/api/guides/${id}`, { method: 'DELETE' }); },
  cloneGuide(id: number) { return request<GuideInfo>(`/api/guides/${id}/clone`, { method: 'POST' }); },
  publishGuide(id: number, studentIds: number[]) {
    return request<{ ok: boolean; assignments: number }>(`/api/guides/${id}/publish`, { method: 'POST', body: { studentIds } });
  },
  listQuizzes() { return request<{ quizzes: QuizSummary[] }>('/api/quizzes'); },
  createQuiz(body: QuizInput) { return request<QuizInfo>('/api/quizzes', { method: 'POST', body }); },
  getQuiz(id: number) { return request<QuizInfo>(`/api/quizzes/${id}`); },
  quizResults(id: number) { return request<{ results: QuizResultRow[] }>(`/api/quizzes/results/${id}`); },
  updateQuiz(id: number, body: QuizInput) { return request<QuizInfo>(`/api/quizzes/${id}`, { method: 'PUT', body }); },
  deleteQuiz(id: number) { return request<{ ok: boolean; id: number }>(`/api/quizzes/${id}`, { method: 'DELETE' }); },
  cloneQuiz(id: number) { return request<QuizInfo>(`/api/quizzes/${id}/clone`, { method: 'POST' }); },
  publishQuiz(id: number, studentIds: number[]) {
    return request<{ ok: boolean; assignments: number }>(`/api/quizzes/${id}/publish`, { method: 'POST', body: { studentIds } });
  },
  typingArticles() { return request<{ articles: TypingArticle[] }>('/api/typing/articles'); },
  createTypingArticle(body: TypingArticleInput) { return request<TypingArticle>('/api/typing/articles', { method: 'POST', body }); },
  deleteTypingArticle(id: number) { return request<{ ok: boolean; id: number }>(`/api/typing/articles/${id}`, { method: 'DELETE' }); },
  typingSessions() { return request<{ sessions: TypingSessionInfo[] }>('/api/typing/sessions'); },
  typingConfig() { return request<TypingSessionConfig>('/api/typing/config'); },
  saveTypingConfig(body: TypingSessionConfig) { return request<TypingSessionConfig>('/api/typing/config', { method: 'PUT', body }); },
  startTyping(body: TypingSessionConfig) { return request<TypingSessionInfo>('/api/typing/sessions', { method: 'POST', body }); },
  stopTyping(id: number) { return request<{ ok: boolean; endedAt: string }>(`/api/typing/sessions/${id}/stop`, { method: 'POST' }); },
  allowTyping(id: number, allowed: boolean) {
    return request<{ ok: boolean; allowed: boolean }>(`/api/typing/sessions/${id}/allow`, { method: 'PUT', body: { allowed } });
  },
  typingResults(id: number) { return request<{ results: TypingResultRow[] }>(`/api/typing/sessions/${id}/results`); },
  quickResponse() { return request<QuickResponsePayload>('/api/quick-response'); },
  startQuickResponse(body: QuickResponseInput) { return request<QuickResponsePayload>('/api/quick-response', { method: 'POST', body }); },
  endQuickResponse(id: number) { return request<QuickResponsePayload>(`/api/quick-response/${id}/end`, { method: 'POST' }); },
  homework(classId?: number) { return request<TeacherHomeworkResponse>(`/api/homework${classId ? `?classId=${classId}` : ''}`); },
  createHomework(body: HomeworkInput) { return request<HomeworkInfo>('/api/homework', { method: 'POST', body }); },
  updateHomework(id: number, body: HomeworkUpdate) { return request<HomeworkInfo>(`/api/homework/${id}`, { method: 'PUT', body }); },
  deleteHomework(id: number) { return request<{ ok: boolean; id: number }>(`/api/homework/${id}`, { method: 'DELETE' }); },
  homeworkSubmissions(id: number) { return request<HomeworkDetailResponse>(`/api/homework/${id}/submissions`); },
  downloadSubmission(id: number) { return client.download(`/api/homework/submissions/${id}/file`); },
  messageThreads() { return request<{ threads: MessageThread[] }>('/api/messages'); },
  messages(studentId: number) { return request<MessageListResponse>(`/api/messages?studentId=${studentId}`); },
  sendMessage(body: SendMessageBody) { return request<ChatMessage>('/api/messages', { method: 'POST', body }); },
  muteStudent(id: number, minutes: number, reason: string) {
    return request<{ ok: boolean; mutedUntil: string }>(`/api/students/${id}/mute`, { method: 'PUT', body: { minutes, reason } });
  },
  unmuteStudent(id: number) { return request<{ ok: boolean; mutedUntil: string }>(`/api/students/${id}/mute`, { method: 'DELETE' }); },
  updateStudent(id: number, name: string) {
    return request<{ ok: boolean; student: { id: number; name: string; seat: number } }>(`/api/students/${id}`, { method: 'PUT', body: { name } });
  }
};
