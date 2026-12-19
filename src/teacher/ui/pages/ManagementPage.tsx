import { App as AntApp, Button, Drawer, Input, InputNumber, Modal, Select, Tabs, Tag } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import type { CSSProperties } from 'react';
import { useSearchParams } from 'react-router-dom';
import { apiMessage } from '../../../shared/errors';
import { downloadBlob, formatElapsed, formatTime, pad, shortFingerprint } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import type { AccessCode, EnrollmentRequestInfo, PresenceInfo, StudentHistory, StudentInfo } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

type CodeState = AccessCode | null;
type PlacementState = { open: boolean; student: StudentInfo | null; classId?: number | undefined; seat?: number | undefined };

const EMPTY_PLACEMENT: PlacementState = { open: false, student: null };

export default function ManagementPage() {
  const { t } = useI18n();
  const { message, modal } = AntApp.useApp();
  const [searchParams, setSearchParams] = useSearchParams();
  const classId = useTeacherStore((s) => s.classId);
  const classes = useTeacherStore((s) => s.classes);
  const seatCount = useTeacherStore((s) => s.seatCount);
  const seatColumns = useTeacherStore((s) => s.seatColumns);
  const seatRows = useTeacherStore((s) => s.seatRows);
  const machineMap = useTeacherStore((s) => s.machineMap);
  const presence = useTeacherStore((s) => s.presence);
  const enrollmentRequests = useTeacherStore((s) => s.enrollmentRequests);
  const applyClassroom = useTeacherStore((s) => s.applyClassroom);

  const TABS = ['seats', 'machines', 'people', 'codes', 'requests'];
  const requestedTab = searchParams.get('tab') || 'seats';
  const legacyTab = requestedTab === 'classes' || requestedTab === 'students' ? 'people' : requestedTab;
  const tab = TABS.includes(legacyTab) ? legacyTab : 'seats';
  const setTab = (key: string) => {
    const next = new URLSearchParams(searchParams);
    next.set('tab', key);
    setSearchParams(next, { replace: true });
  };
  const [note, setNote] = useState('');
  const [rowsInput, setRowsInput] = useState(seatRows || 6);
  const [columnsInput, setColumnsInput] = useState(seatColumns || 10);
  const [hostnames, setHostnames] = useState<Record<number, string>>({});
  const [classModal, setClassModal] = useState({ open: false, id: 0, name: '', grade: '', room: '' });
  const [selectedClassId, setSelectedClassId] = useState<number>(0);
  const [classStudents, setClassStudents] = useState<StudentInfo[]>([]);
  const [studentsLoading, setStudentsLoading] = useState(false);
  const [placement, setPlacement] = useState<PlacementState>(EMPTY_PLACEMENT);
  const [nameEdits, setNameEdits] = useState<Record<number, string>>({});
  const [drawerStudentId, setDrawerStudentId] = useState<number>();
  const [history, setHistory] = useState<StudentHistory | null>(null);
  const [historyLoading, setHistoryLoading] = useState(false);
  const [historyTab, setHistoryTab] = useState('overview');
  const [code, setCode] = useState<CodeState>(null);
  const [codeTtl, setCodeTtl] = useState(15);
  const [tick, setTick] = useState(0);
  const [mapRequest, setMapRequest] = useState<EnrollmentRequestInfo | null>(null);
  const [mapSeat, setMapSeat] = useState(1);
  const [mapNote, setMapNote] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        applyClassroom(await API.classroom());
        await reloadMachines();
      } catch (err) {
        if (alive) setNote(apiMessage(err, t, API.base()));
      }
    })();
    return () => { alive = false; };
  }, [applyClassroom, t]);

  useEffect(() => {
    let alive = true;
    if (!selectedClassId) return;
    (async () => {
      setStudentsLoading(true);
      try {
        const data = await API.students(selectedClassId);
        if (!alive) return;
        setClassStudents(Array.isArray(data.students) ? data.students : []);
        useTeacherStore.setState({ students: Array.isArray(data.students) ? data.students : [] });
      } catch (err) {
        if (alive) setNote(apiMessage(err, t, API.base()));
      } finally {
        if (alive) setStudentsLoading(false);
      }
    })();
    return () => { alive = false; };
  }, [selectedClassId, t]);

  useEffect(() => {
    if (classId) setSelectedClassId((current) => current || Number(classId));
  }, [classId]);

  useEffect(() => {
    if (!code) return;
    const timer = window.setInterval(() => setTick((value) => value + 1), 1000);
    return () => window.clearInterval(timer);
  }, [code]);

  useEffect(() => {
    if (code && Date.parse(code.expiresAt) <= Date.now()) setCode(null);
  }, [code, tick]);

  useLosRefresh(useCallback((type: string) => {
    if (type.startsWith('enrollment') || type.startsWith('student') || type.startsWith('machine') || type.startsWith('mute')) {
      reloadMachines().catch(() => {});
      if (selectedClassId) reloadStudents(selectedClassId).catch(() => {});
    }
  }, [selectedClassId]));

  async function run(action: () => Promise<unknown>, success?: string) {
    try {
      const result = await action();
      if (success) message.success(success);
      return result ?? true;
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
      return undefined;
    }
  }

  async function reloadMachines() {
    const data = await API.machines();
    const list = Array.isArray(data.machines) ? data.machines : [];
    const known = new Map(useTeacherStore.getState().machineMap.map((item) => [Number(item.seat), item.hostname || '']));
    setHostnames((current) => {
      const edits: Record<number, string> = {};
      list.forEach((item) => {
        const seat = Number(item.seat);
        const remote = item.hostname || '';
        const local = current[seat];
        edits[seat] = local !== undefined && local !== (known.get(seat) ?? '') ? local : remote;
      });
      return edits;
    });
    useTeacherStore.setState({ machineMap: list });
  }

  async function reloadStudents(id = selectedClassId) {
    if (!id) return;
    const data = await API.students(id);
    setClassStudents(Array.isArray(data.students) ? data.students : []);
    useTeacherStore.setState({ students: Array.isArray(data.students) ? data.students : [] });
  }

  async function saveSeats() {
    if (!rowsInput || !columnsInput) return;
    if (await run(() => API.update({ seatRows: rowsInput, seatColumns: columnsInput }), t('ui.teacher.management.seatLayoutSaved'))) {
      applyClassroom(await API.classroom());
    }
  }

  async function saveRoster() {
    const list = Array.from({ length: seatCount || 60 }, (_, index) => (hostnames[index + 1] || '').trim());
    if (await run(() => API.saveRoster(list), t('ui.teacher.management.computerNamesSaved'))) {
      await reloadMachines();
      applyClassroom(await API.classroom());
    }
  }

  async function resetFingerprint(seat: number) {
    if (await run(() => API.resetMachineFingerprint(seat), t('ui.teacher.management.fingerprintReset'))) await reloadMachines();
  }

  function switchClass(id: number) {
    const target = classes.find((item) => Number(item.id) === Number(id));
    modal.confirm({
      title: t('ui.teacher.management.switchClassConfirm'),
      content: t('ui.teacher.management.switchClassHint'),
      okText: t('ui.teacher.management.switch'),
      cancelText: t('ui.common.cancel'),
      onOk: async () => {
        if (!(await run(() => API.update({ classId: id }), t('ui.session.classSwitched', target ? target.name : id)))) return;
        applyClassroom(await API.classroom());
        await Promise.all([reloadMachines(), reloadStudents(id)]);
      }
    });
  }

  async function deleteClass(id: number) {
    modal.confirm({
      title: t('ui.teacher.management.deleteClassConfirm'),
      content: t('ui.teacher.management.deleteClassHint'),
      okText: t('ui.common.delete'),
      okButtonProps: { danger: true },
      cancelText: t('ui.common.cancel'),
      onOk: async () => {
        if (await run(() => API.deleteClass(id), t('ui.teacher.management.classDeleted'))) applyClassroom(await API.classroom());
      }
    });
  }

  async function saveClass() {
    const payload = { name: classModal.name.trim(), grade: classModal.grade.trim(), room: classModal.room.trim() };
    if (!payload.name) { setNote(t('ui.teacher.management.enterClassName')); return; }
    const action = classModal.id ? () => API.updateClass(classModal.id, payload) : () => API.createClass(payload);
    if (await run(action, classModal.id ? t('ui.teacher.management.classSaved') : t('ui.teacher.management.classCreated'))) {
      setClassModal({ open: false, id: 0, name: '', grade: '', room: '' });
      applyClassroom(await API.classroom());
    }
  }

  async function saveName(id: number) {
    const name = (nameEdits[id] ?? classStudents.find((item) => Number(item.id) === id)?.name ?? '').trim();
    if (!name) { setNote(t('ui.teacher.management.enterStudentName')); return; }
    if (await run(() => API.updateStudent(id, name), t('ui.teacher.management.studentNameSaved'))) {
      setNameEdits((current) => {
        const next = { ...current };
        delete next[id];
        return next;
      });
      await reloadStudents();
      applyClassroom(await API.classroom());
    }
  }

  function openPlacement(student: StudentInfo) {
    setPlacement({ open: true, student, classId: Number(student.classId ?? selectedClassId), seat: Number(student.seat) });
  }

  async function savePlacement() {
    const student = placement.student;
    const classId = placement.classId;
    const seat = placement.seat;
    if (!student || !classId || !seat) {
      setNote(t('ui.teacher.management.chooseStudentClassSeat'));
      return;
    }
    if (await run(() => API.moveStudent(student.id, classId, seat), t('ui.teacher.management.studentMoved'))) {
      setPlacement(EMPTY_PLACEMENT);
      applyClassroom(await API.classroom());
      await reloadStudents();
    }
  }

  function deleteStudent(student: StudentInfo) {
    modal.confirm({
      title: t('ui.teacher.management.deleteStudentConfirm'),
      content: t('ui.teacher.management.deleteStudentHint'),
      okText: t('ui.common.delete'),
      okButtonProps: { danger: true },
      cancelText: t('ui.common.cancel'),
      onOk: async () => {
        if (await run(() => API.deleteStudent(student.id), t('ui.teacher.management.studentDeleted'))) {
          applyClassroom(await API.classroom());
          await reloadStudents();
        }
      }
    });
  }

  async function openHistory(studentId: number) {
    setDrawerStudentId(studentId);
    setHistory(null);
    setHistoryTab('overview');
    setHistoryLoading(true);
    try {
      setHistory(await API.studentHistory(studentId));
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
      setDrawerStudentId(undefined);
    } finally {
      setHistoryLoading(false);
    }
  }

  async function toggleCode() {
    if (busy) return;
    setBusy(true);
    try {
      if (code) {
        await API.revokeCode(code.id);
        setCode(null);
        setNote(t('ui.teacher.management.codeDiscarded'));
      } else {
        const created = await API.createCode(codeTtl);
        setCode(created);
        setNote(t('ui.teacher.management.enrollmentCodeShare'));
      }
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  async function copyCode() {
    if (!code) return;
    try {
      await navigator.clipboard.writeText(code.code);
      setNote(t('ui.teacher.management.codeCopied'));
    } catch (_) {
      setNote(t('ui.teacher.management.copyManually'));
    }
  }

  async function rejectRequest(id: number) {
    if (await run(() => API.rejectEnrollment(id), t('ui.teacher.management.requestRejected'))) applyClassroom(await API.classroom());
  }

  function openMap(request: EnrollmentRequestInfo) {
    const used = new Set(machineMap.filter((item) => item.hostname).map((item) => Number(item.seat)));
    let seat = 1;
    for (let index = 1; index <= (seatCount || 60); index++) {
      if (!used.has(index)) { seat = index; break; }
    }
    setMapSeat(seat);
    setMapNote('');
    setMapRequest(request);
  }

  async function confirmMap() {
    if (!mapRequest || !mapSeat) return;
    setBusy(true);
    try {
      await API.approveEnrollment(Number(mapRequest.id), mapSeat);
      setMapRequest(null);
      applyClassroom(await API.classroom());
      await reloadMachines();
      message.success(t('ui.teacher.management.computerMappedShort'));
    } catch (err) {
      setMapNote(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  const mappedHostname = (seat: number) => machineMap.find((item) => Number(item.seat) === seat)?.hostname || '';

  function kickStudent(item: PresenceInfo) {
    modal.confirm({
      title: t('ui.teacher.classroom.kickConfirm'),
      content: t('ui.teacher.classroom.releaseHint', item.studentName),
      okText: t('ui.teacher.classroom.kick'),
      cancelText: t('ui.common.cancel'),
      onOk: async () => {
        if (await run(() => API.releaseStudent(item.studentId), t('ui.teacher.classroom.kicked'))) {
          applyClassroom(await API.classroom());
          await reloadStudents();
        }
      }
    });
  }

  async function exportData() {
    const data = await run(() => API.exportData());
    if (!data) return;
    downloadBlob(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }), 'lessononside-export.json');
    setNote(t('ui.teacher.management.exportSaved'));
  }

  const signedIn = presence.slice().sort((a, b) => Number(a.seat) - Number(b.seat));
  const selectedClass = classes.find((item) => Number(item.id) === Number(selectedClassId));
  const canManageSelected = Number(selectedClassId) === Number(classId);

  const seatsTab = (
    <div className="manage-panel">
      <section className="card">
        <div className="card-head"><h2>{t('ui.teacher.management.seatTable')}</h2></div>
        <div className="settings-row">
          <strong>{t('ui.teacher.management.seatsInClassroom')}</strong>
          <div className="settings-control">
            <span>{t('ui.teacher.management.seatRows')}</span>
            <InputNumber min={1} max={Math.max(1, Math.floor(60 / (columnsInput || 1)))} value={rowsInput} onChange={(value) => setRowsInput(Number(value) || 0)} />
            <span>{t('ui.teacher.management.seatColumns')}</span>
            <InputNumber min={1} max={Math.max(1, Math.floor(60 / (rowsInput || 1)))} value={columnsInput} onChange={(value) => setColumnsInput(Number(value) || 0)} />
            <Button onClick={saveSeats}>{t('ui.common.save')}</Button>
          </div>
        </div>
      </section>
      <section className="card">
        <div className="card-head"><h2>{t('ui.common.signedIn')}</h2><span className="muted">{signedIn.length}</span></div>
        <div className="signed-list">
          {signedIn.map((item) => (
            <div className="signed-row" key={item.studentId}>
              <span className="signed-pc">PC-{pad(Number(item.seat))}</span>
              <span className="signed-name">{item.studentName}</span>
              <span className="signed-machine">{item.machine || ''}</span>
              <Button size="small" danger onClick={() => kickStudent(item)}>{t('ui.teacher.classroom.kick')}</Button>
            </div>
          ))}
          {!signedIn.length ? <p className="hint padded">{t('ui.teacher.classroom.noStudentsSignedIn')}</p> : null}
        </div>
      </section>
    </div>
  );

  const machinesTab = (
    <div className="manage-panel">
      <section className="card">
        <div className="card-head"><h2>{t('ui.teacher.management.computerMapping')}</h2><span className="muted">PC → {t('ui.teacher.management.noteName')} → {t('ui.common.fingerprint')}</span></div>
        <div className="table-wrap manage-table-wrap">
          <table className="record-table manage-table">
            <thead><tr><th>PC</th><th>{t('ui.teacher.management.noteName')}</th><th>{t('ui.common.fingerprint')}</th><th>{t('ui.common.updated')}</th><th /></tr></thead>
            <tbody>
              {machineMap.filter((item) => Number(item.seat) <= (seatCount || 60)).slice().sort((a, b) => Number(a.seat) - Number(b.seat)).map((item) => (
                <tr key={item.seat}>
                  <td className="rank">PC-{pad(item.seat)}</td>
                  <td>
                    <Input
                      value={hostnames[Number(item.seat)] ?? ''}
                      onChange={(event) => setHostnames((current) => ({ ...current, [Number(item.seat)]: event.target.value }))}
                    />
                  </td>
                  <td className="machine-fp">{item.fingerprint ? shortFingerprint(item.fingerprint) : t('ui.common.notEnrolled')}</td>
                  <td>{formatTime(item.fingerprintUpdatedAt)}</td>
                  <td><Button size="small" disabled={!item.fingerprint} onClick={() => resetFingerprint(Number(item.seat))}>{t('ui.teacher.management.resetFingerprint')}</Button></td>
                </tr>
              ))}
              {!machineMap.filter((item) => Number(item.seat) <= (seatCount || 60)).length ? <tr><td colSpan={5} className="hint">{t('ui.teacher.management.noComputersMapped')}</td></tr> : null}
            </tbody>
          </table>
        </div>
        <div className="inline-actions manage-actions">
          <Button type="primary" onClick={saveRoster}>{t('ui.teacher.management.saveNotes')}</Button>
          <span className="muted">{note}</span>
        </div>
      </section>
    </div>
  );

  const peopleTab = (
    <div className="manage-panel">
      <div className="people-layout">
        <section className="card people-classes">
          <div className="card-head">
            <h2>{t('ui.teacher.management.classList')}</h2>
            <div className="inline-actions">
              <Button onClick={exportData}>{t('ui.teacher.management.export')}</Button>
              <Button type="primary" onClick={() => setClassModal({ open: true, id: 0, name: '', grade: '', room: '' })}>{t('ui.teacher.management.newClass')}</Button>
            </div>
          </div>
          <div className="class-picker">
            {classes.map((item) => (
              <button
                key={item.id}
                type="button"
                className={`class-pick${Number(item.id) === Number(selectedClassId) ? ' active' : ''}`}
                onClick={() => setSelectedClassId((current) => (current === Number(item.id) ? 0 : Number(item.id)))}
              >
                <span className="class-pick-name">
                  {item.name}
                  {Number(item.id) === Number(classId) ? <Tag>{t('ui.common.current')}</Tag> : null}
                </span>
                <span className="class-pick-meta">
                  {item.grade || '—'} · {item.room || '—'} · {Object.keys(item.students || {}).length} {t('ui.teacher.management.students')}
                </span>
              </button>
            ))}
            {!classes.length ? <p className="hint padded">{t('ui.teacher.management.noClasses')}</p> : null}
          </div>
          {selectedClass ? (
            <div className="inline-actions class-actions">
              {Number(selectedClass.id) !== Number(classId) ? <Button size="small" onClick={() => switchClass(selectedClass.id)}>{t('ui.teacher.management.switch')}</Button> : null}
              <Button size="small" onClick={() => setClassModal({ open: true, id: selectedClass.id, name: selectedClass.name || '', grade: selectedClass.grade || '', room: selectedClass.room || '' })}>{t('ui.common.edit')}</Button>
              {Number(selectedClass.id) !== Number(classId) ? <Button size="small" danger onClick={() => deleteClass(selectedClass.id)}>{t('ui.common.delete')}</Button> : null}
            </div>
          ) : null}
        </section>

        {selectedClassId ? (
        <section className="card people-students">
          <div className="card-head">
            <h2>{selectedClass ? selectedClass.name : t('ui.teacher.management.studentList')}</h2>
          </div>
          <>
              {!canManageSelected ? <p className="hint padded">{t('ui.teacher.management.currentClassOnly')}</p> : null}
              <div className="table-wrap">
                <table className="record-table manage-table student-table">
                  <thead><tr><th>{t('ui.common.seat')}</th><th>{t('ui.common.student')}</th><th>{t('ui.common.machine')}</th><th>{t('ui.common.status')}</th><th>{t('ui.common.actions')}</th></tr></thead>
                  <tbody>
                    {classStudents.map((student) => {
                      const online = presence.find((item) => Number(item.studentId) === Number(student.id));
                      return (
                        <tr key={student.id}>
                          <td className="rank">{pad(student.seat)}</td>
                          <td>
                            <div className="student-name-cell">
                              <Input
                                value={nameEdits[student.id] ?? student.name}
                                disabled={!canManageSelected}
                                onChange={(event) => setNameEdits((current) => ({ ...current, [student.id]: event.target.value }))}
                                onPressEnter={() => saveName(student.id)}
                              />
                              <Button size="small" disabled={!canManageSelected} onClick={() => saveName(student.id)}>{t('ui.common.save')}</Button>
                            </div>
                          </td>
                          <td>{student.machine || '—'}{student.hostname ? <span className="muted"> · {student.hostname}</span> : null}</td>
                          <td>
                            {online ? <Tag>{t('ui.common.online')}</Tag> : <Tag>{t('ui.common.offline')}</Tag>}
                            {student.status && student.status !== 'active' ? <Tag>{student.status}</Tag> : null}
                          </td>
                          <td className="doc-actions">
                            <Button size="small" onClick={() => openHistory(Number(student.id))}>{t('ui.teacher.management.openDetail')}</Button>
                            <Button size="small" onClick={() => openPlacement(student)}>{t('ui.common.move')}</Button>
                            {online ? <Button size="small" onClick={() => kickStudent(online)}>{t('ui.teacher.classroom.kick')}</Button> : null}
                            <Button size="small" danger onClick={() => deleteStudent(student)}>{t('ui.common.delete')}</Button>
                          </td>
                        </tr>
                      );
                    })}
                    {!classStudents.length && !studentsLoading ? <tr><td colSpan={5} className="hint">{t('ui.common.noStudentsInClass')}</td></tr> : null}
                  </tbody>
                </table>
              </div>
          </>
        </section>
        ) : null}
      </div>
    </div>
  );

  const codesTab = (
    <div className="manage-panel">
      <section className="card">
        <div className="card-head"><h2>{t('ui.teacher.management.accessCodes')}</h2></div>
        <div className="settings-row">
          <div><strong>{t('ui.teacher.management.enrollmentCode')}</strong><p>{code ? t('ui.common.expiresAt', formatTime(code.expiresAt)) : t('ui.teacher.management.noActiveCode')}</p></div>
          <div className="settings-control">
            {code ? <code className="code-value">{code.code}</code> : null}
            {code ? <Button onClick={copyCode}>{t('ui.common.copy')}</Button> : null}
            <Select
              value={codeTtl}
              disabled={Boolean(code)}
              onChange={setCodeTtl}
              style={{ width: 100 }}
              options={[5, 15, 30, 60].map((value) => ({ value, label: t('ui.common.minutes', value) }))}
            />
            <Button loading={busy} onClick={toggleCode}>{code ? t('ui.common.discard') : t('ui.common.generate')}</Button>
          </div>
        </div>
      </section>
    </div>
  );

  const requestsTab = (
    <div className="manage-panel">
      <section className="card">
        <div className="card-head"><h2>{t('ui.teacher.management.enrollmentRequests')}</h2></div>
        <div className="request-list">
          {enrollmentRequests.map((request) => (
            <div className="request-row" key={request.id}>
              <div className="request-main">
                <strong>{request.hostname}</strong>
                <span>{shortFingerprint(request.fingerprint)} · {request.ip || '—'} · {formatTime(request.createdAt)}</span>
              </div>
              <div className="settings-control">
                <Button type="primary" onClick={() => openMap(request)}>{t('ui.common.approve')}</Button>
                <Button onClick={() => rejectRequest(Number(request.id))}>{t('ui.common.reject')}</Button>
              </div>
            </div>
          ))}
          {!enrollmentRequests.length ? <p className="hint padded">{t('ui.teacher.management.noPendingRequests')}</p> : null}
        </div>
      </section>
    </div>
  );

  const drawerSummary = history ? (
    <div className="drawer-summary">
      <div><span>{t('ui.common.class')}</span><strong>{history.student.className}</strong></div>
      <div><span>{t('ui.common.seat')}</span><strong>{pad(history.student.seat)}</strong></div>
      <div><span>{t('ui.common.machine')}</span><strong>{history.session?.machine || '—'}</strong></div>
      <div><span>{t('ui.common.loginTime')}</span><strong>{history.session ? formatTime(history.session.loginTime) : '—'}</strong></div>
      <div><span>{t('ui.common.points')}</span><strong>{history.student.points}</strong></div>
      <div>
        <span>{t('ui.teacher.management.muteStatus')}</span>
        <strong>{history.mute ? t('ui.common.mutedUntil', formatTime(history.mute.until)) : t('ui.teacher.management.notMuted')}</strong>
      </div>
    </div>
  ) : null;

  const drawerTabs = history ? [
    {
      key: 'overview',
      label: t('ui.teacher.management.overview'),
      children: (
        <div className="drawer-section">
          <h3>{t('ui.teacher.management.currentSession')}</h3>
          {history.session ? (
            <dl className="drawer-list">
              <div><dt>{t('ui.common.machine')}</dt><dd>{history.session.machine || '—'}</dd></div>
              <div><dt>{t('ui.common.loginTime')}</dt><dd>{formatTime(history.session.loginTime)}</dd></div>
              <div><dt>{t('ui.teacher.management.lastSeen')}</dt><dd>{formatTime(history.session.lastSeenAt)}</dd></div>
            </dl>
          ) : <p className="hint">{t('ui.teacher.management.noSession')}</p>}
          <h3>{t('ui.teacher.management.muteStatus')}</h3>
          {history.mute ? (
            <dl className="drawer-list">
              <div><dt>{t('ui.common.mutedUntil', formatTime(history.mute.until))}</dt><dd>{history.mute.reason || '—'}</dd></div>
            </dl>
          ) : <p className="hint">{t('ui.teacher.management.notMuted')}</p>}
          <h3>{t('ui.common.student')}</h3>
          <dl className="drawer-list">
            <div><dt>{t('ui.common.status')}</dt><dd>{history.student.status || '—'}</dd></div>
            <div><dt>{t('ui.teacher.management.lastSeen')}</dt><dd>{formatTime(history.student.lastSeenAt)}</dd></div>
            <div><dt>{t('ui.common.updated')}</dt><dd>{formatTime(history.student.createdAt)}</dd></div>
          </dl>
        </div>
      )
    },
    {
      key: 'guides',
      label: t('ui.teacher.management.guideHistory'),
      children: history.guides.length ? (
        <div className="table-wrap">
          <table className="record-table manage-table">
            <thead><tr><th>{t('ui.common.title')}</th><th>{t('ui.teacher.management.assignedAt')}</th><th>{t('ui.common.status')}</th><th>{t('ui.teacher.management.submittedAt')}</th></tr></thead>
            <tbody>
              {history.guides.map((item, index) => (
                <tr key={index}>
                  <td>{item.title}</td>
                  <td>{formatTime(item.assignedAt)}</td>
                  <td>{item.completed ? <Tag>{t('ui.common.completed')}</Tag> : <Tag>{t('ui.common.pending')}</Tag>}</td>
                  <td>{item.submittedAt ? formatTime(item.submittedAt) : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : <p className="hint">{t('ui.teacher.management.noGuideHistory')}</p>
    },
    {
      key: 'quizzes',
      label: t('ui.teacher.management.quizHistory'),
      children: history.quizzes.length ? (
        <div className="table-wrap">
          <table className="record-table manage-table">
            <thead><tr><th>{t('ui.common.title')}</th><th>{t('ui.teacher.management.assignedAt')}</th><th>{t('ui.common.score')}</th><th>{t('ui.teacher.management.submittedAt')}</th></tr></thead>
            <tbody>
              {history.quizzes.map((item, index) => (
                <tr key={index}>
                  <td>{item.title}</td>
                  <td>{formatTime(item.assignedAt)}</td>
                  <td>{item.score ?? '—'}</td>
                  <td>{item.submittedAt ? formatTime(item.submittedAt) : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : <p className="hint">{t('ui.teacher.management.noQuizHistory')}</p>
    },
    {
      key: 'typing',
      label: t('ui.teacher.management.typingHistory'),
      children: history.typing.length ? (
        <div className="table-wrap">
          <table className="record-table manage-table">
            <thead><tr><th>{t('ui.common.title')}</th><th>{t('ui.teacher.management.wpm')}</th><th>{t('ui.common.correct')}</th><th>{t('ui.common.error')}</th><th>{t('ui.teacher.management.elapsed')}</th><th>{t('ui.teacher.management.submittedAt')}</th></tr></thead>
            <tbody>
              {history.typing.map((item, index) => (
                <tr key={index}>
                  <td>{item.title}</td>
                  <td>{Number(item.wpm).toFixed(1)}</td>
                  <td>{item.correct}</td>
                  <td>{item.errors}</td>
                  <td>{formatElapsed(item.elapsedMs)}</td>
                  <td>{formatTime(item.submittedAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : <p className="hint">{t('ui.teacher.management.noTypingHistory')}</p>
    }
  ] : [];

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left"><h1>{t('ui.teacher.management.title')}</h1></div>
      </header>
      <div className="page-scroll manage-scroll">
        <Tabs
          activeKey={tab}
          onChange={setTab}
          items={[
            { key: 'seats', label: t('ui.teacher.management.seatTable'), children: seatsTab },
            { key: 'machines', label: t('ui.teacher.management.computerMapping'), children: machinesTab },
            { key: 'people', label: t('ui.teacher.management.people'), children: peopleTab },
            { key: 'codes', label: t('ui.teacher.management.accessCodes'), children: codesTab },
            { key: 'requests', label: t('ui.teacher.management.enrollmentRequests'), children: requestsTab }
          ]}
        />
        <div className="settings-note">{note}</div>
      </div>

      <Modal
        title={classModal.id ? t('ui.teacher.management.editClass') : t('ui.teacher.management.newClass')}
        open={classModal.open}
        onCancel={() => setClassModal({ open: false, id: 0, name: '', grade: '', room: '' })}
        onOk={saveClass}
        okText={classModal.id ? t('ui.common.save') : t('ui.common.create')}
        cancelText={t('ui.common.cancel')}
      >
        <div className="form-field"><label>{t('ui.common.className')}</label><Input value={classModal.name} onChange={(event) => setClassModal((current) => ({ ...current, name: event.target.value }))} placeholder={t('ui.common.className')} /></div>
        <div className="form-field"><label>{t('ui.teacher.management.grade')}</label><Input value={classModal.grade} onChange={(event) => setClassModal((current) => ({ ...current, grade: event.target.value }))} placeholder={t('ui.teacher.management.grade')} /></div>
        <div className="form-field"><label>{t('ui.teacher.management.room')}</label><Input value={classModal.room} onChange={(event) => setClassModal((current) => ({ ...current, room: event.target.value }))} placeholder={t('ui.teacher.management.room')} /></div>
      </Modal>

      <Modal
        title={t('ui.teacher.management.placeStudent')}
        open={placement.open}
        onCancel={() => setPlacement(EMPTY_PLACEMENT)}
        onOk={savePlacement}
        okText={t('ui.common.move')}
        cancelText={t('ui.common.cancel')}
      >
        <p className="hint">{placement.student ? `${pad(placement.student.seat)} · ${placement.student.name}` : ''}</p>
        <div className="form-field">
          <label>{t('ui.common.class')}</label>
          <Select
            style={{ width: '100%' }}
            value={placement.classId ?? null}
            onChange={(value) => setPlacement((current) => ({ ...current, classId: Number(value) }))}
            options={classes.map((item) => ({ value: item.id, label: item.name }))}
          />
        </div>
        <div className="form-field">
          <label>{t('ui.common.seat')}</label>
          <InputNumber min={1} max={60} style={{ width: '100%' }} value={placement.seat ?? null} onChange={(value) => setPlacement((current) => ({ ...current, seat: Number(value) || undefined }))} />
        </div>
      </Modal>

      <Modal
        title={t('ui.teacher.management.mapComputer')}
        open={Boolean(mapRequest)}
        onCancel={() => setMapRequest(null)}
        onOk={confirmMap}
        okText={t('ui.teacher.management.map')}
        cancelText={t('ui.common.cancel')}
        confirmLoading={busy}
      >
        <p className="hint">{mapRequest ? `${mapRequest.hostname} · ${shortFingerprint(mapRequest.fingerprint)}` : ''}</p>
        <p className="hint">{mappedHostname(mapSeat) ? t('ui.teacher.management.seatOccupied', pad(mapSeat), mappedHostname(mapSeat)) : t('ui.teacher.management.seatEmpty', pad(mapSeat))}</p>
        <div className="seat-grid map-grid" style={{ '--seat-cols': String(seatColumns || 10) } as CSSProperties}>
          {Array.from({ length: seatCount || 60 }, (_, index) => index + 1).map((seat) => (
            <button
              key={seat}
              type="button"
              className={`seat ${mappedHostname(seat) ? 'online' : 'empty'}${seat === mapSeat ? ' selected' : ''}`}
              onClick={() => setMapSeat(seat)}
            >
              <span className="seat-no">{pad(seat)}</span>
              <span className="seat-name">{mappedHostname(seat) || t('ui.common.emptyMachine')}</span>
            </button>
          ))}
        </div>
        <div className="settings-note">{mapNote}</div>
      </Modal>

      <Drawer
        title={history?.student?.name || t('ui.teacher.management.studentDetail')}
        open={drawerStudentId !== undefined}
        onClose={() => setDrawerStudentId(undefined)}
        width={560}
        className="student-drawer"
        destroyOnHidden
      >
        {historyLoading ? <p className="hint">{t('ui.common.loading')}</p> : null}
        {history ? (
          <>
            {drawerSummary}
            <Tabs activeKey={historyTab} onChange={setHistoryTab} items={drawerTabs} />
          </>
        ) : null}
      </Drawer>
    </section>
  );
}
