import { App as AntApp, Badge, Button, Empty, Input } from 'antd';
import { useCallback, useEffect, useRef, useState } from 'react';
import { apiMessage } from '../../../shared/errors';
import { downloadBlob, formatFileSize, formatTime, readFileBase64 } from '../../../shared/format';
import { AttachIcon, CloseIcon, SendIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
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

  const thread = threads.find((item: any) => Number(item.studentId) === Number(activeThread));
  const displayName = chatStudentName || (thread && thread.studentName) || 'Student';
  const muted = Boolean(chatMutedUntil);
  const visibleThreads = threads.filter((item: any) => !query.trim() || String(item.studentName).toLowerCase().includes(query.trim().toLowerCase()));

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
        messageThreads: state.messageThreads.map((item: any) =>
          Number(item.studentId) === Number(studentId) ? { ...item, unread: 0 } : item)
      }));
    } catch (err: any) {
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
      const next = list.some((item: any) => Number(item.studentId) === Number(current))
        ? current
        : (list.length ? list[0].studentId : 0);
      if (next) await openThread(next);
    } catch (err: any) {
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
      const payload: any = { studentId: activeThread, body: text.trim() };
      if (file) {
        if (file.size > 5 * 1024 * 1024) {
          message.error('Attachment must be under 5 MB.');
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
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  async function toggleMute() {
    if (!activeThread) return;
    try {
      if (muted) await API.unmuteStudent(activeThread);
      else await API.muteStudent(activeThread, 15, '');
      await openThread(activeThread);
    } catch (err: any) {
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
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    }
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left"><h1>Messages</h1><span className="muted">Only teacher ↔ student</span></div>
      </header>
      <div className="msg-layout">
        <aside className="threads">
          <div className="threads-head">
            <Input value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search student" />
          </div>
          <div className="thread-list">
            {visibleThreads.map((item: any) => (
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
                <span>{item.last || 'No messages yet.'}</span>
              </button>
            ))}
            {!visibleThreads.length ? <Empty description="No students match." /> : null}
          </div>
        </aside>
        <section className="chat">
          <header className="chat-head">
            <strong>{displayName}</strong>
            <span>{muted ? `Muted until ${formatTime(chatMutedUntil)}` : ''}</span>
            <Button size="small" onClick={toggleMute}>{muted ? 'Unmute' : 'Mute'}</Button>
          </header>
          <div className="chat-messages" ref={listRef}>
            {chatMessages.length ? chatMessages.map((item: any) => (
              <div className={`msg ${item.from === 'teacher' ? 'teacher' : 'student'}`} key={item.id}>
                {item.body}
                {item.attachmentName ? (
                  <button type="button" className="msg-file" onClick={() => downloadAttachment(item.id, item.attachmentName)}>{item.attachmentName}</button>
                ) : null}
                {item.createdAt ? <span className="msg-time">{formatTime(item.createdAt)}</span> : null}
              </div>
            )) : <div className="chat-empty">No messages yet.</div>}
          </div>
          {file ? (
            <div className="compose-file">
              <span>{file.name} · {formatFileSize(file.size)}</span>
              <button type="button" onClick={() => { setFile(null); if (fileRef.current) fileRef.current.value = ''; }} aria-label={t('Remove file')}><CloseIcon /></button>
            </div>
          ) : null}
          <div className="chat-compose">
            <input ref={fileRef} type="file" hidden onChange={(event) => setFile(event.target.files && event.target.files[0] || null)} />
            <button type="button" onClick={() => fileRef.current?.click()} aria-label={t('Attach file')} title={t('Attach file')}><AttachIcon /></button>
            <Input value={text} onChange={(event) => setText(event.target.value)} onPressEnter={send} placeholder="Message" />
            <button type="button" onClick={send} aria-label={t('Send')} title={t('Send')}><SendIcon /></button>
          </div>
        </section>
      </div>
    </section>
  );
}
