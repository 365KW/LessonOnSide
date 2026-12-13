import { App as AntApp, Tooltip } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { ChatIcon, GearIcon, GridIcon, LogoutIcon, RefreshIcon, UserIcon } from '../../../shared/icons';
import { apiMessage } from '../../../shared/errors';
import { useI18n } from '../../../shared/i18n';
import { API, setSessionBase } from '../api';
import { loadQuickResponse } from '../quickResponse';
import { loadClassroom } from '../classroom';
import { useLosRefresh, useStudentEvents } from '../events';
import { useStudentStore } from '../store';
import QuickResponseCard from './QuickResponseCard';
import SettingsModal from './SettingsModal';

const WORKSPACE = ['/guide', '/testing', '/typing', '/dm'];

export default function StudentLayout() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const navigate = useNavigate();
  const location = useLocation();
  const user = useStudentStore((s) => s.user);
  const avatar = useStudentStore((s) => s.avatar);
  const loggedIn = useStudentStore((s) => s.loggedIn);
  const lessonActive = useStudentStore((s) => s.lessonActive);
  const dmUnread = useStudentStore((s) => s.dmUnread);
  const reset = useStudentStore((s) => s.reset);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const workspace = WORKSPACE.some((prefix) => location.pathname.startsWith(prefix));
  const displayName = user.name || 'Student';

  useStudentEvents(true);
  useEffect(() => { loadQuickResponse(); }, []);
  useLosRefresh(useCallback((type) => {
    if (type === 'message.new' && !location.pathname.startsWith('/dm')) {
      useStudentStore.setState({ dmUnread: useStudentStore.getState().dmUnread + 1 });
    }
    if (type.startsWith('quick-response')) loadQuickResponse();
  }, [location.pathname]));

  async function refresh() {
    if (refreshing) return;
    setRefreshing(true);
    try {
      await loadClassroom();
      message.success(t('Updated.'));
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base(), 'Wrong student name or password.'));
    } finally {
      setRefreshing(false);
    }
  }

  async function logout() {
    const request = API.token ? API.logout() : null;
    API.clear();
    setSessionBase('');
    reset();
    navigate('/login', { replace: true });
    if (request) {
      try { await request; } catch (_) {}
    }
  }

  return (
    <div className={`app${workspace ? ' focus' : ''}`}>
      {!workspace ? (
        <header className="topbar">
          <div className="topbar-left">
            <span className="student-avatar">
              {avatar ? <img src={avatar} alt="" style={{ width: '100%', height: '100%', borderRadius: '50%', objectFit: 'cover' }} /> : displayName === 'Student' ? 'S' : displayName.slice(0, 1).toUpperCase()}
            </span>
            <span className="student-name">{displayName}</span>
          </div>
          <div className="topbar-right">
            <span className={`class-pill${loggedIn && lessonActive ? ' open' : ''}`} title={t('Current class. Ask the teacher if this is wrong; students cannot change it.')}>
              <GridIcon width={15} height={15} />
              <span>{loggedIn ? `${user.cls || t('Class')} · ${t(lessonActive ? 'Lesson open' : 'Lesson closed')}` : 'LessonOnSide'}</span>
              <i className="class-dot" />
            </span>
            <button className="topbar-icon" type="button" onClick={refresh} disabled={refreshing} title={t('Refresh')} aria-label={t('Refresh')}>
              <RefreshIcon />
            </button>
          </div>
        </header>
      ) : null}

      {!workspace ? (
        <div className="shell">
          <nav className="rail" aria-label={t('Main navigation')}>
            <div className="rail-group">
              <Tooltip title={t('Home')} placement="right">
                <NavLink to="/home" className={({ isActive }) => `rail-btn${isActive ? ' active' : ''}`} aria-label={t('Home')}><GridIcon /></NavLink>
              </Tooltip>
              <Tooltip title={t('Direct message')} placement="right">
                <NavLink to="/dm" className={({ isActive }) => `rail-btn${isActive ? ' active' : ''}`} aria-label={t('Direct message')}>
                  <ChatIcon />
                  {dmUnread ? <span className="rail-dot" /> : null}
                </NavLink>
              </Tooltip>
              <Tooltip title={t('Profile')} placement="right">
                <NavLink to="/profile" className={({ isActive }) => `rail-btn${isActive ? ' active' : ''}`} aria-label={t('Profile')}><UserIcon /></NavLink>
              </Tooltip>
            </div>
            <div className="rail-group">
              <Tooltip title={t('Settings')} placement="right">
                <button className="rail-btn plain" type="button" onClick={() => setSettingsOpen(true)} aria-label={t('Settings')}><GearIcon /></button>
              </Tooltip>
              <Tooltip title={t('Log out')} placement="right">
                <button className="rail-btn plain" type="button" onClick={logout} aria-label={t('Log out')}><LogoutIcon /></button>
              </Tooltip>
            </div>
          </nav>
          <main className="main">
            <Outlet />
          </main>
        </div>
      ) : (
        <div className="workspace active">
          <Outlet />
        </div>
      )}

      <QuickResponseCard />
      <SettingsModal open={settingsOpen} onClose={() => setSettingsOpen(false)} />
    </div>
  );
}
