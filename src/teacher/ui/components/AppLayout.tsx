import { App as AntApp, Button, Input, Modal, Select, Tooltip } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { NavLink, Outlet, useNavigate } from 'react-router-dom';
import { apiMessage } from '../../../shared/errors';
import {
  BookIcon,
  BoltIcon,
  ChatIcon,
  ClipboardIcon,
  GearIcon,
  GridIcon,
  KeyboardIcon,
  LogoutIcon,
  RefreshIcon,
  SlidersIcon
} from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useLosRefresh, useTeacherEvents } from '../events';
import { useTeacherStore } from '../store';

function formatElapsed(ms: number) {
  const total = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const sec = total % 60;
  const mm = String(m).padStart(2, '0');
  const ss = String(sec).padStart(2, '0');
  return h ? `${h}:${mm}:${ss}` : `${mm}:${ss}`;
}

function useNow(active: boolean) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!active) return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [active]);
  return now;
}

const NAV_ITEMS = [
  { to: '/classroom', key: 'Classroom', icon: <GridIcon /> },
  { to: '/manage', key: 'Management', icon: <SlidersIcon />, dot: 'manage' },
  { to: '/guides', key: 'Guides', icon: <BookIcon /> },
  { to: '/testing', key: 'Testing', icon: <ClipboardIcon /> },
  { to: '/typing', key: 'Typing', icon: <KeyboardIcon /> },
  { to: '/quick-response', key: 'Quick response', icon: <BoltIcon /> },
  { to: '/messages', key: 'Messages', icon: <ChatIcon />, dot: 'messages' }
];

export default function AppLayout() {
  const { t, lang, setLang } = useI18n();
  const { message } = AntApp.useApp();
  const navigate = useNavigate();
  const teacherName = useTeacherStore((s) => s.teacherName);
  const lessonActive = useTeacherStore((s) => s.lessonActive);
  const lessonStartedAt = useTeacherStore((s) => s.lessonStartedAt);
  const enrollmentRequests = useTeacherStore((s) => s.enrollmentRequests);
  const messageThreads = useTeacherStore((s) => s.messageThreads);
  const applyClassroom = useTeacherStore((s) => s.applyClassroom);
  const reset = useTeacherStore((s) => s.reset);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [passwordNote, setPasswordNote] = useState('');
  const connected = useTeacherEvents(true);
  const refreshThreads = useCallback(() => {
    API.messageThreads()
      .then((data: any) => useTeacherStore.setState({ messageThreads: Array.isArray(data.threads) ? data.threads : [] }))
      .catch(() => {});
  }, []);
  useEffect(() => { refreshThreads(); }, [refreshThreads]);
  useLosRefresh(useCallback((type: string) => {
    if (type === 'message.new' || type === 'mute.updated') refreshThreads();
  }, [refreshThreads]));
  const now = useNow(lessonActive);
  const started = lessonStartedAt ? Date.parse(lessonStartedAt) : NaN;
  const timer = lessonActive && !Number.isNaN(started) ? formatElapsed(now - started) : '';
  const displayName = teacherName || 'Teacher';
  const hasUnread = messageThreads.some((thread: any) => thread.unread);

  async function refresh() {
    if (refreshing) return;
    setRefreshing(true);
    try {
      applyClassroom(await API.classroom());
      message.success(t('Updated.'));
    } catch (err: any) {
      message.error(err.message || String(err));
    } finally {
      setRefreshing(false);
    }
  }

  async function changePassword() {
    setPasswordNote('');
    try {
      await API.changePassword(currentPassword, newPassword);
      setCurrentPassword('');
      setNewPassword('');
      setPasswordNote(t('Password changed.'));
    } catch (err: any) {
      setPasswordNote(apiMessage(err, t, API.base()));
    }
  }

  async function logout() {
    const request = API.token ? API.logout() : null;
    API.clear();
    reset();
    navigate('/login', { replace: true });
    if (request) {
      try { await request; } catch (_) {}
    }
  }

  return (
    <div className="app">
      <header className="topbar">
        <div className="topbar-left">
          <span className="teacher-avatar">{displayName === 'TeacherName' ? 'T' : displayName.slice(0, 1).toUpperCase()}</span>
          <span className="teacher-name">{displayName}</span>
        </div>
        <div className="topbar-right">
          <span className={`session-connection${lessonActive ? ' lesson-on' : ''}`} title={`${t(lessonActive ? 'Class open' : 'Class closed')} · ${t(connected ? 'Live' : 'Reconnecting…')}`}>
            <i className="status-dot" aria-hidden="true" />
            <span>{t(lessonActive ? 'Class open' : 'Class closed')}</span>
            {timer ? <span className="lesson-timer">{timer}</span> : null}
          </span>
          <button className="topbar-icon" type="button" onClick={refresh} disabled={refreshing} title={t('Refresh')} aria-label={t('Refresh')}>
            <RefreshIcon />
          </button>
        </div>
      </header>

      <div className="shell">
        <nav className="rail" aria-label={t('Teacher navigation')}>
          <div className="rail-group">
            {NAV_ITEMS.map((item) => (
              <Tooltip key={item.to} title={t(item.key)} placement="right">
                <NavLink
                  to={item.to}
                  className={({ isActive }) => `rail-btn${isActive ? ' active' : ''}`}
                  aria-label={t(item.key)}
                >
                  {item.icon}
                  {item.dot === 'manage' && enrollmentRequests.length ? <span className="rail-dot" /> : null}
                  {item.dot === 'messages' && hasUnread ? <span className="rail-dot" /> : null}
                </NavLink>
              </Tooltip>
            ))}
          </div>
          <div className="rail-group">
            <Tooltip title={t('Settings')} placement="right">
              <button className="rail-btn plain" type="button" onClick={() => setSettingsOpen(true)} aria-label={t('Settings')}>
                <GearIcon />
              </button>
            </Tooltip>
            <Tooltip title={t('Log out')} placement="right">
              <button className="rail-btn plain" type="button" onClick={logout} aria-label={t('Log out')}>
                <LogoutIcon />
              </button>
            </Tooltip>
          </div>
        </nav>

        <main className="main">
          <Outlet />
        </main>
      </div>

      <Modal
        title={t('Settings')}
        open={settingsOpen}
        onCancel={() => setSettingsOpen(false)}
        footer={<Button onClick={() => setSettingsOpen(false)}>{t('Done')}</Button>}
      >
        <div className="settings-row">
          <div><strong>{t('Language')}</strong><p>{t('Interface language.')}</p></div>
          <Select
            value={lang}
            onChange={(value) => setLang(value)}
            options={[{ value: 'zh-CN', label: '中文' }, { value: 'en', label: 'English' }]}
            style={{ width: 160 }}
          />
        </div>
        <div className="settings-row">
          <div><strong>{t('Teacher password')}</strong><p>{t('The default password is public. Change it once.')}</p></div>
          <div className="settings-control">
            <Input.Password value={currentPassword} onChange={(event) => setCurrentPassword(event.target.value)} placeholder={t('Current password')} style={{ width: 170 }} />
            <Input.Password value={newPassword} onChange={(event) => setNewPassword(event.target.value)} placeholder={t('New password')} style={{ width: 170 }} />
            <Button onClick={changePassword} disabled={!currentPassword || !newPassword}>{t('Change')}</Button>
          </div>
        </div>
        <div className="settings-note">{passwordNote}</div>
      </Modal>
    </div>
  );
}
