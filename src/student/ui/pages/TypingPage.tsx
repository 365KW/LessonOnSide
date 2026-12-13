import { Button, Input } from 'antd';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { apiMessage } from '../../../shared/errors';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useStudentStore } from '../store';

type Article = { label: string; text: string };

export default function TypingPage() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const markTask = useStudentStore((s) => s.markTask);
  const [articles, setArticles] = useState<Record<string, Article>>({});
  const [key, setKey] = useState('none');
  const [value, setValue] = useState('');
  const [started, setStarted] = useState(false);
  const [done, setDone] = useState(false);
  const [elapsed, setElapsed] = useState(0);
  const [status, setStatus] = useState('');
  const [submitFailed, setSubmitFailed] = useState(false);
  const [teacherLocked, setTeacherLocked] = useState(false);
  const [activeSession, setActiveSession] = useState(0);
  const [menuOpen, setMenuOpen] = useState(false);
  const [search, setSearch] = useState('');
  const startedRef = useRef(false);
  const startRef = useRef(0);
  const accumulatedRef = useRef(0);
  const activeSessionRef = useRef(0);

  const article = articles[key] || { label: '', text: '' };
  const target = article.text;

  let correct = 0;
  let error = 0;
  for (let index = 0; index < value.length; index++) {
    if (index < target.length && value[index] === target[index]) correct++;
    else error++;
  }
  const minutes = elapsed / 1000 / 60;
  const speed = minutes > 0 ? Math.round((correct / 5) / minutes) : 0;

  const pause = useCallback(() => {
    if (startedRef.current) {
      accumulatedRef.current += Date.now() - startRef.current;
      startedRef.current = false;
      setStarted(false);
    }
  }, []);

  const reset = useCallback(() => {
    pause();
    startRef.current = 0;
    accumulatedRef.current = 0;
    setElapsed(0);
    setValue('');
    setDone(false);
    setSubmitFailed(false);
    setStatus('');
  }, [pause]);

  const openPage = useCallback(async () => {
    try {
      const data = await API.typingCurrent();
      if (data.active) {
        const item = data.article || {};
        const sessionId = Number(data.session.id) || 0;
        const sameSession = sessionId !== 0 && sessionId === activeSessionRef.current;
        activeSessionRef.current = sessionId;
        setArticles({ session: { label: item.title || data.session.title || 'Typing', text: item.body || '' } });
        setKey('session');
        setActiveSession(sessionId);
        if (!sameSession) reset();
        if (!data.session.allowed) {
          setTeacherLocked(true);
          setStatus('Typing is locked by the teacher.');
        } else {
          setTeacherLocked(false);
        }
        if (data.result) {
          setDone(true);
          setTeacherLocked(true);
          setStatus(`Submitted · ${data.result.wpm} WPM`);
        }
        return;
      }
      activeSessionRef.current = 0;
      setActiveSession(0);
      const library = await API.typingArticles();
      const list = Array.isArray(library.articles) ? library.articles : [];
      const next: Record<string, Article> = {};
      list.forEach((item: any) => { next['a' + item.id] = { label: item.title, text: item.body }; });
      if (!list.length) {
        next.none = { label: 'No articles yet', text: '' };
        setArticles(next);
        setKey('none');
        reset();
        setTeacherLocked(true);
        setStatus('No typing article yet. Wait for the teacher.');
        return;
      }
      setArticles(next);
      setKey('a' + list[0].id);
      setTeacherLocked(false);
      reset();
    } catch (err: any) {
      setStatus(apiMessage(err, t, API.base()));
    }
  }, [reset, t]);

  useEffect(() => {
    openPage();
    return () => { pause(); };
  }, []);

  useLosRefresh(useCallback((type) => {
    if (type.startsWith('typing.')) openPage();
  }, [openPage]));

  useEffect(() => {
    if (!started || done) return;
    const timer = window.setInterval(() => {
      setElapsed(accumulatedRef.current + (startedRef.current ? Date.now() - startRef.current : 0));
    }, 250);
    return () => window.clearInterval(timer);
  }, [started, done]);

  async function sendResult(nextValue: string): Promise<boolean> {
    if (!activeSession) return false;
    setSubmitFailed(false);
    try {
      const result = await API.typingResult({ sessionId: activeSession, text: nextValue });
      setStatus(`Submitted · ${result.wpm} WPM`);
      return true;
    } catch (err: any) {
      setSubmitFailed(true);
      setStatus(apiMessage(err, t, API.base()));
      return false;
    }
  }

  async function complete(nextValue: string) {
    pause();
    setDone(true);
    setStatus('Completed');
    setElapsed(accumulatedRef.current);
    if (await sendResult(nextValue)) markTask('typing');
  }

  function onChange(next: string) {
    if (done) return;
    if (!startedRef.current) {
      startedRef.current = true;
      startRef.current = Date.now();
      setStarted(true);
    }
    setValue(next);
    if (next === target) complete(next);
  }

  function chooseArticle(nextKey: string) {
    setKey(nextKey);
    setMenuOpen(false);
    reset();
    setTeacherLocked(false);
  }

  const visibleArticles = Object.entries(articles).filter(([articleKey, item]) => {
    if (!search.trim()) return true;
    const query = search.trim().toLowerCase();
    return articleKey.toLowerCase() === query || item.label.toLowerCase().includes(query) || item.text.toLowerCase().includes(query);
  });

  return (
    <section className="page active">
      <header className="typing-bar">
        <div className="typing-left">
          <button className="ws-icon" type="button" onClick={() => navigate('/home')} aria-label={t('Back')}>←</button>
          <strong>Typing</strong>
        </div>
        <div className="typing-stats">
          <span>Correct: <b>{correct}</b></span>
          <span>Time: <b>{Math.floor(elapsed / 60000)}:{String(Math.floor(elapsed / 1000) % 60).padStart(2, '0')}</b></span>
          <span>Error: <b>{error}</b></span>
          <span>Speed: <b>{speed}</b> WPM</span>
          <span>Total: <b>{value.length}</b></span>
        </div>
      </header>

      <div className="typing-body">
        <div className="typing-picker">
          <button className="article-toggle" type="button" disabled={Boolean(activeSession)} onClick={() => setMenuOpen((open) => !open)}>
            <span>{article.label || 'A - Article'}</span>
            <span className="article-lines">≡</span>
          </button>
          {menuOpen ? (
            <div className="article-menu">
              <Input value={search} onChange={(event) => setSearch(event.target.value)} placeholder="search..." autoFocus />
              <div className="article-list">
                {visibleArticles.map(([articleKey, item]) => (
                  <button type="button" key={articleKey} className={articleKey === key ? 'active' : ''} onClick={() => chooseArticle(articleKey)}>{item.label}</button>
                ))}
                {!visibleArticles.length ? <button type="button" disabled>No results</button> : null}
              </div>
            </div>
          ) : null}
        </div>

        <div className="typing-text">
          {target.split('').map((char, index) => {
            let cls = 'pending';
            if (index < value.length) cls = value[index] === char ? 'ok' : 'bad';
            else if (index === value.length && !done) cls += ' cursor';
            return <span key={index} className={cls}>{char}</span>;
          })}
        </div>
        <Input
          className="typing-input"
          value={value}
          disabled={teacherLocked || done}
          maxLength={target.length}
          onChange={(event) => onChange(event.target.value)}
          placeholder="Type here..."
          autoComplete="off"
          spellCheck={false}
        />
        <div className="typing-status">{status}</div>
        <div className="typing-controls">
          {submitFailed ? <Button type="primary" onClick={async () => { if (await sendResult(value)) markTask('typing'); }}>{t('Retry')}</Button> : null}
          <Button onClick={() => { reset(); }}>Reset</Button>
        </div>
      </div>
    </section>
  );
}
