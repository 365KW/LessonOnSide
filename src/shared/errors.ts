import type { Translate } from './i18n';

export type ApiError = Error & { code?: string; status?: number };

const SERVER_MESSAGES: Record<string, string> = {
  wrong_class: 'Wrong class. Find the teacher to switch the teaching class.',
  invalid_credentials: 'Wrong student name or password.',
  missing_machine: 'Open the desktop app on the classroom computer and try again.',
  machine_not_enrolled: 'This computer is not enrolled. Ask the teacher to add its computer name.',
  fingerprint_mismatch: "This computer's hardware changed. Ask the teacher to reset it.",
  fingerprint_conflict: 'This computer identity is already assigned to another seat.',
  wrong_machine: 'You are not at your assigned seat.',
  seat_registered: 'This machine is already registered. Ask the teacher to reset it.',
  name_taken: 'That student name is already registered in this class.',
  invalid_code: 'Registration code is invalid or expired.',
  weak_password: 'Password must be at least 4 characters.',
  hostname_taken: 'That computer name is already assigned to another seat.',
  hostname_duplicate: 'Computer names must be unique.',
  seat_mismatch: 'This seat does not belong to the student. Ask the teacher to check the seating plan.',
  seat_occupied: 'This machine is already signed in. Ask the teacher to release it.',
  machine_not_configured: 'This seat has no machine configured. Ask the teacher to check the room setup.',
  code_used_on_machine: 'This code has already been used on this machine. Ask the teacher for a new code.'
};

export function apiMessage(err: ApiError | null | undefined, t: Translate, base: string, unauthorizedKey = 'ui.auth.login_invalid'): string {
  if (!err) return t('ui.system.request_failed');
  if (err.code && SERVER_MESSAGES[err.code]) return t(SERVER_MESSAGES[err.code]);
  if (err.name === 'AbortError') return t('ui.system.daemon_no_response', base);
  if (err.status === 401) return t(unauthorizedKey);
  if (err instanceof TypeError) return t('ui.system.daemon_unreachable', base);
  return t(err.message || 'Request failed.');
}
