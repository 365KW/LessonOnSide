import { errorMessage } from '../../shared/errors';
import { readLang, translate } from '../../shared/i18n';
import { API } from './api';
import { EMPTY_QUICK_RESPONSE, useStudentStore } from './store';

export async function loadQuickResponse() {
  const store = useStudentStore.getState();
  if (!store.loggedIn) return;
  try {
    const data = await API.quickResponse();
    const response = data.response;
    const current = useStudentStore.getState();
    if (!current.loggedIn) return;
    const previous = current.quickResponse || EMPTY_QUICK_RESPONSE;
    if (!response) {
      current.setQuickResponse(EMPTY_QUICK_RESPONSE);
      return;
    }
    if (previous.id && Number(response.id) < Number(previous.id)) return;
    const same = Number(previous.id) === Number(response.id);
    const seen = current.quickResponseSeen || [];
    const options = response.options || [];
    if (response.status === 'ended') {
      if (seen.includes(response.id)) {
        current.setQuickResponse(EMPTY_QUICK_RESPONSE);
        return;
      }
      const endedAt = Date.parse(response.endsAt || '');
      if (!Number.isFinite(endedAt) || Date.now() - endedAt > 30 * 60 * 1000) {
        current.setQuickResponse(EMPTY_QUICK_RESPONSE);
        return;
      }
      const lang = readLang();
      const label = response.result === 'correct'
        ? translate(lang, 'ui.common.correct')
        : response.result === 'wrong'
          ? translate(lang, 'ui.common.wrong')
          : translate(lang, 'ui.common.noAnswer');
      const selectedText = response.selected != null ? options[response.selected] || '' : '';
      const correctText = response.correctIndex != null ? options[response.correctIndex] || '' : '';
      const answer = selectedText
        ? `${response.question} · ${translate(lang, 'ui.student.home.yourAnswer')}: ${selectedText} · ${label}`
        : `${response.question} · ${label}`;
      current.pushEvent('quickResponse', answer);
      if (correctText) current.pushEvent('quickResponse', `${translate(lang, 'ui.student.home.correctAnswer')}: ${correctText}`);
      useStudentStore.setState({ quickResponseSeen: seen.concat(response.id).slice(-50) });
      useStudentStore.getState().setQuickResponse(EMPTY_QUICK_RESPONSE);
      return;
    }
    current.setQuickResponse({
      id: response.id,
      question: response.question,
      options,
      selected: response.selected != null ? response.selected : (same ? previous.selected : null),
      deadline: Date.parse(response.endsAt) || 0,
      result: response.result || '',
      correctIndex: response.correctIndex != null ? response.correctIndex : -1
    });
  } catch (_) {}
}

export async function answerQuickResponse(optionIndex: number) {
  const store = useStudentStore.getState();
  const quickResponse = store.quickResponse;
  if (!quickResponse.id || quickResponse.selected != null || quickResponse.result) return;
  try {
    await API.answerQuickResponse(quickResponse.id, optionIndex);
    const current = useStudentStore.getState().quickResponse;
    if (Number(current.id) !== Number(quickResponse.id)) return;
    store.setQuickResponse({ ...current, selected: optionIndex });
  } catch (err) {
    store.pushEvent('quickResponse', errorMessage(err) || 'Answer failed.');
  }
}

export function quickResponseRemaining(deadline: number) {
  return deadline ? Math.max(0, Math.ceil((deadline - Date.now()) / 1000)) : 0;
}
