import { App as AntApp, Button, Empty, Input, InputNumber, Select, Tag } from 'antd';
import { useEffect, useState } from 'react';
import { apiMessage } from '../../../shared/errors';
import { formatTime } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

const TYPING_MODES: Record<string, string> = { fixed: 'Fixed article', free: 'Free choice', finger: 'Finger training' };

export default function TypingPage() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const articles = useTeacherStore((s) => s.typingArticles);
  const sessions = useTeacherStore((s) => s.typingSessions);
  const results = useTeacherStore((s) => s.typingResults);
  const activeTyping = useTeacherStore((s) => s.activeTyping);
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [language, setLanguage] = useState('en');
  const [articleId, setArticleId] = useState<number>();
  const [mode, setMode] = useState('fixed');
  const [duration, setDuration] = useState(10);
  const [note, setNote] = useState('');

  const active = sessions.find((item: any) => Number(item.id) === Number(activeTyping)) || null;
  const live = Boolean(active && !active.endedAt);

  async function load() {
    try {
      const [articleData, sessionData] = await Promise.all([API.typingArticles(), API.typingSessions()]);
      const list = Array.isArray(articleData.articles) ? articleData.articles : [];
      const sessionList = Array.isArray(sessionData.sessions) ? sessionData.sessions : [];
      const latest = sessionList[0] || null;
      useTeacherStore.setState({ typingArticles: list, typingSessions: sessionList, activeTyping: latest ? latest.id : 0 });
      if (latest) {
        const resultData = await API.typingResults(latest.id);
        useTeacherStore.setState({ typingResults: Array.isArray(resultData.results) ? resultData.results : [] });
      } else {
        useTeacherStore.setState({ typingResults: [] });
      }
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  useEffect(() => { load(); }, []);
  useLosRefresh((type) => { if (type.startsWith('typing.')) load(); });

  useEffect(() => {
    if (live) {
      const timer = window.setInterval(async () => {
        try {
          const data = await API.typingResults(activeTyping);
          useTeacherStore.setState({ typingResults: Array.isArray(data.results) ? data.results : [] });
        } catch (_) {}
      }, 2000);
      return () => window.clearInterval(timer);
    }
  }, [live, activeTyping]);

  async function addArticle() {
    if (!title.trim() || !body.trim()) {
      setNote('Enter a title and article text.');
      return;
    }
    try {
      await API.createTypingArticle({ title: title.trim(), body: body.trim(), language });
      setTitle('');
      setBody('');
      setNote('Article saved.');
      await load();
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  async function deleteArticle(id: number) {
    try {
      await API.deleteTypingArticle(id);
      await load();
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  async function start() {
    if (!articleId) {
      message.warning('Add an article first.');
      return;
    }
    try {
      const session = await API.startTyping({ articleId, mode, durationMinutes: duration || 10 });
      useTeacherStore.setState({ activeTyping: session.id });
      await load();
      message.success('Typing started.');
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function toggleLock() {
    if (!activeTyping) return;
    try {
      await API.allowTyping(activeTyping, !active?.allowed);
      await load();
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function stop() {
    if (!activeTyping) return;
    try {
      await API.stopTyping(activeTyping);
      useTeacherStore.setState({ activeTyping: 0 });
      await load();
      message.success('Typing stopped.');
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  function exportResults() {
    const cell = (value: unknown) => {
      const text = String(value ?? '');
      return /[",\n]/.test(text) ? '"' + text.replace(/"/g, '""') + '"' : text;
    };
    const rows = [['Student', 'WPM', 'Correct', 'Errors', 'Seconds']].concat(
      results.map((result: any) => [result.studentName, result.wpm, result.correct, result.errors, Math.round((result.elapsedMS || 0) / 1000)])
    );
    navigator.clipboard.writeText(rows.map((row) => row.map(cell).join(',')).join('\n'))
      .then(() => message.success('Results copied.'))
      .catch(() => message.error('Copy failed.'));
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left">
          <h1>Typing</h1>
          <Tag color={live ? 'green' : undefined}>{live ? 'Live' : 'Ready'}</Tag>
          <span className="muted">{active ? `${active.title} · ${active.durationMinutes} min` : ''}</span>
        </div>
        <div className="page-bar-actions"><Button onClick={load}>Reload</Button></div>
      </header>
      <div className="page-scroll typing-scroll">
        <section className="card">
          <div className="card-head"><h3>Articles</h3><span className="muted">{articles.length}</span></div>
          <div className="table-wrap">
            <table className="record-table manage-table">
              <thead><tr><th>Title</th><th>Language</th><th>Updated</th><th /></tr></thead>
              <tbody>
                {articles.map((article: any) => (
                  <tr key={article.id}>
                    <td><strong>{article.title}</strong></td>
                    <td>{article.language === 'zh' ? '中文' : 'English'}</td>
                    <td>{formatTime(article.updatedAt)}</td>
                    <td className="doc-actions">
                      <Button size="small" onClick={() => setArticleId(article.id)}>Use</Button>
                      <Button size="small" danger onClick={() => deleteArticle(article.id)}>Delete</Button>
                    </td>
                  </tr>
                ))}
                {!articles.length ? <tr><td colSpan={4} className="hint">No articles yet.</td></tr> : null}
              </tbody>
            </table>
          </div>
          <div className="inline-actions">
            <Input value={title} onChange={(event) => setTitle(event.target.value)} placeholder="Article title" style={{ maxWidth: 220 }} />
            <Select value={language} onChange={setLanguage} style={{ width: 120 }} options={[{ value: 'en', label: 'English' }, { value: 'zh', label: '中文' }]} />
            <Button onClick={addArticle}>Add article</Button>
          </div>
          <Input.TextArea rows={5} value={body} onChange={(event) => setBody(event.target.value)} placeholder="Article text" />
          <div className="settings-note">{note}</div>
        </section>

        <section className="card">
          <div className="card-head"><h3>Session</h3></div>
          <div className="settings-row">
            <div><strong>Article</strong><p>Choose what students type.</p></div>
            <div className="settings-control">
              <Select
                value={articleId}
                onChange={setArticleId}
                placeholder="Article"
                style={{ minWidth: 200 }}
                options={articles.map((article: any) => ({ value: article.id, label: article.title }))}
              />
              <Select value={mode} onChange={setMode} style={{ width: 150 }} options={Object.entries(TYPING_MODES).map(([value, label]) => ({ value, label }))} />
              <InputNumber min={1} max={60} value={duration} onChange={(value) => setDuration(Number(value) || 10)} />
              <Button type="primary" onClick={start}>Start typing</Button>
            </div>
          </div>
          <div className="settings-row">
            <div>
              <strong>Current session</strong>
              <p>{!active ? 'No active session.' : active.endedAt ? `Ended · ${active.title}` : `${active.title} · ${TYPING_MODES[active.mode] || active.mode} · ${active.allowed ? 'Allowed' : 'Locked'}`}</p>
            </div>
            <div className="settings-control">
              <Button disabled={!live} onClick={toggleLock}>{active && !active.allowed ? 'Allow' : 'Lock'}</Button>
              <Button disabled={!live} onClick={stop}>Stop</Button>
            </div>
          </div>
        </section>

        <section className="card">
          <div className="card-head"><h3>Results</h3><Button onClick={exportResults}>Export</Button></div>
          <div className="table-wrap">
            <table className="record-table typing-table">
              <thead><tr><th className="rank">#</th><th>Student</th><th className="num">WPM</th><th className="num">Correct</th><th className="num">Errors</th><th className="num">Time</th></tr></thead>
              <tbody>
                {results.map((result: any, index: number) => (
                  <tr key={index}>
                    <td className="rank">{index + 1}</td>
                    <td className="student">{result.studentName}</td>
                    <td className="num">{result.wpm}</td>
                    <td className="num">{result.correct}</td>
                    <td className="num">{result.errors}</td>
                    <td className="num">{Math.round((result.elapsedMS || 0) / 1000)}s</td>
                  </tr>
                ))}
                {!results.length ? <tr><td colSpan={6} className="hint">No results yet.</td></tr> : null}
              </tbody>
            </table>
          </div>
        </section>
        {!articles.length && !sessions.length ? <Empty /> : null}
      </div>
    </section>
  );
}
