import { Button, Input, InputNumber, Modal, Select, Tooltip } from 'antd';
import { useEffect, useState } from 'react';
import { NavLink, Outlet, useNavigate } from 'react-router-dom';
import { apiMessage } from '../../../shared/errors';
import {
  BookIcon,
  BoltIcon,
  ClipboardIcon,
  GearIcon,
  GridIcon,
  HomeworkIcon,
  KeyboardIcon,
  LogoutIcon,
  SlidersIcon
} from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import SoftwareInfoModal from '../../../shared/software';
import { API } from '../api';
import { useTeacherEvents } from '../events';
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
  { to: '/homework', key: 'ui.common.homework', icon: <HomeworkIcon /> }
];

export default function AppLayout() {
  const { t, lang, setLang } = useI18n();
  const navigate = useNavigate();
  const teacherName = useTeacherStore((s) => s.teacherName);
  const lessonActive = useTeacherStore((s) => s.lessonActive);
  const lessonStartedAt = useTeacherStore((s) => s.lessonStartedAt);
  const enrollmentRequests = useTeacherStore((s) => s.enrollmentRequests);
  const reset = useTeacherStore((s) => s.reset);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [softwareOpen, setSoftwareOpen] = useState(false);
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [passwordNote, setPasswordNote] = useState('');
  const [homeworkMaxMb, setHomeworkMaxMb] = useState(10);
  const [settingsNote, setSettingsNote] = useState('');
  const connected = useTeacherEvents(true);
  const now = useNow(lessonActive);
  const started = lessonStartedAt ? Date.parse(lessonStartedAt) : NaN;
  const timer = lessonActive && !Number.isNaN(started) ? formatElapsed(now - started) : '';
  const displayName = teacherName || 'Teacher';

  async function changePassword() {
    setPasswordNote('');
    try {
      await API.changePassword(currentPassword, newPassword);
      setCurrentPassword('');
      setNewPassword('');
      setPasswordNote(t('ui.common.passwordChanged'));
    } catch (err) {
      setPasswordNote(apiMessage(err, t, API.base()));
    }
  }

  async function openSettings() {
    setSettingsOpen(true);
    setSettingsNote('');
    try {
      const data = await API.settings();
      setHomeworkMaxMb(Number(data.homeworkMaxSizeMb) || 10);
    } catch (_) {}
  }

  async function saveSettings() {
    setSettingsNote('');
    try {
      const data = await API.updateSettings({ homeworkMaxSizeMb: homeworkMaxMb });
      setHomeworkMaxMb(Number(data.homeworkMaxSizeMb) || 10);
      setSettingsNote(t('ui.common.saved'));
    } catch (err) {
      setSettingsNote(apiMessage(err, t, API.base()));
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
          <span className={`session-connection${lessonActive ? ' lesson-on' : ''}`} title={`${t(lessonActive ? 'ui.session.classOpen' : 'ui.session.classClosed')} · ${t(connected ? 'ui.common.live' : 'ui.connection.reconnecting')}`}>
            <i className="status-dot" aria-hidden="true" />
            <span>{t(lessonActive ? 'ui.session.classOpen' : 'ui.session.classClosed')}</span>
            {timer ? <span className="lesson-timer">{timer}</span> : null}
          </span>
        </div>
      </header>

      <div className="shell">
        <nav className="rail" aria-label={t('ui.teacher.shell.nav')}>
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
                </NavLink>
              </Tooltip>
            ))}
          </div>
          <div className="rail-group">
            <Tooltip title={t('ui.common.settings')} placement="right">
              <button className="rail-btn plain" type="button" onClick={openSettings} aria-label={t('ui.common.settings')}>
                <GearIcon />
              </button>
            </Tooltip>
            <Tooltip title={t('ui.common.logOut')} placement="right">
              <button className="rail-btn plain" type="button" onClick={logout} aria-label={t('ui.common.logOut')}>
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
        title={t('ui.common.settings')}
        open={settingsOpen}
        onCancel={() => setSettingsOpen(false)}
        width={680}
        footer={[
          <Button key="software" style={{ marginRight: 'auto' }} onClick={() => setSoftwareOpen(true)}>{t('ui.software.title')}</Button>,
          <Button key="done" onClick={() => setSettingsOpen(false)}>{t('ui.common.done')}</Button>
        ]}
      >
        <div className="settings-body">
          <div className="settings-group">
            <div className="settings-row">
              <strong>{t('ui.common.language')}</strong>
              <Select
                value={lang}
                onChange={(value) => setLang(value)}
                options={[{ value: 'zh-CN', label: '中文' }, { value: 'en', label: 'English' }]}
              />
            </div>
            <div className="settings-row">
              <div><strong>{t('ui.teacher.settings.homeworkMaxSize')}</strong><p>{t('ui.teacher.settings.homeworkMaxSizeHint')}</p></div>
              <div className="settings-control">
                <InputNumber min={1} max={100} value={homeworkMaxMb} onChange={(value) => setHomeworkMaxMb(Number(value) || 10)} addonAfter="MB" />
                <Button onClick={saveSettings}>{t('ui.common.save')}</Button>
              </div>
            </div>
            <div className="settings-row">
              <div><strong>{t('ui.teacher.settings.teacherPassword')}</strong><p>{t('ui.teacher.settings.defaultPasswordHint')}</p></div>
              <div className="settings-control">
                <Input.Password value={currentPassword} onChange={(event) => setCurrentPassword(event.target.value)} placeholder={t('ui.common.currentPassword')} />
                <Input.Password value={newPassword} onChange={(event) => setNewPassword(event.target.value)} placeholder={t('ui.common.newPassword')} />
                <Button onClick={changePassword} disabled={!currentPassword || !newPassword}>{t('ui.common.change')}</Button>
              </div>
            </div>
          </div>
          <div className="settings-note">{passwordNote}</div>
          <div className="settings-note">{settingsNote}</div>
        </div>
      </Modal>
      <SoftwareInfoModal open={softwareOpen} onClose={() => setSoftwareOpen(false)} server={API.base()} />
    </div>
  );
}
