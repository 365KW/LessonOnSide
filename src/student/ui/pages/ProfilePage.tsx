import { Button, Input } from 'antd';
import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { formatTime } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import { API, setSessionBase } from '../api';
import { useStudentStore } from '../store';

export default function ProfilePage() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const user = useStudentStore((s) => s.user);
  const avatar = useStudentStore((s) => s.avatar);
  const tasks = useStudentStore((s) => s.tasks);
  const loggedIn = useStudentStore((s) => s.loggedIn);
  const setAvatar = useStudentStore((s) => s.setAvatar);
  const reset = useStudentStore((s) => s.reset);
  const quizAssignments = useStudentStore((s) => s.quizAssignments);
  const fileRef = useRef<HTMLInputElement>(null);
  const [note, setNote] = useState('');
  const [guideAssignments, setGuideAssignments] = useState<any[]>([]);

  useEffect(() => {
    let alive = true;
    Promise.all([API.guides(), API.quizzes()])
      .then(([guides, quizzes]: any[]) => {
        if (!alive) return;
        setGuideAssignments(Array.isArray(guides.guides) ? guides.guides : []);
        useStudentStore.setState({ quizAssignments: Array.isArray(quizzes.quizzes) ? quizzes.quizzes : [] });
      })
      .catch(() => {});
    return () => { alive = false; };
  }, []);

  const completedGuides = guideAssignments.filter((guide: any) => guide.completed).length;
  const submittedCount = quizAssignments.filter((quiz: any) => quiz.submittedAt).length;
  const displayName = user.name || 'Student';

  function chooseAvatar(file: File | null) {
    if (!file) return;
    if (!file.type.startsWith('image/')) {
      setNote(t('Choose an image file.'));
      return;
    }
    if (file.size > 1024 * 1024) {
      setNote(t('Choose an image under 1 MB.'));
      return;
    }
    const reader = new FileReader();
    reader.addEventListener('load', () => {
      setAvatar(typeof reader.result === 'string' ? reader.result : '');
      setNote(t('Avatar updated.'));
    });
    reader.addEventListener('error', () => setNote(t('Choose an image file.')));
    reader.readAsDataURL(file);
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
    <section className="page active">
      <div className="simple-head"><h1>Profile</h1><span>Dashboard</span></div>
      <div className="profile-layout">
        <section className="panel profile-identity">
          <button type="button" className="profile-avatar-large" onClick={() => fileRef.current?.click()} aria-label={t('Change avatar')}>
            {avatar ? <img src={avatar} alt="" style={{ width: '100%', height: '100%', borderRadius: '50%', objectFit: 'cover' }} /> : displayName === 'Student' ? 'S' : displayName.slice(0, 1).toUpperCase()}
          </button>
          <input ref={fileRef} type="file" accept="image/*" hidden onChange={(event) => chooseAvatar(event.target.files && event.target.files[0] || null)} />
          <Button onClick={() => fileRef.current?.click()}>{t('Change avatar')}</Button>
          <strong>{displayName}</strong>
          <span>{user.cls || t('Class')}</span>
          <Button onClick={logout}>{t('Log out')}</Button>
        </section>
        <section className="panel profile-dashboard">
          <div className="panel-head"><h2>Dashboard</h2><span>{t(loggedIn ? 'Signed in' : 'Not signed in')}</span></div>
          <div className="dashboard-grid">
            <div className="dashboard-stat"><span>Guides</span><strong>{guideAssignments.length ? `${completedGuides} / ${guideAssignments.length}` : '0 / 0'}</strong></div>
            <div className="dashboard-stat"><span>Testing</span><strong>{quizAssignments.length ? `${submittedCount} / ${quizAssignments.length}` : '0 / 0'}</strong></div>
            <div className="dashboard-stat"><span>Typing</span><strong>{t(tasks.typing ? 'Completed' : 'Pending')}</strong></div>
            <div className="dashboard-stat"><span>Class</span><strong>{user.cls || '—'}</strong></div>
          </div>
        </section>
      </div>
      <div className="settings-body">
        <section className="settings-group">
          <div className="settings-row">
            <div><strong>Name</strong><p>From the school roster.</p></div>
            <Input value={user.name} placeholder="StudentName" readOnly />
          </div>
          <div className="settings-row">
            <div><strong>Class</strong><p>Current teaching class.</p></div>
            <Input value={user.cls} placeholder="Class" readOnly />
          </div>
          <div className="settings-row">
            <div><strong>Seat</strong><p>Assigned by the school seating plan.</p></div>
            <Input value={user.seat} placeholder="Seat" readOnly />
          </div>
          <div className="settings-row">
            <div><strong>Machine</strong><p>Machine at this seat.</p></div>
            <Input value={user.machine || '—'} placeholder="Machine" readOnly />
          </div>
          <div className="settings-row">
            <div><strong>Login time</strong><p>Recorded by the classroom server.</p></div>
            <Input value={formatTime(user.loginTime)} placeholder="Login time" readOnly />
          </div>
        </section>
        <div className="settings-actions"><span className="settings-note">{note}</span></div>
      </div>
    </section>
  );
}
