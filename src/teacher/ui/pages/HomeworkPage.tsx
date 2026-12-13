import { App as AntApp, Button, Empty, Spin, Tag } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import { apiMessage } from '../../../shared/errors';
import { downloadBlob, formatFileSize, formatTime } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import type { HomeworkInfo, HomeworkSubmissionRow } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';
import { useTeacherStore } from '../store';

export default function HomeworkPage() {
  const { t } = useI18n();
  const { message, modal } = AntApp.useApp();
  const classId = useTeacherStore((s) => s.classId);
  const [list, setList] = useState<HomeworkInfo[]>([]);
  const [selected, setSelected] = useState<HomeworkInfo | null>(null);
  const [submissions, setSubmissions] = useState<HomeworkSubmissionRow[]>([]);
  const [loading, setLoading] = useState(false);
  const [note, setNote] = useState('');

  const load = useCallback(async (target: number) => {
    if (!target || !API.token) return;
    setLoading(true);
    try {
      const data = await API.homework(target);
      const items = Array.isArray(data.homework) ? data.homework : [];
      setList(items);
      setSelected((current) => items.find((item) => item.id === current?.id) || items[0] || null);
      setNote('');
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    } finally {
      setLoading(false);
    }
  }, [t]);

  const loadSubmissions = useCallback(async (id: number) => {
    if (!id || !API.token) {
      setSubmissions([]);
      return;
    }
    try {
      const data = await API.homeworkSubmissions(id);
      setSubmissions(Array.isArray(data.submissions) ? data.submissions : []);
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }, [t]);

  useEffect(() => { load(classId); }, [classId, load]);
  useEffect(() => { loadSubmissions(selected?.id || 0); }, [selected?.id, loadSubmissions]);
  useLosRefresh(useCallback((type: string) => {
    if (type !== 'homework.updated') return;
    load(classId);
    if (selected?.id) loadSubmissions(selected.id);
  }, [classId, selected?.id, load, loadSubmissions]));

  async function createHomework() {
    const title = `${t('ui.common.homework')} ${new Date().toLocaleString()}`;
    try {
      await API.createHomework({ title });
      message.success(t('ui.teacher.homework.created'));
      await load(classId);
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  async function toggleStatus(item: HomeworkInfo) {
    try {
      await API.updateHomework(item.id, { status: item.status === 'open' ? 'closed' : 'open' });
      message.success(t('ui.teacher.homework.updated'));
      await load(classId);
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  function remove(item: HomeworkInfo) {
    modal.confirm({
      title: t('ui.teacher.homework.deleteTitle'),
      content: t('ui.teacher.homework.deleteConfirm', item.title),
      okText: t('ui.common.delete'),
      okButtonProps: { danger: true },
      cancelText: t('ui.common.cancel'),
      onOk: async () => {
        try {
          await API.deleteHomework(item.id);
          message.success(t('ui.teacher.homework.deleted'));
          await load(classId);
        } catch (err) {
          setNote(apiMessage(err, t, API.base()));
        }
      }
    });
  }

  async function download(submissionId: number, filename: string) {
    try {
      downloadBlob(await API.downloadSubmission(submissionId), filename);
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left">
          <h1>{t('ui.common.homework')}</h1>
        </div>
      </header>

      <div className="page-scroll homework-page">
        {note ? <div className="settings-note">{note}</div> : null}
        <div className="homework-grid">
          <section className="card homework-list-card">
            <div className="card-head">
              <h2>{t('ui.teacher.homework.list')}</h2>
              <span className="muted">{list.length}</span>
            </div>

            <div className="homework-form">
              <Button type="primary" onClick={createHomework}>{t('ui.teacher.homework.create')}</Button>
            </div>

            {loading ? <Spin /> : list.length ? (
              <div className="homework-items">
                {list.map((item) => (
                  <div className={`homework-item${selected?.id === item.id ? ' active' : ''}`} key={item.id}>
                    <button type="button" className="homework-item-main" onClick={() => setSelected(item)}>
                      <strong>{item.title}</strong>
                      <span className="muted">
                        {t('ui.teacher.homework.counts', item.submittedCount, item.studentCount)}
                      </span>
                    </button>
                    <div className="homework-item-side">
                      <Tag {...(item.status === 'open' ? { color: 'green' } : {})}>
                        {t(item.status === 'open' ? 'ui.teacher.homework.statusOpen' : 'ui.teacher.homework.statusClosed')}
                      </Tag>
                      <div className="doc-actions">
                        <button type="button" onClick={() => toggleStatus(item)}>
                          {t(item.status === 'open' ? 'ui.teacher.homework.close' : 'ui.teacher.homework.reopen')}
                        </button>
                        <button type="button" className="danger" onClick={() => remove(item)}>{t('ui.common.delete')}</button>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            ) : <Empty description={t('ui.teacher.homework.empty')} />}
          </section>

          <section className="card homework-detail-card">
            <div className="card-head">
              <h2>{t('ui.teacher.homework.submissions')}</h2>
              <span className="muted">{selected ? selected.title : ''}</span>
            </div>
            {selected ? (
              <div className="table-scroll">
                <table className="record-table">
                  <thead>
                    <tr>
                      <th>{t('ui.teacher.homework.seat')}</th>
                      <th>{t('ui.teacher.homework.student')}</th>
                      <th>{t('ui.teacher.homework.status')}</th>
                      <th>{t('ui.teacher.homework.file')}</th>
                      <th>{t('ui.teacher.homework.size')}</th>
                      <th>{t('ui.teacher.homework.time')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {submissions.map((item) => (
                      <tr key={item.studentId}>
                        <td className="rank">{item.seat}</td>
                        <td className="student">{item.studentName}</td>
                        <td>
                          <Tag {...(item.submitted ? { color: 'green' } : {})}>
                            {t(item.submitted ? 'ui.teacher.homework.submitted' : 'ui.teacher.homework.notSubmitted')}
                          </Tag>
                        </td>
                        <td>
                          {item.submitted ? (
                            <button type="button" className="link-btn" onClick={() => download(item.submissionId ?? 0, item.filename ?? '')}>
                              {item.filename}
                            </button>
                          ) : '—'}
                        </td>
                        <td>{item.submitted ? formatFileSize(item.size ?? 0) : '—'}</td>
                        <td>{item.submitted ? formatTime(item.submittedAt) : '—'}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : <Empty description={t('ui.teacher.homework.selectHint')} />}
          </section>
        </div>
      </div>
    </section>
  );
}
