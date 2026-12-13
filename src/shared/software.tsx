import { Modal } from 'antd';
import { useEffect, useState } from 'react';
import { useI18n } from './i18n';

type SoftwareInfoProps = {
  open: boolean;
  onClose: () => void;
  server: string;
  computerName?: string;
  fingerprint?: string;
};

const VALUE_STYLE = { whiteSpace: 'normal' as const, overflowWrap: 'anywhere' as const, textAlign: 'right' as const };

export default function SoftwareInfoModal({ open, onClose, server, computerName, fingerprint }: SoftwareInfoProps) {
  const { t } = useI18n();
  const [clientVersion, setClientVersion] = useState('dev');
  const [daemonVersion, setDaemonVersion] = useState('');

  useEffect(() => {
    if (!open) return;
    let alive = true;
    const tauri = window.__TAURI__;
    if (tauri && tauri.app && typeof tauri.app.getVersion === 'function') {
      tauri.app.getVersion()
        .then((value) => { if (alive) setClientVersion(String(value)); })
        .catch(() => {});
    }
    fetch(server.replace(/\/+$/, '') + '/api/health', { cache: 'no-store' })
      .then((res) => res.json())
      .then((data) => { if (alive) setDaemonVersion(String(data.version || '')); })
      .catch(() => { if (alive) setDaemonVersion(''); });
    return () => { alive = false; };
  }, [open, server]);

  const address = server.replace(/^https?:\/\//, '').replace(/\/+$/, '');

  return (
    <Modal title={t('ui.software.title')} open={open} onCancel={onClose} footer={null} width={560}>
      <div className="settings-body">
        <div className="settings-group">
          <div className="settings-row">
            <strong>{t('ui.software.version')}</strong>
            <span className="settings-value" style={VALUE_STYLE}>{clientVersion || '—'}</span>
          </div>
          <div className="settings-row">
            <strong>{t('ui.software.build')}</strong>
            <span className="settings-value" style={VALUE_STYLE}>{daemonVersion || '—'}</span>
          </div>
          <div className="settings-row">
            <strong>{t('ui.connection.serverAddress')}</strong>
            <span className="settings-value" style={VALUE_STYLE}>{address || '—'}</span>
          </div>
          {computerName !== undefined ? (
            <div className="settings-row">
              <strong>{t('ui.common.computerName')}</strong>
              <span className="settings-value" style={VALUE_STYLE}>{computerName || '—'}</span>
            </div>
          ) : null}
          {fingerprint !== undefined ? (
            <div className="settings-row">
              <strong>{t('ui.common.fingerprint')}</strong>
              <span className="settings-value" style={VALUE_STYLE}>{fingerprint || '—'}</span>
            </div>
          ) : null}
        </div>
      </div>
    </Modal>
  );
}
