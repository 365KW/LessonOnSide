import { App as AntApp, Button, Empty, Input, Select } from 'antd';
import { useMemo, useState } from 'react';
import { useI18n } from '../../../shared/i18n';
import { apiMessage } from '../../../shared/errors';
import { pad } from '../../../shared/format';
import { API } from '../api';
import { useTeacherStore } from '../store';

export default function ClassroomPage() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const cls = useTeacherStore((s) => s.cls);
  const classId = useTeacherStore((s) => s.classId);
  const classes = useTeacherStore((s) => s.classes);
  const seatCount = useTeacherStore((s) => s.seatCount);
  const seatColumns = useTeacherStore((s) => s.seatColumns);
  const machines = useTeacherStore((s) => s.machines);
  const presence = useTeacherStore((s) => s.presence);
  const lessonActive = useTeacherStore((s) => s.lessonActive);
  const applyClassroom = useTeacherStore((s) => s.applyClassroom);
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);

  const total = useMemo(() => {
    const highest = presence.reduce((max: number, item: any) => Math.max(max, Number(item.seat) || 0), 0);
    return Math.max(seatCount || 60, highest);
  }, [presence, seatCount]);

  const presenceForSeat = (seat: number) => presence.find((item: any) => Number(item.seat) === seat && (!item.className || item.className === cls)) || null;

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
  }, [query, total, presence, machines, cls]);

  const online = useMemo(() => Array.from({ length: total }, (_, i) => i + 1).filter((seat) => presenceForSeat(seat)).length, [total, presence, cls]);

  async function run(action: () => Promise<any>, success: string) {
    if (busy) return;
    setBusy(true);
    try {
      applyClassroom(await action());
      message.success(success);
    } catch (err: any) {
      message.error(apiMessage(err, t, API.base()));
      if (err && err.status === 401) window.dispatchEvent(new Event('los:session-expired'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left"><h1>{t('Classroom')}</h1></div>
        <div className="page-bar-actions">
          {lessonActive ? (
            <Button danger loading={busy} onClick={() => run(() => API.endLesson(), t('ui.classroom.lesson_status_ended'))}>{t('End lesson')}</Button>
          ) : (
            <Button type="primary" loading={busy} onClick={() => run(() => API.startLesson(), t('ui.classroom.lesson_status_active', cls))}>{t('Start lesson')}</Button>
          )}
        </div>
      </header>

      <div className="class-session session-controls">
        <label>
          <span>{t('Class')}</span>
          <Select
            value={classId || undefined}
            style={{ minWidth: 180 }}
            onChange={(value) => run(() => API.update({ classId: value }), t('ui.classroom.class_switched', cls))}
            options={classes.filter((item: any) => item && item.id).map((item: any) => ({ value: item.id, label: item.name }))}
          />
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
                <span className="seat-name">{item?.studentName || item?.name || t('ui.status.empty_seat')}</span>
                <span className="seat-points">{machine}</span>
                <span className="seat-marker" />
              </div>
            ))}
          </div>
        ) : (
          <Empty description={t('No seats match this filter.')} />
        )}
        <div className="seat-note">{t('ui.status.seat_summary', total, online, cls || '—')}</div>
      </div>
    </section>
  );
}
