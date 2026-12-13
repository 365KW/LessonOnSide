import type { Translate } from './i18n';

export type ApiError = Error & { code?: string; status?: number };

export function errorCode(err: unknown): string {
  return err instanceof Error && 'code' in err && typeof err.code === 'string' ? err.code : '';
}

export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  return typeof err === 'string' ? err : '';
}

const SERVER_MESSAGES: Record<string, string> = {
  wrong_class: 'ui.error.wrongClass',
  invalid_credentials: 'ui.error.wrongCredentials',
  invalid_current_password: 'ui.error.currentPasswordWrong',
  missing_machine: 'ui.error.missingMachine',
  machine_not_enrolled: 'ui.error.machineNotEnrolled',
  fingerprint_mismatch: "ui.error.fingerprintMismatch",
  fingerprint_conflict: 'ui.error.fingerprintConflict',
  seat_registered: 'ui.error.machineAlreadyRegistered',
  name_taken: 'ui.error.nameTaken',
  invalid_code: 'ui.error.invalidCode',
  weak_password: 'ui.error.passwordLength',
  weak_new_password: 'ui.error.newPasswordLength',
  hostname_taken: 'ui.error.hostnameTaken',
  hostname_duplicate: 'ui.error.hostnameDuplicateShort',
  seat_occupied: 'ui.error.machineAlreadySignedIn',
  machine_not_configured: 'ui.error.machineNotConfigured',
  code_used_on_machine: 'ui.error.codeUsedOnMachine',
  homework_closed: 'ui.error.homeworkClosed',
  file_too_large: 'ui.error.fileTooLarge'
};

export function apiMessage(err: unknown, t: Translate, base: string, unauthorizedKey = 'ui.error.wrongLogin'): string {
  const code = errorCode(err);
  if (!(err instanceof Error)) return t('ui.error.requestFailed');
  if (code && SERVER_MESSAGES[code]) return t(SERVER_MESSAGES[code]);
  if (err.name === 'AbortError') return t('ui.error.daemonTimeout', base);
  const status = 'status' in err && typeof err.status === 'number' ? err.status : undefined;
  if (status === 401) return t(unauthorizedKey);
  if (status === 404 && !code) return t('ui.error.notFound');
  if (err instanceof TypeError) return t('ui.error.daemonUnreachable', base);
  return t(err.message || 'ui.error.requestFailed');
}
