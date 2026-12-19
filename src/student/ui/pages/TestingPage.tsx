import { App as AntApp, Button, Empty } from 'antd';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { apiMessage, errorCode } from '../../../shared/errors';
import { formatTime } from '../../../shared/format';
import { ArrowLeftIcon, RefreshIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import type { QuizAssignmentDetail, QuizAssignmentSummary, QuizModule } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useStudentStore } from '../store';

function answerPresent(value: unknown) {
  if (value === undefined || value === null || value === '') return false;
  if (Array.isArray(value)) return value.length > 0;
  if (typeof value === 'object') return Object.values(value as Record<string, unknown>).some((entry) => String(entry ?? '').trim() !== '');
  return true;
}

function formatElapsed(ms: number) {
  const total = Math.max(0, Math.floor(ms / 1000));
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}

export default function TestingPage() {
  const { t } = useI18n();
  const { message, modal } = AntApp.useApp();
  const navigate = useNavigate();
  const markTask = useStudentStore((s) => s.markTask);
  const pushEvent = useStudentStore((s) => s.pushEvent);
  const [assignments, setAssignments] = useState<QuizAssignmentSummary[]>([]);
  const [activeId, setActiveId] = useState(0);
  const [detail, setDetail] = useState<QuizAssignmentDetail | null>(null);
  const [status, setStatus] = useState('');
  const [saveState, setSaveState] = useState('');
  const [startedAt, setStartedAt] = useState(0);
  const [now, setNow] = useState(() => Date.now());
  const [current, setCurrent] = useState(0);
  const [refreshing, setRefreshing] = useState(false);
  const saveTimer = useRef<number | undefined>(undefined);
  const saveChain = useRef<Promise<void>>(Promise.resolve());
  const dirtyRef = useRef(false);

  const loadList = useCallback(async () => {
    try {
      const data = await API.quizzes();
      const list = Array.isArray(data.quizzes) ? data.quizzes : [];
      setAssignments(list);
      useStudentStore.setState({ quizAssignments: list });
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }, [t]);

  useEffect(() => { loadList(); }, []);
  useLosRefresh(useCallback((type) => { if (type === 'quiz.assigned') loadList(); }, [loadList]));

  useEffect(() => {
    if (!detail || detail.submittedAt) return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [detail]);

  const modules = useMemo(() => (detail && Array.isArray(detail.modules) ? detail.modules : []), [detail]);
  const answers = (detail && detail.answers) || {};
  const answeredCount = modules.reduce((count, _module, index) => count + (answerPresent(answers[String(index)]) ? 1 : 0), 0);
  const unansweredCount = modules.length - answeredCount;
  const elapsed = startedAt ? formatElapsed(now - startedAt) : '00:00';

  async function refreshList() {
    if (refreshing) return;
    setRefreshing(true);
    try {
      if (detail && activeId && !detail.submittedAt) {
        if (!(await flushPending())) return;
        setDetail(await API.quizAssignment(activeId));
      }
      await loadList();
    } finally {
      setRefreshing(false);
    }
  }

  async function flushPending() {
    if (!dirtyRef.current || !activeId || !detail || detail.submittedAt) return true;
    window.clearTimeout(saveTimer.current);
    try {
      await API.quizProgress(activeId, detail.answers || {});
      dirtyRef.current = false;
      setSaveState('saved');
      return true;
    } catch (err) {
      setSaveState('failed');
      setStatus(apiMessage(err, t, API.base()));
      return false;
    }
  }

  async function openQuiz(id: number) {
    window.clearTimeout(saveTimer.current);
    try {
      const data = await API.quizAssignment(id);
      setDetail(data);
      setActiveId(id);
      setStatus('');
      setSaveState('');
      dirtyRef.current = false;
      setCurrent(0);
      setStartedAt(data.submittedAt ? 0 : Date.now());
      setNow(Date.now());
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  function scheduleSave(answersValue: Record<string, unknown>) {
    window.clearTimeout(saveTimer.current);
    const id = activeId;
    const submitted = Boolean(detail && detail.submittedAt);
    if (!id || submitted) return;
    dirtyRef.current = true;
    setSaveState('saving');
    saveTimer.current = window.setTimeout(() => {
      saveChain.current = saveChain.current.then(async () => {
        try {
          await API.quizProgress(id, answersValue);
          dirtyRef.current = false;
          setSaveState('saved');
        } catch (err) {
          setSaveState('failed');
          setStatus(apiMessage(err, t, API.base()));
        }
      });
    }, 400);
  }

  function setAnswer(index: number, value: unknown) {
    if (!detail || detail.submittedAt) return;
    const next = { ...(detail.answers || {}), [index]: value };
    setDetail({ ...detail, answers: next });
    setCurrent(index);
    scheduleSave(next);
  }

  async function submit() {
    if (!activeId || !detail || detail.submittedAt) return;
    modal.confirm({
      title: t('ui.student.testing.submitTitle'),
      content: unansweredCount
        ? t('ui.student.testing.submitUnanswered', unansweredCount, modules.length)
        : t('ui.student.testing.submitAllAnswered', modules.length),
      okText: t('ui.common.submit'),
      cancelText: t('ui.common.cancel'),
      onOk: () => doSubmit()
    });
  }

  async function doSubmit() {
    if (!activeId || !detail) return;
    window.clearTimeout(saveTimer.current);
    setSaveState('saving');
    try {
      await saveChain.current;
      try {
        await API.quizProgress(activeId, detail.answers || {});
      } catch (err) {
        if (errorCode(err) !== 'quiz_submitted') throw err;
      }
      const result = await API.quizSubmit(activeId);
      markTask('testing');
      pushEvent('testing', t('ui.student.home.testingDone'));
      setDetail(await API.quizAssignment(activeId));
      await loadList();
      setSaveState('saved');
      dirtyRef.current = false;
      setStatus(`${t('ui.common.score')}: ${result.score}%`);
    } catch (err) {
      setSaveState('failed');
      setStatus(apiMessage(err, t, API.base()));
    }
  }

  function exit() {
    window.clearTimeout(saveTimer.current);
    if (activeId && detail && !detail.submittedAt) {
      const id = activeId;
      const answersValue = detail.answers || {};
      saveChain.current = saveChain.current.then(async () => { await API.quizProgress(id, answersValue); }).catch(() => {});
    }
    setDetail(null);
    setActiveId(0);
    setStatus('');
    setSaveState('');
    dirtyRef.current = false;
    setStartedAt(0);
    setCurrent(0);
    loadList();
  }

  function jumpTo(index: number) {
    setCurrent(index);
    document.getElementById(`quiz-q-${index}`)?.scrollIntoView({ block: 'start', behavior: 'smooth' });
  }

  function renderModule(module: QuizModule, index: number, answer: unknown, locked: boolean) {
    const kind = module.kind || 'fill';
    const head = (
      <>
        <div className="test-question-title">{index + 1}. {module.title || ''}</div>
        {module.body ? <div className="test-module-body">{module.body}</div> : null}
      </>
    );
    if (kind === 'choice' || kind === 'multi') {
      const options = Array.isArray(module.options) ? module.options : [];
      const picked = kind === 'multi'
        ? (Array.isArray(answer) ? answer.map(Number) : [])
        : answerPresent(answer) ? [Number(answer)] : [];
      return (
        <section className={`test-module${current === index ? ' current' : ''}`} id={`quiz-q-${index}`} key={index}>
          {head}
          <div className="test-options">
            {options.map((option, optionIndex) => (
              <button
                type="button"
                key={optionIndex}
                className={`test-option${picked.includes(optionIndex) ? ' selected' : ''}`}
                disabled={locked}
                onClick={() => {
                  if (kind === 'multi') {
                    const current = Array.isArray(answer) ? answer.map(Number) : [];
                    setAnswer(index, current.includes(optionIndex) ? current.filter((value) => value !== optionIndex) : current.concat(optionIndex));
                  } else {
                    setAnswer(index, optionIndex);
                  }
                }}
              >
                <span className="radio" /><span>{String(option)}</span>
              </button>
            ))}
          </div>
        </section>
      );
    }
    if (kind === 'judge') {
      return (
        <section className={`test-module${current === index ? ' current' : ''}`} id={`quiz-q-${index}`} key={index}>
          {head}
          <div className="test-options">
            <button type="button" className={`test-option${answer === true ? ' selected' : ''}`} disabled={locked} onClick={() => setAnswer(index, true)}>{t('ui.common.true')}</button>
            <button type="button" className={`test-option${answer === false ? ' selected' : ''}`} disabled={locked} onClick={() => setAnswer(index, false)}>{t('ui.common.false')}</button>
          </div>
        </section>
      );
    }
    if (kind === 'fill' && Array.isArray(module.blanks) && module.blanks.length) {
      const given = answer && typeof answer === 'object' && !Array.isArray(answer) ? answer as Record<string, unknown> : {};
      const parts = String(module.title || '').split(/(\{\d+\})/g);
      return (
        <section className={`test-module${current === index ? ' current' : ''}`} id={`quiz-q-${index}`} key={index}>
          {module.body ? <div className="test-module-body">{module.body}</div> : null}
          <div className="test-blanks">
            {parts.map((part, partIndex) => {
              const match = part.match(/^\{(\d+)\}$/);
              if (!match) return <span key={partIndex}>{part}</span>;
              const id = match[1];
              if (!id) return <span key={partIndex}>{part}</span>;
              return (
                <input
                  key={partIndex}
                  className="test-blank-input"
                  value={typeof given[id] === 'string' ? given[id] as string : ''}
                  disabled={locked}
                  onChange={(event) => setAnswer(index, { ...given, [id]: event.target.value })}
                />
              );
            })}
          </div>
        </section>
      );
    }
    return (
      <section className={`test-module${current === index ? ' current' : ''}`} id={`quiz-q-${index}`} key={index}>
        {head}
        <textarea
          className="test-module-answer"
          placeholder={t('ui.common.answer')}
          disabled={locked}
          value={typeof answer === 'string' ? answer : ''}
          onChange={(event) => setAnswer(index, event.target.value)}
        />
      </section>
    );
  }

  return (
    <section className="page active">
      {!detail ? (
        <div className="test-list-view">
          <header className="ws-bar">
            <div className="ws-left">
              <button className="ws-icon" type="button" onClick={() => navigate('/home')} aria-label={t('ui.common.back')}><ArrowLeftIcon width={17} height={17} /></button>
              <strong>{t('ui.common.testing')}</strong>
            </div>
            <div className="ws-right">
              <button className="ws-icon" type="button" onClick={refreshList} disabled={refreshing} title={t('ui.common.refresh')} aria-label={t('ui.common.refresh')}>
                <RefreshIcon />
              </button>
            </div>
          </header>
          <div className="test-cart">
            {assignments.length ? assignments.map((quiz) => {
              const score = quiz.score != null ? `${quiz.score}%` : quiz.submittedAt ? t('ui.common.submitted') : '';
              return (
                <div className="test-cart-row" key={quiz.id}>
                  <div className="test-cart-main">
                    <strong>{quiz.title}</strong>
                    <span>{t('ui.common.moduleCount', quiz.moduleCount)} · {formatTime(quiz.assignedAt)}</span>
                  </div>
                  <div className="test-cart-side">
                    {score ? <span className="test-score">{score}</span> : null}
                    <Button type="primary" onClick={() => openQuiz(quiz.id)}>{quiz.submittedAt ? t('ui.common.review') : t('ui.common.open')}</Button>
                  </div>
                </div>
              );
            }) : <Empty description={t('ui.student.testing.nonePublished')} />}
          </div>
        </div>
      ) : (
        <div className="test-layout">
          <aside className="test-nav">
            <button className="test-exit" type="button" onClick={exit}><ArrowLeftIcon width={15} height={15} />{t('ui.common.back')}</button>
            <div className="test-nav-head">
              <span>{t('ui.common.testing')}</span>
              {!detail.submittedAt ? <span className="test-timer">{elapsed}</span> : null}
            </div>
            {!detail.submittedAt ? (
              <div className="test-save-state" aria-live="polite">
                {saveState === 'saving' ? t('ui.student.testing.saveSaving') : saveState === 'saved' ? t('ui.student.testing.saveSaved') : saveState === 'failed' ? t('ui.student.testing.saveFailed') : ''}
              </div>
            ) : null}
            <div className="test-nav-counts">{t('ui.student.testing.answeredSummary', answeredCount, unansweredCount)}</div>
            <div className="test-nav-list">
              {modules.map((_module, index) => (
                <button
                  key={index}
                  type="button"
                  className={`${answerPresent(answers[String(index)]) ? 'answered' : ''}${current === index ? ' current' : ''}`}
                  aria-current={current === index ? 'true' : undefined}
                  onClick={() => jumpTo(index)}
                >
                  {index + 1}
                </button>
              ))}
            </div>
            <button className="test-submit" type="button" onClick={submit} disabled={Boolean(detail.submittedAt)}>
              {detail.submittedAt ? t('ui.common.submitted') : t('ui.common.submit')}
            </button>
            <div className="test-nav-status">{detail.submittedAt && detail.score != null ? `${t('ui.common.score')}: ${detail.score}%` : status}</div>
          </aside>
          <main className="test-main">
            <div className="test-content">
              {(detail.modules || []).map((module, index) => renderModule(module, index, (detail.answers || {})[String(index)], Boolean(detail.submittedAt)))}
              {!(detail.modules || []).length ? <div className="test-empty"><strong>{detail.title}</strong><span>{t('ui.student.testing.empty')}</span></div> : null}
            </div>
          </main>
        </div>
      )}
    </section>
  );
}
