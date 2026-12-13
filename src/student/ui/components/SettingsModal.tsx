import { App as AntApp, Button, Input, Modal, Select } from 'antd';
import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useI18n } from '../../../shared/i18n';
import { API, apiBase, getSessionBase, setSessionBase, teacherBase } from '../api';
import { ensureDevice } from '../device';
import { useStudentStore } from '../store';

export default function SettingsModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { t, lang, setLang } = useI18n();
  const { message } = AntApp.useApp();
  const navigate = useNavigate();
  const teacherIp = useStudentStore((s) => s.teacherIp);
  const setTeacherIp = useStudentStore((s) => s.setTeacherIp);
  const reset = useStudentStore((s) => s.reset);
  const [address, setAddress] = useState(teacherIp);
  const [validated, setValidated] = useState('');
  const [connState, setConnState] = useState(t('Not checked'));
  const [note, setNote] = useState('');
  const [testing, setTesting] = useState(false);

  async function testConnection() {
    const base = teacherBase(address);
    if (!base) {
      setConnState(t('Not checked'));
      setNote(t('Enter the teacher address.'));
      return;
    }
    setTesting(true);
    setConnState(t('Connecting…'));
    setNote('');
    const started = performance.now();
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 5000);
    try {
      const res = await fetch(base + '/api/health', { cache: 'no-store', signal: controller.signal });
      if (!res.ok) throw new Error('HTTP ' + res.status);
      const data = await res.json();
      if (data.service !== 'losd') throw new Error('Not losd');
      setValidated(address.trim());
      setConnState(t('Connected'));
      setNote(t('Connected · {0} · {1} ms · v{2}', base, Math.round(performance.now() - started), data.version || ''));
      message.success(t('Connected'));
    } catch (_) {
      setConnState(t('Disconnected'));
      setNote(t('Cannot reach {0}.', base));
    } finally {
      clearTimeout(timer);
      setTesting(false);
    }
  }

  async function openSoftwareInfo() {
    let device = useStudentStore.getState().device;
    if (!device) {
      try { device = await ensureDevice(); } catch (_) { device = null; }
    }
    const params = new URLSearchParams();
    params.set('server', apiBase());
    params.set('computerName', device && device.hostname ? String(device.hostname) : '');
    params.set('fingerprint', device && device.fingerprint ? String(device.fingerprint) : '');
    params.set('lang', lang);
    const query = params.toString();
    const tauri = (window as any).__TAURI__;
    if (tauri && tauri.core && typeof tauri.core.invoke === 'function') {
      try {
        await tauri.core.invoke('open_software_info', { query });
        return;
      } catch (_) {}
    }
    window.open('software.html?' + query, 'lessononside-software', 'width=560,height=460');
  }

  async function done() {
    if (validated && validated !== teacherIp) setTeacherIp(validated);
    const changed = Boolean(API.token && getSessionBase() && API.base() !== getSessionBase());
    onClose();
    if (!changed) return;
    const request = API.logout();
    API.clear();
    setSessionBase('');
    reset();
    navigate('/login', { replace: true });
    try { await request; } catch (_) {}
  }

  return (
    <Modal title={t('Settings')} open={open} onCancel={onClose} width={560} footer={[
      <Button key="software" onClick={openSoftwareInfo}>{t('Software information')}</Button>,
      <Button key="done" type="primary" onClick={done}>{t('Done')}</Button>
    ]}>
      <div className="settings-body">
        <div className="settings-row">
          <div><strong>{t('Language')}</strong><p>{t('Interface language.')}</p></div>
          <Select value={lang} onChange={(value) => setLang(value)} style={{ width: 150 }} options={[{ value: 'zh-CN', label: '中文' }, { value: 'en', label: 'English' }]} />
        </div>
        <div className="settings-row">
          <div><strong>{t('Server address')}</strong><p>{t('Current classroom server on the intranet.')}</p></div>
          <span className="settings-value">{apiBase().replace(/^https?:\/\//, '')}</span>
        </div>
        <div className="settings-row">
          <div><strong>{t('Connection')}</strong><p>{t('Result of the last connection test.')}</p></div>
          <span className="settings-value">{connState}</span>
        </div>
        <div className="settings-row">
          <div><strong>{t('Teacher address')}</strong><p>{t('Address of the teacher computer. Applied only after it answers as losd.')}</p></div>
          <div className="settings-control">
            <Input value={address} onChange={(event) => { setAddress(event.target.value); setValidated(''); setConnState(t('Not checked')); }} placeholder="192.168.x.x:8787" style={{ maxWidth: 200 }} />
            <Button loading={testing} onClick={testConnection}>{t('Test')}</Button>
          </div>
        </div>
        <div className="settings-note">{note}</div>
      </div>
    </Modal>
  );
}
