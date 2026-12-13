import { App as AntApp, Button, Empty, Input } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { apiMessage } from '../../../shared/errors';
import { formatTime } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useStudentStore } from '../store';

export default function GuidePage() {
  const { t, lang } = useI18n();
  const { message } = AntApp.useApp();
  const navigate = useNavigate();
  const markTask = useStudentStore((s) => s.markTask);
  const [assignments, setAssignments] = useState<any[]>([]);
  const [activeId, setActiveId] = useState(0);
  const [detail, setDetail] = useState<any>(null);
  const [note, setNote] = useState('');
  const [fill, setFill] = useState('');

  const openList = useCallback(async () => {
    try {
      const data = await API.guides();
      const list = Array.isArray(data.guides) ? data.guides : [];
      setAssignments(list);
      setDetail((current: any) => current && list.some((item: any) => Number(item.id) === Number(activeId)) ? current : null);
      if (detail && !list.some((item: any) => Number(item.id) === Number(activeId))) setActiveId(0);
    } catch (err: any) {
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
    } catch (err: any) {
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

  async function answer(value: unknown) {
    if (!detail) return;
    try {
      const result = await API.guideAnswer(activeId, detail.blockIndex, value);
      if (!result.correct) {
        setNote(t('Not correct. Try again.'));
        return;
      }
      setDetail(await API.guideAssignment(activeId));
      setNote('');
      setFill('');
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  async function submit() {
    try {
      await API.guideSubmit(activeId);
      markTask('guide');
      setDetail(await API.guideAssignment(activeId));
      setNote(t('Submitted.'));
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  function renderBlock(block: any, current: boolean, key: number) {
    const kind = block.kind || 'text';
    if (kind === 'html') {
      const doc = `<!doctype html><html lang="${lang}"><head><meta charset="utf-8"><style>${block.css || ''}</style></head><body>${block.html || ''}<script>${block.js || ''}<\/script></body></html>`;
      return (
        <section className="guide-block" key={key}>
          <iframe className="guide-module" title={block.title || 'Guide content'} sandbox="allow-scripts" srcDoc={doc} />
          {current ? <div className="inline-actions"><Button type="primary" onClick={() => answer(null)}>{t('Continue')}</Button></div> : null}
        </section>
      );
    }
    if (kind === 'fill') {
      return (
        <section className="guide-block" key={key}>
          <h3>{block.title || ''}</h3>
          <p>{block.prompt || ''}</p>
          {current ? (
            <div className="settings-control">
              <Input value={fill} onChange={(event) => setFill(event.target.value)} />
              <Button onClick={() => answer(fill)}>{t('Check')}</Button>
            </div>
          ) : <p className="hint">{t('Answered')}</p>}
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
            {options.map((option: unknown, index: number) => current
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
        {current ? <div className="inline-actions"><Button type="primary" onClick={() => answer(null)}>{t('Continue')}</Button></div> : null}
      </section>
    );
  }

  return (
    <section className="page active">
      <header className="ws-bar">
        <div className="ws-left">
          <button className="ws-icon" type="button" onClick={() => navigate('/home')} aria-label={t('Back')}>←</button>
          <strong>Guide</strong>
        </div>
        <div className="ws-right"><span className="ws-meta">Task</span></div>
      </header>
      <div className="ws-body">
        {detail ? (
          <>
            <div className="assigned-picker">
              <h2>{detail.title}</h2>
              <Button type="link" onClick={back}>← {t('All guides')}</Button>
            </div>
            <article className="assigned-content">
              {(Array.isArray(detail.blocks) ? detail.blocks : []).map((block: any, index: number) => index <= Number(detail.blockIndex || 0) ? renderBlock(block, index === Number(detail.blockIndex || 0) && !detail.completed, index) : null)}
              {!detail.submittedAt && (!detail.blocks || !detail.blocks.length || Number(detail.blockIndex) >= detail.blocks.length || detail.completed) ? (
                <div className="inline-actions"><Button type="primary" onClick={submit}>{t('Submit')}</Button></div>
              ) : null}
              <div className="settings-note">{note}</div>
            </article>
          </>
        ) : assignments.length ? (
          <div className="assigned-picker">
            <h2>{t('Teacher-published guides')}</h2>
            <div className="assigned-list">
              {assignments.map((item: any) => (
                <button type="button" key={item.id} onClick={() => openAssignment(item.id)}>
                  <strong>{item.title}</strong>
                  <span>{item.completed ? t('Completed') : `${item.blockIndex} / ${item.blockCount}`} · {formatTime(item.assignedAt)}</span>
                </button>
              ))}
            </div>
          </div>
        ) : (
          <div className="workspace-empty"><Empty description={<><h2>{t('No teacher-published guide')}</h2><p>{t('Choose a guide after the teacher publishes one.')}</p></>} /></div>
        )}
      </div>
    </section>
  );
}
