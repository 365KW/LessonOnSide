import { Button, Input } from 'antd';
import { pinyin } from 'pinyin-pro';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { apiMessage } from '../../../shared/errors';
import { useI18n } from '../../../shared/i18n';
import type { TypingSessionInfo } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useStudentStore } from '../store';

type Article = { id: number; label: string; text: string; language: string };

function formatClock(ms: number) {
  const total = Math.max(0, Math.floor(ms / 1000));
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
}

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
  const [settings, setSettings] = useState<TypingSessionInfo | null>(null);
  const [deadline, setDeadline] = useState(0);
  const [now, setNow] = useState(() => Date.now());
  const [menuOpen, setMenuOpen] = useState(false);
  const [search, setSearch] = useState('');
  const [hint, setHint] = useState<{ char: string; pinyin: string } | null>(null);
  const startedRef = useRef(false);
  const startRef = useRef(0);
  const accumulatedRef = useRef(0);
  const activeSessionRef = useRef(0);

  const article = articles[key] || { id: 0, label: '', text: '', language: 'en' };
  const target = article.text;
  const charsPerLine = Math.max(10, Number(settings?.charsPerLine) || 80);
  const remaining = deadline ? Math.max(0, deadline - now) : 0;
  const timeUp = Boolean(deadline) && remaining <= 0 && !done;

  let correct = 0;
  let error = 0;
  for (let index = 0; index < value.length; index++) {
    if (index < target.length && value[index] === target[index]) correct++;
    else error++;
  }
  const minutes = elapsed / 1000 / 60;
  const speed = minutes > 0 ? Math.round((correct / 5) / minutes) : 0;
  const standardMin = Number(article.language === 'zh' ? settings?.zhMin : settings?.enMin) || 0;
  const standardMax = Number(article.language === 'zh' ? settings?.zhMax : settings?.enMax) || 0;
  const metStandard = standardMin > 0 && speed >= standardMin;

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
    setHint(null);
  }, [pause]);

  const openPage = useCallback(async () => {
    try {
      const data = await API.typingCurrent();
      if (data.active) {
        const session = data.session;
        const item = data.article;
        if (!session) return;
        const sessionId = Number(session.id) || 0;
        const sameSession = sessionId !== 0 && sessionId === activeSessionRef.current;
        activeSessionRef.current = sessionId;
        setSettings(session);
        const startMs = Date.parse(session.startedAt || '');
        setDeadline(Number.isFinite(startMs) ? startMs + (Number(session.durationMinutes) || 0) * 60000 : 0);
        setNow(Date.now());
        const fixed = session.mode === 'fixed';
        const next: Record<string, Article> = {};
        if (fixed) {
          next['session'] = {
            id: Number(session.articleId) || 0,
            label: item?.title || session.title || 'Typing',
            text: item?.body || '',
            language: item?.language || 'en'
          };
        } else {
          const list = Array.isArray(data.articles) ? data.articles : [];
          list.forEach((entry) => {
            next['a' + entry.id] = { id: Number(entry.id), label: entry.title || '', text: entry.body || '', language: entry.language || 'en' };
          });
          if (!list.length) {
            next['session'] = {
              id: Number(session.articleId) || 0,
              label: item?.title || session.title || 'Typing',
              text: item?.body || '',
              language: item?.language || 'en'
            };
          }
        }
        setArticles(next);
        setKey((current) => {
          if (fixed) return 'session';
          if (next[current]) return current;
          const preferred = next['a' + session.articleId] ? 'a' + session.articleId : Object.keys(next)[0] || 'none';
          return preferred;
        });
        setActiveSession(sessionId);
        if (!sameSession) reset();
        if (!session.allowed) {
          setTeacherLocked(true);
          setStatus(t('ui.student.typing.locked'));
        } else {
          setTeacherLocked(false);
        }
        if (data.result) {
          setDone(true);
          setTeacherLocked(true);
          setStatus(`${t('ui.common.submitted')} · ${data.result.wpm} WPM`);
        }
        return;
      }
      activeSessionRef.current = 0;
      setActiveSession(0);
      setSettings(null);
      setDeadline(0);
      const library = await API.typingArticles();
      const list = Array.isArray(library.articles) ? library.articles : [];
      const next: Record<string, Article> = {};
      list.forEach((item) => {
        next['a' + item.id] = { id: Number(item.id), label: item.title, text: item.body, language: item.language || 'en' };
      });
      const first = list[0];
      if (!first) {
        next['none'] = { id: 0, label: t('ui.teacher.typing.noArticles'), text: '', language: 'en' };
        setArticles(next);
        setKey('none');
        reset();
        setTeacherLocked(true);
        setStatus(t('ui.student.typing.noneYet'));
        return;
      }
      setArticles(next);
      setKey('a' + first.id);
      setTeacherLocked(false);
      reset();
    } catch (err) {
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

  useEffect(() => {
    if (!activeSession) return;
    const timer = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(timer);
  }, [activeSession]);

  useEffect(() => {
    if (timeUp && !done && activeSession && value.length > 0) complete(value);
  }, [timeUp]);

  async function sendResult(nextValue: string): Promise<boolean> {
    if (!activeSession) return false;
    setSubmitFailed(false);
    try {
      const result = await API.typingResult({ sessionId: activeSession, articleId: article.id || 0, text: nextValue });
      const extra = result.passed
        ? ` · ${t('ui.student.typing.passed')}`
        : ` · ${t('ui.student.typing.notPassed')}`;
      setStatus(`${t('ui.common.submitted')} · ${result.wpm} WPM${extra}`);
      return true;
    } catch (err) {
      setSubmitFailed(true);
      setStatus(apiMessage(err, t, API.base()));
      return false;
    }
  }

  async function complete(nextValue: string) {
    pause();
    setDone(true);
    setStatus(t('ui.common.completed'));
    setElapsed(accumulatedRef.current);
    if (await sendResult(nextValue)) markTask('typing');
  }

  function onChange(next: string) {
    if (done || timeUp) return;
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

  function showHint(char: string) {
    const reading = pinyin(char, { toneType: 'symbol' });
    if (reading && reading !== char) setHint({ char, pinyin: reading });
  }

  const visibleArticles = Object.entries(articles).filter(([articleKey, item]) => {
    if (!search.trim()) return true;
    const query = search.trim().toLowerCase();
    return articleKey.toLowerCase() === query || item.label.toLowerCase().includes(query) || item.text.toLowerCase().includes(query);
  });

  const lineCount = Math.max(1, Math.ceil(target.length / charsPerLine));

  return (
    <section className="page active">
      <header className="typing-bar">
        <div className="typing-left">
          <button className="ws-icon" type="button" onClick={() => navigate('/home')} aria-label={t('ui.common.back')}>←</button>
          <strong>{t('ui.common.typing')}</strong>
        </div>
        <div className="typing-stats">
          <span>{t('ui.common.correct')}: <b>{correct}</b></span>
          <span>{t('ui.common.time')}: <b>{formatClock(elapsed)}</b></span>
          <span>{t('ui.common.error')}: <b>{error}</b></span>
          <span>{t('ui.common.speed')}: <b className={metStandard ? 'pass' : ''}>{speed}</b> WPM</span>
          {standardMin ? <span>{t('ui.student.typing.standard', standardMin, standardMax)}</span> : null}
          {deadline ? <span>{t('ui.student.typing.remaining', formatClock(remaining))}</span> : null}
          <span>{t('ui.common.total')}: <b>{value.length}</b></span>
        </div>
      </header>

      <div className="typing-body">
        <div className="typing-picker">
          <button
            className="article-toggle"
            type="button"
            disabled={Boolean(activeSession && settings?.mode === 'fixed') || started || done}
            onClick={() => setMenuOpen((open) => !open)}
          >
            <span>{article.label || 'A - Article'}</span>
            <span className="article-lines">≡</span>
          </button>
          {menuOpen ? (
            <div className="article-menu">
              <Input value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t('ui.common.searchPlaceholder')} autoFocus />
              <div className="article-list">
                {visibleArticles.map(([articleKey, item]) => (
                  <button type="button" key={articleKey} className={articleKey === key ? 'active' : ''} onClick={() => chooseArticle(articleKey)}>{item.label}</button>
                ))}
                {!visibleArticles.length ? <button type="button" disabled>{t('ui.common.noResults')}</button> : null}
              </div>
            </div>
          ) : null}
        </div>

        <div className="typing-text">
          {Array.from({ length: lineCount }, (_, lineIndex) => (
            <div className="typing-line" key={lineIndex}>
              {target.slice(lineIndex * charsPerLine, (lineIndex + 1) * charsPerLine).split('').map((char, offset) => {
                const index = lineIndex * charsPerLine + offset;
                let cls = 'pending';
                if (index < value.length) cls = value[index] === char ? 'ok' : 'bad';
                else if (index === value.length && !done) cls += ' cursor';
                return (
                  <span
                    key={index}
                    className={`${cls} hintable`}
                    onClick={() => showHint(char)}
                  >
                    {char}
                  </span>
                );
              })}
            </div>
          ))}
        </div>
        {hint ? <div className="typing-hint"><b>{hint.char}</b> {hint.pinyin}</div> : null}

        <Input
          className="typing-input"
          value={value}
          disabled={teacherLocked || done || timeUp}
          maxLength={target.length}
          onChange={(event) => onChange(event.target.value)}
          placeholder={t('ui.student.typing.placeholder')}
          autoComplete="off"
          spellCheck={false}
        />
        <div className="typing-status">{timeUp && !done ? t('ui.student.typing.timeUp') : status}</div>
        <div className="typing-controls">
          {submitFailed ? <Button type="primary" onClick={async () => { if (await sendResult(value)) markTask('typing'); }}>{t('ui.common.retry')}</Button> : null}
          <Button onClick={() => { reset(); }}>{t('ui.common.reset')}</Button>
        </div>
      </div>
    </section>
  );
}
