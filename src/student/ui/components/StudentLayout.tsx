import { Tooltip } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { GearIcon, GridIcon, HomeworkIcon, LogoutIcon, UserIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import { API, setSessionBase } from '../api';
import { loadQuickResponse } from '../quickResponse';
import { useLosRefresh, useStudentEvents } from '../events';
import { useStudentStore } from '../store';
import SettingsModal from './SettingsModal';

const WORKSPACE = ['/guide', '/testing', '/typing', '/dm'];

export default function StudentLayout() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const location = useLocation();
  const user = useStudentStore((s) => s.user);
  const avatar = useStudentStore((s) => s.avatar);
  const loggedIn = useStudentStore((s) => s.loggedIn);
  const reset = useStudentStore((s) => s.reset);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const workspace = WORKSPACE.some((prefix) => location.pathname.startsWith(prefix));
  const displayName = user.name || t('ui.common.student');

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
              {avatar ? <img src={avatar} alt="" /> : <UserIcon width={15} height={15} />}
            </span>
            <span className="student-name">{displayName}</span>
          </div>
          <div className="topbar-right">
            <span className="class-pill">
              <GridIcon width={14} height={14} />
              <span>{loggedIn ? user.cls || 'LessonOnSide' : 'LessonOnSide'}</span>
            </span>
          </div>
        </header>
      ) : null}

      {!workspace ? (
        <div className="shell">
          <nav className="rail" aria-label={t('ui.common.mainNav')}>
            <div className="rail-brand">
              <span className="rail-brand-text">LessonOnSide</span>
            </div>
            <div className="rail-scroll">
              <div className="rail-group">
                <Tooltip title={t('ui.common.home')} placement="right">
                  <NavLink to="/home" className={({ isActive }) => `rail-btn${isActive ? ' active' : ''}`} aria-label={t('ui.common.home')}>
                    <GridIcon /><span className="rail-label">{t('ui.common.home')}</span>
                  </NavLink>
                </Tooltip>
                <Tooltip title={t('ui.common.homework')} placement="right">
                  <NavLink to="/homework" className={({ isActive }) => `rail-btn${isActive ? ' active' : ''}`} aria-label={t('ui.common.homework')}>
                    <HomeworkIcon /><span className="rail-label">{t('ui.common.homework')}</span>
                  </NavLink>
                </Tooltip>
                <Tooltip title={t('ui.common.profile')} placement="right">
                  <NavLink to="/profile" className={({ isActive }) => `rail-btn${isActive ? ' active' : ''}`} aria-label={t('ui.common.profile')}>
                    <UserIcon /><span className="rail-label">{t('ui.common.profile')}</span>
                  </NavLink>
                </Tooltip>
              </div>
              <div className="rail-group rail-foot">
                <Tooltip title={t('ui.common.settings')} placement="right">
                  <button className="rail-btn plain" type="button" onClick={() => setSettingsOpen(true)} aria-label={t('ui.common.settings')}>
                    <GearIcon /><span className="rail-label">{t('ui.common.settings')}</span>
                  </button>
                </Tooltip>
                <Tooltip title={t('ui.common.logOut')} placement="right">
                  <button className="rail-btn plain" type="button" onClick={logout} aria-label={t('ui.common.logOut')}>
                    <LogoutIcon /><span className="rail-label">{t('ui.common.logOut')}</span>
                  </button>
                </Tooltip>
              </div>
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

      <SettingsModal open={settingsOpen} onClose={() => setSettingsOpen(false)} />
    </div>
  );
}
