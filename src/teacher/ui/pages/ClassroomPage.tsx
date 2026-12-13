import { App as AntApp, Button, Empty, Input, Select } from 'antd';
import { useEffect, useMemo, useState } from 'react';
import { useI18n } from '../../../shared/i18n';
import { apiMessage } from '../../../shared/errors';
import { pad } from '../../../shared/format';
import { API } from '../api';
import { useTeacherStore } from '../store';

export default function ClassroomPage() {
  const { t } = useI18n();
  const { message, modal } = AntApp.useApp();
  const cls = useTeacherStore((s) => s.cls);
  const classId = useTeacherStore((s) => s.classId);
  const classes = useTeacherStore((s) => s.classes);
  const seatCount = useTeacherStore((s) => s.seatCount);
  const seatColumns = useTeacherStore((s) => s.seatColumns);
  const machines = useTeacherStore((s) => s.machines);
  const presence = useTeacherStore((s) => s.presence);
  const lessonActive = useTeacherStore((s) => s.lessonActive);
  const lessonTopic = useTeacherStore((s) => s.lessonTopic);
  const applyClassroom = useTeacherStore((s) => s.applyClassroom);
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);
  const [topic, setTopic] = useState(lessonTopic);

  useEffect(() => { setTopic(lessonTopic); }, [lessonTopic]);

  const total = useMemo(() => {
    const highest = presence.reduce((max: number, item: any) => Math.max(max, Number(item.seat) || 0), 0);
    return Math.max(seatCount || 60, highest);
  }, [presence, seatCount]);

  const presenceForSeat = (seat: number) => presence.find((item: any) => Number(item.seat) === seat) || null;

  const seats = useMemo(() => {
    const q = query.trim().toLowerCase();
    const rows: { seat: number; presence: any; machine: string }[] = [];
    for (let seat = 1; seat <= total; seat++) {
      const item = presenceForSeat(seat);
      const machine = item?.machine || (machines && machines[seat - 1]) || `Machine ${pad(seat)}`;
      const name = item?.studentName || item?.name || '';
      if (q && !(name.toLowerCase().includes(q) || machine.toLowerCase().includes(q) || String(seat) === q || pad(seat) === q)) continue;
      rows.push({ seat, presence: item, machine });
    }
    return rows;
  }, [query, total, presence, machines]);

  const online = useMemo(() => Array.from({ length: total }, (_, i) => i + 1).filter((seat) => presenceForSeat(seat)).length, [total, presence]);

  async function run(action: () => Promise<any>, success: string) {
    if (busy) return;
    setBusy(true);
    try {
      applyClassroom(await action());
      message.success(success);
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  function switchClass(value: number) {
    const target = classes.find((item: any) => Number(item.id) === Number(value));
    if (Number(value) === Number(classId)) return;
    modal.confirm({
      title: t('Switch class?'),
      content: t('Students in the current class will be signed out and the lesson will close.'),
      okText: t('Switch'),
      cancelText: t('Cancel'),
      onOk: () => run(() => API.update({ classId: value }), t('Class switched to {0}.', target ? target.name : value))
    });
  }

  function saveTopic() {
    if (topic.trim() === lessonTopic) return;
    run(() => API.update({ lessonTopic: topic.trim() }), t('Saved.'));
  }

  function release(item: any) {
    modal.confirm({
      title: t('Release this machine?'),
      content: t('{0} will be signed out and can sign in again.', item.studentName),
      okText: t('Release'),
      cancelText: t('Cancel'),
      onOk: () => run(() => API.releaseStudent(item.studentId), t('Machine released.'))
    });
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left"><h1>{t('Classroom')}</h1></div>
        <div className="page-bar-actions">
          {lessonActive ? (
            <Button danger loading={busy} onClick={() => run(() => API.endLesson(), t('Lesson off.'))}>{t('End lesson')}</Button>
          ) : (
            <Button type="primary" loading={busy} onClick={() => run(() => API.startLesson(), t('Lesson on · {0}', cls))}>{t('Start lesson')}</Button>
          )}
        </div>
      </header>

      <div className="class-session session-controls">
        <label>
          <span>{t('Class')}</span>
          <Select
            value={classId || undefined}
            style={{ minWidth: 180 }}
            onChange={switchClass}
            options={classes.filter((item: any) => item && item.id).map((item: any) => ({ value: item.id, label: item.name }))}
          />
        </label>
        <label>
          <span>{t('Lesson topic')}</span>
          <Input
            value={topic}
            onChange={(event) => setTopic(event.target.value)}
            onPressEnter={saveTopic}
            placeholder={t('What students should see on their home page.')}
            style={{ minWidth: 280 }}
          />
          <Button onClick={saveTopic} disabled={topic.trim() === lessonTopic}>{t('Save')}</Button>
        </label>
      </div>

      <div className="page-scroll">
        <div className="seat-toolbar">
          <Input.Search allowClear value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('Search student, machine or seat')} style={{ maxWidth: 320 }} />
        </div>
        {seats.length ? (
          <div className="seat-grid" style={{ ['--seat-cols' as any]: String(seatColumns || 10) }}>
            {seats.map(({ seat, presence: item, machine }) => (
              <div key={seat} className={`seat ${item ? 'online' : 'empty'}`} title={machine}>
                <span className="seat-no">{pad(seat)}</span>
                <span className="seat-name">{item?.studentName || item?.name || t('Empty machine')}</span>
                <span className="seat-points">{machine}</span>
                {item ? <button className="seat-release" type="button" onClick={() => release(item)}>{t('Release')}</button> : null}
                <span className="seat-marker" />
              </div>
            ))}
          </div>
        ) : (
          <Empty description={t('No seats match this filter.')} />
        )}
        <div className="seat-note">{t('{0} machines · {1} signed in · {2}', total, online, cls || '—')}</div>
      </div>
    </section>
  );
}
