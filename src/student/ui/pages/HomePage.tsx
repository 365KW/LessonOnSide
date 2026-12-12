import { useCallback, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { formatTime } from '../../../shared/format';
import { useI18n } from '../../../shared/i18n';
import { answerBuzz, buzzRemaining, loadQuickResponse } from '../buzz';
import { useBuzzTicker, useLosRefresh } from '../events';
import { useStudentStore } from '../store';

const EVENT_LABELS: Record<string, string> = { class: 'Classroom', guide: 'Guide', testing: 'Testing', typing: 'Typing', buzz: 'Buzz', points: 'Points' };

function escapeHtml(value: string) {
  return value.replace(/[&<>"']/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char] || char));
}

function instructionHtml(text: string) {
  return text.split(/\r?\n/).map((line) => {
    let out = escapeHtml(line);
    out = out.replace(/\*\*(.+?)\*\*/g, '<strong>$1</strong>');
    out = out.replace(/\[([^\]]+)\]\((home|guide|testing|typing|dm|profile)\)/g, '<button type="button" class="instruction-link" data-jump="$2">$1</button>');
    return out;
  }).join('<br>');
}

export default function HomePage() {
  const { t } = useI18n();
  const navigate = useNavigate();
  const events = useStudentStore((s) => s.events);
  const buzz = useStudentStore((s) => s.buzz);
  const instructions = useStudentStore((s) => s.instructions);

  useBuzzTicker(Boolean(buzz.id && !buzz.result));
  useEffect(() => { loadQuickResponse(); }, []);
  useLosRefresh(useCallback(() => { loadQuickResponse(); }, []));

  const left = buzzRemaining(buzz.deadline);
  const locked = buzz.selected != null || Boolean(buzz.result) || (buzz.deadline > 0 && Date.now() >= buzz.deadline);

  return (
    <section className="page active">
      <div className="home-top">
        <article className="home-card">
          <div><h2>Guide</h2><p>Read the guide your teacher sent.</p></div>
          <div className="card-bottom"><span className="card-index">01</span><button className="card-btn" type="button" onClick={() => navigate('/guide')}>Open guide</button></div>
        </article>
        <article className="home-card testing-card">
          <div><h2>Testing</h2><p>Open the testing your teacher sent.</p></div>
          <div className="card-bottom"><span className="card-index">02</span><button className="card-btn" type="button" onClick={() => navigate('/testing')}>Open testing</button></div>
        </article>
        <article className="home-card">
          <div><h2>Typing</h2><p>Practice the typing article.</p></div>
          <div className="card-bottom"><span className="card-index">03</span><button className="card-btn" type="button" onClick={() => navigate('/typing')}>Practice typing</button></div>
        </article>
      </div>

      <div className="home-bottom">
        <section className="panel classroom-instructions-panel">
          <div className="panel-head"><h2>Classroom instructions</h2></div>
          {String(instructions || '').trim() ? (
            <div
              className="instruction-rendered markdown-body"
              onClick={(event) => {
                const target = (event.target as HTMLElement).closest('[data-jump]') as HTMLElement | null;
                if (target) navigate('/' + target.dataset.jump);
              }}
              dangerouslySetInnerHTML={{ __html: instructionHtml(String(instructions)) }}
            />
          ) : (
            <div className="instruction-rendered markdown-body hint">{t('Teacher instructions will appear here.')}</div>
          )}
        </section>

        <section className="panel system-messages-panel">
          <div className="panel-head"><h2>System messages</h2></div>
          <div className="message-scroll">
            {events.length ? events.map((event: any) => (
              <div className={`message-box system-message ${event.kind || ''}`} key={event.id}>
                <strong className="message-kind">{t(EVENT_LABELS[event.kind] || 'Classroom')}</strong>
                <span className="message-text">{event.text}</span>
                {event.at ? <time>{formatTime(event.at)}</time> : null}
              </div>
            )) : <p className="hint">{t('No messages yet.')}</p>}
          </div>
          {buzz.id ? (
            <div className="buzz-card">
              <div className="buzz-head"><strong>{buzz.question}</strong><span className="buzz-time">{buzz.result ? '' : buzz.deadline ? `${left}s` : ''}</span></div>
              <div className="buzz-options">
                {buzz.options.map((option, index) => {
                  const classes = [
                    'buzz-option',
                    Number(buzz.selected) === index ? 'selected' : '',
                    buzz.result && index === buzz.correctIndex ? 'correct' : '',
                    buzz.result === 'wrong' && Number(buzz.selected) === index ? 'wrong' : ''
                  ].filter(Boolean).join(' ');
                  return (
                    <button key={index} type="button" className={classes} disabled={locked} onClick={() => answerBuzz(index)}>
                      {option}
                    </button>
                  );
                })}
              </div>
              <div className="buzz-foot">
                <span>{buzz.result === 'correct' ? t('Correct') : buzz.result === 'wrong' ? t('Wrong') : buzz.result === 'missed' ? t('No answer') : ''}</span>
              </div>
            </div>
          ) : null}
        </section>
      </div>
    </section>
  );
}
