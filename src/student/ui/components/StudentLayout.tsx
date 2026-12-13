import { Tooltip } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { GearIcon, GridIcon, HomeworkIcon, LogoutIcon, UserIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import { API, setSessionBase } from '../api';
import { loadQuickResponse } from '../quickResponse';
import { useLosRefresh, useStudentEvents } from '../events';
import { useStudentStore } from '../store';
import QuickResponseCard from './QuickResponseCard';
import SettingsModal from './SettingsModal';

const WORKSPACE = ['/guide', '/testing', '/typing', '/dm'];

export default function StudentLayout() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const location = useLocation();
  const user = useStudentStore((s) => s.user);
  const avatar = useStudentStore((s) => s.avatar);
  const loggedIn = useStudentStore((s) => s.loggedIn);
  const lessonActive = useStudentStore((s) => s.lessonActive);
  const reset = useStudentStore((s) => s.reset);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const workspace = WORKSPACE.some((prefix) => location.pathname.startsWith(prefix));
  const displayName = user.name || 'Student';

  useStudentEvents(true);
  useEffect(() => { loadQuickResponse(); }, []);
  useLosRefresh(useCallback((type) => {
    if (type.startsWith('quick-response')) loadQuickResponse();
  }, []));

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
              {avatar ? <img src={avatar} alt="" /> : displayName === 'Student' ? 'S' : displayName.slice(0, 1).toUpperCase()}
            </span>
            <span className="student-name">{displayName}</span>
          </div>
          <div className="topbar-right">
            <span className={`class-pill${loggedIn && lessonActive ? ' open' : ''}`}>
              <GridIcon width={15} height={15} />
              <span>{loggedIn ? t(lessonActive ? 'ui.session.lessonOpen' : 'ui.session.lessonClosed') : 'LessonOnSide'}</span>
              <i className="class-dot" />
            </span>
          </div>
        </header>
      ) : null}

      {!workspace ? (
        <div className="shell">
          <nav className="rail" aria-label={t('ui.common.mainNav')}>
            <div className="rail-group">
              <Tooltip title={t('ui.common.home')} placement="right">
                <NavLink to="/home" className={({ isActive }) => `rail-btn${isActive ? ' active' : ''}`} aria-label={t('ui.common.home')}><GridIcon /></NavLink>
              </Tooltip>
              <Tooltip title={t('ui.common.homework')} placement="right">
                <NavLink to="/homework" className={({ isActive }) => `rail-btn${isActive ? ' active' : ''}`} aria-label={t('ui.common.homework')}><HomeworkIcon /></NavLink>
              </Tooltip>
              <Tooltip title={t('ui.common.profile')} placement="right">
                <NavLink to="/profile" className={({ isActive }) => `rail-btn${isActive ? ' active' : ''}`} aria-label={t('ui.common.profile')}><UserIcon /></NavLink>
              </Tooltip>
            </div>
            <div className="rail-group">
              <Tooltip title={t('ui.common.settings')} placement="right">
                <button className="rail-btn plain" type="button" onClick={() => setSettingsOpen(true)} aria-label={t('ui.common.settings')}><GearIcon /></button>
              </Tooltip>
              <Tooltip title={t('ui.common.logOut')} placement="right">
                <button className="rail-btn plain" type="button" onClick={logout} aria-label={t('ui.common.logOut')}><LogoutIcon /></button>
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
