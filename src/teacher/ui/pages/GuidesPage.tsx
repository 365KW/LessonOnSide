import { App as AntApp, Button, Empty, Input, Select, Tag } from 'antd';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { loadDraft, saveDraft } from '../../../shared/draft';
import { apiMessage } from '../../../shared/errors';
import { formatTime, pad, prettyJSON } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

type GuideDraft = { id: number; title: string; status: string; blocks: string } | null;

const STATUS_LABEL: Record<string, string> = { draft: 'Draft', archived: 'Archived' };
const DRAFT_KEY = 'los-guide-editor-draft-v1';

export default function GuidesPage() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const guides = useTeacherStore((s) => s.guides);
  const classId = useTeacherStore((s) => s.classId);
  const classes = useTeacherStore((s) => s.classes);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('all');
  const [draft, setDraftState] = useState<GuideDraft>(() => {
    const saved = loadDraft<GuideDraft>(DRAFT_KEY);
    return saved && saved.status === 'draft' ? saved : null;
  });
  const setDraft = (value: GuideDraft) => {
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
      const data = await API.listGuides();
      useTeacherStore.setState({ guides: Array.isArray(data.guides) ? data.guides : [] });
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  useEffect(() => { load(); }, []);
  useLosRefresh(useCallback((type: string) => {
    if (type !== 'guide.submitted' || !draft || draft.status === 'draft') return;
    API.guideResults(draft.id)
      .then((data: any) => setResults(Array.isArray(data.results) ? data.results : []))
      .catch(() => {});
  }, [draft]));

  const rows = useMemo(() => guides
    .filter((guide: any) => filter === 'all' || guide.status === filter)
    .filter((guide: any) => !query.trim() || String(guide.title || '').toLowerCase().includes(query.trim().toLowerCase())), [guides, filter, query]);

  async function openEditor(id: number) {
    try {
      const guide = await API.getGuide(id);
      setDraft({ id: guide.id, title: guide.title, status: guide.status, blocks: prettyJSON(guide.blocks) });
      setNote('');
      setPublishTarget('class');
      setPublishIds([]);
      setResults([]);
      if (guide.status !== 'draft') {
        const data = await API.guideResults(id);
        setResults(Array.isArray(data.results) ? data.results : []);
      }
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function createGuide() {
    setBusy(true);
    try {
      const guide = await API.createGuide({ title: 'Guide ' + (guides.length + 1), blocks: [{ kind: 'text', title: 'Intro', body: 'Hello world' }] });
      await load();
      await openEditor(guide.id);
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  async function persistDraft(): Promise<boolean> {
    if (!draft) return false;
    let blocks;
    try {
      blocks = JSON.parse(draft.blocks || '[]');
    } catch (_) {
      setNote('Blocks must be valid JSON.');
      return false;
    }
    try {
      await API.updateGuide(draft.id, { title: draft.title.trim(), blocks });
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
      await API.publishGuide(draft.id, ids);
      setDraft(null);
      await load();
      message.success('Guide published. Moved to archive.');
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: number) {
    if (!window.confirm('Delete this guide? Copies already sent to students stay.')) return;
    try {
      await API.deleteGuide(id);
      if (draft && draft.id === id) setDraft(null);
      await load();
      message.success('Guide deleted.');
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function clone(id: number) {
    try {
      const copy = await API.cloneGuide(id);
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
          <Button type="link" onClick={() => setDraft(null)}>← All guides</Button>
          <div className="guide-editor-meta">
            <Tag color={draft.status === 'archived' ? 'green' : undefined}>{STATUS_LABEL[draft.status] || 'Draft'}</Tag>
            {draft.status !== 'draft' ? <Button onClick={() => clone(draft.id)}>Clone as draft</Button> : null}
          </div>
        </header>
        <div className="editor-scroll">
          <article className="editor-paper">
            <h2>{draft.title || 'Guide'}</h2>
            <div className="form-field"><label>Title</label><Input disabled={readonly} value={draft.title} onChange={(event) => setDraft({ ...draft, title: event.target.value })} /></div>
            <div className="form-field"><label>Blocks (JSON array)</label><Input.TextArea disabled={readonly} rows={14} value={draft.blocks} onChange={(event) => setDraft({ ...draft, blocks: event.target.value })} /></div>
            {readonly ? (
              <div className="form-field">
                <label>Results</label>
                <div className="table-wrap">
                  <table className="record-table manage-table">
                    <thead><tr><th>Student</th><th className="rank">Seat</th><th>Progress</th><th>Submitted</th></tr></thead>
                    <tbody>
                      {results.map((row: any) => (
                        <tr key={`${row.assignmentId}-${row.studentId}`}>
                          <td>{row.studentName}</td>
                          <td className="rank">{pad(row.seat)}</td>
                          <td>{row.completed ? 'Completed' : `${row.blockIndex} / ${row.blockCount}`}</td>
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
              <Select
                value={publishTarget}
                onChange={setPublishTarget}
                options={[{ value: 'class', label: 'Whole class' }, { value: 'students', label: 'Selected students' }]}
              />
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
        <div className="page-bar-left"><h1>Guides</h1><span className="muted">Content library</span></div>
        <div className="page-bar-actions"><Button type="primary" loading={busy} onClick={createGuide}>New guide</Button></div>
      </header>
      <div className="page-scroll">
        <div className="doc-toolbar">
          <Input.Search allowClear value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search guides" style={{ maxWidth: 300 }} />
          <div className="filters">
            {['all', 'draft', 'archived'].map((value) => (
              <Button key={value} type={filter === value ? 'primary' : 'default'} onClick={() => setFilter(value)}>
                {value === 'all' ? 'All' : value === 'draft' ? 'Draft' : 'Archive'}
              </Button>
            ))}
          </div>
        </div>
        <p className="doc-note">Publishing requires an active lesson. A published guide moves to the archive; student copies are snapshots and stay readable after the original is edited or deleted.</p>
        <div className="doc-list">
          <div className="doc-head"><span /><span>Guide</span><span>Status</span><span>Edited</span><span>Actions</span></div>
          {rows.map((guide: any) => (
            <div className="doc-row" key={guide.id}>
              <span className="doc-icon">GUIDE</span>
              <div className="doc-main">
                <strong>{guide.title}</strong>
                <span>{guide.blockCount} block{guide.blockCount === 1 ? '' : 's'} · v{guide.version}</span>
              </div>
              <Tag color={guide.status === 'archived' ? 'green' : undefined}>{STATUS_LABEL[guide.status] || 'Draft'}</Tag>
              <span className="doc-updated">{formatTime(guide.updatedAt)}</span>
              <div className="doc-actions">
                <Button size="small" onClick={() => openEditor(guide.id)}>Open</Button>
                {guide.status !== 'draft' ? <Button size="small" onClick={() => clone(guide.id)}>Clone</Button> : null}
                <Button size="small" danger onClick={() => remove(guide.id)}>Delete</Button>
              </div>
            </div>
          ))}
          {!rows.length ? <Empty description="No guides in this view." /> : null}
        </div>
      </div>
    </section>
  );
}
