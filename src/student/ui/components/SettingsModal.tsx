import { Button, Input, Modal, Select } from 'antd';
import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useI18n } from '../../../shared/i18n';
import SoftwareInfoModal from '../../../shared/software';
import type { DeviceInfo } from '../../../shared/types';
import { API, apiBase, getSessionBase, pingTeacher, setSessionBase, teacherBase } from '../api';
import { ensureDevice } from '../device';
import { useStudentStore } from '../store';

export default function SettingsModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { t, lang, setLang } = useI18n();
  const navigate = useNavigate();
  const teacherIp = useStudentStore((s) => s.teacherIp);
  const setTeacherIp = useStudentStore((s) => s.setTeacherIp);
  const reset = useStudentStore((s) => s.reset);
  const [address, setAddress] = useState(teacherIp);
  const [saving, setSaving] = useState(false);
  const [note, setNote] = useState('');
  const [noteOk, setNoteOk] = useState(false);
  const [softwareOpen, setSoftwareOpen] = useState(false);
  const [device, setDevice] = useState<DeviceInfo | null>(null);

  useEffect(() => {
    if (!open) return;
    setAddress(useStudentStore.getState().teacherIp);
    setNote('');
    setNoteOk(false);
  }, [open]);

  async function openSoftwareInfo() {
    let current = useStudentStore.getState().device;
    if (!current) {
      try { current = await ensureDevice(); } catch (_) { current = null; }
    }
    setDevice(current);
    setSoftwareOpen(true);
  }

  async function saveAddress() {
    const next = address.trim();
    if (!next) {
      setNoteOk(false);
      setNote(t('ui.connection.enterTeacherAddress'));
      return;
    }
    setSaving(true);
    setNote('');
    try {
      await pingTeacher(next);
      setTeacherIp(next);
      setNoteOk(true);
      setNote(t('ui.common.saved'));
    } catch (_) {
      setNoteOk(false);
      setNote(t('ui.connection.unreachable', teacherBase(next)));
    } finally {
      setSaving(false);
    }
  }

  async function done() {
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
    <>
      <Modal title={t('ui.common.settings')} open={open} onCancel={onClose} width={600} footer={[
        <Button key="software" onClick={openSoftwareInfo}>{t('ui.software.title')}</Button>,
        <Button key="done" type="primary" onClick={done}>{t('ui.common.done')}</Button>
      ]}>
        <div className="settings-body">
          <div className="settings-group">
            <div className="settings-row">
              <strong>{t('ui.common.language')}</strong>
              <Select value={lang} onChange={(value) => setLang(value)} options={[{ value: 'zh-CN', label: '中文' }, { value: 'en', label: 'English' }]} />
            </div>
            <div className="settings-row">
              <div>
                <strong>{t('ui.connection.teacherAddress')}</strong>
                <p>{t('ui.connection.teacherAddressHint')}</p>
              </div>
              <div className="settings-control">
                <Input
                  value={address}
                  onChange={(event) => { setAddress(event.target.value); setNote(''); }}
                  onPressEnter={saveAddress}
                  placeholder="192.168.x.x:8787"
                  disabled={saving}
                />
                <Button onClick={saveAddress} loading={saving}>{t('ui.common.save')}</Button>
              </div>
            </div>
          </div>
          <div className={`settings-note${note ? (noteOk ? ' ok' : ' error') : ''}`}>{note}</div>
        </div>
      </Modal>
      <SoftwareInfoModal
        open={softwareOpen}
        onClose={() => setSoftwareOpen(false)}
        server={apiBase()}
        computerName={device?.hostname ? String(device.hostname) : ''}
        fingerprint={device?.fingerprint ? String(device.fingerprint) : ''}
      />
    </>
  );
}
