import { App as AntApp, Badge, Button, Empty, Input } from 'antd';
import { useCallback, useEffect, useRef, useState } from 'react';
import AttachmentCard from '../../../shared/AttachmentCard';
import { apiMessage } from '../../../shared/errors';
import { downloadBlob, formatTime, readFileBase64 } from '../../../shared/format';
import { AttachIcon, CloseIcon, SendIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import type { SendMessageBody } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

export default function MessagesPage() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const threads = useTeacherStore((s) => s.messageThreads);
  const activeThread = useTeacherStore((s) => s.activeThread);
  const chatMessages = useTeacherStore((s) => s.chatMessages);
  const chatMutedUntil = useTeacherStore((s) => s.chatMutedUntil);
  const chatStudentName = useTeacherStore((s) => s.chatStudentName);
  const [query, setQuery] = useState('');
  const [text, setText] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);

  const thread = threads.find((item) => Number(item.studentId) === Number(activeThread));
  const displayName = chatStudentName || (thread && thread.studentName) || 'Student';
  const muted = Boolean(chatMutedUntil);
  const visibleThreads = threads.filter((item) => !query.trim() || String(item.studentName).toLowerCase().includes(query.trim().toLowerCase()));

  async function openThread(studentId: number) {
    useTeacherStore.setState({ activeThread: studentId });
    const stillActive = () => Number(useTeacherStore.getState().activeThread) === Number(studentId);
    try {
      const data = await API.messages(studentId);
      if (!stillActive()) return;
      useTeacherStore.setState((state) => ({
        chatMessages: Array.isArray(data.messages) ? data.messages : [],
        chatMutedUntil: data.mutedUntil || '',
        chatStudentName: (data.student && data.student.name) || '',
        messageThreads: state.messageThreads.map((item) =>
          Number(item.studentId) === Number(studentId) ? { ...item, unread: 0 } : item)
      }));
    } catch (err) {
      if (!stillActive()) return;
      message.error(apiMessage(err, t, API.base()));
      useTeacherStore.setState({ chatMessages: [] });
    }
  }

  async function loadThreads() {
    try {
      const data = await API.messageThreads();
      const list = Array.isArray(data.threads) ? data.threads : [];
      useTeacherStore.setState({ messageThreads: list });
      const current = useTeacherStore.getState().activeThread;
      const next = list.some((item) => Number(item.studentId) === Number(current))
        ? current
        : (list[0]?.studentId ?? 0);
      if (next) await openThread(next);
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  useEffect(() => { loadThreads(); }, []);

  useLosRefresh(useCallback((type: string) => {
    if (type === 'message.new' || type === 'mute.updated') loadThreads();
  }, []));

  useEffect(() => {
    if (listRef.current) listRef.current.scrollTop = listRef.current.scrollHeight;
  }, [chatMessages]);

  async function send() {
    if ((!text.trim() && !file) || !activeThread) return;
    try {
      const payload: SendMessageBody = { studentId: activeThread, body: text.trim() };
      if (file) {
        if (file.size > 5 * 1024 * 1024) {
          message.error(t('ui.error.attachmentTooLarge'));
          return;
        }
        payload.attachmentName = file.name;
        payload.attachmentData = await readFileBase64(file);
      }
      await API.sendMessage(payload);
      setText('');
      setFile(null);
      if (fileRef.current) fileRef.current.value = '';
      await openThread(activeThread);
      const data = await API.messageThreads();
      useTeacherStore.setState({ messageThreads: Array.isArray(data.threads) ? data.threads : [] });
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function toggleMute() {
    if (!activeThread) return;
    try {
      if (muted) await API.unmuteStudent(activeThread);
      else await API.muteStudent(activeThread, 15, '');
      await openThread(activeThread);
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function downloadAttachment(id: number, filename: string) {
    try {
      const res = await fetch(`${API.base()}/api/messages/${id}/attachment`, { headers: { Authorization: `Bearer ${API.token}` } });
      if (!res.ok) {
        message.error(`HTTP ${res.status}`);
        return;
      }
      downloadBlob(await res.blob(), filename || 'attachment');
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left"><h1>{t('ui.common.messages')}</h1></div>
      </header>
      <div className="msg-layout">
        <aside className="threads">
          <div className="threads-head">
            <Input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('ui.teacher.messages.searchStudent')} />
          </div>
          <div className="thread-list">
            {visibleThreads.map((item) => (
              <button
                key={item.studentId}
                className={`thread${Number(item.studentId) === Number(activeThread) ? ' active' : ''}`}
                type="button"
                onClick={() => openThread(Number(item.studentId))}
              >
                <strong>
                  {item.unread ? <Badge status="processing" /> : null}
                  {item.studentName}
                </strong>
                <span>{item.last || t('ui.teacher.messages.noMessagesYet')}</span>
              </button>
            ))}
            {!visibleThreads.length ? <Empty description={t('ui.teacher.messages.noStudentsMatch')} /> : null}
          </div>
        </aside>
        <section className="chat">
          <header className="chat-head">
            <strong>{displayName}</strong>
            <span>{muted ? t('ui.common.mutedUntil', formatTime(chatMutedUntil)) : ''}</span>
            <Button size="small" onClick={toggleMute}>{muted ? t('ui.teacher.messages.unmute') : t('ui.teacher.messages.mute')}</Button>
          </header>
          <div className="chat-messages" ref={listRef}>
            {chatMessages.length ? chatMessages.map((item) => (
              <div className={`msg ${item.from === 'teacher' ? 'teacher' : 'student'}`} key={item.id}>
                {item.body}
                {item.attachmentName ? (
                  <AttachmentCard name={item.attachmentName} onClick={() => downloadAttachment(item.id, item.attachmentName || '')} compact />
                ) : null}
                {item.createdAt ? <span className="msg-time">{formatTime(item.createdAt)}</span> : null}
              </div>
            )) : <div className="chat-empty">{t('ui.teacher.messages.noMessagesYet')}</div>}
          </div>
          {file ? (
            <div className="compose-file">
              <AttachmentCard name={file.name} size={file.size} mime={file.type} compact />
              <button type="button" onClick={() => { setFile(null); if (fileRef.current) fileRef.current.value = ''; }} aria-label={t('ui.common.removeFile')}><CloseIcon /></button>
            </div>
          ) : null}
          <div className="chat-compose">
            <input ref={fileRef} type="file" hidden onChange={(event) => setFile(event.target.files && event.target.files[0] || null)} />
            <button type="button" onClick={() => fileRef.current?.click()} aria-label={t('ui.common.attachFile')} title={t('ui.common.attachFile')}><AttachIcon /></button>
            <Input value={text} onChange={(event) => setText(event.target.value)} onPressEnter={send} placeholder={t('ui.common.message')} />
            <button type="button" onClick={send} aria-label={t('ui.common.send')} title={t('ui.common.send')}><SendIcon /></button>
          </div>
        </section>
      </div>
    </section>
  );
}
