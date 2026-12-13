import { createApiClient } from '../../shared/client';
import type {
  ChatMessage,
  ClassroomSnapshot,
  DeviceInfo,
  GuideAssignmentDetail,
  GuideAssignmentSummary,
  HomeworkSubmissionInfo,
  MessageListResponse,
  QuickResponsePayload,
  QuizAssignmentDetail,
  QuizAssignmentSummary,
  SendMessageBody,
  StatusResponse,
  StudentHomeworkResponse,
  StudentLoginResponse,
  StudentUserInfo,
  TypingArticle,
  TypingCurrentResponse,
  TypingResultResponse
} from '../../shared/types';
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

export async function pingTeacher(raw: string, timeout = 4000): Promise<StatusResponse> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeout);
  try {
    const res = await fetch(teacherBase(raw) + '/api/status', { signal: controller.signal });
    if (!res.ok) throw new Error(`Request failed (${res.status})`);
    const data: unknown = await res.json().catch(() => null);
    if (!data || typeof data !== 'object' || !('class' in data) || !('lessonActive' in data)) {
      throw new Error('Not a LessonOnSide server');
    }
    return data as StatusResponse;
  } finally {
    clearTimeout(timer);
  }
}

const client = createApiClient({
  base: apiBase,
  tokenKey: 'los-student-token-v1',
  onUnauthorized: () => window.dispatchEvent(new Event('los:session-expired'))
});
const request = client.request;

export type StudentSession = { role: string; user: StudentUserInfo; classroom?: ClassroomSnapshot };
export type GuideAnswerResult = { correct: boolean; blockIndex: number; completed: boolean };
export type QuizSubmitResult = { ok: boolean; score: number; correct: number; total: number; submittedAt: string };

export const API = {
  get token() { return client.token; },
  base: apiBase,
  request: client.request,
  restore: client.restore,
  store: client.store,
  clear: client.clear,
  status() { return request<StatusResponse>('/api/status'); },
  login(name: string, password: string, device: DeviceInfo) {
    return request<StudentLoginResponse>('/api/auth/login', {
      method: 'POST',
      body: {
        role: 'student', class: '', name, password,
        hostname: device.hostname,
        fingerprint: device.fingerprint,
        previous: Array.isArray(device.previous) ? device.previous : []
      }
    });
  },
  register(code: string, name: string, password: string, device: DeviceInfo) {
    return request<StudentLoginResponse>('/api/auth/register', {
      method: 'POST',
      body: {
        code, name, password,
        hostname: device.hostname,
        fingerprint: device.fingerprint,
        previous: Array.isArray(device.previous) ? device.previous : []
      }
    });
  },
  me() { return request<StudentSession>('/api/me'); },
  requestEnrollment(body: { hostname: string; fingerprint: string }) {
    return request<{ id: number; status: string }>('/api/enrollment/request', { method: 'POST', body });
  },
  guides() { return request<{ guides: GuideAssignmentSummary[] }>('/api/guides'); },
  guideAssignment(id: number) { return request<GuideAssignmentDetail>(`/api/guides/assignments/${id}`); },
  guideAnswer(id: number, blockIndex: number, answer: unknown) {
    return request<GuideAnswerResult>(`/api/guides/assignments/${id}/answer`, { method: 'POST', body: { blockIndex, answer } });
  },
  guideSubmit(id: number) { return request<{ ok: boolean; submittedAt: string }>(`/api/guides/assignments/${id}/submit`, { method: 'POST' }); },
  quizzes() { return request<{ quizzes: QuizAssignmentSummary[] }>('/api/quizzes'); },
  quizAssignment(id: number) { return request<QuizAssignmentDetail>(`/api/quizzes/assignments/${id}`); },
  quizProgress(id: number, answers: Record<string, unknown>) {
    return request<{ ok: boolean }>(`/api/quizzes/assignments/${id}/progress`, { method: 'POST', body: { answers } });
  },
  quizSubmit(id: number) { return request<QuizSubmitResult>(`/api/quizzes/assignments/${id}/submit`, { method: 'POST' }); },
  typingCurrent() { return request<TypingCurrentResponse>('/api/typing'); },
  typingArticles() { return request<{ articles: TypingArticle[] }>('/api/typing/articles'); },
  typingResult(body: { sessionId: number; articleId: number; text: string }) {
    return request<TypingResultResponse>('/api/typing/results', { method: 'POST', body });
  },
  quickResponse() { return request<QuickResponsePayload>('/api/quick-response'); },
  answerQuickResponse(id: number, optionIndex: number) {
    return request<{ ok: boolean; selected: number; answeredAt: string }>(`/api/quick-response/${id}/answer`, { method: 'POST', body: { optionIndex } });
  },
  homework() { return request<StudentHomeworkResponse>('/api/homework'); },
  submitHomework(id: number, file: File) {
    const form = new FormData();
    form.append('file', file);
    return request<HomeworkSubmissionInfo>(`/api/homework/${id}/submit`, { method: 'POST', body: form, timeout: 60000 });
  },
  submitFreeHomework(file: File) {
    const form = new FormData();
    form.append('file', file);
    return request<HomeworkSubmissionInfo>('/api/homework/submit', { method: 'POST', body: form, timeout: 60000 });
  },
  downloadSubmission(id: number) { return client.download(`/api/homework/submissions/${id}/file`); },
  messages() { return request<MessageListResponse>('/api/messages'); },
  sendMessage(body: SendMessageBody) { return request<ChatMessage>('/api/messages', { method: 'POST', body }); },
  changePassword(currentPassword: string, newPassword: string) {
    return request<{ ok: boolean }>('/api/auth/password', { method: 'PUT', body: { currentPassword, newPassword } });
  },
  logout() { return request<{ ok: boolean }>('/api/auth/logout', { method: 'POST' }); },
  classroom() { return request<ClassroomSnapshot>('/api/classroom'); }
};
