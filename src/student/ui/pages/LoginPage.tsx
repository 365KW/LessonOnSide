import { Button, Form, Input } from 'antd';
import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { apiMessage, errorCode } from '../../../shared/errors';
import { GearIcon, GridIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import type { StudentLoginResponse } from '../../../shared/types';
import { API, setSessionBase } from '../api';
import { loadClassroom } from '../classroom';
import { ensureDevice } from '../device';
import { useStudentStore } from '../store';
import SettingsModal from '../components/SettingsModal';

export default function LoginPage() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const user = useStudentStore((s) => s.user);
  const patchUser = useStudentStore((s) => s.patchUser);
  const setLoggedIn = useStudentStore((s) => s.setLoggedIn);
  const [mode, setMode] = useState<'login' | 'signup'>('login');
  const [name, setName] = useState(user.name || '');
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [signupName, setSignupName] = useState('');
  const [signupPassword, setSignupPassword] = useState('');
  const [note, setNote] = useState('');
  const [signupNote, setSignupNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [enrollVisible, setEnrollVisible] = useState(false);
  const [status, setStatus] = useState<{ cls: string; active: boolean } | null>(null);
  const [offline, setOffline] = useState(false);

  useEffect(() => {
    let alive = true;
    const refresh = async () => {
      try {
        const data = await API.status();
        if (!alive) return;
        setStatus({ cls: (data.class && data.class.name) || 'Class', active: Boolean(data.lessonActive) });
        setOffline(false);
      } catch (_) {
        if (alive) setOffline(true);
      }
    };
    refresh();
    const timer = window.setInterval(refresh, 15000);
    return () => { alive = false; window.clearInterval(timer); };
  }, []);

  function handleError(err: unknown, setter: (value: string) => void) {
    setter(apiMessage(err, t, API.base(), 'Wrong student name or password.'));
    setEnrollVisible(errorCode(err) === 'machine_not_enrolled');
  }

  async function applySession(data: StudentLoginResponse, fallbackName: string) {
    API.store(data.token);
    setSessionBase(API.base());
    const u = data.user || {};
    patchUser({
      id: Number(u.id || 0),
      name: u.name || fallbackName,
      cls: u.className || '',
      seat: u.seat == null ? '' : String(u.seat),
      machine: u.machine || '',
      loginTime: u.loginTime || ''
    });
    setLoggedIn(true);
    setEnrollVisible(false);
    navigate('/home', { replace: true });
    try { await loadClassroom(); } catch (_) {}
  }

  async function login() {
    if (busy) return;
    if (!name.trim() || !password) {
      setNote(t('ui.common.enterNamePassword'));
      return;
    }
    setBusy(true);
    setNote(t('ui.common.signingIn'));
    try {
      const device = await ensureDevice();
      await applySession(await API.login(name.trim(), password, device), name.trim());
    } catch (err) {
      API.clear();
      setSessionBase('');
      setLoggedIn(false);
      handleError(err, setNote);
    } finally {
      setBusy(false);
    }
  }

  async function register() {
    if (busy) return;
    if (!code.trim() || !signupName.trim() || !signupPassword) {
      setSignupNote(t('ui.student.login.registerHint'));
      return;
    }
    setBusy(true);
    setSignupNote(t('ui.student.login.registering'));
    try {
      const device = await ensureDevice();
      await applySession(await API.register(code.trim(), signupName.trim(), signupPassword, device), signupName.trim());
      setSignupPassword('');
    } catch (err) {
      API.clear();
      setSessionBase('');
      setLoggedIn(false);
      handleError(err, setSignupNote);
    } finally {
      setBusy(false);
    }
  }

  async function requestEnrollment() {
    if (busy) return;
    setBusy(true);
    try {
      const device = await ensureDevice();
      await API.requestEnrollment({ hostname: device.hostname || '', fingerprint: device.fingerprint || '' });
      const text = t('ui.student.login.requestSent');
      setNote(text);
      setSignupNote(text);
      setEnrollVisible(false);
    } catch (err) {
      const text = apiMessage(err, t, API.base());
      setNote(text);
      setSignupNote(text);
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="login-screen">
      <header className="login-head">
        <button className="login-logo" type="button" onClick={() => setSettingsOpen(true)} title={t('ui.common.settings')} aria-label={t('ui.common.settings')}><GearIcon width={18} height={18} /></button>
        <span className={`class-pill${status && status.active ? ' open' : ''}`} title={t('ui.student.login.currentClassHint')}>
          <GridIcon width={15} height={15} />
          <span>{offline ? t('ui.connection.offline') : status ? `${status.cls} · ${t(status.active ? 'ui.session.lessonOpen' : 'ui.session.lessonClosed')}` : t('ui.connection.checking')}</span>
          <i className="class-dot" />
        </span>
      </header>

      <div className="login-body">
        <div className="login-panel">
          <div className="login-icon">LessonOnSide</div>
          {mode === 'login' ? (
            <Form layout="vertical" onFinish={login}>
              <Form.Item label={t('ui.common.name')}>
                <Input value={name} onChange={(event) => setName(event.target.value)} placeholder={t('ui.common.studentName')} autoComplete="username" />
              </Form.Item>
              <Form.Item label={t('ui.common.password')}>
                <Input.Password value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="current-password" />
              </Form.Item>
              <div className="login-actions">
                <Button type="primary" htmlType="submit" loading={busy}>{t('ui.common.logIn')}</Button>
              </div>
              <div className="login-note">{note}</div>
              <p className="login-switch"><button type="button" className="text-link" onClick={() => { setMode('signup'); setSignupNote(''); }}>{t('ui.student.login.createAccount')}</button></p>
            </Form>
          ) : (
            <Form layout="vertical" onFinish={register}>
              <Form.Item label={t('ui.common.classCode')}>
                <Input value={code} onChange={(event) => setCode(event.target.value)} autoComplete="off" />
              </Form.Item>
              <Form.Item label={t('ui.common.name')}>
                <Input value={signupName} onChange={(event) => setSignupName(event.target.value)} autoComplete="name" />
              </Form.Item>
              <Form.Item label={t('ui.common.password')}>
                <Input.Password value={signupPassword} onChange={(event) => setSignupPassword(event.target.value)} autoComplete="new-password" />
              </Form.Item>
              <div className="login-actions">
                <Button type="primary" htmlType="submit" loading={busy}>{t('ui.student.login.register')}</Button>
              </div>
              <div className="login-note">{signupNote}</div>
              <p className="hint">{t('ui.student.profile.nameEditableHint')}</p>
              <p className="login-switch"><button type="button" className="text-link" onClick={() => { setMode('login'); setNote(''); }}>{t('ui.common.backToSignIn')}</button></p>
            </Form>
          )}
          {enrollVisible ? (
            <Button type="link" loading={busy} onClick={requestEnrollment}>{t('ui.student.login.sendEnrollment')}</Button>
          ) : null}
        </div>
      </div>

      <SettingsModal open={settingsOpen} onClose={() => setSettingsOpen(false)} />
    </section>
  );
}
