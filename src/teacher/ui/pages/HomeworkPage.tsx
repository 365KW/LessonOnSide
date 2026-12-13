import { App as AntApp, Button, Empty, Input, Modal, Spin, Tag } from 'antd';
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
  const [creating, setCreating] = useState(false);
  const [titleDraft, setTitleDraft] = useState('');
  const [preview, setPreview] = useState<{ name: string; text?: string; url?: string; image?: boolean } | null>(null);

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

  function openCreate() {
    setTitleDraft(`${t('ui.common.homework')} ${new Date().toLocaleString()}`);
    setCreating(true);
  }

  async function createHomework() {
    const title = titleDraft.trim();
    if (!title) return;
    try {
      await API.createHomework({ title });
      message.success(t('ui.teacher.homework.created'));
      setCreating(false);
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

  function closePreview() {
    setPreview((current) => {
      if (current?.url) URL.revokeObjectURL(current.url);
      return null;
    });
  }

  async function previewFile(submissionId: number, filename: string, mime: string) {
    try {
      const blob = await API.downloadSubmission(submissionId);
      const type = (mime || blob.type || '').toLowerCase();
      if (type.startsWith('text/') || type === 'application/json') {
        const text = (await blob.text()).slice(0, 50000);
        closePreview();
        setPreview({ name: filename, text });
        return;
      }
      if (type.startsWith('image/') || type === 'application/pdf') {
        const url = URL.createObjectURL(new Blob([blob], { type }));
        closePreview();
        setPreview({ name: filename, url, image: type.startsWith('image/') });
        return;
      }
      downloadBlob(blob, filename);
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  const openCount = list.filter((item) => item.status === 'open').length;
  const submittedTotal = list.reduce((sum, item) => sum + item.submittedCount, 0);

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left">
          <h1>{t('ui.common.homework')}</h1>
        </div>
        <div className="page-bar-actions">
          <Button type="primary" onClick={openCreate}>{t('ui.teacher.homework.create')}</Button>
        </div>
      </header>

      <div className="page-scroll homework-page">
        {note ? <div className="settings-note">{note}</div> : null}

        <div className="homework-stats">
          <div className="homework-stat">
            <span>{t('ui.teacher.homework.statInvites')}</span>
            <strong>{list.length}</strong>
          </div>
          <div className="homework-stat">
            <span>{t('ui.teacher.homework.statOpen')}</span>
            <strong>{openCount}</strong>
          </div>
          <div className="homework-stat">
            <span>{t('ui.teacher.homework.statSubmitted')}</span>
            <strong>{submittedTotal}</strong>
          </div>
        </div>

        <div className="homework-layout">
          <section className="card homework-list-card">
            <div className="card-head">
              <h2>{t('ui.teacher.homework.list')}</h2>
              <span className="muted">{list.length}</span>
            </div>

            {loading ? <Spin /> : list.length ? (
              <div className="homework-items">
                {list.map((item) => {
                  const percent = item.studentCount
                    ? Math.min(100, Math.round((item.submittedCount / item.studentCount) * 100))
                    : 0;
                  return (
                    <article className={`homework-item${selected?.id === item.id ? ' active' : ''}`} key={item.id}>
                      <button type="button" className="homework-item-main" onClick={() => setSelected(item)}>
                        <div className="homework-item-title">
                          <strong>{item.title}</strong>
                          <Tag {...(item.status === 'open' ? { color: 'green' } : {})}>
                            {t(item.status === 'open' ? 'ui.teacher.homework.statusOpen' : 'ui.teacher.homework.statusClosed')}
                          </Tag>
                        </div>
                        <div className="homework-progress">
                          <span style={{ width: `${percent}%` }} />
                        </div>
                        <span className="muted">
                          {t('ui.teacher.homework.counts', item.submittedCount, item.studentCount)}
                        </span>
                      </button>
                      <div className="homework-item-side">
                        <button type="button" className="homework-action" onClick={() => toggleStatus(item)}>
                          {t(item.status === 'open' ? 'ui.teacher.homework.close' : 'ui.teacher.homework.reopen')}
                        </button>
                        <button type="button" className="homework-action danger" onClick={() => remove(item)}>
                          {t('ui.common.delete')}
                        </button>
                      </div>
                    </article>
                  );
                })}
              </div>
            ) : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('ui.teacher.homework.empty')} />}
          </section>

          <section className="card homework-detail-card">
            <div className="card-head">
              <div className="homework-detail-title">
                <h2>{t('ui.teacher.homework.submissions')}</h2>
                <span className="muted">{selected ? selected.title : ''}</span>
              </div>
              {selected ? (
                <Tag {...(selected.status === 'open' ? { color: 'green' } : {})}>
                  {t(selected.status === 'open' ? 'ui.teacher.homework.statusOpen' : 'ui.teacher.homework.statusClosed')}
                </Tag>
              ) : null}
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
                            <span className="homework-file-actions">
                              <button type="button" className="link-btn" onClick={() => previewFile(item.submissionId ?? 0, item.filename ?? '', item.mime ?? '')}>
                                {item.filename}
                              </button>
                              <button type="button" className="homework-action" onClick={() => download(item.submissionId ?? 0, item.filename ?? '')}>
                                {t('ui.common.download')}
                              </button>
                            </span>
                          ) : '—'}
                        </td>
                        <td>{item.submitted ? formatFileSize(item.size ?? 0) : '—'}</td>
                        <td>{item.submitted ? formatTime(item.submittedAt) : '—'}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('ui.teacher.homework.selectHint')} />}
          </section>
        </div>

      </div>

      <Modal
        open={Boolean(preview)}
        title={preview?.name}
        footer={null}
        width={760}
        onCancel={closePreview}
      >
        {preview?.text !== undefined ? (
          <pre className="homework-preview">{preview.text}</pre>
        ) : preview?.url ? (
          preview.image
            ? <img className="homework-preview-image" src={preview.url} alt={preview.name} />
            : <iframe className="homework-preview-frame" src={preview.url} title={preview.name} />
        ) : null}
      </Modal>

      <Modal
        open={creating}
        title={t('ui.teacher.homework.create')}
        okText={t('ui.teacher.homework.inviteAction')}
        cancelText={t('ui.common.cancel')}
        onOk={createHomework}
        onCancel={() => setCreating(false)}
      >
        <Input
          value={titleDraft}
          maxLength={200}
          placeholder={t('ui.teacher.homework.inviteTitle')}
          onChange={(event) => setTitleDraft(event.target.value)}
          onPressEnter={createHomework}
        />
      </Modal>
    </section>
  );
}
