import { App as AntApp, Button, Form, Input, Modal, Select } from 'antd';
import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { apiMessage } from '../../../shared/errors';
import { GearIcon } from '../../../shared/icons';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useTeacherStore } from '../store';

export default function LoginPage() {
  const { t, lang, setLang } = useI18n();
  const { message } = AntApp.useApp();
  const navigate = useNavigate();
  const setLoggedIn = useTeacherStore((s) => s.setLoggedIn);
  const setTeacherName = useTeacherStore((s) => s.setTeacherName);
  const applyClassroom = useTeacherStore((s) => s.applyClassroom);
  const [password, setPassword] = useState('');
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);

  async function submit() {
    if (busy) return;
    if (!password) {
      setNote(t('Enter password.'));
      return;
    }
    setBusy(true);
    setNote(t('Signing in…'));
    try {
      const data = await API.login('teacher', password);
      API.store(data.token);
      setTeacherName((data.user && data.user.displayName) || 'teacher');
      setLoggedIn(true);
      applyClassroom(await API.classroom());
      navigate('/classroom', { replace: true });
    } catch (err: any) {
      API.clear();
      setLoggedIn(false);
      setNote(apiMessage(err, t, API.base()));
      message.error(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="login-screen">
      <header className="login-head">
        <button className="login-logo" type="button" onClick={() => setSettingsOpen(true)} title={t('Settings')} aria-label={t('Settings')}>
          <GearIcon width={18} height={18} />
        </button>
      </header>
      <div className="login-body">
        <div className="login-panel">
          <div className="login-icon">LessonOnSide</div>
          <Form onFinish={submit} layout="vertical">
            <Form.Item label={t('Password')}>
              <Input.Password
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                placeholder={t('Password')}
                autoComplete="current-password"
                autoFocus
              />
            </Form.Item>
            <div className="login-actions">
              <Button type="primary" htmlType="submit" loading={busy}>{t('Log in')}</Button>
            </div>
            <div className="login-note">{note}</div>
          </Form>
        </div>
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
      </Modal>
    </section>
  );
}
