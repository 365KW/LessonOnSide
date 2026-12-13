import { useEffect } from 'react';
import { useI18n } from '../../../shared/i18n';
import { useQuickResponseTicker } from '../events';
import { answerQuickResponse, quickResponseRemaining } from '../quickResponse';
import { EMPTY_QUICK_RESPONSE, useStudentStore } from '../store';

export default function QuickResponseCard() {
  const { t } = useI18n();
  const quickResponse = useStudentStore((s) => s.quickResponse);
  useQuickResponseTicker(Boolean(quickResponse.id && !quickResponse.result));
  useEffect(() => {
    if (!quickResponse.result) return;
    const timer = window.setTimeout(() => useStudentStore.getState().setQuickResponse(EMPTY_QUICK_RESPONSE), 6000);
    return () => window.clearTimeout(timer);
  }, [quickResponse.id, quickResponse.result]);
  if (!quickResponse.id) return null;
  const left = quickResponseRemaining(quickResponse.deadline);
  const locked = quickResponse.selected != null || Boolean(quickResponse.result) || (quickResponse.deadline > 0 && Date.now() >= quickResponse.deadline);
  return (
    <div className="quick-response-card quick-response-dock">
      <div className="quick-response-head">
        <strong>{quickResponse.question}</strong>
        <span className="quick-response-time">{quickResponse.result ? '' : quickResponse.deadline ? `${left}s` : ''}</span>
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
      <div className="quick-response-foot">
        <span>{quickResponse.result === 'correct' ? t('ui.common.correct') : quickResponse.result === 'wrong' ? t('ui.common.wrong') : quickResponse.result === 'missed' ? t('ui.common.noAnswer') : ''}</span>
      </div>
    </div>
  );
}
