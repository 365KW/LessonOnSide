import { App as AntApp, Button, Empty, Input } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { apiMessage } from '../../../shared/errors';
import { formatTime } from '../../../shared/format';
import { ArrowLeftIcon, RefreshIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import type { GuideAssignmentDetail, GuideAssignmentSummary, GuideBlock } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useStudentStore } from '../store';

export default function GuidePage() {
  const { t, lang } = useI18n();
  const { message } = AntApp.useApp();
  const navigate = useNavigate();
  const markTask = useStudentStore((s) => s.markTask);
  const pushEvent = useStudentStore((s) => s.pushEvent);
  const [assignments, setAssignments] = useState<GuideAssignmentSummary[]>([]);
  const [activeId, setActiveId] = useState(0);
  const [detail, setDetail] = useState<GuideAssignmentDetail | null>(null);
  const [note, setNote] = useState('');
  const [fill, setFill] = useState('');
  const [refreshing, setRefreshing] = useState(false);

  const openList = useCallback(async () => {
    try {
      const data = await API.guides();
      const list = Array.isArray(data.guides) ? data.guides : [];
      setAssignments(list);
      setDetail((current) => current && list.some((item) => Number(item.id) === Number(activeId)) ? current : null);
      if (detail && !list.some((item) => Number(item.id) === Number(activeId))) setActiveId(0);
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }, [activeId, detail, t]);

  const openAssignment = useCallback(async (id: number) => {
    try {
      const data = await API.guideAssignment(id);
      setDetail(data);
      setActiveId(id);
      setNote('');
      setFill('');
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }, [t]);

  useEffect(() => { openList(); }, []);
  useLosRefresh(useCallback((type) => { if (type === 'guide.assigned') openList(); }, [openList]));

  function back() {
    setDetail(null);
    setActiveId(0);
    openList();
  }

  async function refresh() {
    if (refreshing) return;
    setRefreshing(true);
    try {
      if (detail && activeId) {
        const pendingFill = fill;
        await openAssignment(activeId);
        if (pendingFill) setFill(pendingFill);
      } else {
        await openList();
      }
    } finally {
      setRefreshing(false);
    }
  }

  async function answer(value: unknown) {
    if (!detail) return;
    try {
      const result = await API.guideAnswer(activeId, detail.blockIndex, value);
      if (!result.correct) {
        setNote(t('ui.student.testing.retry'));
        return;
      }
      setDetail(await API.guideAssignment(activeId));
      setNote('');
      setFill('');
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  async function submit() {
    try {
      await API.guideSubmit(activeId);
      markTask('guide');
      pushEvent('guide', t('ui.student.home.guideDone'));
      setDetail(await API.guideAssignment(activeId));
      setNote(t('ui.common.submittedDone'));
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  function renderBlock(block: GuideBlock, current: boolean, key: number) {
    const kind = block.kind || 'text';
    if (kind === 'html') {
      const doc = `<!doctype html><html lang="${lang}"><head><meta charset="utf-8"><style>${block.css || ''}</style></head><body>${block.html || ''}<script>${block.js || ''}<\/script></body></html>`;
      return (
        <section className="guide-block" key={key}>
          <iframe className="guide-module" title={block.title || 'Guide content'} sandbox="allow-scripts" srcDoc={doc} />
          {current ? <div className="inline-actions"><Button type="primary" onClick={() => answer(null)}>{t('ui.common.continue')}</Button></div> : null}
        </section>
      );
    }
    if (kind === 'fill') {
      const prompt = String(block.prompt || '');
      const parts = prompt.split(/(_{3,}|\{\d+\})/);
      const hasBlank = parts.length > 1;
      let blankRendered = false;
      return (
        <section className="guide-block" key={key}>
          <h3>{block.title || ''}</h3>
          {hasBlank ? (
            <p className="guide-fill-sentence">
              {parts.map((part, partIndex) => {
                if (/^(_{3,}|\{\d+\})$/.test(part)) {
                  if (blankRendered) return <span className="guide-blank-filled" key={partIndex}>______</span>;
                  blankRendered = true;
                  return current
                    ? <Input key={partIndex} className="guide-blank-input" value={fill} onChange={(event) => setFill(event.target.value)} onPressEnter={() => answer(fill)} />
                    : <span className="guide-blank-filled" key={partIndex}>______</span>;
                }
                return <span key={partIndex}>{part}</span>;
              })}
            </p>
          ) : (
            <p>{prompt}</p>
          )}
          {current ? (
            <div className="settings-control">
              {!hasBlank ? <Input value={fill} onChange={(event) => setFill(event.target.value)} /> : null}
              <Button onClick={() => answer(fill)}>{t('ui.student.testing.check')}</Button>
            </div>
          ) : <p className="hint">{t('ui.student.testing.answered')}</p>}
        </section>
      );
    }
    if (kind === 'choice') {
      const options = Array.isArray(block.options) ? block.options : [];
      return (
        <section className="guide-block" key={key}>
          <h3>{block.title || ''}</h3>
          <p>{block.prompt || ''}</p>
          <div className="guide-options">
            {options.map((option, index) => current
              ? <Button key={index} onClick={() => answer(index)}>{String(option)}</Button>
              : <span className="guide-option" key={index}>{String(option)}</span>)}
          </div>
        </section>
      );
    }
    return (
      <section className="guide-block" key={key}>
        <h3>{block.title || ''}</h3>
        <div className="guide-text">{block.body || ''}</div>
        {current ? <div className="inline-actions"><Button type="primary" onClick={() => answer(null)}>{t('ui.common.continue')}</Button></div> : null}
      </section>
    );
  }

  return (
    <section className="page active">
      <header className="ws-bar">
        <div className="ws-left">
          <button className="ws-icon" type="button" onClick={() => navigate('/home')} aria-label={t('ui.common.back')}><ArrowLeftIcon width={17} height={17} /></button>
          <strong>{t('ui.common.guide')}</strong>
          {detail ? <span className="ws-meta">{t('ui.student.guide.progress', Math.min(Number(detail.blockIndex || 0) + 1, Number(detail.blockCount || detail.blocks.length || 1)), Number(detail.blockCount || detail.blocks.length || 1))}</span> : null}
        </div>
        <div className="ws-right">
          <button className="ws-icon" type="button" onClick={refresh} disabled={refreshing} title={t('ui.common.refresh')} aria-label={t('ui.common.refresh')}>
            <RefreshIcon />
          </button>
        </div>
      </header>
      <div className="ws-body">
        {detail ? (
          <>
            <div className="assigned-picker">
              <h2>{detail.title}</h2>
              <span className="ws-meta">{detail.submittedAt ? t('ui.common.submitted') : detail.completed ? t('ui.common.pending') : ''}</span>
              <Button type="link" onClick={back}><ArrowLeftIcon width={14} height={14} style={{ verticalAlign: '-2px', marginRight: 4 }} />{t('ui.student.guide.allGuides')}</Button>
            </div>
            <article className="assigned-content">
              {(Array.isArray(detail.blocks) ? detail.blocks : []).map((block, index) => index <= Number(detail.blockIndex || 0) ? renderBlock(block, index === Number(detail.blockIndex || 0) && !detail.completed, index) : null)}
              {!detail.submittedAt && (!detail.blocks || !detail.blocks.length || Number(detail.blockIndex) >= detail.blocks.length || detail.completed) ? (
                <div className="inline-actions"><Button type="primary" onClick={submit}>{t('ui.common.submit')}</Button></div>
              ) : null}
              <div className="settings-note">{note}</div>
            </article>
          </>
        ) : assignments.length ? (
          <div className="assigned-picker">
            <h2>{t('ui.student.guide.published')}</h2>
            <div className="assigned-list">
              {assignments.map((item) => (
                <button type="button" key={item.id} onClick={() => openAssignment(item.id)}>
                  <strong>{item.title}</strong>
                  <span>{item.completed ? t('ui.common.completed') : `${item.blockIndex} / ${item.blockCount}`} · {formatTime(item.assignedAt)}</span>
                </button>
              ))}
            </div>
          </div>
        ) : (
          <div className="workspace-empty"><Empty description={<><h2>{t('ui.student.guide.nonePublished')}</h2><p>{t('ui.student.guide.chooseHint')}</p></>} /></div>
        )}
      </div>
    </section>
  );
}
