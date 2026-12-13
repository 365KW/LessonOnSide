import { Button, Input } from 'antd';
import { useRef, useState } from 'react';
import { apiMessage } from '../../../shared/errors';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useStudentStore } from '../store';

const AVATAR_SIZE = 256;

function squareThumbnail(file: File) {
  return new Promise<string>((resolve, reject) => {
    const source = URL.createObjectURL(file);
    const image = new Image();
    image.addEventListener('load', () => {
      try {
        const side = Math.min(image.naturalWidth, image.naturalHeight);
        const canvas = document.createElement('canvas');
        canvas.width = AVATAR_SIZE;
        canvas.height = AVATAR_SIZE;
        const context = canvas.getContext('2d');
        if (!context) throw new Error('canvas');
        context.fillStyle = '#fff';
        context.fillRect(0, 0, AVATAR_SIZE, AVATAR_SIZE);
        context.drawImage(
          image,
          (image.naturalWidth - side) / 2,
          (image.naturalHeight - side) / 2,
          side,
          side,
          0,
          0,
          AVATAR_SIZE,
          AVATAR_SIZE
        );
        resolve(canvas.toDataURL('image/jpeg', 0.9));
      } catch (error) {
        reject(error);
      } finally {
        URL.revokeObjectURL(source);
      }
    });
    image.addEventListener('error', () => {
      URL.revokeObjectURL(source);
      reject(new Error('image'));
    });
    image.src = source;
  });
}

export default function ProfilePage() {
  const { t } = useI18n();
  const user = useStudentStore((s) => s.user);
  const avatar = useStudentStore((s) => s.avatar);
  const setAvatar = useStudentStore((s) => s.setAvatar);
  const fileRef = useRef<HTMLInputElement>(null);
  const [note, setNote] = useState('');
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const displayName = user.name || 'Student';

  async function chooseAvatar(file: File | null) {
    if (!file) return;
    if (!file.type.startsWith('image/')) {
      setNote(t('ui.student.profile.chooseImage'));
      return;
    }
    if (file.size > 1024 * 1024) {
      setNote(t('ui.error.imageTooLarge'));
      return;
    }
    try {
      setAvatar(await squareThumbnail(file));
      setNote(t('ui.student.profile.avatarUpdated'));
    } catch (_) {
      setNote(t('ui.student.profile.chooseImage'));
    }
  }

  async function changePassword() {
    if (busy) return;
    setBusy(true);
    setNote('');
    try {
      await API.changePassword(currentPassword, newPassword);
      setCurrentPassword('');
      setNewPassword('');
      setNote(t('ui.common.passwordChanged'));
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="page active">
      <div className="simple-head"><h1>{t('ui.common.profile')}</h1></div>
      <div className="profile-layout">
        <section className="panel profile-identity">
          <button type="button" className="profile-avatar-large" onClick={() => fileRef.current?.click()} aria-label={t('ui.student.profile.changeAvatar')}>
            {avatar ? <img src={avatar} alt="" /> : displayName === 'Student' ? 'S' : displayName.slice(0, 1).toUpperCase()}
          </button>
          <input ref={fileRef} type="file" accept="image/*" hidden onChange={(event) => chooseAvatar(event.target.files && event.target.files[0] || null)} />
          <Button onClick={() => fileRef.current?.click()}>{t('ui.student.profile.changeAvatar')}</Button>
        </section>
      </div>
      <div className="settings-body">
        <section className="settings-group">
          <div className="settings-row">
            <strong>{t('ui.common.name')}</strong>
            <Input value={user.name} placeholder={t('ui.common.name')} readOnly />
          </div>
          <div className="settings-row">
            <strong>{t('ui.common.class')}</strong>
            <Input value={user.cls} placeholder={t('ui.common.class')} readOnly />
          </div>
        </section>
        <section className="settings-group">
          <div className="settings-row">
            <strong>{t('ui.common.currentPassword')}</strong>
            <Input.Password value={currentPassword} onChange={(event) => setCurrentPassword(event.target.value)} placeholder={t('ui.common.currentPassword')} />
          </div>
          <div className="settings-row">
            <strong>{t('ui.common.newPassword')}</strong>
            <Input.Password value={newPassword} onChange={(event) => setNewPassword(event.target.value)} placeholder={t('ui.common.newPassword')} />
          </div>
        </section>
        <div className="settings-actions">
          <Button type="primary" loading={busy} disabled={!currentPassword || !newPassword} onClick={changePassword}>{t('ui.common.change')}</Button>
          <span className="settings-note">{note}</span>
        </div>
      </div>
    </section>
  );
}
