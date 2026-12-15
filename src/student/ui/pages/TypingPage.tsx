import { Button, Input } from 'antd';
import { pinyin } from 'pinyin-pro';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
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

function normalizeTyping(text: string) {
  return text.replace(/\r\n/g, ' ').replace(/\n/g, ' ');
}

function splitLines(text: string, size: number) {
  if (!text) return { lines: [''], breaks: [false] };
  const lines: string[] = [];
  const breaks: boolean[] = [];
  let start = 0;
  while (start < text.length) {
    let end = Math.min(text.length, start + size);
    if (end < text.length) {
      const space = text.lastIndexOf(' ', end - 1);
      if (space > start) {
        lines.push(text.slice(start, space));
        breaks.push(true);
        start = space + 1;
        continue;
      }
    }
    lines.push(text.slice(start, end));
    breaks.push(false);
    start = end;
  }
  return { lines, breaks };
}

function joinLines(values: string[], lines: string[], breaks: boolean[]) {
  let out = '';
  for (let index = 0; index < lines.length; index++) {
    const value = values[index] ?? '';
    out += value;
    if (breaks[index] && value === lines[index]) out += ' ';
  }
  return out;
}

export default function TypingPage() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const markTask = useStudentStore((s) => s.markTask);
  const pushEvent = useStudentStore((s) => s.pushEvent);
  const [articles, setArticles] = useState<Record<string, Article>>({});
  const [key, setKey] = useState('none');
  const [lineValues, setLineValues] = useState<string[]>([]);
  const [currentLine, setCurrentLine] = useState(0);
  const [started, setStarted] = useState(false);
  const [paused, setPaused] = useState(false);
  const [done, setDone] = useState(false);
  const [finalWpm, setFinalWpm] = useState<number | null>(null);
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
  const [freeText, setFreeText] = useState('');
  const [hint, setHint] = useState<{ char: string; pinyin: string } | null>(null);
  const startedRef = useRef(false);
  const startRef = useRef(0);
  const accumulatedRef = useRef(0);
  const activeSessionRef = useRef(0);
  const doneRef = useRef(false);
  const lastFreeSentRef = useRef('');
  const inputRefs = useRef<(HTMLInputElement | null)[]>([]);

  const article = articles[key] || { id: 0, label: '', text: '', language: 'en' };
  const isFree = settings?.mode === 'free';
  const target = useMemo(() => isFree ? '' : normalizeTyping(article.text), [article.text, isFree]);
  const charsPerLine = Math.max(10, Number(settings?.charsPerLine) || 80);
  const { lines, breaks } = useMemo(() => splitLines(target, charsPerLine), [target, charsPerLine]);
  const typed = isFree ? freeText : joinLines(lineValues, lines, breaks);
  const remaining = deadline ? Math.max(0, deadline - now) : 0;
  const timeUp = Boolean(deadline) && remaining <= 0 && !done;

  let correct = 0;
  let error = 0;
  if (!target) {
    correct = typed.length;
  } else {
    for (let index = 0; index < typed.length; index++) {
      if (index < target.length && typed[index] === target[index]) correct++;
      else error++;
    }
  }
  const minutes = elapsed / 1000 / 60;
  const chineseTyped = /[\u3400-\u9fff]/.test(typed);
  const speedUnits = isFree && chineseTyped ? correct : correct / 5;
  const liveSpeed = minutes > 0 ? Math.round(speedUnits / minutes) : 0;
  const speed = done && finalWpm !== null ? finalWpm : liveSpeed;
  const language = isFree ? (chineseTyped ? 'zh' : 'en') : article.language;
  const standardMin = Number(language === 'zh' ? settings?.zhMin : settings?.enMin) || 0;
  const standardMax = Number(language === 'zh' ? settings?.zhMax : settings?.enMax) || 0;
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
    doneRef.current = false;
    setElapsed(0);
    setLineValues([]);
    setCurrentLine(0);
    setStarted(false);
    setPaused(false);
    setDone(false);
    setFinalWpm(null);
    setSubmitFailed(false);
    setStatus('');
    setHint(null);
    setFreeText('');
    lastFreeSentRef.current = '';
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
        if (data.result && session.mode !== 'free') {
          doneRef.current = true;
          setDone(true);
          setFinalWpm(Math.round(Number(data.result.wpm) || 0));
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
    setLineValues(Array.from({ length: lines.length }, () => ''));
    setCurrentLine(0);
  }, [lines]);

  useEffect(() => {
    if (done || paused || teacherLocked || timeUp) return;
    inputRefs.current[currentLine]?.focus();
  }, [currentLine, done, paused, teacherLocked, timeUp, lines.length]);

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
    if (timeUp && !done && activeSession && typed.length > 0) complete(typed);
    if (timeUp && !done && typed.length === 0) setStatus(t('ui.student.typing.timeUp'));
  }, [timeUp]);

  useEffect(() => {
    if (!isFree || !activeSession || !started || done || paused || teacherLocked || timeUp) return;
    if (!freeText || freeText === lastFreeSentRef.current) return;
    const timer = window.setTimeout(() => {
      lastFreeSentRef.current = freeText;
      sendResult(freeText, true);
    }, 900);
    return () => window.clearTimeout(timer);
  }, [freeText, isFree, activeSession, started, done, paused, teacherLocked, timeUp]);

  async function sendResult(nextValue: string, quiet = false): Promise<boolean> {
    if (!activeSession) return false;
    if (!quiet) setSubmitFailed(false);
    try {
      const result = await API.typingResult({ sessionId: activeSession, articleId: isFree ? 0 : article.id || 0, text: nextValue });
      if (!quiet) {
        const extra = result.passed
          ? ` · ${t('ui.student.typing.passed')}`
          : ` · ${t('ui.student.typing.notPassed')}`;
        setFinalWpm(Math.round(Number(result.wpm) || 0));
        setStatus(`${t('ui.common.submitted')} · ${result.wpm} WPM${extra}`);
      }
      return true;
    } catch (err) {
      if (!quiet) {
        setSubmitFailed(true);
        setStatus(apiMessage(err, t, API.base()));
      }
      return false;
    }
  }

  async function complete(nextValue: string) {
    if (doneRef.current) return;
    doneRef.current = true;
    pause();
    setDone(true);
    setStatus(t('ui.common.completed'));
    // Keep the final time on screen so the student can see how long the run
    // took. The next attempt starts from 0 because reset() clears both refs.
    setElapsed(accumulatedRef.current);
    if (await sendResult(nextValue)) {
      markTask('typing');
      pushEvent('typing', t('ui.student.home.typingDone'));
    }
  }

  // The clock only runs after real input. Empty changes (deleting back to an
  // empty line, focus changes, ...) must not start the timer.
  function ensureStarted(next: string) {
    if (paused || startedRef.current || !next) return;
    startedRef.current = true;
    startRef.current = Date.now();
    setStarted(true);
  }

  function onLineChange(index: number, next: string) {
    if (done || timeUp || teacherLocked || paused || index !== currentLine) return;
    ensureStarted(next);
    const values = lineValues.slice();
    while (values.length < lines.length) values.push('');
    values[index] = next;
    setLineValues(values);
    const line = lines[index] || '';
    if ((next === line || (line.length > 0 && next.length >= line.length)) && index + 1 < lines.length) {
      setCurrentLine(index + 1);
    }
    const full = joinLines(values, lines, breaks);
    if (full === target && target.length > 0) complete(full);
  }

  function onFreeChange(next: string) {
    if (done || timeUp || teacherLocked || paused) return;
    ensureStarted(next);
    setFreeText(next);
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

  function togglePause() {
    if (paused) {
      setPaused(false);
      setStatus('');
      return;
    }
    if (isFree && freeText) sendResult(freeText, true);
    pause();
    setPaused(true);
    setStatus(t('ui.student.typing.paused'));
  }

  const visibleArticles = Object.entries(articles).filter(([articleKey, item]) => {
    if (!search.trim()) return true;
    const query = search.trim().toLowerCase();
    return articleKey.toLowerCase() === query || item.label.toLowerCase().includes(query) || item.text.toLowerCase().includes(query);
  });
  const articleFixed = Boolean(activeSession && settings?.mode === 'fixed');
  const articleDisabled = articleFixed || typed.length > 0 || elapsed > 0 || done;

  return (
    <section className="page active typing-page">
      <header className="typing-head">
        <div className="typing-title">
          <h1>{t('ui.common.typing')}</h1>
        </div>
        <div className="typing-stats">
          <span>{t('ui.common.speed')}: <b className={metStandard ? 'pass' : ''}>{speed}</b></span>
          <span>{t('ui.common.total')}: <b>{isFree ? typed.length : target.length}</b></span>
          <span>{t('ui.common.correct')}: <b>{correct}</b></span>
          <span>{t('ui.common.error')}: <b>{error}</b></span>
          <span>{t('ui.common.time')}: <b>{formatClock(elapsed)}</b></span>
          {isFree ? null : <span>{t('ui.student.typing.lines', lines.length)}</span>}
          {deadline ? <span>{t('ui.student.typing.remaining', formatClock(remaining))}</span> : null}
          {standardMin ? <span>{t('ui.student.typing.standard', standardMin, standardMax)}</span> : null}
        </div>
      </header>

      <div className="typing-toolbar">
        {isFree ? (
          <span className="typing-picker">{t('ui.student.typing.freeTitle')}</span>
        ) : (
          <div className="typing-picker">
            <span>{t('ui.student.typing.article')}</span>
            <button
              type="button"
              className="typing-article-toggle"
              disabled={articleDisabled}
              onClick={() => setMenuOpen((open) => !open)}
            >
              {article.label || t('ui.common.typing')}
              <span aria-hidden="true">▾</span>
            </button>
            {menuOpen ? (
              <div className="typing-article-menu">
                <Input value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t('ui.common.searchPlaceholder')} autoFocus />
                <div className="typing-article-list">
                  {visibleArticles.map(([articleKey, item]) => (
                    <button
                      type="button"
                      key={articleKey}
                      className={articleKey === key ? 'active' : ''}
                      onClick={() => chooseArticle(articleKey)}
                    >
                      {item.label}
                    </button>
                  ))}
                </div>
              </div>
            ) : null}
          </div>
        )}
        <div className="typing-actions">
          <button type="button" onClick={togglePause} disabled={done || teacherLocked || timeUp}>
            {paused ? t('ui.common.continue') : t('ui.common.stop')}
          </button>
          <button type="button" onClick={reset}>{t('ui.common.reset')}</button>
          <button type="button" onClick={() => { if (isFree && freeText) sendResult(freeText, true); pause(); navigate('/home'); }}>{t('ui.common.close')}</button>
        </div>
      </div>

      {status ? <div className="typing-status">{status}</div> : null}
      {!started && !done && !paused && !teacherLocked && !timeUp
        ? <div className="typing-status">{t('ui.student.typing.startHint')}</div>
        : null}
      {submitFailed ? (
        <div className="typing-status">
          <Button type="primary" onClick={async () => {
            if (await sendResult(typed)) {
              markTask('typing');
              pushEvent('typing', t('ui.student.home.typingDone'));
            }
          }}>{t('ui.common.retry')}</Button>
        </div>
      ) : null}

      <div className="typing-lines">
        {isFree ? (
          <div className="typing-free">
            <Input.TextArea
              className="typing-free-input"
              value={freeText}
              onChange={(event) => onFreeChange(event.target.value)}
              disabled={done || paused || timeUp || teacherLocked}
              placeholder={t('ui.student.typing.freePlaceholder')}
              autoSize={{ minRows: 8, maxRows: 18 }}
              autoFocus
              autoComplete="off"
              spellCheck={false}
            />
          </div>
        ) : lines.map((line, index) => {
          const input = lineValues[index] ?? '';
          const isCurrent = index === currentLine && !done && !paused && !timeUp && !teacherLocked;
          return (
            <div className={`typing-line-block${isCurrent ? ' current' : ''}`} key={index}>
              <div className="typing-line-text">
                {Array.from(line).map((char, charIndex) => {
                  let state = 'pending';
                  if (charIndex < input.length) state = input[charIndex] === char ? 'ok' : 'bad';
                  else if (isCurrent && charIndex === input.length) state = 'cursor';
                  return (
                    <span key={charIndex} className={`${state} hintable`} onClick={() => showHint(char)}>
                      {char === ' ' ? '\u00a0' : char}
                    </span>
                  );
                })}
              </div>
              <input
                ref={(element) => { inputRefs.current[index] = element; }}
                className="typing-line-input"
                value={input}
                disabled={!isCurrent}
                onChange={(event) => onLineChange(index, event.target.value)}
                placeholder={isCurrent ? t('ui.student.typing.placeholder') : ''}
                autoComplete="off"
                spellCheck={false}
                maxLength={line.length}
                aria-label={`${t('ui.common.typing')} ${index + 1}`}
              />
            </div>
          );
        })}
      </div>

      {hint ? <div className="typing-hint"><b>{hint.char}</b> {hint.pinyin}</div> : null}
    </section>
  );
}
