import { App as AntApp, Button, Empty, InputNumber, Select, Tabs, Tag } from 'antd';
import { useEffect, useRef, useState } from 'react';
import { apiMessage } from '../../../shared/errors';
import { formatTime, downloadBlob } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import type { TypingResultRow, TypingSessionConfig, TypingSessionInfo } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

const TYPING_MODES: Record<string, string> = { fixed: 'ui.teacher.typing.fixedArticle', free: 'ui.teacher.typing.freeTyping', finger: 'ui.teacher.typing.fingerTraining', article: 'ui.teacher.typing.freeArticle' };
const RESULTS_REFRESH_MS = 5000;

export default function TypingPage() {
  const { t } = useI18n();
  const { message, modal } = AntApp.useApp();
  const articles = useTeacherStore((s) => s.typingArticles);
  const sessions = useTeacherStore((s) => s.typingSessions);
  const activeTyping = useTeacherStore((s) => s.activeTyping);
  const classes = useTeacherStore((s) => s.classes);
  const classId = useTeacherStore((s) => s.classId);
  const fileRef = useRef<HTMLInputElement>(null);
  const configLoaded = useRef(false);
  const [articleId, setArticleId] = useState<number>();
  const [mode, setMode] = useState('fixed');
  const [duration, setDuration] = useState(10);
  const [enMin, setEnMin] = useState(80);
  const [enMax, setEnMax] = useState(120);
  const [zhMin, setZhMin] = useState(10);
  const [zhMax, setZhMax] = useState(20);
  const [charsPerLine, setCharsPerLine] = useState(80);
  const [note, setNote] = useState('');
  const [tab, setTab] = useState('articles');
  const [recordClass, setRecordClass] = useState(0);
  const [recordSessions, setRecordSessions] = useState<TypingSessionInfo[]>([]);
  const [recordSessionId, setRecordSessionId] = useState(0);
  const [records, setRecords] = useState<TypingResultRow[]>([]);

  const active = sessions.find((item) => Number(item.id) === Number(activeTyping)) || null;
  const live = Boolean(active && !active.endedAt);

  function applyConfig(config: Partial<TypingSessionConfig> | null) {
    if (!config) return;
    if (Number(config.articleId)) setArticleId(Number(config.articleId));
    if (config.mode) setMode(config.mode);
    if (Number(config.durationMinutes)) setDuration(Number(config.durationMinutes));
    if (Number(config.enMin)) setEnMin(Number(config.enMin));
    if (Number(config.enMax)) setEnMax(Number(config.enMax));
    if (Number(config.zhMin)) setZhMin(Number(config.zhMin));
    if (Number(config.zhMax)) setZhMax(Number(config.zhMax));
    if (Number(config.charsPerLine)) setCharsPerLine(Number(config.charsPerLine));
  }

  async function load() {
    try {
      const [articleData, sessionData, configData] = await Promise.all([API.typingArticles(), API.typingSessions(), API.typingConfig()]);
      const list = Array.isArray(articleData.articles) ? articleData.articles : [];
      const sessionList = Array.isArray(sessionData.sessions) ? sessionData.sessions : [];
      const latest = sessionList[0] || null;
      useTeacherStore.setState({ typingArticles: list, typingSessions: sessionList, activeTyping: latest ? latest.id : 0 });
      if (!configLoaded.current) {
        configLoaded.current = true;
        if (configData && (configData.articleId || configData.mode || configData.durationMinutes)) {
          applyConfig(configData);
        } else if (latest) {
          applyConfig(latest);
        }
      }
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function saveConfig() {
    try {
      await API.saveTypingConfig({
        articleId: mode === 'free' || mode === 'article' ? 0 : (articleId || 0), mode, durationMinutes: duration || 10,
        enMin, enMax, zhMin, zhMax, charsPerLine
      });
      message.success(t('ui.teacher.typing.configSaved'));
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function loadRecords(classValue: number, sessionValue?: number) {
    try {
      const data = await API.typingSessions(classValue);
      const list = Array.isArray(data.sessions) ? data.sessions : [];
      setRecordSessions(list);
      const chosen = sessionValue && list.some((item) => Number(item.id) === Number(sessionValue)) ? sessionValue : (list[0]?.id || 0);
      setRecordSessionId(chosen);
      if (!chosen) {
        setRecords([]);
        return;
      }
      const resultData = await API.typingResults(chosen);
      setRecords(Array.isArray(resultData.results) ? resultData.results : []);
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  useEffect(() => { load(); }, []);
  useEffect(() => {
    if (!recordClass && classId) setRecordClass(classId);
  }, [classId, recordClass]);
  useEffect(() => {
    if (tab !== 'records' || !recordClass) return;
    loadRecords(recordClass);
  }, [tab, recordClass]);
  useLosRefresh((type) => {
    if (!type.startsWith('typing.')) return;
    load();
    if (tab === 'records' && recordClass) loadRecords(recordClass, recordSessionId);
  });

  useEffect(() => {
    if (tab !== 'records' || !live || Number(recordSessionId) !== Number(activeTyping)) return;
    const timer = window.setInterval(async () => {
      try {
        const data = await API.typingResults(recordSessionId);
        setRecords(Array.isArray(data.results) ? data.results : []);
      } catch (_) {}
    }, RESULTS_REFRESH_MS);
    return () => window.clearInterval(timer);
  }, [tab, live, recordSessionId, activeTyping]);

  async function importArticle(file: File) {
    try {
      const text = await file.text();
      if (!text.trim()) {
        setNote(t('ui.teacher.typing.importEmpty'));
        return;
      }
      const title = file.name.replace(/\.txt$/i, '');
      const language = /[\u3400-\u9fff]/.test(text) ? 'zh' : 'en';
      await API.createTypingArticle({ title, body: text, language });
      setNote(t('ui.teacher.typing.articleImported', title));
      await load();
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  function deleteArticle(id: number) {
    modal.confirm({
      title: t('ui.teacher.typing.deleteConfirm'),
      content: t('ui.teacher.typing.deleteHint'),
      okText: t('ui.common.delete'),
      okButtonProps: { danger: true },
      cancelText: t('ui.common.cancel'),
      onOk: async () => {
        try {
          await API.deleteTypingArticle(id);
          await load();
          setNote(t('ui.teacher.typing.deleted'));
        } catch (err) {
          setNote(apiMessage(err, t, API.base()));
        }
      }
    });
  }

  async function start() {
    if (mode !== 'free' && mode !== 'article' && !articleId) {
      message.warning(t('ui.teacher.typing.addFirst'));
      return;
    }
    try {
      const config = {
        articleId: mode === 'free' || mode === 'article' ? 0 : (articleId || 0), mode, durationMinutes: duration || 10,
        enMin, enMax, zhMin, zhMax, charsPerLine
      };
      await API.saveTypingConfig(config);
      const session = await API.startTyping(config);
      useTeacherStore.setState({ activeTyping: session.id });
      await load();
      message.success(t('ui.teacher.typing.started'));
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function toggleLock() {
    if (!activeTyping) return;
    try {
      await API.allowTyping(activeTyping, !active?.allowed);
      await load();
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function stop() {
    if (!activeTyping) return;
    try {
      await API.stopTyping(activeTyping);
      useTeacherStore.setState({ activeTyping: 0 });
      await load();
      message.success(t('ui.teacher.typing.stopped'));
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  function exportResults() {
    const cell = (value: unknown) => {
      const text = String(value ?? '');
      return /[",\n]/.test(text) ? '"' + text.replace(/"/g, '""') + '"' : text;
    };
    const rows: (string | number)[][] = [
      [t('ui.common.student'), t('ui.common.status'), 'WPM', t('ui.common.correct'), t('ui.common.error'), t('ui.common.time')],
      ...records.map((result) => result.submitted
        ? [result.studentName, t('ui.common.submitted'), result.wpm, result.correct, result.errors, Math.round((result.elapsedMs || 0) / 1000)]
        : [result.studentName, t('ui.teacher.typing.notSubmitted'), '', '', '', ''])
    ];
    const csv = rows.map((row) => row.map(cell).join(',')).join('\r\n');
    downloadBlob(new Blob(['\ufeff' + csv], { type: 'text/csv;charset=utf-8' }), 'typing-records.csv');
    message.success(t('ui.teacher.typing.resultsExported'));
  }

  const articlesTab = (
    <section className="card">
      <div className="card-head"><h2>{t('ui.teacher.typing.articles')}</h2><span className="muted">{articles.length}</span></div>
      <div className="table-wrap">
        <table className="record-table manage-table">
          <thead><tr><th>{t('ui.common.title')}</th><th>{t('ui.teacher.typing.language')}</th><th>{t('ui.common.updated')}</th><th /></tr></thead>
          <tbody>
            {articles.map((article) => (
              <tr key={article.id}>
                <td><strong>{article.title}</strong></td>
                <td>{article.language === 'zh' ? '中文' : 'English'}</td>
                <td>{formatTime(article.updatedAt)}</td>
                <td className="doc-actions">
                  <Button size="small" onClick={() => setArticleId(article.id)}>{t('ui.teacher.typing.use')}</Button>
                  <Button size="small" danger onClick={() => deleteArticle(article.id)}>{t('ui.common.delete')}</Button>
                </td>
              </tr>
            ))}
            {!articles.length ? <tr><td colSpan={4} className="hint">{t('ui.teacher.typing.noArticles')}</td></tr> : null}
          </tbody>
        </table>
      </div>
      <div className="inline-actions">
        <input
          ref={fileRef}
          type="file"
          accept=".txt,text/plain"
          hidden
          onChange={(event) => {
            const file = event.target.files && event.target.files[0];
            if (file) importArticle(file);
            event.target.value = '';
          }}
        />
        <Button onClick={() => fileRef.current?.click()}>{t('ui.teacher.typing.importArticle')}</Button>
        <span className="hint">{t('ui.teacher.typing.importHint')}</span>
      </div>
      <div className="settings-note">{note}</div>
    </section>
  );

  const sessionTab = (
    <section className="card">
      <div className="card-head"><h2>{t('ui.teacher.typing.session')}</h2></div>
      <div className="typing-session-config">
        <div className="typing-config-grid">
          {mode !== 'free' && mode !== 'article' ? (
            <label className="form-field">
              <span>{t('ui.common.article')}</span>
              <Select
                value={articleId}
                onChange={setArticleId}
                placeholder={t('ui.common.article')}
                options={articles.map((article) => ({ value: article.id, label: article.title }))}
              />
            </label>
          ) : null}
          <label className="form-field">
            <span>{t('ui.teacher.typing.mode')}</span>
            <Select value={mode} onChange={setMode} options={Object.entries(TYPING_MODES).map(([value, label]) => ({ value, label: t(label) }))} />
          </label>
          <label className="form-field">
            <span>{t('ui.teacher.typing.duration')}</span>
            <InputNumber min={1} max={60} value={duration} onChange={(value) => setDuration(Number(value) || 10)} />
          </label>
          <label className="form-field">
            <span>{t('ui.teacher.typing.enStandard')}</span>
            <span className="inline-number">
              <InputNumber min={1} max={999} value={enMin} onChange={(value) => setEnMin(Number(value) || 1)} />
              <span>–</span>
              <InputNumber min={1} max={999} value={enMax} onChange={(value) => setEnMax(Number(value) || 1)} />
            </span>
          </label>
          <label className="form-field">
            <span>{t('ui.teacher.typing.zhStandard')}</span>
            <span className="inline-number">
              <InputNumber min={1} max={999} value={zhMin} onChange={(value) => setZhMin(Number(value) || 1)} />
              <span>–</span>
              <InputNumber min={1} max={999} value={zhMax} onChange={(value) => setZhMax(Number(value) || 1)} />
            </span>
          </label>
          <label className="form-field">
            <span>{t('ui.teacher.typing.charsPerLine')}</span>
            <InputNumber min={10} max={200} value={charsPerLine} onChange={(value) => setCharsPerLine(Number(value) || 80)} />
          </label>
        </div>
        <Button onClick={saveConfig}>{t('ui.teacher.typing.saveConfig')}</Button>
      </div>
      <div className="settings-row">
        <div>
          <strong>{t('ui.teacher.typing.currentSession')}</strong>
          <p>{!active
            ? t('ui.teacher.typing.noSession')
            : active.endedAt
              ? `${t('ui.common.ended')} · ${active.mode === 'free' ? t('ui.teacher.typing.freeTyping') : active.title}`
              : `${active.mode === 'free' ? t('ui.teacher.typing.freeTyping') : active.title} · ${t(TYPING_MODES[active.mode] || active.mode)} · ${t(active.allowed ? 'ui.teacher.typing.allowed' : 'ui.teacher.typing.lockedSession')}`}</p>
        </div>
        <div className="settings-control">
          <Button type="primary" onClick={start}>{t('ui.teacher.typing.startTyping')}</Button>
          <Button disabled={!live} onClick={toggleLock}>{t(active && !active.allowed ? 'ui.teacher.typing.allow' : 'ui.teacher.typing.lock')}</Button>
          <Button disabled={!live} onClick={stop}>{t('ui.teacher.typing.stop')}</Button>
        </div>
      </div>
    </section>
  );

  const recordsTab = (
    <section className="card">
      <div className="card-head">
        <h2>{t('ui.teacher.typing.records')}</h2>
        <Button disabled={!records.length} onClick={exportResults}>{t('ui.teacher.typing.exportCsv')}</Button>
      </div>
      <div className="inline-actions">
        <label className="form-field">
          <span>{t('ui.common.class')}</span>
          <Select
            value={recordClass || null}
            onChange={setRecordClass}
            options={classes.filter((item) => item && item.id).map((item) => ({ value: item.id, label: item.name }))}
            style={{ minWidth: 200 }}
          />
        </label>
        <label className="form-field">
          <span>{t('ui.teacher.typing.session')}</span>
          <Select
            value={recordSessionId || null}
            onChange={(value) => loadRecords(recordClass, value)}
            options={recordSessions.map((item) => ({ value: item.id, label: `${item.title} · ${formatTime(item.createdAt)}` }))}
            placeholder={t('ui.teacher.typing.noSession')}
            style={{ minWidth: 280 }}
          />
        </label>
      </div>
      <p className="hint">{t('ui.teacher.typing.recordsHint')}</p>
      <div className="table-wrap">
        <table className="record-table typing-table">
          <thead><tr><th className="rank">#</th><th>{t('ui.common.student')}</th><th>{t('ui.common.status')}</th><th className="num">WPM</th><th className="num">{t('ui.common.correct')}</th><th className="num">{t('ui.common.error')}</th><th className="num">{t('ui.common.time')}</th></tr></thead>
          <tbody>
            {records.map((result, index) => (
              <tr key={result.studentId || index}>
                <td className="rank">{result.submitted ? index + 1 : '–'}</td>
                <td className="student">{result.studentName}</td>
                <td>{result.submitted ? t('ui.common.submitted') : t('ui.teacher.typing.notSubmitted')}</td>
                <td className="num">{result.submitted ? result.wpm : '–'}</td>
                <td className="num">{result.submitted ? result.correct : '–'}</td>
                <td className="num">{result.submitted ? result.errors : '–'}</td>
                <td className="num">{result.submitted ? `${Math.round((result.elapsedMs || 0) / 1000)}s` : '–'}</td>
              </tr>
            ))}
            {!records.length ? <tr><td colSpan={7} className="hint">{t('ui.teacher.typing.noResults')}</td></tr> : null}
          </tbody>
        </table>
      </div>
    </section>
  );

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left">
          <h1>{t('ui.common.typing')}</h1>
          <Tag {...(live ? { color: 'green' } : {})}>{t(live ? 'ui.common.live' : 'ui.common.ready')}</Tag>
        </div>
      </header>
      <div className="page-scroll typing-scroll">
        <Tabs
          activeKey={tab}
          onChange={setTab}
          items={[
            { key: 'articles', label: t('ui.teacher.typing.articles'), children: articlesTab },
            { key: 'session', label: t('ui.teacher.typing.session'), children: sessionTab },
            { key: 'records', label: t('ui.common.answers'), children: recordsTab }
          ]}
        />
        {!articles.length && !sessions.length ? <Empty /> : null}
      </div>
    </section>
  );
}
