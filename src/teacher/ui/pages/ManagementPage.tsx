import { App as AntApp, Button, Input, InputNumber, Modal, Select, Tabs, Tag } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { apiMessage } from '../../../shared/errors';
import { downloadBlob, formatTime, pad, shortFingerprint } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

type CodeState = { id: number; code: string; expiresAt: string } | null;

export default function ManagementPage() {
  const { t } = useI18n();
  const { message, modal } = AntApp.useApp();
  const [searchParams, setSearchParams] = useSearchParams();
  const classId = useTeacherStore((s) => s.classId);
  const classes = useTeacherStore((s) => s.classes);
  const seatCount = useTeacherStore((s) => s.seatCount);
  const seatColumns = useTeacherStore((s) => s.seatColumns);
  const machineMap = useTeacherStore((s) => s.machineMap);
  const students = useTeacherStore((s) => s.students);
  const enrollmentRequests = useTeacherStore((s) => s.enrollmentRequests);
  const applyClassroom = useTeacherStore((s) => s.applyClassroom);

  const TABS = ['seats', 'classes', 'students', 'codes', 'requests'];
  const requestedTab = searchParams.get('tab') || 'seats';
  const tab = TABS.includes(requestedTab) ? requestedTab : 'seats';
  const setTab = (key: string) => {
    const next = new URLSearchParams(searchParams);
    next.set('tab', key);
    setSearchParams(next, { replace: true });
  };
  const [note, setNote] = useState('');
  const [countInput, setCountInput] = useState(seatCount || 60);
  const [columnsInput, setColumnsInput] = useState(seatColumns || 10);
  const [hostnames, setHostnames] = useState<Record<number, string>>({});
  const [classModal, setClassModal] = useState<{ open: boolean; id: number; name: string; grade: string; room: string }>({ open: false, id: 0, name: '', grade: '', room: '' });
  const [moveTarget, setMoveTarget] = useState(0);
  const [placementStudent, setPlacementStudent] = useState<number>();
  const [placementClass, setPlacementClass] = useState<number>();
  const [placementSeat, setPlacementSeat] = useState<number>();
  const [nameEdits, setNameEdits] = useState<Record<number, string>>({});
  const [code, setCode] = useState<CodeState>(null);
  const [codeTtl, setCodeTtl] = useState(15);
  const [tick, setTick] = useState(0);
  const [mapRequest, setMapRequest] = useState<any>(null);
  const [mapSeat, setMapSeat] = useState(1);
  const [mapNote, setMapNote] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        applyClassroom(await API.classroom());
        await reloadMachines();
        const studentData = await API.students();
        useTeacherStore.setState({ students: Array.isArray(studentData.students) ? studentData.students : [] });
      } catch (err: any) {
        if (alive) setNote(apiMessage(err, t, API.base()));
      }
    })();
    return () => { alive = false; };
  }, [applyClassroom, t]);

  useEffect(() => {
    if (!code) return;
    const timer = window.setInterval(() => setTick((value) => value + 1), 1000);
    return () => window.clearInterval(timer);
  }, [code]);

  useEffect(() => {
    if (code && Date.parse(code.expiresAt) <= Date.now()) setCode(null);
  }, [code, tick]);

  useLosRefresh(useCallback((type: string) => {
    if (type.startsWith('enrollment') || type.startsWith('student') || type.startsWith('machine')) {
      reloadMachines().catch(() => {});
      reloadStudents().catch(() => {});
    }
  }, []));

  async function run(action: () => Promise<any>, success?: string) {
    try {
      const result = await action();
      if (success) message.success(success);
      return result ?? true;
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
      return undefined;
    }
  }

  async function reloadMachines() {
    const data = await API.machines();
    const list = Array.isArray(data.machines) ? data.machines : [];
    const known = new Map(useTeacherStore.getState().machineMap.map((item: any) => [Number(item.seat), item.hostname || '']));
    setHostnames((current) => {
      const edits: Record<number, string> = {};
      list.forEach((item: any) => {
        const seat = Number(item.seat);
        const remote = item.hostname || '';
        const local = current[seat];
        edits[seat] = local !== undefined && local !== (known.get(seat) ?? '') ? local : remote;
      });
      return edits;
    });
    useTeacherStore.setState({ machineMap: list });
  }

  async function reloadStudents() {
    const data = await API.students();
    useTeacherStore.setState({ students: Array.isArray(data.students) ? data.students : [] });
  }

  async function saveSeats() {
    if (!countInput) return;
    if (await run(() => API.update({ seatCount: countInput, seatColumns: columnsInput || 10 }), 'Seat count saved.')) {
      applyClassroom(await API.classroom());
    }
  }

  async function saveRoster() {
    const list = Array.from({ length: seatCount || 60 }, (_, index) => (hostnames[index + 1] || '').trim());
    if (await run(() => API.saveRoster(list), 'Computer names saved.')) {
      await reloadMachines();
      applyClassroom(await API.classroom());
    }
  }

  async function resetFingerprint(seat: number) {
    if (await run(() => API.resetMachineFingerprint(seat), 'Fingerprint reset.')) await reloadMachines();
  }

  function switchClass(id: number) {
    const target = classes.find((item: any) => Number(item.id) === Number(id));
    modal.confirm({
      title: t('Switch class?'),
      content: t('Students in the current class will be signed out and the lesson will close.'),
      okText: t('Switch'),
      cancelText: t('Cancel'),
      onOk: async () => {
        if (!(await run(() => API.update({ classId: id }), t('Class switched to {0}.', target ? target.name : id)))) return;
        applyClassroom(await API.classroom());
        await Promise.all([reloadMachines(), reloadStudents()]);
      }
    });
  }

  async function deleteClass(id: number) {
    if (!window.confirm('Delete this class?')) return;
    if (moveTarget === id) { setNote('Choose a different class to move students to.'); return; }
    if (await run(() => API.deleteClass(id, moveTarget || undefined), 'Class deleted.')) applyClassroom(await API.classroom());
  }

  async function saveClass() {
    const payload = { name: classModal.name.trim(), grade: classModal.grade.trim(), room: classModal.room.trim() };
    if (!payload.name) { setNote('Enter a class name.'); return; }
    const action = classModal.id ? () => API.updateClass(classModal.id, payload) : () => API.createClass(payload);
    if (await run(action, classModal.id ? 'Class saved.' : 'Class created.')) {
      setClassModal({ open: false, id: 0, name: '', grade: '', room: '' });
      applyClassroom(await API.classroom());
    }
  }

  async function moveStudent() {
    if (!placementStudent || !placementClass || !placementSeat) { setNote('Choose a student, class and seat.'); return; }
    if (await run(() => API.moveStudent(placementStudent, placementClass, placementSeat), 'Student moved.')) {
      applyClassroom(await API.classroom());
      await reloadStudents();
    }
  }

  async function deleteStudent() {
    if (!placementStudent || !window.confirm('Delete this student?')) return;
    if (await run(() => API.deleteStudent(placementStudent), 'Student deleted.')) {
      applyClassroom(await API.classroom());
      await reloadStudents();
    }
  }

  async function saveName(id: number) {
    const name = (nameEdits[id] ?? students.find((item: any) => Number(item.id) === id)?.name ?? '').trim();
    if (!name) { setNote('Enter a student name.'); return; }
    if (await run(() => API.updateStudent(id, name), 'Student name saved.')) {
      await reloadStudents();
      applyClassroom(await API.classroom());
    }
  }

  async function toggleCode() {
    if (busy) return;
    setBusy(true);
    try {
      if (code) {
        await API.revokeCode(code.id);
        setCode(null);
        setNote('Code discarded.');
      } else {
        const created = await API.createCode(codeTtl);
        setCode(created);
        setNote('Give this code to students on their own machines.');
      }
    } catch (err: any) {
      setNote(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  async function copyCode() {
    if (!code) return;
    try {
      await navigator.clipboard.writeText(code.code);
      setNote('Code copied.');
    } catch (_) {
      setNote('Select and copy the code manually.');
    }
  }

  async function rejectRequest(id: number) {
    if (await run(() => API.rejectEnrollment(id), 'Request rejected.')) applyClassroom(await API.classroom());
  }

  function openMap(request: any) {
    const used = new Set(machineMap.filter((item: any) => item.hostname).map((item: any) => Number(item.seat)));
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
      message.success('Computer mapped.');
    } catch (err: any) {
      setMapNote(apiMessage(err, t, API.base()));
    } finally {
      setBusy(false);
    }
  }

  const mappedHostname = (seat: number) => machineMap.find((item: any) => Number(item.seat) === seat)?.hostname || '';

  const seatsTab = (
    <div className="manage-panel">
      <section className="card">
        <div className="card-head"><h3>Seat table</h3></div>
        <div className="settings-row">
          <div><strong>Seats in the classroom</strong><p>How many seats the seat table shows.</p></div>
          <div className="settings-control">
            <span>Seats</span>
            <InputNumber min={1} max={60} value={countInput} onChange={(value) => setCountInput(Number(value) || 0)} />
            <span>Columns</span>
            <InputNumber min={1} max={20} value={columnsInput} onChange={(value) => setColumnsInput(Number(value) || 10)} />
            <Button onClick={saveSeats}>Save</Button>
          </div>
        </div>
      </section>
      <section className="card">
        <div className="card-head"><h3>Computer mapping</h3><span className="muted">Seat → computer name → fingerprint</span></div>
        <div className="table-wrap manage-table-wrap">
          <table className="record-table manage-table">
            <thead><tr><th className="rank">Seat</th><th>Computer name</th><th>Fingerprint</th><th>Updated</th><th /></tr></thead>
            <tbody>
              {machineMap.filter((item: any) => Number(item.seat) <= (seatCount || 60)).map((item: any) => (
                <tr key={item.seat}>
                  <td className="rank">{pad(item.seat)}</td>
                  <td>
                    <Input
                      value={hostnames[Number(item.seat)] ?? ''}
                      placeholder={`PC-${pad(item.seat)}`}
                      onChange={(event) => setHostnames((current) => ({ ...current, [Number(item.seat)]: event.target.value }))}
                    />
                  </td>
                  <td className="machine-fp">{item.fingerprint ? shortFingerprint(item.fingerprint) : t('Not enrolled')}</td>
                  <td>{formatTime(item.fingerprintUpdatedAt)}</td>
                  <td><Button size="small" onClick={() => resetFingerprint(Number(item.seat))}>Reset fingerprint</Button></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <div className="inline-actions manage-actions">
          <Button type="primary" onClick={saveRoster}>Save names</Button>
          <span className="muted">{note}</span>
        </div>
      </section>
    </div>
  );

  const classesTab = (
    <div className="manage-panel">
      <section className="card">
        <div className="card-head">
          <h3>Classes</h3>
          <div className="inline-actions">
            <Button onClick={exportData}>Export</Button>
            <Button type="primary" onClick={() => setClassModal({ open: true, id: 0, name: '', grade: '', room: '' })}>New class</Button>
          </div>
        </div>
        <div className="table-wrap">
          <table className="record-table manage-table">
            <thead><tr><th>Class</th><th>Grade</th><th>Room</th><th className="num">Students</th><th /></tr></thead>
            <tbody>
              {classes.map((item: any) => (
                <tr key={item.id}>
                  <td><strong>{item.name}</strong>{item.id === classId ? <Tag style={{ marginLeft: 8 }}>Current</Tag> : null}</td>
                  <td>{item.grade || '—'}</td>
                  <td>{item.room || '—'}</td>
                  <td className="num">{Object.keys(item.students || {}).length}</td>
                  <td className="doc-actions">
                    {item.id === classId ? null : <Button size="small" onClick={() => switchClass(item.id)}>Switch</Button>}
                    <Button size="small" onClick={() => setClassModal({ open: true, id: item.id, name: item.name || '', grade: item.grade || '', room: item.room || '' })}>Edit</Button>
                    {item.id === classId ? null : <Button size="small" danger onClick={() => deleteClass(item.id)}>Delete</Button>}
                  </td>
                </tr>
              ))}
              {!classes.length ? <tr><td colSpan={5} className="hint">No classes yet.</td></tr> : null}
            </tbody>
          </table>
        </div>
        <div className="settings-row">
          <div><strong>Move students to</strong><p>Used when deleting a class that still has students.</p></div>
          <Select
            value={moveTarget}
            onChange={setMoveTarget}
            style={{ minWidth: 180 }}
            options={[{ value: 0, label: 'Do not move' }, ...classes.map((item: any) => ({ value: item.id, label: item.name + (item.id === classId ? ' (current)' : '') }))]}
          />
        </div>
      </section>
    </div>
  );

  const studentsTab = (
    <div className="manage-panel">
      <section className="card">
        <div className="card-head"><h3>Students</h3><Button onClick={reloadStudents}>Reload</Button></div>
        <p className="hint">Names apply immediately. Correct them here; students cannot change their own name.</p>
        <div className="settings-row">
          <div><strong>Placement</strong><p>Move the selected student to another class or seat, or delete the account.</p></div>
          <div className="settings-control">
            <Select
              style={{ minWidth: 160 }}
              placeholder="Student"
              value={placementStudent}
              onChange={setPlacementStudent}
              options={students.map((item: any) => ({ value: item.id, label: `${pad(item.seat)} · ${item.name}` }))}
            />
            <Select
              style={{ minWidth: 140 }}
              placeholder="Class"
              value={placementClass}
              onChange={setPlacementClass}
              options={classes.map((item: any) => ({ value: item.id, label: item.name }))}
            />
            <InputNumber min={1} max={60} placeholder="Seat" value={placementSeat} onChange={(value) => setPlacementSeat(Number(value) || undefined)} />
            <Button onClick={moveStudent}>Move</Button>
            <Button danger onClick={deleteStudent}>Delete</Button>
          </div>
        </div>
        <div className="name-list">
          {students.map((student: any) => (
            <div className="name-row" key={student.id}>
              <span className="name-seat">{pad(student.seat)}</span>
              <Input
                value={nameEdits[student.id] ?? student.name}
                placeholder="Student name"
                onChange={(event) => setNameEdits((current) => ({ ...current, [student.id]: event.target.value }))}
              />
              <Button onClick={() => saveName(student.id)}>Save</Button>
            </div>
          ))}
          {!students.length ? <p className="hint">No students registered yet.</p> : null}
        </div>
      </section>
    </div>
  );

  const codesTab = (
    <div className="manage-panel">
      <section className="card">
        <div className="card-head"><h3>Access codes</h3></div>
        <div className="settings-row">
          <div><strong>Class enrollment code</strong><p>{code ? t('Expires at {0}', formatTime(code.expiresAt)) : 'No active code.'}</p></div>
          <div className="settings-control">
            {code ? <code className="code-value">{code.code}</code> : null}
            {code ? <Button onClick={copyCode}>Copy</Button> : null}
            <Select
              value={codeTtl}
              disabled={Boolean(code)}
              onChange={setCodeTtl}
              style={{ width: 100 }}
              options={[5, 15, 30, 60].map((value) => ({ value, label: `${value} min` }))}
            />
            <Button loading={busy} onClick={toggleCode}>{code ? 'Discard' : 'Generate'}</Button>
          </div>
        </div>
      </section>
    </div>
  );

  const requestsTab = (
    <div className="manage-panel">
      <section className="card">
        <div className="card-head"><h3>Enrollment requests</h3></div>
        <div className="request-list">
          {enrollmentRequests.map((request: any) => (
            <div className="request-row" key={request.id}>
              <div className="request-main">
                <strong>{request.hostname}</strong>
                <span>{shortFingerprint(request.fingerprint)} · {request.ip || '—'} · {formatTime(request.createdAt)}</span>
              </div>
              <div className="settings-control">
                <Button type="primary" onClick={() => openMap(request)}>Approve</Button>
                <Button onClick={() => rejectRequest(Number(request.id))}>Reject</Button>
              </div>
            </div>
          ))}
          {!enrollmentRequests.length ? <p className="hint padded">No pending requests.</p> : null}
        </div>
      </section>
    </div>
  );

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left"><h1>Management</h1><span className="muted">Seats, classes, students, codes and requests</span></div>
      </header>
      <Tabs
        activeKey={tab}
        onChange={setTab}
        items={[
          { key: 'seats', label: 'Seat table', children: seatsTab },
          { key: 'classes', label: 'Classes', children: classesTab },
          { key: 'students', label: 'Students', children: studentsTab },
          { key: 'codes', label: 'Codes', children: codesTab },
          { key: 'requests', label: 'Requests', children: requestsTab }
        ]}
      />
      <div className="page-scroll manage-scroll">
        <div className="settings-note">{note}</div>
      </div>

      <Modal
        title={classModal.id ? 'Edit class' : 'New class'}
        open={classModal.open}
        onCancel={() => setClassModal({ open: false, id: 0, name: '', grade: '', room: '' })}
        onOk={saveClass}
        okText={classModal.id ? 'Save' : 'Create'}
      >
        <div className="form-field"><label>Class name</label><Input value={classModal.name} onChange={(event) => setClassModal((current) => ({ ...current, name: event.target.value }))} placeholder="Class 03" /></div>
        <div className="form-field"><label>Grade</label><Input value={classModal.grade} onChange={(event) => setClassModal((current) => ({ ...current, grade: event.target.value }))} placeholder="Grade" /></div>
        <div className="form-field"><label>Room</label><Input value={classModal.room} onChange={(event) => setClassModal((current) => ({ ...current, room: event.target.value }))} placeholder="Room" /></div>
      </Modal>

      <Modal
        title="Map computer to seat"
        open={Boolean(mapRequest)}
        onCancel={() => setMapRequest(null)}
        onOk={confirmMap}
        okText="Map"
        confirmLoading={busy}
      >
        <p className="hint">{mapRequest ? `${mapRequest.hostname} · ${shortFingerprint(mapRequest.fingerprint)}` : ''}</p>
        <p className="hint">{mappedHostname(mapSeat) ? `Seat ${pad(mapSeat)} already has ${mappedHostname(mapSeat)}. Its binding will be replaced.` : `Seat ${pad(mapSeat)} is empty.`}</p>
        <div className="seat-grid map-grid" style={{ ['--seat-cols' as any]: '10' }}>
          {Array.from({ length: seatCount || 60 }, (_, index) => index + 1).map((seat) => (
            <button
              key={seat}
              type="button"
              className={`seat ${mappedHostname(seat) ? 'online' : 'empty'}${seat === mapSeat ? ' selected' : ''}`}
              onClick={() => setMapSeat(seat)}
            >
              <span className="seat-no">{pad(seat)}</span>
              <span className="seat-name">{mappedHostname(seat) || t('Empty machine')}</span>
              <span className="seat-marker" />
            </button>
          ))}
        </div>
        <div className="settings-note">{mapNote}</div>
      </Modal>
    </section>
  );

  async function exportData() {
    const data = await run(() => API.exportData());
    if (!data) return;
    downloadBlob(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }), 'lessononside-export.json');
    setNote('Export saved.');
  }
}
