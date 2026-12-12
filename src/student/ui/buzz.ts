import { readLang, translate } from '../../shared/i18n';
import { API } from './api';
import { EMPTY_BUZZ, useStudentStore } from './store';

export async function loadQuickResponse() {
  const store = useStudentStore.getState();
  if (!store.loggedIn) return;
  try {
    const data = await API.quickResponse();
    const qr = data.response;
    const previous = store.buzz || EMPTY_BUZZ;
    if (!qr) {
      store.setBuzz(EMPTY_BUZZ);
      return;
    }
    const same = Number(previous.id) === Number(qr.id);
    const participated = same || qr.selected != null;
    const seen = store.buzzSeen || [];
    if (qr.status === 'ended' && (!participated || seen.includes(qr.id))) {
      store.setBuzz(EMPTY_BUZZ);
      return;
    }
    store.setBuzz({
      id: qr.id,
      question: qr.question,
      options: qr.options || [],
      selected: qr.selected != null ? qr.selected : (same ? previous.selected : null),
      deadline: Date.parse(qr.endsAt) || 0,
      result: qr.result || '',
      correctIndex: qr.correctIndex != null ? qr.correctIndex : -1
    });
    if (qr.result && !seen.includes(qr.id) && participated) {
      useStudentStore.setState({ buzzSeen: seen.concat(qr.id).slice(-50) });
      const lang = readLang();
      const label = qr.result === 'correct' ? translate(lang, 'Correct') : qr.result === 'wrong' ? translate(lang, 'Wrong') : translate(lang, 'No answer');
      store.pushEvent('buzz', `${qr.question} · ${label}`);
    }
  } catch (_) {}
}

export async function answerBuzz(optionIndex: number) {
  const store = useStudentStore.getState();
  const buzz = store.buzz;
  if (!buzz.id || buzz.selected != null || buzz.result) return;
  try {
    await API.answerQuickResponse(buzz.id, optionIndex);
    store.setBuzz({ ...buzz, selected: optionIndex });
  } catch (err: any) {
    store.pushEvent('buzz', err.message || 'Answer failed.');
  }
}

export function buzzRemaining(deadline: number) {
  return deadline ? Math.max(0, Math.ceil((deadline - Date.now()) / 1000)) : 0;
}
