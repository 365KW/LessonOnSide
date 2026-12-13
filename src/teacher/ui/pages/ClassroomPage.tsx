import { App as AntApp, Button, Empty, Input, Modal, Select } from 'antd';
import type { TextAreaRef } from 'antd/es/input/TextArea';
import { useEffect, useMemo, useRef, useState } from 'react';
import type { CSSProperties } from 'react';
import { useI18n } from '../../../shared/i18n';
import { instructionHtml } from '../../../shared/instruction';
import { apiMessage } from '../../../shared/errors';
import { pad } from '../../../shared/format';
import type { ClassroomSnapshot, PresenceInfo } from '../../../shared/types';
import { API } from '../api';
import { seatLayout } from '../seatOrder';
import { useTeacherStore } from '../store';

const DESC_LINKS: [string, string][] = [
  ['Guide', 'guide'],
  ['Testing', 'testing'],
  ['Typing', 'typing'],
  ['Home', 'home'],
  ['Profile', 'profile']
];

export default function ClassroomPage() {
  const { t } = useI18n();
  const { message, modal } = AntApp.useApp();
  const cls = useTeacherStore((s) => s.cls);
  const classId = useTeacherStore((s) => s.classId);
  const classes = useTeacherStore((s) => s.classes);
  const seatCount = useTeacherStore((s) => s.seatCount);
  const seatColumns = useTeacherStore((s) => s.seatColumns);
  const seatRows = useTeacherStore((s) => s.seatRows);
  const seatHostnames = useTeacherStore((s) => s.seatHostnames);
  const machines = useTeacherStore((s) => s.machines);
  const presence = useTeacherStore((s) => s.presence);
  const lessonActive = useTeacherStore((s) => s.lessonActive);
  const lessonTopic = useTeacherStore((s) => s.lessonTopic);
  const applyClassroom = useTeacherStore((s) => s.applyClassroom);
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);
  const [topic, setTopic] = useState(lessonTopic);
  const [descOpen, setDescOpen] = useState(false);
  const areaRef = useRef<TextAreaRef>(null);

  useEffect(() => { setTopic(lessonTopic); }, [lessonTopic]);

  const total = useMemo(() => {
    const highest = presence.reduce((max, item) => Math.max(max, Number(item.seat) || 0), 0);
    return Math.max(seatCount || 60, highest);
  }, [presence, seatCount]);

  const presenceForSeat = (seat: number): PresenceInfo | null => presence.find((item) => Number(item.seat) === seat) || null;

  const layout = useMemo(
    () => seatLayout(total, seatColumns || 10, seatRows),
    [total, seatColumns, seatRows]
  );
  const { columns, rows: rowCount, positions } = layout;

  const seatTracks = useMemo(() => {
    const tracks: string[] = [];
    for (let col = 0; col < columns; col++) tracks.push('minmax(0,1fr)');
    return tracks.join(' ');
  }, [columns]);

  const seats = useMemo(() => {
    const q = query.trim().toLowerCase();
    const rows: { seat: number; presence: PresenceInfo | null; machine: string; hostname: string; row: number; col: number }[] = [];
    for (const [seat, position] of positions) {
      const item = presenceForSeat(seat);
      const machine = item?.machine || (machines && machines[seat - 1]) || `Machine ${pad(seat)}`;
      const hostname = seatHostnames[seat] || '';
      const name = item?.studentName || '';
      if (q && !(name.toLowerCase().includes(q) || machine.toLowerCase().includes(q) || hostname.toLowerCase().includes(q) || String(seat) === q || pad(seat) === q)) continue;
      rows.push({ seat, presence: item, machine, hostname, ...position });
    }
    return rows;
  }, [query, positions, presence, machines, seatHostnames, t]);

  const online = useMemo(() => Array.from({ length: total }, (_, i) => i + 1).filter((seat) => presenceForSeat(seat)).length, [total, presence]);

  async function run(action: () => Promise<ClassroomSnapshot>, success: string) {
    if (busy) return;
    setBusy(true);
    try {
      applyClassroom(await action());
      message.success(success);
    } catch (err) {
      message.error(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  function switchClass(value: number) {
    const target = classes.find((item) => Number(item.id) === Number(value));
    if (Number(value) === Number(classId)) return;
    modal.confirm({
      title: t('ui.teacher.management.switchClassConfirm'),
      content: t('ui.teacher.management.switchClassHint'),
      okText: t('ui.teacher.management.switch'),
      cancelText: t('ui.common.cancel'),
      onOk: () => run(() => API.update({ classId: value }), t('ui.session.classSwitched', target ? target.name : value))
    });
  }

  function saveTopic() {
    if (topic.trim() === lessonTopic) return;
    run(() => API.update({ lessonTopic: topic.trim() }), t('ui.common.saved'));
  }

  function openDescription() {
    setTopic(lessonTopic);
    setDescOpen(true);
  }

  function insertLink(target: string, label: string) {
    const snippet = `[${t(label)}](${target})`;
    const area = areaRef.current?.resizableTextArea?.textArea as HTMLTextAreaElement | undefined;
    const value = topic;
    if (!area || document.activeElement !== area) {
      setTopic(`${value}${value && !value.endsWith('\n') ? '\n' : ''}${snippet}`);
      return;
    }
    const start = area.selectionStart ?? value.length;
    const end = area.selectionEnd ?? value.length;
    setTopic(`${value.slice(0, start)}${snippet}${value.slice(end)}`);
    requestAnimationFrame(() => {
      area.focus();
      area.setSelectionRange(start + snippet.length, start + snippet.length);
    });
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left"><h1>{t('ui.common.classroom')}</h1></div>
        <div className="page-bar-actions">
          <Button onClick={openDescription}>{t('ui.teacher.classroom.courseDescription')}</Button>
          {lessonActive ? (
            <Button danger loading={busy} onClick={() => run(() => API.endLesson(), t('ui.session.lessonOffHint'))}>{t('ui.teacher.classroom.endLesson')}</Button>
          ) : (
            <Button type="primary" loading={busy} onClick={() => run(() => API.startLesson(), t('ui.session.lessonOnWithTime', cls))}>{t('ui.teacher.classroom.startLesson')}</Button>
          )}
        </div>
      </header>

      <div className="class-session session-controls">
        <label>
          <span>{t('ui.common.class')}</span>
          <Select
            value={classId || null}
            style={{ minWidth: 180 }}
            onChange={switchClass}
            options={classes.filter((item) => item && item.id).map((item) => ({ value: item.id, label: item.name }))}
          />
        </label>
      </div>

      <div className="page-scroll">
        <div className="seat-toolbar">
          <Input.Search allowClear value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t('ui.teacher.classroom.search')} style={{ maxWidth: 320 }} />
        </div>
        {seats.length ? (
          <div className="seat-grid seat-grid-aisles" data-columns={columns} data-rows={rowCount} style={{ '--seat-tracks': seatTracks } as CSSProperties}>
            {seats.map(({ seat, presence: item, machine, hostname, row, col }) => (
              <div
                key={seat}
                className={`seat ${item ? 'online' : 'empty'}`}
                style={{ gridColumn: col + 1, gridRow: row + 1 }}
                title={hostname ? `${hostname} · ${machine}` : machine}
                aria-label={`${t('ui.common.seat')} ${pad(seat)} · ${item ? t('ui.common.signedIn') : t('ui.common.emptyMachine')} · ${machine}`}
              >
                <span className="seat-no">PC-{pad(seat)}</span>
                <span className="seat-name">{item?.studentName || hostname || t('ui.common.emptyMachine')}</span>
                <span className="seat-points">{hostname}</span>
              </div>
            ))}
          </div>
        ) : (
          <Empty description={t('ui.teacher.classroom.noSeatsMatch')} />
        )}
        <div className="seat-note">{t('ui.teacher.classroom.machinesSummary', online)}</div>
      </div>

      <Modal
        open={descOpen}
        title={t('ui.teacher.classroom.courseDescription')}
        okText={t('ui.common.save')}
        cancelText={t('ui.common.cancel')}
        okButtonProps={{ disabled: topic.trim() === lessonTopic }}
        onCancel={() => setDescOpen(false)}
        onOk={() => { saveTopic(); setDescOpen(false); }}
        width={640}
      >
        <div className="desc-editor">
          <div className="desc-links">
            <span>{t('ui.teacher.classroom.insertLink')}</span>
            {DESC_LINKS.map(([label, target]) => (
              <button key={target} type="button" className="instruction-link" onClick={() => insertLink(target, label)}>{t(label)}</button>
            ))}
          </div>
          <Input.TextArea
            ref={areaRef}
            value={topic}
            onChange={(event) => setTopic(event.target.value)}
            placeholder={t('ui.teacher.classroom.featureModulesHint')}
            autoSize={{ minRows: 5, maxRows: 12 }}
          />
          <div className="desc-preview-label">{t('ui.common.preview')}</div>
          <div className="instruction-rendered markdown-body desc-preview">
            {topic.trim()
              ? <div dangerouslySetInnerHTML={{ __html: instructionHtml(topic) }} />
              : <span className="hint">{t('ui.teacher.classroom.noCourseDescription')}</span>}
          </div>
        </div>
      </Modal>
    </section>
  );
}
