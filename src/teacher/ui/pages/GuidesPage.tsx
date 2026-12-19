import { App as AntApp, Button, Empty, Input, Modal, Radio, Segmented, Select, Tabs, Tag } from 'antd';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { loadDraft, saveDraft } from '../../../shared/draft';
import { apiMessage, errorMessage } from '../../../shared/errors';
import { formatTime, pad } from '../../../shared/format';
import { ArrowLeftIcon, BookIcon, CloseIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import type { GuideBlock, GuideResultRow } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

type StoredDraft = { id: number; title: string; status: string; blocks: GuideBlock[] | string; advanced?: boolean; json?: string };
type GuideDraft = { id: number; title: string; status: string; blocks: GuideBlock[]; advanced: boolean; json: string };

const STATUS_LABEL: Record<string, string> = { draft: 'ui.common.draft', archived: 'ui.common.published' };
const DRAFT_KEY = 'los-guide-editor-draft-v1';
const KINDS = ['text', 'html', 'fill', 'choice'];

function normalize(saved: StoredDraft | null, allowPublished = false): GuideDraft | null {
  if (!saved || (!allowPublished && saved.status !== 'draft')) return null;
  let blocks: GuideBlock[] = [];
  let advanced = Boolean(saved.advanced);
  let json = saved.json || '';
  if (Array.isArray(saved.blocks)) {
    blocks = saved.blocks;
  } else if (typeof saved.blocks === 'string') {
    json = saved.blocks;
    try {
      const parsed: unknown = JSON.parse(saved.blocks || '[]');
      if (Array.isArray(parsed)) blocks = parsed as GuideBlock[];
      else advanced = true;
    } catch (_) {
      advanced = true;
    }
  }
  if (!json) json = JSON.stringify(blocks, null, 2);
  return { id: saved.id, title: saved.title || '', status: saved.status, blocks, advanced, json };
}

export default function GuidesPage() {
  const { t } = useI18n();
  const { message, modal } = AntApp.useApp();
  const guides = useTeacherStore((s) => s.guides);
  const classId = useTeacherStore((s) => s.classId);
  const classes = useTeacherStore((s) => s.classes);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('all');
  const [draft, setDraftState] = useState<GuideDraft | null>(() => normalize(loadDraft<StoredDraft>(DRAFT_KEY)));
  const setDraft = (value: GuideDraft | null) => {
    setDraftState(value);
    saveDraft(DRAFT_KEY, value);
  };
  const [results, setResults] = useState<GuideResultRow[]>([]);
  const [note, setNote] = useState('');
  const [publishTarget, setPublishTarget] = useState('class');
  const [publishIds, setPublishIds] = useState<number[]>([]);
  const [publishOpen, setPublishOpen] = useState(false);
  const currentClass = classes.find((item) => Number(item.id) === Number(classId));
  const studentOptions = Object.entries(currentClass && currentClass.students ? currentClass.students : {})
    .map(([value, label]) => ({ value: Number(value), label: String(label) }));
  const [busy, setBusy] = useState(false);
  const [viewTab, setViewTab] = useState('content');
  const [resultClass, setResultClass] = useState(0);

  async function load() {
    try {
      const data = await API.listGuides();
      useTeacherStore.setState({ guides: Array.isArray(data.guides) ? data.guides : [] });
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  useEffect(() => { load(); }, []);
  useLosRefresh(useCallback((type: string) => {
    if (type !== 'guide.submitted' || !draft || draft.status === 'draft') return;
    API.guideResults(draft.id)
      .then((data) => setResults(Array.isArray(data.results) ? data.results : []))
      .catch(() => {});
  }, [draft]));

  const rows = useMemo(() => guides
    .filter((guide) => filter === 'all' || guide.status === filter)
    .filter((guide) => !query.trim() || String(guide.title || '').toLowerCase().includes(query.trim().toLowerCase())), [guides, filter, query]);

  const resultClasses = useMemo(() => {
    const map = new Map<number, string>();
    results.forEach((row) => {
      const id = Number(row.classId) || 0;
      if (id) map.set(id, row.className || String(id));
    });
    return Array.from(map, ([value, label]) => ({ value, label }));
  }, [results]);
  const activeResultClass = resultClasses.some((item) => item.value === resultClass) ? resultClass : (resultClasses[0]?.value || 0);
  const latestResults = useMemo(() => {
    const scoped = results.filter((row) => !activeResultClass || Number(row.classId) === activeResultClass);
    const latest = scoped.reduce((max, row) => Math.max(max, Number(row.assignmentId) || 0), 0);
    return scoped.filter((row) => Number(row.assignmentId) === latest);
  }, [results, activeResultClass]);

  async function openEditor(id: number) {
    try {
      const guide = await API.getGuide(id);
      setDraft(normalize({ id: guide.id, title: guide.title, status: guide.status, blocks: Array.isArray(guide.blocks) ? guide.blocks : [] }, true));
      setNote('');
      setViewTab('content');
      setResultClass(0);
      setPublishTarget('class');
      setPublishIds([]);
      setResults([]);
      if (guide.status !== 'draft') {
        const data = await API.guideResults(id);
        setResults(Array.isArray(data.results) ? data.results : []);
      }
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function createGuide() {
    setBusy(true);
    try {
      const guide = await API.createGuide({ title: `${t('ui.common.guide')} ${guides.length + 1}`, blocks: [{ kind: 'text', title: t('ui.teacher.guides.kind.text'), body: '' }] });
      await load();
      await openEditor(guide.id);
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  function validateBlocks(blocks: GuideBlock[]): string | null {
    for (let index = 0; index < blocks.length; index++) {
      const block = blocks[index] || {};
      const kind = block.kind || 'text';
      let error = '';
      if (!KINDS.includes(kind)) error = t('ui.teacher.guides.validation.kind');
      else if (kind === 'choice') {
        const options = Array.isArray(block.options) ? block.options : [];
        if (options.length < 2) error = t('ui.teacher.guides.validation.needOptions');
        else {
          const correct = Number(block.correct);
          if (!Number.isInteger(correct) || correct < 0 || correct >= options.length) error = t('ui.teacher.guides.validation.correctOption');
        }
      } else if (kind === 'fill' && !String(block.answer || '').trim()) {
        error = t('ui.teacher.guides.validation.fillAnswer');
      } else if (kind === 'html' && !String(block.html || '').trim()) {
        error = t('ui.teacher.guides.validation.html');
      }
      if (error) return t('ui.teacher.guides.blockError', index + 1, error);
    }
    return null;
  }

  function resolveBlocks(): GuideBlock[] | null {
    if (!draft) return null;
    if (!draft.advanced) return draft.blocks;
    try {
      const parsed: unknown = JSON.parse(draft.json || '[]');
      if (!Array.isArray(parsed)) throw new Error(t('ui.teacher.guides.validation.kind'));
      return parsed as GuideBlock[];
    } catch (err) {
      setNote(`${t('ui.teacher.guides.invalidJson')} ${errorMessage(err)}`.trim());
      return null;
    }
  }

  async function persistDraft(): Promise<boolean> {
    if (!draft) return false;
    const blocks = resolveBlocks();
    if (!blocks) return false;
    const error = validateBlocks(blocks);
    if (error) {
      setNote(error);
      return false;
    }
    try {
      await API.updateGuide(draft.id, { title: draft.title.trim(), blocks });
      return true;
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
      return false;
    }
  }

  async function save() {
    if (!draft) return;
    setBusy(true);
    try {
      if (await persistDraft()) {
        setNote(t('ui.common.saved'));
        await load();
      }
    } finally {
      setBusy(false);
    }
  }

  function openPublish() {
    setPublishTarget('class');
    setPublishIds([]);
    setPublishOpen(true);
  }

  async function publish(): Promise<boolean> {
    if (!draft) return false;
    const ids = publishTarget === 'students' ? publishIds : [];
    if (publishTarget === 'students' && !ids.length) {
      setNote(t('ui.common.chooseStudent'));
      return false;
    }
    setBusy(true);
    try {
      if (draft.status === 'draft' && !(await persistDraft())) return false;
      await API.publishGuide(draft.id, ids);
      setPublishOpen(false);
      setDraft(null);
      await load();
      message.success(t('ui.teacher.guides.publishedMessage'));
      return true;
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
      return false;
    } finally {
      setBusy(false);
    }
  }

  function remove(id: number) {
    modal.confirm({
      title: t('ui.teacher.guides.deleteConfirm'),
      content: t('ui.teacher.guides.deleteHint'),
      okText: t('ui.common.delete'),
      okButtonProps: { danger: true },
      cancelText: t('ui.common.cancel'),
      onOk: async () => {
        try {
          await API.deleteGuide(id);
          if (draft && draft.id === id) setDraft(null);
          await load();
          message.success(t('ui.teacher.guides.deletedMessage'));
        } catch (err) {
          message.error(apiMessage(err, t, API.base()));
        }
      }
    });
  }

  async function clone(id: number) {
    try {
      const copy = await API.cloneGuide(id);
      await load();
      await openEditor(copy.id);
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  function patchBlock(index: number, patch: GuideBlock) {
    if (!draft) return;
    const blocks = draft.blocks.slice();
    blocks[index] = { ...blocks[index], ...patch };
    setDraft({ ...draft, blocks });
  }

  function changeKind(index: number, kind: string) {
    if (!draft) return;
    const block: GuideBlock = { ...draft.blocks[index], kind };
    if (kind === 'choice') {
      if (!Array.isArray(block.options) || block.options.length < 2) block.options = ['', ''];
      const options = block.options;
      if (!Number.isInteger(block.correct) || Number(block.correct) < 0 || Number(block.correct) >= options.length) block.correct = 0;
    }
    if (kind === 'fill' && typeof block.answer !== 'string') block.answer = '';
    if (kind === 'html') {
      block.html = block.html || '';
      block.css = block.css || '';
      block.js = block.js || '';
    }
    patchBlock(index, block);
  }

  function moveBlock(index: number, delta: number) {
    if (!draft) return;
    const target = index + delta;
    if (target < 0 || target >= draft.blocks.length) return;
    const blocks = draft.blocks.slice();
    const [item] = blocks.splice(index, 1);
    if (!item) return;
    blocks.splice(target, 0, item);
    setDraft({ ...draft, blocks });
  }

  function removeBlock(index: number) {
    if (!draft) return;
    setDraft({ ...draft, blocks: draft.blocks.filter((_, i) => i !== index) });
  }

  function addBlock() {
    if (!draft) return;
    setDraft({ ...draft, blocks: draft.blocks.concat({ kind: 'text', title: '', body: '' }) });
  }

  function toggleAdvanced() {
    if (!draft) return;
    if (!draft.advanced) {
      setDraft({ ...draft, advanced: true, json: JSON.stringify(draft.blocks, null, 2) });
      return;
    }
    try {
      const parsed: unknown = JSON.parse(draft.json || '[]');
      if (!Array.isArray(parsed)) throw new Error('array');
      setDraft({ ...draft, advanced: false, blocks: parsed as GuideBlock[] });
      setNote('');
    } catch (_) {
      setNote(t('ui.teacher.guides.invalidJson'));
    }
  }

  function renderBlockFields(block: GuideBlock, index: number, readonly: boolean) {
    const kind = block.kind || 'text';
    return (
      <div className="block-fields">
        <div className="form-field">
          <label>{t('ui.teacher.guides.blockTitle')}</label>
          <Input disabled={readonly} value={block.title || ''} onChange={(event) => patchBlock(index, { title: event.target.value })} />
        </div>
        {kind === 'text' ? (
          <div className="form-field">
            <label>{t('ui.teacher.guides.text')}</label>
            <Input.TextArea disabled={readonly} rows={3} value={block.body || ''} onChange={(event) => patchBlock(index, { body: event.target.value })} />
          </div>
        ) : null}
        {kind === 'fill' ? (
          <>
            <div className="form-field">
              <label>{t('ui.teacher.guides.prompt')}</label>
              <Input.TextArea disabled={readonly} rows={2} value={block.prompt || ''} onChange={(event) => patchBlock(index, { prompt: event.target.value })} />
            </div>
            <div className="form-field">
              <label>{t('ui.teacher.guides.fillAnswer')}</label>
              <Input disabled={readonly} value={block.answer || ''} onChange={(event) => patchBlock(index, { answer: event.target.value })} />
            </div>
          </>
        ) : null}
        {kind === 'choice' ? (
          <>
            <div className="form-field">
              <label>{t('ui.teacher.guides.prompt')}</label>
              <Input.TextArea disabled={readonly} rows={2} value={block.prompt || ''} onChange={(event) => patchBlock(index, { prompt: event.target.value })} />
            </div>
            <div className="form-field">
              <label>{t('ui.teacher.guides.options')}</label>
              {(Array.isArray(block.options) ? block.options : []).map((option: string, optionIndex: number) => (
                <div className="option-row" key={optionIndex}>
                  <Radio
                    checked={Number(block.correct) === optionIndex}
                    disabled={readonly}
                    onChange={() => patchBlock(index, { correct: optionIndex })}
                  >
                    {t('ui.teacher.guides.correctOption')}
                  </Radio>
                  <Input
                    disabled={readonly}
                    value={option}
                    onChange={(event) => {
                      const options = (block.options || []).slice();
                      options[optionIndex] = event.target.value;
                      patchBlock(index, { options });
                    }}
                  />
                  {!readonly && (block.options || []).length > 2 ? (
                    <Button
                      size="small"
                      danger
                      onClick={() => {
                        const options = (block.options || []).filter((_: string, i: number) => i !== optionIndex);
                        patchBlock(index, { options, correct: Math.min(Number(block.correct) || 0, options.length - 1) });
                      }}
                    >
                      −
                    </Button>
                  ) : null}
                </div>
              ))}
              {!readonly ? (
                <Button type="link" onClick={() => patchBlock(index, { options: (block.options || []).concat('') })}>+ {t('ui.teacher.guides.addOption')}</Button>
              ) : null}
            </div>
          </>
        ) : null}
        {kind === 'html' ? (
          <>
            <div className="form-field">
              <label>{t('ui.teacher.guides.html')}</label>
              <Input.TextArea disabled={readonly} rows={5} value={block.html || ''} onChange={(event) => patchBlock(index, { html: event.target.value })} />
            </div>
            <div className="form-field">
              <label>{t('ui.teacher.guides.css')}</label>
              <Input.TextArea disabled={readonly} rows={3} value={block.css || ''} onChange={(event) => patchBlock(index, { css: event.target.value })} />
            </div>
            <div className="form-field">
              <label>{t('ui.teacher.guides.js')}</label>
              <Input.TextArea disabled={readonly} rows={3} value={block.js || ''} onChange={(event) => patchBlock(index, { js: event.target.value })} />
            </div>
          </>
        ) : null}
      </div>
    );
  }

  if (draft) {
    const readonly = draft.status !== 'draft';
    const paper = (
      <article className="editor-paper">
        <div className="form-field">
          <label>{t('ui.common.title')}</label>
          <Input disabled={readonly} value={draft.title} onChange={(event) => setDraft({ ...draft, title: event.target.value })} />
        </div>

        {draft.advanced ? (
          <div className="form-field">
            <label>{t('ui.teacher.guides.advancedJson')}</label>
            <p className="hint">{t('ui.teacher.guides.jsonHint')}</p>
            <Input.TextArea disabled={readonly} rows={14} value={draft.json} onChange={(event) => setDraft({ ...draft, json: event.target.value })} />
          </div>
        ) : (
          <div className="block-list">
            {draft.blocks.map((block, index) => (
              <section className="block-card" key={index}>
                <header className="block-head">
                  <strong>{index + 1}</strong>
                  <Select
                    disabled={readonly}
                    value={block.kind || 'text'}
                    onChange={(value) => changeKind(index, value)}
                    options={KINDS.map((kind) => ({ value: kind, label: t(`ui.teacher.guides.kind.${kind}`) }))}
                    style={{ width: 160 }}
                  />
                  {!readonly ? (
                    <div className="block-actions">
                      <Button size="small" disabled={index === 0} onClick={() => moveBlock(index, -1)} aria-label={t('ui.teacher.guides.moveUp')}>↑</Button>
                      <Button size="small" disabled={index === draft.blocks.length - 1} onClick={() => moveBlock(index, 1)} aria-label={t('ui.teacher.guides.moveDown')}>↓</Button>
                      <Button size="small" danger onClick={() => removeBlock(index)} aria-label={t('ui.teacher.guides.removeBlock')}><CloseIcon width={13} height={13} /></Button>
                    </div>
                  ) : null}
                </header>
                {renderBlockFields(block, index, readonly)}
              </section>
            ))}
            {!draft.blocks.length ? <p className="hint">{t('ui.teacher.guides.noBlocks')}</p> : null}
            {!readonly ? <Button onClick={addBlock}>+ {t('ui.teacher.guides.addBlock')}</Button> : null}
          </div>
        )}

        {!readonly ? (
          <>
            <Segmented
              value={draft.advanced ? 'json' : 'blocks'}
              onChange={(value) => { if ((value === 'json') !== draft.advanced) toggleAdvanced(); }}
              options={[
                { value: 'blocks', label: t('ui.teacher.guides.blocksTitle') },
                { value: 'json', label: t('ui.teacher.guides.advancedJson') }
              ]}
            />
            <div className="inline-actions">
              <Button type="primary" loading={busy} onClick={save}>{t('ui.common.save')}</Button>
              <Button loading={busy} onClick={openPublish}>{t('ui.teacher.guides.publish')}</Button>
            </div>
          </>
        ) : null}
        <div className="settings-note">{note}</div>
      </article>
    );
    const resultsPaper = (
      <article className="editor-paper">
        <div className="form-field">
          <label>{t('ui.common.class')}</label>
          <Select
            value={activeResultClass || null}
            onChange={setResultClass}
            options={resultClasses}
            placeholder={t('ui.teacher.guides.noAssignments')}
            style={{ minWidth: 220 }}
          />
          <span className="hint">{t('ui.teacher.guides.latestOnly')}</span>
        </div>
        <div className="table-wrap">
          <table className="record-table manage-table">
            <thead><tr><th>{t('ui.teacher.guides.student')}</th><th className="rank">{t('ui.common.seat')}</th><th>{t('ui.teacher.guides.progress')}</th><th>{t('ui.teacher.guides.submitted')}</th></tr></thead>
            <tbody>
              {latestResults.map((row) => (
                <tr key={`${row.assignmentId}-${row.studentId}`}>
                  <td>{row.studentName}</td>
                  <td className="rank">{pad(row.seat)}</td>
                  <td>{row.completed ? t('ui.common.completed') : `${row.blockIndex} / ${row.blockCount}`}</td>
                  <td>{row.submittedAt ? formatTime(row.submittedAt) : t('ui.teacher.guides.notSubmitted')}</td>
                </tr>
              ))}
              {!latestResults.length ? <tr><td colSpan={4} className="hint">{t('ui.teacher.guides.noAssignments')}</td></tr> : null}
            </tbody>
          </table>
        </div>
      </article>
    );
    return (
      <section className="page active">
        <header className="guide-editor-bar">
          <Button type="link" onClick={() => setDraft(null)}><ArrowLeftIcon width={14} height={14} style={{ verticalAlign: '-2px', marginRight: 4 }} />{t('ui.teacher.guides.allGuides')}</Button>
          <div className="guide-editor-meta">
            <Tag {...(draft.status === 'archived' ? { color: 'green' } : {})}>{t(STATUS_LABEL[draft.status] || 'ui.common.draft')}</Tag>
            {readonly ? <Button onClick={() => clone(draft.id)}>{t('ui.teacher.guides.cloneAsDraft')}</Button> : null}
          </div>
        </header>
        <div className="editor-scroll">
          {readonly ? (
            <Tabs
              activeKey={viewTab}
              onChange={setViewTab}
              items={[
                { key: 'content', label: t('ui.common.content'), children: paper },
                { key: 'results', label: t('ui.common.answers'), children: resultsPaper }
              ]}
            />
          ) : paper}
        </div>

        <Modal
          open={publishOpen}
          title={t('ui.teacher.guides.publish')}
          okText={t('ui.teacher.guides.publish')}
          cancelText={t('ui.common.cancel')}
          confirmLoading={busy}
          onCancel={() => setPublishOpen(false)}
          onOk={() => { publish(); }}
        >
          <div className="form-field">
            <label>{t('ui.teacher.guides.publishMethod')}</label>
            <Radio.Group value={publishTarget} onChange={(event) => setPublishTarget(event.target.value)}>
              <Radio value="class">{t('ui.teacher.guides.wholeClass')}</Radio>
              <Radio value="students">{t('ui.teacher.guides.selectedStudents')}</Radio>
            </Radio.Group>
          </div>
          {publishTarget === 'students' ? (
            <div className="form-field">
              <label>{t('ui.common.chooseStudents')}</label>
              <Select
                mode="multiple"
                value={publishIds}
                onChange={setPublishIds}
                options={studentOptions}
                placeholder={studentOptions.length ? t('ui.common.chooseStudents') : t('ui.common.noStudentsInClass')}
              />
            </div>
          ) : null}
        </Modal>
      </section>
    );
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left"><h1>{t('ui.teacher.guides.title')}</h1></div>
        <div className="page-bar-actions"><Button type="primary" loading={busy} onClick={createGuide}>{t('ui.teacher.guides.newGuide')}</Button></div>
      </header>
      <div className="page-scroll">
        <div className="doc-toolbar">
          <Input.Search allowClear value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('ui.teacher.guides.search')} style={{ maxWidth: 300 }} />
          <div className="filters">
            {['all', 'draft', 'archived'].map((value) => (
              <Button key={value} type={filter === value ? 'primary' : 'default'} onClick={() => setFilter(value)}>
                {value === 'all' ? t('ui.common.all') : t(value === 'draft' ? 'ui.common.draft' : 'ui.common.published')}
              </Button>
            ))}
          </div>
        </div>
        <div className="doc-list">
          <div className="doc-head"><span /><span>{t('ui.common.guide')}</span><span>{t('ui.common.status')}</span><span>{t('ui.common.updated')}</span><span>{t('ui.common.actions')}</span></div>
          {rows.map((guide) => (
            <div className="doc-row" key={guide.id}>
              <span className="doc-icon" aria-hidden="true"><BookIcon width={15} height={15} /></span>
              <div className="doc-main">
                <strong>{guide.title}</strong>
                <span>{t('ui.teacher.guides.blockCount', guide.blockCount, guide.version)}</span>
              </div>
              <Tag {...(guide.status === 'archived' ? { color: 'green' } : {})}>{t(STATUS_LABEL[guide.status] || 'ui.common.draft')}</Tag>
              <span className="doc-updated">{formatTime(guide.updatedAt)}</span>
              <div className="doc-actions">
                <Button size="small" onClick={() => openEditor(guide.id)}>{t('ui.common.open')}</Button>
                {guide.status !== 'draft' ? <Button size="small" onClick={() => clone(guide.id)}>{t('ui.teacher.guides.cloneAsDraft')}</Button> : null}
                <Button size="small" danger onClick={() => remove(guide.id)}>{t('ui.common.delete')}</Button>
              </div>
            </div>
          ))}
          {!rows.length ? <Empty description={t('ui.teacher.guides.noGuides')} /> : null}
        </div>
      </div>
    </section>
  );
}
