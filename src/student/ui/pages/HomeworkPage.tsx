import { UploadOutlined } from '@ant-design/icons';
import { App as AntApp, Button, Empty, Spin, Tag } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import AttachmentCard from '../../../shared/AttachmentCard';
import { apiMessage } from '../../../shared/errors';
import { downloadBlob, formatFileSize, formatTime } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import type { HomeworkSubmissionInfo, StudentHomeworkItem } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';

type PendingUpload = { id: number; file: File };

export default function HomeworkPage() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const [list, setList] = useState<StudentHomeworkItem[]>([]);
  const [defaultMax, setDefaultMax] = useState(10);
  const [loading, setLoading] = useState(true);
  const [uploading, setUploading] = useState(0);
  const [pending, setPending] = useState<PendingUpload | null>(null);
  const [note, setNote] = useState('');

  const load = useCallback(async () => {
    if (!API.token) return;
    try {
      const data = await API.homework();
      setList(Array.isArray(data.homework) ? data.homework : []);
      setDefaultMax(Number(data.defaultMaxSizeMb) || 10);
      setNote('');
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => { load(); }, [load]);
  useLosRefresh(useCallback((type: string) => {
    if (type === 'homework.updated') load();
  }, [load]));

  function pick(id: number, file: File, maxMB: number) {
    if (file.size > maxMB * 1024 * 1024) {
      message.error(t('ui.student.homework.tooLarge', maxMB));
      return;
    }
    setPending({ id, file });
  }

  async function confirmSubmit() {
    if (!pending) return;
    setUploading(pending.id);
    try {
      await API.submitHomework(pending.id, pending.file);
      message.success(t('ui.student.homework.uploaded'));
      setPending(null);
      await load();
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    } finally {
      setUploading(0);
    }
  }

  async function download(submissionId: number, filename: string) {
    try {
      downloadBlob(await API.downloadSubmission(submissionId), filename);
    } catch (err) {
      setNote(apiMessage(err, t, API.base()));
    }
  }

  function fileInput(onFile: (file: File) => void, key: string) {
    return (
      <label className="homework-dropzone" key={key}>
        <UploadOutlined />
        <span>{t('ui.student.homework.upload')}</span>
        <input
          type="file"
          onChange={(event) => {
            const file = event.target.files?.[0];
            if (file) onFile(file);
            event.target.value = '';
          }}
        />
      </label>
    );
  }

  function pendingBox(active: boolean) {
    if (!active || !pending) return null;
    return (
      <div className="homework-pending">
        <div className="homework-pending-file">
          <span>{t('ui.student.homework.pending')}</span>
          <strong>{pending.file.name}</strong>
          <span className="muted">{formatFileSize(pending.file.size)}</span>
        </div>
        <div className="homework-pending-actions">
          <Button size="small" type="primary" onClick={confirmSubmit}>{t('ui.student.homework.confirmSubmit')}</Button>
          <Button size="small" onClick={() => setPending(null)}>{t('ui.common.cancel')}</Button>
        </div>
      </div>
    );
  }

  const records = list
    .filter((item): item is StudentHomeworkItem & { submission: HomeworkSubmissionInfo } => Boolean(item.submission))
    .map((item) => ({ key: `hw-${item.id}`, title: item.title, submission: item.submission }));

  return (
    <section className="page active homework-student-page">
      <header className="page-bar">
        <div className="page-bar-left">
          <h1>{t('ui.common.homework')}</h1>
        </div>
      </header>

      <div className="homework-student-body">
        {note ? <div className="settings-note">{note}</div> : null}

        <section className="panel homework-invites-panel">
          <div className="panel-head">
            <h2>{t('ui.student.homework.openList')}</h2>
            <span>{list.length}</span>
          </div>

          {loading ? <Spin /> : list.length ? (
            <div className="homework-student-list">
              {list.map((item) => {
                const submission = item.submission;
                return (
                  <article className="homework-student-item" key={item.id}>
                    <div className="homework-student-head">
                      <div className="homework-invite-title">
                        <strong>{item.title}</strong>
                        <span className="muted">{formatTime(item.createdAt)}</span>
                      </div>
                      <div className="homework-student-tags">
                        <Tag {...(item.status === 'open' ? { color: 'green' } : {})}>
                          {t(item.status === 'open' ? 'ui.teacher.homework.statusOpen' : 'ui.student.homework.closed')}
                        </Tag>
                        {submission ? <Tag color="green">{t('ui.teacher.homework.submitted')}</Tag> : null}
                      </div>
                    </div>

                    {submission ? (
                      <div className="homework-current-file">
                        <AttachmentCard
                          name={submission.filename}
                          size={submission.size}
                          mime={submission.mime}
                          onClick={() => download(submission.id, submission.filename)}
                        />
                        <span className="muted">{formatTime(submission.submittedAt)}</span>
                      </div>
                    ) : null}

                    {item.status === 'open' ? (
                      uploading === item.id
                        ? <Spin size="small" />
                        : pendingBox(pending?.id === item.id)
                          || fileInput((file) => pick(item.id, file, defaultMax), `hw-${item.id}`)
                    ) : null}
                  </article>
                );
              })}
            </div>
          ) : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('ui.student.homework.empty')} />}
        </section>

        <section className="panel homework-records-panel">
          <div className="panel-head">
            <h2>{t('ui.student.homework.records')}</h2>
            <span>{records.length}</span>
          </div>

          {records.length ? (
            <div className="homework-record-list">
              {records.map((record) => (
                <div className="homework-record-row" key={record.key}>
                  <span className="homework-record-title">{record.title}</span>
                  <AttachmentCard
                    compact
                    name={record.submission.filename}
                    size={record.submission.size}
                    mime={record.submission.mime}
                    onClick={() => download(record.submission.id, record.submission.filename)}
                  />
                  <span className="muted">{formatTime(record.submission.submittedAt)}</span>
                </div>
              ))}
            </div>
          ) : <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('ui.student.homework.noRecords')} />}
        </section>
      </div>
    </section>
  );
}
