import { App as AntApp, Button, Empty, Input, Select, Tag } from 'antd';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { loadDraft, saveDraft } from '../../../shared/draft';
import { apiMessage } from '../../../shared/errors';
import { formatTime, pad, prettyJSON } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

type QuizDraft = { id: number; title: string; status: string; modules: string } | null;

const STATUS_LABEL: Record<string, string> = { draft: 'Draft', archived: 'Archived' };
const DRAFT_KEY = 'los-quiz-editor-draft-v1';

export default function TestingPage() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const tests = useTeacherStore((s) => s.tests);
  const classId = useTeacherStore((s) => s.classId);
  const classes = useTeacherStore((s) => s.classes);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('all');
  const [draft, setDraftState] = useState<QuizDraft>(() => {
    const saved = loadDraft<QuizDraft>(DRAFT_KEY);
    return saved && saved.status === 'draft' ? saved : null;
  });
  const setDraft = (value: QuizDraft) => {
    setDraftState(value);
    saveDraft(DRAFT_KEY, value);
  };
  const [results, setResults] = useState<any[]>([]);
  const [note, setNote] = useState('');
  const [publishTarget, setPublishTarget] = useState('class');
  const [publishIds, setPublishIds] = useState<number[]>([]);
  const currentClass = classes.find((item: any) => Number(item.id) === Number(classId));
  const studentOptions = Object.entries(currentClass && currentClass.students ? currentClass.students : {})
    .map(([value, label]) => ({ value: Number(value), label: String(label) }));
  const [busy, setBusy] = useState(false);

  async function load() {
    try {
      const data = await API.listQuizzes();
      useTeacherStore.setState({ tests: Array.isArray(data.quizzes) ? data.quizzes : [] });
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  useEffect(() => { load(); }, []);
  useLosRefresh(useCallback((type: string) => {
    if (type !== 'quiz.submitted' || !draft || draft.status === 'draft') return;
    API.quizResults(draft.id)
      .then((data: any) => setResults(Array.isArray(data.results) ? data.results : []))
      .catch(() => {});
  }, [draft]));

  const rows = useMemo(() => tests
    .filter((test: any) => filter === 'all' || test.status === filter)
    .filter((test: any) => !query.trim() || String(test.title || '').toLowerCase().includes(query.trim().toLowerCase())), [tests, filter, query]);

  async function openEditor(id: number) {
    try {
      const quiz = await API.getQuiz(id);
      setDraft({ id: quiz.id, title: quiz.title, status: quiz.status, modules: prettyJSON(quiz.modules) });
      setNote('');
      setPublishTarget('class');
      setPublishIds([]);
      setResults([]);
      if (quiz.status !== 'draft') {
        const data = await API.quizResults(id);
        setResults(Array.isArray(data.results) ? data.results : []);
      }
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function createTest() {
    setBusy(true);
    try {
      const quiz = await API.createQuiz({ title: 'Testing ' + (tests.length + 1), modules: [{ kind: 'choice', title: 'Question 1', options: ['A', 'B'], correct: 0 }] });
      await load();
      await openEditor(quiz.id);
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  async function persistDraft(): Promise<boolean> {
    if (!draft) return false;
    let modules;
    try {
      modules = JSON.parse(draft.modules || '[]');
    } catch (_) {
      setNote('Questions must be valid JSON.');
      return false;
    }
    try {
      await API.updateQuiz(draft.id, { title: draft.title.trim(), modules });
      return true;
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
      return false;
    }
  }

  async function save() {
    if (!draft) return;
    setBusy(true);
    try {
      if (await persistDraft()) {
        setNote('Saved.');
        await load();
      }
    } finally {
      setBusy(false);
    }
  }

  async function publish() {
    if (!draft) return;
    const ids = publishTarget === 'students' ? publishIds : [];
    if (publishTarget === 'students' && !ids.length) {
      setNote('Choose at least one student.');
      return;
    }
    setBusy(true);
    try {
      if (draft.status === 'draft' && !(await persistDraft())) return;
      await API.publishQuiz(draft.id, ids);
      setDraft(null);
      await load();
      message.success('Testing published. Moved to archive.');
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: number) {
    if (!window.confirm('Delete this testing? Copies already sent to students stay.')) return;
    try {
      await API.deleteQuiz(id);
      if (draft && draft.id === id) setDraft(null);
      await load();
      message.success('Testing deleted.');
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function clone(id: number) {
    try {
      const copy = await API.cloneQuiz(id);
      await load();
      await openEditor(copy.id);
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  if (draft) {
    const readonly = draft.status !== 'draft';
    return (
      <section className="page active">
        <header className="guide-editor-bar">
          <Button type="link" onClick={() => setDraft(null)}>← All testing</Button>
          <div className="guide-editor-meta">
            <Tag color={draft.status === 'archived' ? 'green' : undefined}>{STATUS_LABEL[draft.status] || 'Draft'}</Tag>
            {draft.status !== 'draft' ? <Button onClick={() => clone(draft.id)}>Clone as draft</Button> : null}
          </div>
        </header>
        <div className="editor-scroll">
          <article className="editor-paper test-paper">
            <h2>{draft.title || 'Testing'}</h2>
            <div className="form-field"><label>Title</label><Input disabled={readonly} value={draft.title} onChange={(event) => setDraft({ ...draft, title: event.target.value })} /></div>
            <div className="form-field"><label>Questions (JSON array)</label><Input.TextArea disabled={readonly} rows={14} value={draft.modules} onChange={(event) => setDraft({ ...draft, modules: event.target.value })} /></div>
            {readonly ? (
              <div className="form-field">
                <label>Results</label>
                <div className="table-wrap">
                  <table className="record-table manage-table">
                    <thead><tr><th>Student</th><th className="rank">Seat</th><th className="num">Score</th><th>Submitted</th></tr></thead>
                    <tbody>
                      {results.map((row: any) => (
                        <tr key={`${row.assignmentId}-${row.studentId}`}>
                          <td>{row.studentName}</td>
                          <td className="rank">{pad(row.seat)}</td>
                          <td className="num">{row.score != null ? `${row.score}%` : '—'}</td>
                          <td>{row.submittedAt ? formatTime(row.submittedAt) : 'Not submitted'}</td>
                        </tr>
                      ))}
                      {!results.length ? <tr><td colSpan={4} className="hint">No assignments yet.</td></tr> : null}
                    </tbody>
                  </table>
                </div>
              </div>
            ) : null}
            <div className="form-field">
              <label>Publish target</label>
              <Select value={publishTarget} onChange={setPublishTarget} options={[{ value: 'class', label: 'Whole class' }, { value: 'students', label: 'Selected students' }]} />
            </div>
            <div className="form-field">
              <label>Students</label>
              <Select
                mode="multiple"
                disabled={publishTarget !== 'students'}
                value={publishIds}
                onChange={setPublishIds}
                options={studentOptions}
                placeholder={studentOptions.length ? 'Choose students' : 'No students in this class'}
              />
            </div>
            <div className="inline-actions">
              <Button type="primary" loading={busy} disabled={readonly} onClick={save}>Save</Button>
              <Button loading={busy} disabled={readonly} onClick={publish}>Publish</Button>
              <Button danger onClick={() => remove(draft.id)}>Delete</Button>
            </div>
            <div className="settings-note">{note}</div>
          </article>
        </div>
      </section>
    );
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left"><h1>Testing</h1><span className="muted">Content library</span></div>
        <div className="page-bar-actions"><Button type="primary" loading={busy} onClick={createTest}>New testing</Button></div>
      </header>
      <div className="page-scroll">
        <div className="doc-toolbar">
          <Input.Search allowClear value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search testing" style={{ maxWidth: 300 }} />
          <div className="filters">
            {['all', 'draft', 'archived'].map((value) => (
              <Button key={value} type={filter === value ? 'primary' : 'default'} onClick={() => setFilter(value)}>
                {value === 'all' ? 'All' : value === 'draft' ? 'Draft' : 'Archive'}
              </Button>
            ))}
          </div>
        </div>
        <p className="doc-note">Publishing requires an active lesson. Each student gets a snapshot of the test, and the original moves to the archive.</p>
        <div className="doc-list">
          <div className="doc-head"><span /><span>Testing</span><span>Status</span><span>Edited</span><span>Actions</span></div>
          {rows.map((test: any) => (
            <div className="doc-row" key={test.id}>
              <span className="doc-icon">TEST</span>
              <div className="doc-main">
                <strong>{test.title}</strong>
                <span>{test.moduleCount} question{test.moduleCount === 1 ? '' : 's'} · v{test.version}</span>
              </div>
              <Tag color={test.status === 'archived' ? 'green' : undefined}>{STATUS_LABEL[test.status] || 'Draft'}</Tag>
              <span className="doc-updated">{formatTime(test.updatedAt)}</span>
              <div className="doc-actions">
                <Button size="small" onClick={() => openEditor(test.id)}>Open</Button>
                {test.status !== 'draft' ? <Button size="small" onClick={() => clone(test.id)}>Clone</Button> : null}
                <Button size="small" danger onClick={() => remove(test.id)}>Delete</Button>
              </div>
            </div>
          ))}
          {!rows.length ? <Empty description="No testing in this view." /> : null}
        </div>
      </div>
    </section>
  );
}
