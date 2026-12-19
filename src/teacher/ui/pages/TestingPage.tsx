import { App as AntApp, Button, Checkbox, Collapse, Dropdown, Empty, Input, Modal, Radio, Segmented, Select, Switch, Tabs, Tag } from 'antd';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { loadDraft, saveDraft } from '../../../shared/draft';
import { apiMessage, errorMessage } from '../../../shared/errors';
import { formatTime, pad } from '../../../shared/format';
import { ArrowLeftIcon, ClipboardIcon, CloseIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import type { QuizBlank, QuizModule, QuizResultRow } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

type StoredDraft = { id: number; title: string; status: string; modules: QuizModule[] | string; advanced?: boolean; json?: string };
type QuizDraft = { id: number; title: string; status: string; modules: QuizModule[]; advanced: boolean; json: string };

const STATUS_LABEL: Record<string, string> = { draft: 'ui.common.draft', archived: 'ui.common.published' };
const DRAFT_KEY = 'los-quiz-editor-draft-v1';
const KINDS = ['choice', 'multi', 'judge', 'fill'];

function normalize(saved: StoredDraft | null, allowPublished = false): QuizDraft | null {
  if (!saved || (!allowPublished && saved.status !== 'draft')) return null;
  let modules: QuizModule[] = [];
  let advanced = Boolean(saved.advanced);
  let json = saved.json || '';
  if (Array.isArray(saved.modules)) {
    modules = saved.modules;
  } else if (typeof saved.modules === 'string') {
    json = saved.modules;
    try {
      const parsed: unknown = JSON.parse(saved.modules || '[]');
      if (Array.isArray(parsed)) modules = parsed as QuizModule[];
      else advanced = true;
    } catch (_) {
      advanced = true;
    }
  }
  if (!json) json = JSON.stringify(modules, null, 2);
  return { id: saved.id, title: saved.title || '', status: saved.status, modules, advanced, json };
}

function snapshot(draft: QuizDraft) {
  return JSON.stringify({ title: draft.title, advanced: draft.advanced, modules: draft.modules, json: draft.json });
}

function blankIDs(prompt: string): number[] {
  const ids: number[] = [];
  const pattern = /\{(\d+)\}/g;
  let match: RegExpExecArray | null;
  while ((match = pattern.exec(prompt || ''))) {
    const id = Number(match[1]);
    if (id > 0 && !ids.includes(id)) ids.push(id);
  }
  return ids;
}

function blankList(module: QuizModule): QuizBlank[] {
  const current = Array.isArray(module.blanks) ? module.blanks : [];
  return blankIDs(String(module.title || '')).map((id) => {
    const found = current.find((blank) => Number(blank.id) === id);
    return found && Array.isArray(found.answers) && found.answers.length
      ? { id, answers: found.answers.map((answer) => String(answer ?? '')) }
      : { id, answers: [''] };
  });
}

export default function TestingPage() {
  const { t } = useI18n();
  const { message, modal } = AntApp.useApp();
  const tests = useTeacherStore((s) => s.tests);
  const classId = useTeacherStore((s) => s.classId);
  const classes = useTeacherStore((s) => s.classes);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('all');
  const [draft, setDraftState] = useState<QuizDraft | null>(() => normalize(loadDraft<StoredDraft>(DRAFT_KEY)));
  const setDraft = (value: QuizDraft | null) => {
    setDraftState(value);
    saveDraft(DRAFT_KEY, value);
  };
  const [results, setResults] = useState<QuizResultRow[]>([]);
  const [note, setNote] = useState('');
  const [publishTarget, setPublishTarget] = useState('class');
  const [publishIds, setPublishIds] = useState<number[]>([]);
  const [publishOpen, setPublishOpen] = useState(false);
  const [baseline, setBaseline] = useState('');
  const [leaveOpen, setLeaveOpen] = useState(false);
  const [openKeys, setOpenKeys] = useState<number[]>([]);
  const currentClass = classes.find((item) => Number(item.id) === Number(classId));
  const studentOptions = Object.entries(currentClass && currentClass.students ? currentClass.students : {})
    .map(([value, label]) => ({ value: Number(value), label: String(label) }));
  const [busy, setBusy] = useState(false);
  const [viewTab, setViewTab] = useState('content');
  const [resultClass, setResultClass] = useState(0);

  async function load() {
    try {
      const data = await API.listQuizzes();
      useTeacherStore.setState({ tests: Array.isArray(data.quizzes) ? data.quizzes : [] });
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  useEffect(() => { load(); }, []);
  useLosRefresh(useCallback((type: string) => {
    if (type !== 'quiz.submitted' || !draft || draft.status === 'draft') return;
    API.quizResults(draft.id)
      .then((data) => setResults(Array.isArray(data.results) ? data.results : []))
      .catch(() => {});
  }, [draft]));

  const rows = useMemo(() => tests
    .filter((test) => filter === 'all' || test.status === filter)
    .filter((test) => !query.trim() || String(test.title || '').toLowerCase().includes(query.trim().toLowerCase())), [tests, filter, query]);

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
      const quiz = await API.getQuiz(id);
      const next = normalize({ id: quiz.id, title: quiz.title, status: quiz.status, modules: Array.isArray(quiz.modules) ? quiz.modules : [] }, true);
      setDraft(next);
      setBaseline(next ? snapshot(next) : '');
      setOpenKeys(next && next.modules.length ? [0] : []);
      setNote('');
      setViewTab('content');
      setResultClass(0);
      setPublishTarget('class');
      setPublishIds([]);
      setResults([]);
      if (quiz.status !== 'draft') {
        const data = await API.quizResults(id);
        setResults(Array.isArray(data.results) ? data.results : []);
      }
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function createTest() {
    setBusy(true);
    try {
      const quiz = await API.createQuiz({ title: `${t('ui.common.testing')} ${tests.length + 1}`, modules: [{ kind: 'choice', title: t('ui.teacher.testing.moduleTitle'), options: ['', ''], correct: 0 }] });
      await load();
      await openEditor(quiz.id);
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  function patternInvalid(pattern?: string) {
    if (!String(pattern || '').trim()) return false;
    try { new RegExp(String(pattern)); return false; } catch (_) { return true; }
  }

  function validateModules(modules: QuizModule[]): string | null {
    for (let index = 0; index < modules.length; index++) {
      const module = modules[index] || {};
      const kind = module.kind || 'fill';
      const options = Array.isArray(module.options) ? module.options : [];
      let error = '';
      if (!KINDS.includes(kind)) error = t('ui.teacher.testing.validation.kind');
      else if (kind === 'choice') {
        if (options.length < 2) error = t('ui.teacher.testing.validation.needOptions');
        else {
          const correct = Number(module.correct);
          if (!Number.isInteger(correct) || correct < 0 || correct >= options.length) error = t('ui.teacher.testing.validation.correctOption');
        }
      } else if (kind === 'multi') {
        const correct = Array.isArray(module.correct) ? module.correct : [];
        if (options.length < 2) error = t('ui.teacher.testing.validation.needOptions');
        else if (!correct.length) error = t('ui.teacher.testing.validation.multiCorrect');
        else if (correct.some((value) => !Number.isInteger(value) || value < 0 || value >= options.length)) error = t('ui.teacher.testing.validation.correctOption');
      } else if (kind === 'judge') {
        if (typeof module.correct !== 'boolean') error = t('ui.teacher.testing.validation.judgeCorrect');
      } else if (kind === 'fill') {
        const ids = blankIDs(String(module.title || ''));
        if (ids.length) {
          for (const id of ids) {
            const blank = blankList(module).find((entry) => entry.id === id);
            if (!blank || !blank.answers.some((answer) => answer.trim())) {
              error = t('ui.teacher.testing.validation.blankAnswer', id);
              break;
            }
          }
        } else if (!String(module.answer || '').trim() && !String(module.pattern || '').trim()) {
          error = t('ui.teacher.testing.validation.fillAnswer');
        } else if (patternInvalid(module.pattern)) {
          error = t('ui.teacher.testing.validation.patternInvalid');
        }
      }
      if (error) return t('ui.teacher.testing.moduleError', index + 1, error);
    }
    return null;
  }

  function resolveModules(): QuizModule[] | null {
    if (!draft) return null;
    if (!draft.advanced) return draft.modules;
    try {
      const parsed: unknown = JSON.parse(draft.json || '[]');
      if (!Array.isArray(parsed)) throw new Error(t('ui.teacher.testing.validation.kind'));
      return parsed as QuizModule[];
    } catch (err) {
      setNote(`${t('ui.teacher.testing.invalidJson')} ${errorMessage(err)}`.trim());
      return null;
    }
  }

  async function persistDraft(): Promise<boolean> {
    if (!draft) return false;
    const modules = resolveModules();
    if (!modules) return false;
    const error = validateModules(modules);
    if (error) {
      setNote(error);
      return false;
    }
    try {
      await API.updateQuiz(draft.id, { title: draft.title.trim(), modules });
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
        setBaseline(snapshot(draft));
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
      await API.publishQuiz(draft.id, ids);
      setPublishOpen(false);
      setDraft(null);
      await load();
      message.success(t('ui.teacher.testing.publishedMessage'));
      return true;
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
      return false;
    } finally {
      setBusy(false);
    }
  }

  function requestLeave() {
    if (!draft) return;
    if (snapshot(draft) === baseline) setDraft(null);
    else setLeaveOpen(true);
  }

  async function saveAndLeave() {
    setBusy(true);
    try {
      if (await persistDraft()) {
        setLeaveOpen(false);
        setDraft(null);
        await load();
      }
    } finally {
      setBusy(false);
    }
  }

  function discardAndLeave() {
    setLeaveOpen(false);
    setDraft(null);
  }

  function remove(id: number) {
    modal.confirm({
      title: t('ui.teacher.testing.deleteConfirm'),
      content: t('ui.teacher.testing.deleteHint'),
      okText: t('ui.common.delete'),
      okButtonProps: { danger: true },
      cancelText: t('ui.common.cancel'),
      onOk: async () => {
        try {
          await API.deleteQuiz(id);
          if (draft && draft.id === id) setDraft(null);
          await load();
          message.success(t('ui.teacher.testing.deletedMessage'));
        } catch (err) {
          message.error(apiMessage(err, t, API.base()));
        }
      }
    });
  }

  async function clone(id: number) {
    try {
      const copy = await API.cloneQuiz(id);
      await load();
      await openEditor(copy.id);
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  function patchModule(index: number, patch: QuizModule) {
    if (!draft) return;
    const modules = draft.modules.slice();
    modules[index] = { ...modules[index], ...patch };
    setDraft({ ...draft, modules });
  }

  function changeKind(index: number, kind: string) {
    if (!draft) return;
    const module: QuizModule = { ...draft.modules[index], kind };
    if (kind === 'choice' || kind === 'multi') {
      if (!Array.isArray(module.options) || module.options.length < 2) module.options = ['', ''];
      const options = module.options;
      if (kind === 'choice') {
        const correct = Number(module.correct);
        module.correct = Number.isInteger(correct) && correct >= 0 && correct < options.length ? correct : 0;
      } else {
        module.correct = Array.isArray(module.correct) ? module.correct.filter((value) => Number.isInteger(value) && value >= 0 && value < options.length) : [];
      }
    }
    if (kind === 'judge' && typeof module.correct !== 'boolean') module.correct = true;
    if (kind === 'fill') {
      module.blanks = blankList(module);
      if (typeof module.ignoreCase !== 'boolean') module.ignoreCase = true;
      if (typeof module.ignoreWidth !== 'boolean') module.ignoreWidth = true;
      if (typeof module.answer !== 'string') module.answer = '';
      if (typeof module.pattern !== 'string') module.pattern = '';
    }
    patchModule(index, module);
  }

  function setPrompt(index: number, value: string) {
    if (!draft) return;
    const module = draft.modules[index] || {};
    if ((module.kind || 'fill') === 'fill') {
      patchModule(index, { title: value, blanks: blankList({ ...module, title: value }) });
    } else {
      patchModule(index, { title: value });
    }
  }

  function updateBlank(index: number, id: number, answerIndex: number, value: string) {
    if (!draft) return;
    const blanks = blankList(draft.modules[index] ?? {}).map((blank) => (
      blank.id === id ? { ...blank, answers: blank.answers.map((answer, i) => (i === answerIndex ? value : answer)) } : blank
    ));
    patchModule(index, { blanks });
  }

  function addBlankAnswer(index: number, id: number) {
    if (!draft) return;
    const blanks = blankList(draft.modules[index] ?? {}).map((blank) => (
      blank.id === id ? { ...blank, answers: blank.answers.concat('') } : blank
    ));
    patchModule(index, { blanks });
  }

  function removeBlankAnswer(index: number, id: number, answerIndex: number) {
    if (!draft) return;
    const blanks = blankList(draft.modules[index] ?? {}).map((blank) => (
      blank.id === id ? { ...blank, answers: blank.answers.filter((_, i) => i !== answerIndex) } : blank
    ));
    patchModule(index, { blanks });
  }

  function moveModule(index: number, delta: number) {
    if (!draft) return;
    const target = index + delta;
    if (target < 0 || target >= draft.modules.length) return;
    const modules = draft.modules.slice();
    const [item] = modules.splice(index, 1);
    if (!item) return;
    modules.splice(target, 0, item);
    setDraft({ ...draft, modules });
  }

  function removeModule(index: number) {
    if (!draft) return;
    setDraft({ ...draft, modules: draft.modules.filter((_, i) => i !== index) });
  }

  function addModule(kind = 'choice') {
    if (!draft) return;
    const module: QuizModule = kind === 'fill'
      ? { kind, title: '{1}', blanks: [{ id: 1, answers: [''] }], ignoreCase: true, ignoreWidth: true }
      : kind === 'judge'
        ? { kind, title: '', correct: true }
        : { kind, title: '', options: ['', ''], correct: kind === 'multi' ? [] : 0 };
    setDraft({ ...draft, modules: draft.modules.concat(module) });
    setOpenKeys((keys) => keys.concat(draft.modules.length));
  }

  function toggleAdvanced() {
    if (!draft) return;
    if (!draft.advanced) {
      setDraft({ ...draft, advanced: true, json: JSON.stringify(draft.modules, null, 2) });
      return;
    }
    try {
      const parsed: unknown = JSON.parse(draft.json || '[]');
      if (!Array.isArray(parsed)) throw new Error('array');
      setDraft({ ...draft, advanced: false, modules: parsed as QuizModule[] });
      setNote('');
    } catch (_) {
      setNote(t('ui.teacher.testing.invalidJson'));
    }
  }

  function renderModuleFields(module: QuizModule, index: number, readonly: boolean) {
    const kind = module.kind || 'fill';
    const blanks = blankList(module);
    return (
      <div className="block-fields">
        <div className="form-field">
          <label>{t('ui.teacher.testing.questionPrompt')}</label>
          <Input.TextArea disabled={readonly} rows={kind === 'fill' ? 3 : 2} value={module.title || ''} onChange={(event) => setPrompt(index, event.target.value)} />
          {kind === 'fill' ? <span className="hint">{t('ui.teacher.testing.blankPromptHint')}</span> : null}
        </div>
        {module.body ? (
          <div className="form-field">
            <label>{t('ui.teacher.testing.moduleBody')}</label>
            <Input.TextArea disabled={readonly} rows={2} value={module.body || ''} onChange={(event) => patchModule(index, { body: event.target.value })} />
          </div>
        ) : null}
        {kind === 'choice' || kind === 'multi' ? (
          <div className="form-field">
            <label>{t('ui.teacher.testing.options')}</label>
            <div className="question-options">
              <div className="question-option question-option-head">
                <span>#</span>
                <span>{t('ui.teacher.testing.optionText')}</span>
                <span>{t('ui.teacher.testing.correctAnswer')}</span>
                <span />
              </div>
              {(module.options || []).map((option: string, optionIndex: number) => {
                const correctList = Array.isArray(module.correct) ? module.correct.map(Number) : [];
                return (
                  <div className="question-option" key={optionIndex}>
                    <span className="option-id">{optionIndex + 1}</span>
                    <Input
                      disabled={readonly}
                      value={option}
                      onChange={(event) => {
                        const options = (module.options || []).slice();
                        options[optionIndex] = event.target.value;
                        patchModule(index, { options });
                      }}
                    />
                    <Checkbox
                      disabled={readonly}
                      checked={kind === 'multi' ? correctList.includes(optionIndex) : Number(module.correct) === optionIndex}
                      onChange={(event) => {
                        if (kind === 'multi') {
                          patchModule(index, { correct: event.target.checked ? correctList.concat(optionIndex) : correctList.filter((value) => value !== optionIndex) });
                        } else if (event.target.checked) {
                          patchModule(index, { correct: optionIndex });
                        }
                      }}
                    />
                    {!readonly && (module.options || []).length > 2 ? (
                      <Button
                        size="small"
                        danger
                        onClick={() => {
                          const options = (module.options || []).filter((_: string, i: number) => i !== optionIndex);
                          const correct = kind === 'multi'
                            ? correctList.filter((value) => value !== optionIndex).map((value) => (value > optionIndex ? value - 1 : value))
                            : Math.min(Number(module.correct) || 0, options.length - 1);
                          patchModule(index, { options, correct });
                        }}
                      >
                        <CloseIcon width={13} height={13} />
                      </Button>
                    ) : <span />}
                  </div>
                );
              })}
            </div>
            {!readonly ? (
              <Button type="link" onClick={() => patchModule(index, { options: (module.options || []).concat('') })}>+ {t('ui.teacher.testing.addOption')}</Button>
            ) : null}
          </div>
        ) : null}
        {kind === 'judge' ? (
          <div className="form-field">
            <label>{t('ui.teacher.testing.judgeAnswer')}</label>
            <div className="inline-switches">
              <Checkbox disabled={readonly} checked={module.correct !== false} onChange={() => patchModule(index, { correct: true })}>{t('ui.common.true')}</Checkbox>
              <Checkbox disabled={readonly} checked={module.correct === false} onChange={() => patchModule(index, { correct: false })}>{t('ui.common.false')}</Checkbox>
            </div>
          </div>
        ) : null}
        {kind === 'fill' ? (
          <>
            {blanks.map((blank) => (
              <div className="form-field blank-field" key={blank.id}>
                <label>{t('ui.teacher.testing.blankAnswers', blank.id)}</label>
                {blank.answers.map((answer, answerIndex) => (
                  <div className="blank-answer" key={answerIndex}>
                    <Input
                      disabled={readonly}
                      value={answer}
                      onChange={(event) => updateBlank(index, blank.id, answerIndex, event.target.value)}
                      placeholder={t('ui.teacher.testing.answer')}
                    />
                    {!readonly && blank.answers.length > 1 ? (
                      <Button size="small" danger onClick={() => removeBlankAnswer(index, blank.id, answerIndex)}>−</Button>
                    ) : null}
                  </div>
                ))}
                {!readonly ? <Button type="link" onClick={() => addBlankAnswer(index, blank.id)}>+ {t('ui.teacher.testing.addAnswer')}</Button> : null}
              </div>
            ))}
            {!blanks.length ? (
              <>
                <div className="form-field">
                  <label>{t('ui.teacher.testing.answer')}</label>
                  <Input disabled={readonly} value={module.answer || ''} onChange={(event) => patchModule(index, { answer: event.target.value })} />
                </div>
                <div className="form-field">
                  <label>{t('ui.teacher.testing.pattern')}</label>
                  <Input disabled={readonly} value={module.pattern || ''} onChange={(event) => patchModule(index, { pattern: event.target.value })} />
                  {patternInvalid(module.pattern) ? <span className="field-error">{t('ui.teacher.testing.invalidPattern')}</span> : null}
                </div>
              </>
            ) : null}
            <div className="inline-switches">
              <label><Switch size="small" disabled={readonly} checked={module.ignoreCase !== false} onChange={(value) => patchModule(index, { ignoreCase: value })} />{t('ui.teacher.testing.ignoreCase')}</label>
              <label><Switch size="small" disabled={readonly} checked={module.ignoreWidth !== false} onChange={(value) => patchModule(index, { ignoreWidth: value })} />{t('ui.teacher.testing.ignoreWidth')}</label>
            </div>
          </>
        ) : null}
      </div>
    );
  }

  if (draft) {
    const readonly = draft.status !== 'draft';
    const paper = (
      <article className="editor-paper test-paper">
        <div className="form-field">
          <label>{t('ui.common.title')}</label>
          <Input disabled={readonly} value={draft.title} onChange={(event) => setDraft({ ...draft, title: event.target.value })} />
        </div>

        {draft.advanced ? (
          <div className="form-field">
            <label>{t('ui.teacher.testing.advancedJson')}</label>
            <p className="hint">{t('ui.teacher.testing.jsonHint')}</p>
            <Input.TextArea disabled={readonly} rows={14} value={draft.json} onChange={(event) => setDraft({ ...draft, json: event.target.value })} />
          </div>
        ) : (
          <div className="block-list">
            <Collapse
              className="question-collapse"
              activeKey={openKeys.map(String)}
              onChange={(keys) => setOpenKeys((Array.isArray(keys) ? keys : [keys]).map(Number))}
              items={draft.modules.map((module, index) => ({
                key: String(index),
                label: (
                  <span className="question-head">
                    <strong>{index + 1}</strong>
                    <Tag>{t(`ui.teacher.testing.kind.${module.kind || 'fill'}`)}</Tag>
                  </span>
                ),
                extra: !readonly ? (
                  <span className="block-actions" onClick={(event) => event.stopPropagation()}>
                    <Button size="small" disabled={index === 0} onClick={() => moveModule(index, -1)} aria-label={t('ui.common.moveUp')}>↑</Button>
                    <Button size="small" disabled={index === draft.modules.length - 1} onClick={() => moveModule(index, 1)} aria-label={t('ui.common.moveDown')}>↓</Button>
                    <Button size="small" danger onClick={() => removeModule(index)} aria-label={t('ui.teacher.testing.removeModule')}><CloseIcon width={13} height={13} /></Button>
                  </span>
                ) : null,
                children: (
                  <>
                    <div className="block-head">
                      <span>{t('ui.teacher.testing.kind')}</span>
                      <Select
                        disabled={readonly}
                        value={module.kind || 'fill'}
                        onChange={(value) => changeKind(index, value)}
                        options={KINDS.map((kind) => ({ value: kind, label: t(`ui.teacher.testing.kind.${kind}`) }))}
                        style={{ width: 170 }}
                      />
                    </div>
                    {renderModuleFields(module, index, readonly)}
                  </>
                )
              }))}
            />
            {!draft.modules.length ? <p className="hint">{t('ui.teacher.testing.noModules')}</p> : null}
            {!readonly ? (
              <Dropdown menu={{ items: KINDS.map((kind) => ({ key: kind, label: t(`ui.teacher.testing.kind.${kind}`), onClick: () => addModule(kind) })) }}>
                <Button>+ {t('ui.teacher.testing.addModule')}</Button>
              </Dropdown>
            ) : null}
          </div>
        )}

        {!readonly ? (
          <>
            <Segmented
              value={draft.advanced ? 'json' : 'modules'}
              onChange={(value) => { if ((value === 'json') !== draft.advanced) toggleAdvanced(); }}
              options={[
                { value: 'modules', label: t('ui.teacher.testing.modulesTitle') },
                { value: 'json', label: t('ui.teacher.testing.advancedJson') }
              ]}
            />
            <div className="inline-actions">
              <Button type="primary" loading={busy} onClick={save}>{t('ui.common.save')}</Button>
              <Button loading={busy} onClick={openPublish}>{t('ui.teacher.testing.publish')}</Button>
            </div>
          </>
        ) : null}
        <div className="settings-note">{note}</div>
      </article>
    );
    const resultsPaper = (
      <article className="editor-paper test-paper">
        <div className="form-field">
          <label>{t('ui.common.class')}</label>
          <Select
            value={activeResultClass || null}
            onChange={setResultClass}
            options={resultClasses}
            placeholder={t('ui.teacher.testing.noAssignments')}
            style={{ minWidth: 220 }}
          />
          <span className="hint">{t('ui.teacher.testing.latestOnly')}</span>
        </div>
        <div className="table-wrap">
          <table className="record-table manage-table">
            <thead><tr><th>{t('ui.common.student')}</th><th className="rank">{t('ui.common.seat')}</th><th className="num">{t('ui.common.score')}</th><th>{t('ui.common.submitted')}</th></tr></thead>
            <tbody>
              {latestResults.map((row) => (
                <tr key={`${row.assignmentId}-${row.studentId}`}>
                  <td>{row.studentName}</td>
                  <td className="rank">{pad(row.seat)}</td>
                  <td className="num">{row.score != null ? `${row.score}%` : '—'}</td>
                  <td>{row.submittedAt ? formatTime(row.submittedAt) : t('ui.teacher.testing.notSubmitted')}</td>
                </tr>
              ))}
              {!latestResults.length ? <tr><td colSpan={4} className="hint">{t('ui.teacher.testing.noAssignments')}</td></tr> : null}
            </tbody>
          </table>
        </div>
      </article>
    );
    return (
      <section className="page active">
        <header className="guide-editor-bar">
          <Button type="link" onClick={requestLeave}><ArrowLeftIcon width={14} height={14} style={{ verticalAlign: '-2px', marginRight: 4 }} />{t('ui.teacher.testing.allTesting')}</Button>
          <div className="guide-editor-meta">
            <Tag {...(draft.status === 'archived' ? { color: 'green' } : {})}>{t(STATUS_LABEL[draft.status] || 'ui.common.draft')}</Tag>
            {readonly ? <Button onClick={() => clone(draft.id)}>{t('ui.teacher.testing.cloneAsDraft')}</Button> : null}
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
          title={t('ui.teacher.testing.publish')}
          okText={t('ui.teacher.testing.publish')}
          cancelText={t('ui.common.cancel')}
          confirmLoading={busy}
          onCancel={() => setPublishOpen(false)}
          onOk={() => { publish(); }}
        >
          <div className="form-field">
            <label>{t('ui.teacher.testing.publishMethod')}</label>
            <Radio.Group value={publishTarget} onChange={(event) => setPublishTarget(event.target.value)}>
              <Radio value="class">{t('ui.teacher.testing.wholeClass')}</Radio>
              <Radio value="students">{t('ui.teacher.testing.selectedStudents')}</Radio>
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

        <Modal
          open={leaveOpen}
          title={t('ui.teacher.testing.unsavedTitle')}
          onCancel={() => setLeaveOpen(false)}
          footer={[
            <Button key="cancel" onClick={() => setLeaveOpen(false)}>{t('ui.common.cancel')}</Button>,
            <Button key="discard" onClick={discardAndLeave}>{t('ui.teacher.testing.discardChanges')}</Button>,
            <Button key="save" type="primary" loading={busy} onClick={saveAndLeave}>{t('ui.common.save')}</Button>
          ]}
        >
          <p>{t('ui.teacher.testing.unsavedHint')}</p>
        </Modal>
      </section>
    );
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left"><h1>{t('ui.common.testing')}</h1></div>
        <div className="page-bar-actions"><Button type="primary" loading={busy} onClick={createTest}>{t('ui.teacher.testing.newTesting')}</Button></div>
      </header>
      <div className="page-scroll">
        <div className="doc-toolbar">
          <Input.Search allowClear value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('ui.teacher.testing.search')} style={{ maxWidth: 300 }} />
          <div className="filters">
            {['all', 'draft', 'archived'].map((value) => (
              <Button key={value} type={filter === value ? 'primary' : 'default'} onClick={() => setFilter(value)}>
                {value === 'all' ? t('ui.common.all') : t(value === 'draft' ? 'ui.common.draft' : 'ui.common.published')}
              </Button>
            ))}
          </div>
        </div>
        <div className="doc-list">
          <div className="doc-head"><span /><span>{t('ui.common.testing')}</span><span>{t('ui.common.status')}</span><span>{t('ui.common.updated')}</span><span>{t('ui.common.actions')}</span></div>
          {rows.map((test) => (
            <div className="doc-row" key={test.id}>
              <span className="doc-icon" aria-hidden="true"><ClipboardIcon width={15} height={15} /></span>
              <div className="doc-main">
                <strong>{test.title}</strong>
                <span>{t('ui.teacher.testing.questionCount', test.moduleCount)}</span>
              </div>
              <Tag {...(test.status === 'archived' ? { color: 'green' } : {})}>{t(STATUS_LABEL[test.status] || 'ui.common.draft')}</Tag>
              <span className="doc-updated">{formatTime(test.updatedAt)}</span>
              <div className="doc-actions">
                <Button size="small" onClick={() => openEditor(test.id)}>{t('ui.common.open')}</Button>
                <Button size="small" danger onClick={() => remove(test.id)}>{t('ui.common.delete')}</Button>
              </div>
            </div>
          ))}
          {!rows.length ? <Empty description={t('ui.teacher.testing.noTesting')} /> : null}
        </div>
      </div>
    </section>
  );
}
