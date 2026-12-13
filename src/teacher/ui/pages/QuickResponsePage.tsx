import { App as AntApp, Button, Empty, Input, InputNumber, Radio, Tag } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { apiMessage } from '../../../shared/errors';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

export default function QuickResponsePage() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const draft = useTeacherStore((s) => s.quickDraft);
  const setQuickDraft = useTeacherStore((s) => s.setQuickDraft);
  const quickResponse = useTeacherStore((s) => s.quickResponse);
  const [note, setNote] = useState('');
  const [now, setNow] = useState(() => Date.now());

  async function load() {
    if (!API.token) return;
    try {
      const data = await API.quickResponse();
      useTeacherStore.setState({ quickResponse: data.response || null });
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  useEffect(() => { load(); }, []);

  useLosRefresh(useCallback((type) => {
    if (type.startsWith('quick-response')) load();
  }, []));

  useEffect(() => {
    const timer = window.setInterval(() => {
      const current = useTeacherStore.getState().quickResponse;
      if (!current || current.status !== 'live') return;
      setNow(Date.now());
      if (Date.now() >= Date.parse(current.endsAt)) load();
    }, 500);
    return () => window.clearInterval(timer);
  }, []);

  const live = Boolean(quickResponse && quickResponse.status === 'live');
  const counts = (quickResponse && quickResponse.counts) || [];
  const total = counts.reduce((sum: number, value: number) => sum + value, 0);
  const answers = (quickResponse && quickResponse.answers) || [];
  const remaining = live ? Math.max(0, Math.ceil((Date.parse(quickResponse.endsAt) - now) / 1000)) : 0;

  function setOption(index: number, value: string) {
    const options = draft.options.slice();
    options[index] = value;
    setQuickDraft({ options });
  }

  function removeOption(index: number) {
    if (draft.options.length <= 2) {
      message.warning('Keep at least two options.');
      return;
    }
    const options = draft.options.filter((_, i) => i !== index);
    const correct = draft.correct === index ? 0 : draft.correct > index ? draft.correct - 1 : draft.correct;
    setQuickDraft({ options, correct });
  }

  function addOption() {
    if (draft.options.length >= 6) {
      message.warning('Use at most six options.');
      return;
    }
    setQuickDraft({ options: draft.options.concat('') });
  }

  async function start() {
    try {
      const data = await API.startQuickResponse({ question: draft.question, options: draft.options, correctIndex: draft.correct, durationSeconds: draft.seconds });
      useTeacherStore.setState({ quickResponse: data.response });
      setNote('');
      message.success('Quick response started.');
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  async function end() {
    if (!quickResponse) return;
    try {
      const data = await API.endQuickResponse(quickResponse.id);
      useTeacherStore.setState({ quickResponse: data.response });
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left">
          <h1>Quick response</h1>
          <Tag color={live ? 'green' : undefined}>{!quickResponse ? 'Idle' : live ? 'Live' : 'Ended'}</Tag>
          <span className="muted">{live ? `${remaining}s` : ''}</span>
        </div>
      </header>
      <div className="page-scroll">
        <div className="inter-grid">
          <section className="card">
            <div className="card-head"><h3>Question</h3></div>
            <div className="form-field">
              <label>Question</label>
              <Input value={draft.question} onChange={(event) => setQuickDraft({ question: event.target.value })} placeholder="Question" />
            </div>
            <div className="form-field">
              <label>Options</label>
              <div>
                {draft.options.map((option, index) => (
                  <div className="poll-opt-row" key={index}>
                    <Radio checked={draft.correct === index} onChange={() => setQuickDraft({ correct: index })} title="Correct option" />
                    <Input value={option} onChange={(event) => setOption(index, event.target.value)} placeholder="Option" />
                    <Button onClick={() => removeOption(index)} aria-label="Remove option">−</Button>
                  </div>
                ))}
              </div>
              <Button type="link" onClick={addOption}>+ Add option</Button>
            </div>
            <div className="form-field">
              <label>Seconds</label>
              <InputNumber min={5} max={300} value={draft.seconds} onChange={(value) => setQuickDraft({ seconds: Number(value) || 20 })} />
            </div>
            <div className="inline-actions">
              <Button type="primary" onClick={start}>{live ? 'Restart' : 'Start'}</Button>
              <Button disabled={!live} onClick={end}>End now</Button>
            </div>
            <div className="settings-note">{note}</div>
          </section>
          <section className="card">
            <div className="card-head"><h3>Results</h3><span className="muted">{quickResponse ? `${total} answer${total === 1 ? '' : 's'}` : ''}</span></div>
            <div className="poll-bars">
              {quickResponse ? quickResponse.options.map((option: string, index: number) => {
                const votes = counts[index] || 0;
                const percent = total ? Math.round((votes / total) * 100) : 0;
                const correct = quickResponse.status === 'ended' && index === quickResponse.correctIndex;
                return (
                  <div className="poll-bar" key={index}>
                    <div className="poll-bar-top"><span>{option}{correct ? ' ✓' : ''}</span><span>{votes} · {percent}%</span></div>
                    <div className="poll-bar-track"><div className="poll-bar-fill" style={{ width: `${percent}%` }} /></div>
                  </div>
                );
              }) : <Empty description="No quick response yet." />}
            </div>
            <div>
              {quickResponse && quickResponse.status === 'ended' ? answers.map((answer: any, index: number) => (
                <div className="queue-row" key={index}>
                  <span>{answer.studentName}</span>
                  <span className="muted">{quickResponse.options[answer.optionIndex] || ''} · {answer.correct === 1 ? 'Correct' : 'Wrong'}</span>
                </div>
              )) : null}
            </div>
          </section>
        </div>
      </div>
    </section>
  );
}
