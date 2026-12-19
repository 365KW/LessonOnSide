import { App as AntApp, Button, Checkbox, Empty, Input, InputNumber, Modal, Tag } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { apiMessage } from '../../../shared/errors';
import { formatTime } from '../../../shared/format';
import { CloseIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import type { QuickResponseInfo } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

function responseTotal(item: QuickResponseInfo) {
  return (item.counts || []).reduce((sum, value) => sum + value, 0);
}

function responseCorrect(item: QuickResponseInfo) {
  return (item.answers || []).filter((answer) => answer.correct === 1).length;
}

export default function QuickResponsePage() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const draft = useTeacherStore((s) => s.quickDraft);
  const setQuickDraft = useTeacherStore((s) => s.setQuickDraft);
  const quickResponse = useTeacherStore((s) => s.quickResponse);
  const [note, setNote] = useState('');
  const [now, setNow] = useState(() => Date.now());
  const [history, setHistory] = useState<QuickResponseInfo[]>([]);
  const [historyLoading, setHistoryLoading] = useState(true);
  const [historyItem, setHistoryItem] = useState<QuickResponseInfo | null>(null);

  async function load() {
    if (!API.token) return;
    try {
      const data = await API.quickResponse();
      useTeacherStore.setState({ quickResponse: data.response || null });
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  async function loadHistory() {
    if (!API.token) {
      setHistoryLoading(false);
      return;
    }
    try {
      const data = await API.quickResponseHistory();
      setHistory(Array.isArray(data.items) ? data.items : []);
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    } finally {
      setHistoryLoading(false);
    }
  }

  useEffect(() => { load(); loadHistory(); }, []);

  useLosRefresh(useCallback((type) => {
    if (!type.startsWith('quick-response')) return;
    load();
    if (type === 'quick-response.started' || type === 'quick-response.ended') loadHistory();
  }, []));

  useEffect(() => {
    const timer = window.setInterval(() => {
      const current = useTeacherStore.getState().quickResponse;
      if (!current || current.status !== 'live') return;
      setNow(Date.now());
      if (Date.now() >= Date.parse(current.endsAt)) {
        load();
        loadHistory();
      }
    }, 500);
    return () => window.clearInterval(timer);
  }, []);

  const live = Boolean(quickResponse && quickResponse.status === 'live');
  const remaining = live && quickResponse ? Math.max(0, Math.ceil((Date.parse(quickResponse.endsAt) - now) / 1000)) : 0;

  function setOption(index: number, value: string) {
    const options = draft.options.slice();
    options[index] = value;
    setQuickDraft({ options });
  }

  function removeOption(index: number) {
    if (draft.options.length <= 2) {
      message.warning(t('ui.teacher.quick.keepTwo'));
      return;
    }
    const options = draft.options.filter((_, i) => i !== index);
    const correct = draft.correct === index ? 0 : draft.correct > index ? draft.correct - 1 : draft.correct;
    setQuickDraft({ options, correct });
  }

  function addOption() {
    if (draft.options.length >= 6) {
      message.warning(t('ui.teacher.quick.maxSix'));
      return;
    }
    setQuickDraft({ options: draft.options.concat('') });
  }

  function resultBars(item: QuickResponseInfo) {
    const itemCounts = item.counts || [];
    const itemTotal = responseTotal(item);
    return (
      <div className="poll-bars">
        {item.options.map((option: string, index: number) => {
          const votes = itemCounts[index] || 0;
          const percent = itemTotal ? Math.round((votes / itemTotal) * 100) : 0;
          const correct = item.status === 'ended' && index === item.correctIndex;
          return (
            <div className="poll-bar" key={index}>
              <div className="poll-bar-top"><span>{option}{correct ? ' ✓' : ''}</span><span>{votes} · {percent}%</span></div>
              <div className="poll-bar-track"><div className="poll-bar-fill" style={{ width: `${percent}%` }} /></div>
            </div>
          );
        })}
      </div>
    );
  }

  function resultAnswers(item: QuickResponseInfo) {
    const itemAnswers = item.answers || [];
    if (!itemAnswers.length) return <p className="hint">{t('ui.teacher.quick.noAnswers')}</p>;
    return itemAnswers.map((answer, index) => (
      <div className="queue-row" key={`${answer.studentId}-${index}`}>
        <span>{answer.studentName}</span>
        <span className="muted">{item.options[answer.optionIndex] || ''} · {answer.correct === 1 ? t('ui.common.correct') : t('ui.common.wrong')}</span>
      </div>
    ));
  }

  const invalid = !draft.question.trim() || draft.options.some((option) => !option.trim());

  async function start() {
    if (invalid) {
      message.warning(t('ui.teacher.quick.emptyForm'));
      return;
    }
    try {
      const data = await API.startQuickResponse({ question: draft.question.trim(), options: draft.options.map((option) => option.trim()), correctIndex: draft.correct, durationSeconds: draft.seconds });
      useTeacherStore.setState({ quickResponse: data.response });
      setNote('');
      message.success(t('ui.teacher.quick.started'));
      await loadHistory();
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  async function end() {
    if (!quickResponse) return;
    try {
      const data = await API.endQuickResponse(quickResponse.id);
      useTeacherStore.setState({ quickResponse: data.response });
      await loadHistory();
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left">
          <h1>{t('ui.common.quickResponse')}</h1>
          <Tag {...(live ? { color: 'green' } : {})}>{t(!quickResponse ? 'ui.common.idle' : live ? 'ui.common.live' : 'ui.common.ended')}</Tag>
          <span className="muted">{live ? `${remaining}s` : ''}</span>
        </div>
      </header>
      <div className="page-scroll">
        <div className="inter-grid">
          <section className="card">
            <div className="card-head"><h2>{t('ui.teacher.quick.question')}</h2></div>
            <div className="form-field">
              <label>{t('ui.teacher.quick.question')}</label>
              <Input value={draft.question} onChange={(event) => setQuickDraft({ question: event.target.value })} placeholder={t('ui.teacher.quick.question')} />
            </div>
            <div className="form-field">
              <label>{t('ui.teacher.quick.options')}</label>
              <div className="question-options">
                <div className="question-option question-option-head">
                  <span>#</span>
                  <span>{t('ui.teacher.testing.optionText')}</span>
                  <span>{t('ui.teacher.testing.correctAnswer')}</span>
                  <span />
                </div>
                {draft.options.map((option, index) => (
                  <div className={`question-option${draft.correct === index ? ' correct' : ''}`} key={index}>
                    <span className="option-id">{index + 1}</span>
                    <Input value={option} onChange={(event) => setOption(index, event.target.value)} placeholder={t('ui.teacher.quick.option')} />
                    <Checkbox
                      checked={draft.correct === index}
                      onChange={(event) => { if (event.target.checked) setQuickDraft({ correct: index }); }}
                      aria-label={t('ui.common.correct')}
                    />
                    {draft.options.length > 2 ? (
                      <Button
                        size="small"
                        danger
                        onClick={() => removeOption(index)}
                        aria-label={t('ui.teacher.quick.removeOption')}
                      >
                        <CloseIcon width={13} height={13} />
                      </Button>
                    ) : <span />}
                  </div>
                ))}
              </div>
              <Button type="link" onClick={addOption}>+ {t('ui.teacher.quick.addOption')}</Button>
            </div>
            <div className="form-field">
              <label>{t('ui.teacher.quick.seconds')}</label>
              <InputNumber min={5} max={300} value={draft.seconds} onChange={(value) => setQuickDraft({ seconds: Number(value) || 20 })} />
            </div>
            <div className="inline-actions">
              <Button type="primary" onClick={start} disabled={invalid}>{live ? t('ui.teacher.quick.restart') : t('ui.teacher.quick.start')}</Button>
              <Button disabled={!live} onClick={end}>{t('ui.teacher.quick.endNow')}</Button>
            </div>
            <div className="settings-note">{note}</div>
          </section>
          <section className="card">
            <div className="card-head">
              <h2>{t('ui.teacher.quick.results')}</h2>
              <span className="muted">{quickResponse ? t('ui.teacher.quick.answerCount', responseTotal(quickResponse)) : ''}</span>
            </div>
            {quickResponse ? (
              <>
                {resultBars(quickResponse)}
                {quickResponse.status === 'ended' ? <div className="quick-answers">{resultAnswers(quickResponse)}</div> : null}
              </>
            ) : <Empty description={t('ui.teacher.quick.noResponse')} />}
          </section>
        </div>
        <section className="card quick-history-card">
          <div className="card-head">
            <h2>{t('ui.teacher.quick.history')}</h2>
            <span className="muted">{history.length}</span>
          </div>
          {historyLoading ? (
            <p className="hint">{t('ui.common.loading')}</p>
          ) : history.length ? (
            <div className="quick-history-list">
              {history.map((item) => (
                <div className="quick-history-row" key={item.id}>
                  <div className="quick-history-main">
                    <strong>{item.question}</strong>
                    <span>
                      {formatTime(item.endedAt || item.startedAt)} · {t('ui.teacher.quick.answerCount', responseTotal(item))} · {t('ui.teacher.quick.correctCount', responseCorrect(item))}
                    </span>
                  </div>
                  <Button size="small" onClick={() => setHistoryItem(item)}>{t('ui.common.review')}</Button>
                </div>
              ))}
            </div>
          ) : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('ui.teacher.quick.historyEmpty')} />}
        </section>
      </div>
      <Modal
        open={Boolean(historyItem)}
        title={t('ui.teacher.quick.historyDetail')}
        footer={null}
        onCancel={() => setHistoryItem(null)}
        width={620}
      >
        {historyItem ? (
          <div className="quick-history-detail">
            <p className="quick-history-question">{historyItem.question}</p>
            <div className="quick-history-meta">
              <span>{formatTime(historyItem.endedAt || historyItem.startedAt)}</span>
              <span>{t('ui.teacher.quick.answerCount', responseTotal(historyItem))}</span>
              <span>{t('ui.teacher.quick.correctCount', responseCorrect(historyItem))}</span>
            </div>
            {resultBars(historyItem)}
            <div className="quick-answers">{resultAnswers(historyItem)}</div>
          </div>
        ) : null}
      </Modal>
    </section>
  );
}
