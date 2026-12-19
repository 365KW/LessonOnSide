import { Input } from 'antd';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import AttachmentCard from '../../../shared/AttachmentCard';
import { apiMessage } from '../../../shared/errors';
import { downloadBlob, formatTime, readFileBase64 } from '../../../shared/format';
import { ArrowLeftIcon, AttachIcon, CloseIcon, SendIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import type { SendMessageBody } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useStudentStore } from '../store';

export default function DmPage() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const dmMessages = useStudentStore((s) => s.dmMessages);
  const dmMutedUntil = useStudentStore((s) => s.dmMutedUntil);
  const markTask = useStudentStore((s) => s.markTask);
  const [text, setText] = useState('');
  const [note, setNote] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [now, setNow] = useState(Date.now());
  const listRef = useRef<HTMLDivElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const muted = Boolean(dmMutedUntil && Date.parse(dmMutedUntil) > now);

  useEffect(() => {
    if (!dmMutedUntil) return;
    const timer = window.setInterval(() => setNow(Date.now()), 30000);
    return () => window.clearInterval(timer);
  }, [dmMutedUntil]);

  const openDm = useCallback(async () => {
    try {
      const data = await API.messages();
      useStudentStore.setState({
        dmMessages: Array.isArray(data.messages) ? data.messages : [],
        dmMutedUntil: data.mutedUntil || ''
      });
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }, [t]);

  useEffect(() => {
    useStudentStore.setState({ dmUnread: 0 });
    openDm();
  }, []);
  useLosRefresh(useCallback((type) => {
    if (type === 'message.new') {
      useStudentStore.setState({ dmUnread: 0 });
      openDm();
    }
  }, [openDm]));
  useEffect(() => {
    if (listRef.current) listRef.current.scrollTop = listRef.current.scrollHeight;
  }, [dmMessages]);

  function clearFile() {
    setFile(null);
    if (fileRef.current) fileRef.current.value = '';
  }

  async function send() {
    if (!text.trim() && !file) return;
    try {
      const payload: SendMessageBody = { body: text.trim() };
      if (file) {
        if (file.size > 5 * 1024 * 1024) {
          setNote(t('ui.error.attachmentTooLarge'));
          return;
        }
        payload.attachmentName = file.name;
        payload.attachmentData = await readFileBase64(file);
      }
      await API.sendMessage(payload);
      setText('');
      clearFile();
      markTask('dm');
      await openDm();
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  async function downloadAttachment(id: number, filename: string) {
    try {
      const res = await fetch(`${API.base()}/api/messages/${id}/attachment`, { headers: { Authorization: `Bearer ${API.token}` } });
      if (!res.ok) {
        setNote(`HTTP ${res.status}`);
        return;
      }
      downloadBlob(await res.blob(), filename || 'attachment');
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  return (
    <section className="page active">
      <header className="dm-bar">
        <div className="ws-left">
          <button className="ws-icon" type="button" onClick={() => navigate('/home')} aria-label={t('ui.common.back')}><ArrowLeftIcon width={17} height={17} /></button>
          <strong>{t('ui.common.teacher')}</strong>
        </div>
      </header>
      <div className="dm-body">
        <div className="dm-messages" ref={listRef}>
          {dmMessages.length ? dmMessages.map((item) => (
            <div className={`dm-msg ${item.from === 'student' ? 'me' : 'teacher'}`} key={item.id}>
              {item.body}
              {item.attachmentName ? (
                <AttachmentCard name={item.attachmentName} onClick={() => downloadAttachment(item.id, item.attachmentName || '')} compact />
              ) : null}
              {item.createdAt ? <span className="dm-msg-time">{formatTime(item.createdAt)}</span> : null}
            </div>
          )) : <div className="dm-empty">{t('ui.common.noMessages')}</div>}
        </div>
        {file ? (
          <div className="compose-file">
            <AttachmentCard name={file.name} size={file.size} mime={file.type} compact />
            <button type="button" onClick={clearFile} aria-label={t('ui.common.removeFile')}><CloseIcon /></button>
          </div>
        ) : null}
        <div className="dm-note">{muted ? t('ui.common.mutedUntil', formatTime(dmMutedUntil)) : note}</div>
        <div className="dm-compose">
          <input ref={fileRef} type="file" hidden onChange={(event) => setFile(event.target.files && event.target.files[0] || null)} />
          <button className="dm-attach" type="button" onClick={() => fileRef.current?.click()} aria-label={t('ui.common.attachFile')} title={t('ui.common.attachFile')}>
            <AttachIcon />
          </button>
          <Input disabled={muted} value={text} onChange={(event) => setText(event.target.value)} onPressEnter={send} placeholder={t('ui.common.message')} autoComplete="off" />
          <button className="dm-send" type="button" disabled={muted} onClick={send} aria-label={t('ui.common.send')}>
            <SendIcon />
          </button>
        </div>
      </div>
    </section>
  );
}
