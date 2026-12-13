import { useI18n } from '../../../shared/i18n';
import { useQuickResponseTicker } from '../events';
import { answerQuickResponse, quickResponseRemaining } from '../quickResponse';
import type { QuickResponse } from '../store';

export default function QuickResponseMessage({ quickResponse }: { quickResponse: QuickResponse }) {
  const { t } = useI18n();
  useQuickResponseTicker(Boolean(quickResponse.id && !quickResponse.result));
  const left = quickResponseRemaining(quickResponse.deadline);
  const locked = quickResponse.selected != null
    || Boolean(quickResponse.result)
    || (quickResponse.deadline > 0 && Date.now() >= quickResponse.deadline);

  return (
    <div className="message-box system-message quickResponse">
      <strong className="message-kind">{t('ui.common.quickResponse')}</strong>
      <div className="quick-response-card">
        <div className="quick-response-head">
          <strong>{quickResponse.question}</strong>
          {left ? <span className="quick-response-time">{left}s</span> : null}
        </div>
        <div className="quick-response-options">
          {quickResponse.options.map((option, index) => {
            const classes = [
              'quick-response-option',
              Number(quickResponse.selected) === index ? 'selected' : '',
              quickResponse.result && index === quickResponse.correctIndex ? 'correct' : '',
              quickResponse.result === 'wrong' && Number(quickResponse.selected) === index ? 'wrong' : ''
            ].filter(Boolean).join(' ');
            return (
              <button key={index} type="button" className={classes} disabled={locked} onClick={() => answerQuickResponse(index)}>
                {option}
              </button>
            );
          })}
        </div>
        {quickResponse.selected != null ? <div className="quick-response-foot">{t('ui.common.submitted')}</div> : null}
      </div>
    </div>
  );
}
