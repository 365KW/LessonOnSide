import { useEffect, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { formatTime } from '../../../shared/format';
import { instructionHtml } from '../../../shared/instruction';
import { useI18n } from '../../../shared/i18n';
import QuickResponseMessage from '../components/QuickResponseMessage';
import { useStudentStore } from '../store';

const EVENT_LABELS: Record<string, string> = {
  class: 'ui.common.classroom',
  guide: 'ui.common.guide',
  testing: 'ui.common.testing',
  typing: 'ui.common.typing',
  quickResponse: 'ui.common.quickResponse',
  points: 'ui.common.points'
};

const EVENT_TEXT: Record<string, string> = {
  'Lesson started.': 'ui.session.started',
  'Lesson ended.': 'ui.session.ended'
};

export default function HomePage() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const events = useStudentStore((s) => s.events);
  const topic = useStudentStore((s) => s.lessonTopic);
  const tasks = useStudentStore((s) => s.tasks);
  const quickResponse = useStudentStore((s) => s.quickResponse);
  const scrollRef = useRef<HTMLDivElement>(null);
  const stickyRef = useRef(true);

  useEffect(() => {
    const element = scrollRef.current;
    if (element && stickyRef.current) element.scrollTop = element.scrollHeight;
  }, [events.length, quickResponse.id, quickResponse.selected, quickResponse.result]);

  function onScroll() {
    const element = scrollRef.current;
    if (!element) return;
    stickyRef.current = element.scrollHeight - element.scrollTop - element.clientHeight < 24;
  }

  const rows = [
    { key: 'guide', no: '01', title: t('ui.common.guide'), desc: t('ui.teacher.guides.description'), done: tasks.guide, action: t('ui.student.home.openGuide'), to: '/guide' },
    { key: 'testing', no: '02', title: t('ui.common.testing'), desc: t('ui.teacher.testing.description'), done: tasks.testing, action: t(tasks.testing ? 'ui.student.home.reviewTesting' : 'ui.student.home.startTesting'), to: '/testing' },
    { key: 'typing', no: '03', title: t('ui.common.typing'), desc: t('ui.teacher.typing.description'), done: tasks.typing, action: t('ui.student.home.practiceTyping'), to: '/typing' }
  ];

  return (
    <section className="page active dashboard">
      <header className="dash-head">
        <h1>{t('ui.common.classroom')}</h1>
      </header>

      <div className="home-top">
        {rows.map((row) => (
          <article className="home-card" key={row.key}>
            <div>
              <div className="home-card-head">
                <h2>{row.title}</h2>
              </div>
              <p>{row.desc}</p>
            </div>
            <div className="card-bottom">
              <span className="card-index">{row.no}</span>
              <button className="card-btn" type="button" onClick={() => navigate(row.to)}>{row.action}</button>
            </div>
          </article>
        ))}
      </div>

      <div className="home-bottom">
        <section className="panel classroom-instructions-panel">
          <div className="panel-head"><h2>{t('ui.teacher.classroom.courseDescription')}</h2></div>
          {String(topic || '').trim() ? (
            <div
              className="instruction-rendered markdown-body"
              onClick={(event) => {
                const target = (event.target as HTMLElement).closest('[data-jump]') as HTMLElement | null;
                const jump = target?.dataset['jump'];
                if (jump) navigate('/' + jump);
              }}
              dangerouslySetInnerHTML={{ __html: instructionHtml(String(topic)) }}
            />
          ) : (
            <div className="instruction-rendered markdown-body hint">{t('ui.teacher.classroom.noCourseDescription')}</div>
          )}
        </section>

        <section className="panel system-messages-panel">
          <div className="panel-head"><h2>{t('ui.student.home.systemMessages')}</h2><span>{events.length}</span></div>
          <div className="message-scroll" ref={scrollRef} onScroll={onScroll}>
            {events.map((event) => {
              const textKey = EVENT_TEXT[event.text];
              return (
                <div className={`message-box system-message ${event.kind || ''}`} key={event.id}>
                  <strong className="message-kind">{t(EVENT_LABELS[event.kind] || 'ui.common.classroom')}</strong>
                  <span className="message-text">{textKey ? t(textKey) : event.text}</span>
                  {event.at ? <time>{formatTime(event.at)}</time> : null}
                </div>
              );
            })}
            {quickResponse.id ? <QuickResponseMessage quickResponse={quickResponse} /> : null}
            {!events.length && !quickResponse.id ? <p className="hint">{t('ui.common.noMessages')}</p> : null}
          </div>
        </section>
      </div>
    </section>
  );
}
