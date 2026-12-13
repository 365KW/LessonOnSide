import { App as AntApp, Empty, Spin, Tag } from 'antd';
import { useCallback, useEffect, useState } from 'react';
import AttachmentCard from '../../../shared/AttachmentCard';
import { apiMessage } from '../../../shared/errors';
import { downloadBlob, formatTime } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import type { HomeworkSubmissionInfo, StudentHomeworkItem } from '../../../shared/types';
import { API } from '../api';
import { useLosRefresh } from '../events';

export default function HomeworkPage() {
  const { t } = useI18n();
  const { message } = AntApp.useApp();
  const [list, setList] = useState<StudentHomeworkItem[]>([]);
  const [free, setFree] = useState<HomeworkSubmissionInfo | null>(null);
  const [defaultMax, setDefaultMax] = useState(10);
  const [loading, setLoading] = useState(true);
  const [uploading, setUploading] = useState(0);
  const [note, setNote] = useState('');

  const load = useCallback(async () => {
    if (!API.token) return;
    try {
      const data = await API.homework();
      setList(Array.isArray(data.homework) ? data.homework : []);
      setFree(data.freeSubmission || null);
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

  async function upload(id: number, file: File, maxMB: number, freeSubmit = false) {
    if (file.size > maxMB * 1024 * 1024) {
      message.error(t('ui.student.homework.tooLarge', maxMB));
      return;
    }
    setUploading(freeSubmit ? -1 : id);
    try {
      if (freeSubmit) await API.submitFreeHomework(file);
      else await API.submitHomework(id, file);
      message.success(t('ui.student.homework.uploaded'));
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
      <label className="homework-upload" key={key}>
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

  return (
    <section className="page active">
      <header className="page-bar">
        <div className="page-bar-left">
          <h1>{t('ui.common.homework')}</h1>
        </div>
      </header>

      <div className="page-scroll homework-student-page">
        {note ? <div className="settings-note">{note}</div> : null}

        <section className="card">
          <div className="card-head">
            <h2>{t('ui.student.homework.openList')}</h2>
            <span className="muted">{list.length}</span>
          </div>
          {loading ? <Spin /> : list.length ? (
            <div className="homework-student-list">
              {list.map((item) => {
                const submission = item.submission;
                return (
                  <article className="homework-student-item" key={item.id}>
                    <div className="homework-student-head">
                      <strong>{item.title}</strong>
                      <div className="homework-student-tags">
                        <Tag {...(item.status === 'open' ? { color: 'green' } : {})}>
                          {t(item.status === 'open' ? 'ui.teacher.homework.statusOpen' : 'ui.student.homework.closed')}
                        </Tag>
                        <span className="muted">{t('ui.student.homework.maxSize', item.maxSizeMb)}</span>
                      </div>
                    </div>
                    {submission ? (
                      <div className="homework-current-file">
                        <span className="muted">{t('ui.student.homework.currentFile')}</span>
                        <AttachmentCard
                          name={submission.filename}
                          size={submission.size}
                          mime={submission.mime}
                          onClick={() => download(submission.id, submission.filename)}
                        />
                        <span className="muted">{formatTime(submission.submittedAt)}</span>
                      </div>
                    ) : (
                      <span className="muted">{t('ui.student.homework.noFile')}</span>
                    )}
                    {item.status === 'open' ? (
                      uploading === item.id
                        ? <Spin size="small" />
                        : fileInput((file) => upload(item.id, file, item.maxSizeMb ?? defaultMax), `hw-${item.id}`)
                    ) : null}
                  </article>
                );
              })}
            </div>
          ) : <Empty description={t('ui.student.homework.empty')} />}
        </section>

        <section className="card">
          <div className="card-head">
            <h2>{t('ui.student.homework.free')}</h2>
            <span className="muted">{t('ui.student.homework.maxSize', defaultMax)}</span>
          </div>
          <p className="hint">{t('ui.student.homework.freeHint')}</p>
          {free ? (
            <div className="homework-current-file">
              <span className="muted">{t('ui.student.homework.currentFile')}</span>
              <AttachmentCard
                name={free.filename}
                size={free.size}
                mime={free.mime}
                onClick={() => download(free.id, free.filename)}
              />
              <span className="muted">{formatTime(free.submittedAt)}</span>
            </div>
          ) : <span className="muted">{t('ui.student.homework.noFile')}</span>}
          {uploading === -1
            ? <Spin size="small" />
            : fileInput((file) => upload(0, file, defaultMax, true), 'free')}
        </section>
      </div>
    </section>
  );
}
