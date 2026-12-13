import { App as AntApp, Button, Empty } from 'antd';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { apiMessage } from '../../../shared/errors';
import { formatTime } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useStudentStore } from '../store';

function answerPresent(value: unknown) {
  return value !== undefined && value !== null && value !== '';
}

export default function TestingPage() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const navigate = useNavigate();
  const markTask = useStudentStore((s) => s.markTask);
  const [assignments, setAssignments] = useState<any[]>([]);
  const [activeId, setActiveId] = useState(0);
  const [detail, setDetail] = useState<any>(null);
  const [status, setStatus] = useState('');
  const saveTimer = useRef<number | undefined>(undefined);
  const saveChain = useRef<Promise<void>>(Promise.resolve());

  const loadList = useCallback(async () => {
    try {
      const data = await API.quizzes();
      const list = Array.isArray(data.quizzes) ? data.quizzes : [];
      setAssignments(list);
      useStudentStore.setState({ quizAssignments: list });
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }, [t]);

  useEffect(() => { loadList(); }, []);
  useLosRefresh(useCallback((type) => { if (type === 'quiz.assigned') loadList(); }, [loadList]));

  async function openQuiz(id: number) {
    window.clearTimeout(saveTimer.current);
    try {
      const data = await API.quizAssignment(id);
      setDetail(data);
      setActiveId(id);
      setStatus('');
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  function scheduleSave(answers: unknown) {
    window.clearTimeout(saveTimer.current);
    const id = activeId;
    const submitted = Boolean(detail && detail.submittedAt);
    saveTimer.current = window.setTimeout(() => {
      if (!id || submitted) return;
      saveChain.current = saveChain.current.then(async () => {
        try {
          await API.quizProgress(id, answers);
        } catch (err: any) {
          setStatus(apiMessage(err, t, API.base()));
        }
      });
    }, 400);
  }

  function setAnswer(index: number, value: unknown) {
    if (!detail || detail.submittedAt) return;
    const answers = { ...(detail.answers || {}), [index]: value };
    setDetail({ ...detail, answers });
    scheduleSave(answers);
  }

  async function submit() {
    if (!activeId || !detail || detail.submittedAt) return;
    window.clearTimeout(saveTimer.current);
    try {
      await saveChain.current;
      try {
        await API.quizProgress(activeId, detail.answers || {});
      } catch (err: any) {
        if (err && err.code !== 'quiz_submitted') throw err;
      }
      const result = await API.quizSubmit(activeId);
      markTask('testing');
      setDetail(await API.quizAssignment(activeId));
      await loadList();
      setStatus(`${t('Score')}: ${result.score}%`);
    } catch (err: any) {
      setStatus(apiMessage(err, t, API.base()));
    }
  }

  function exit() {
    window.clearTimeout(saveTimer.current);
    if (activeId && detail && !detail.submittedAt) {
      const id = activeId;
      const answers = detail.answers || {};
      saveChain.current = saveChain.current.then(() => API.quizProgress(id, answers)).catch(() => {});
    }
    setDetail(null);
    setActiveId(0);
    setStatus('');
    loadList();
  }

  function renderModule(module: any, index: number, answer: unknown, locked: boolean) {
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
        <section className="test-module" id={`quiz-q-${index}`} key={index}>
          {head}
          <div className="test-options">
            {options.map((option: unknown, optionIndex: number) => (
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
        <section className="test-module" id={`quiz-q-${index}`} key={index}>
          {head}
          <div className="test-options">
            <button type="button" className={`test-option${answer === true ? ' selected' : ''}`} disabled={locked} onClick={() => setAnswer(index, true)}>{t('True')}</button>
            <button type="button" className={`test-option${answer === false ? ' selected' : ''}`} disabled={locked} onClick={() => setAnswer(index, false)}>{t('False')}</button>
          </div>
        </section>
      );
    }
    return (
      <section className="test-module" id={`quiz-q-${index}`} key={index}>
        {head}
        <textarea
          className="test-module-answer"
          placeholder={t('Answer')}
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
              <button className="ws-icon" type="button" onClick={() => navigate('/home')} aria-label={t('Back')}>←</button>
              <strong>Testing</strong>
            </div>
          </header>
          <div className="test-cart">
            {assignments.length ? assignments.map((quiz: any) => {
              const score = quiz.score != null ? `${quiz.score}%` : quiz.submittedAt ? t('Submitted') : '';
              return (
                <div className="test-cart-row" key={quiz.id}>
                  <div className="test-cart-main">
                    <strong>{quiz.title}</strong>
                    <span>{t('{0} modules', quiz.moduleCount)} · {formatTime(quiz.assignedAt)}</span>
                  </div>
                  <div className="test-cart-side">
                    {score ? <span className="test-score">{score}</span> : null}
                    <Button type="primary" onClick={() => openQuiz(quiz.id)}>{quiz.submittedAt ? t('Review') : t('Open')}</Button>
                  </div>
                </div>
              );
            }) : <Empty description={t('No teacher-published testing yet.')} />}
          </div>
        </div>
      ) : (
        <div className="test-layout">
          <aside className="test-nav">
            <button className="test-exit" type="button" onClick={exit}>← back</button>
            <div className="test-nav-head">Teacher testing</div>
            <div className="test-nav-list">
              {(detail.modules || []).map((_module: any, index: number) => (
                <button
                  key={index}
                  type="button"
                  className={answerPresent((detail.answers || {})[String(index)]) ? 'answered' : ''}
                  onClick={() => document.getElementById(`quiz-q-${index}`)?.scrollIntoView({ block: 'start' })}
                >
                  {index + 1}
                </button>
              ))}
            </div>
            <button className="test-submit" type="button" onClick={submit} disabled={Boolean(detail.submittedAt)}>
              {detail.submittedAt ? t('Submitted') : t('Submit')}
            </button>
            <div className="test-nav-status">{detail.submittedAt && detail.score != null ? `${t('Score')}: ${detail.score}%` : status}</div>
          </aside>
          <main className="test-main">
            <div className="test-content">
              {(detail.modules || []).map((module: any, index: number) => renderModule(module, index, (detail.answers || {})[String(index)], Boolean(detail.submittedAt)))}
              {!(detail.modules || []).length ? <div className="test-empty"><strong>{detail.title}</strong><span>{t('No modules in this testing.')}</span></div> : null}
            </div>
          </main>
        </div>
      )}
    </section>
  );
}
