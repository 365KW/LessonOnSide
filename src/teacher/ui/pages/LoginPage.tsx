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
      setNote(t('ui.common.enterPassword'));
      return;
    }
    setBusy(true);
    setNote(t('ui.common.signingIn'));
    try {
      const data = await API.login('teacher', password);
      API.store(data.token);
      setTeacherName((data.user && data.user.displayName) || 'teacher');
      setLoggedIn(true);
      applyClassroom(await API.classroom());
      navigate('/classroom', { replace: true });
    } catch (err) {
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
        <button className="login-logo" type="button" onClick={() => setSettingsOpen(true)} title={t('ui.common.settings')} aria-label={t('ui.common.settings')}>
          <GearIcon width={16} height={16} />
        </button>
      </header>
      <div className="login-body">
        <div className="login-panel">
          <div className="login-icon">
            <strong>LessonOnSide</strong>
            <span>{t('ui.teacher.login.subtitle')}</span>
          </div>
          <Form onFinish={submit} layout="vertical">
            <Form.Item label={t('ui.common.password')}>
              <Input.Password
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                placeholder={t('ui.common.password')}
                autoComplete="current-password"
                autoFocus
              />
            </Form.Item>
            <div className="login-actions">
              <Button type="primary" htmlType="submit" loading={busy}>{t('ui.common.logIn')}</Button>
            </div>
            <div className="login-note">{note}</div>
          </Form>
        </div>
      </div>

      <Modal
        title={t('ui.common.settings')}
        open={settingsOpen}
        onCancel={() => setSettingsOpen(false)}
        width={600}
        footer={<Button onClick={() => setSettingsOpen(false)}>{t('ui.common.done')}</Button>}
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
          </div>
        </div>
      </Modal>
    </section>
  );
}
