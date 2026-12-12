import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react';
import LOS_I18N, { type MessageKey } from '../locales/i18n';

export type Lang = 'en' | 'zh-CN';

const LANG_KEY = 'los-lang';
const MESSAGES = LOS_I18N.messages as Record<string, Record<string, string>>;
const EN = MESSAGES.en || {};
const REVERSE: Record<string, string> = {};
Object.keys(EN).forEach((key) => {
  const value = EN[key];
  if (typeof value === 'string' && value) REVERSE[value] = key;
});

export function readLang(): Lang {
  try {
    const stored = localStorage.getItem(LANG_KEY);
    if (stored && MESSAGES[stored]) return stored as Lang;
  } catch (_) {}
  return (LOS_I18N.default || 'zh-CN') as Lang;
}

export function translate(lang: Lang, key: string): string {
  const dict = MESSAGES[lang] || EN;
  if (dict[key]) return dict[key];
  if (EN[key]) return EN[key];
  const reverse = REVERSE[key];
  if (reverse) {
    const hit = (MESSAGES[lang] && MESSAGES[lang][reverse]) || EN[reverse];
    if (hit) return hit;
  }
  return key;
}

export type Translate = (key: MessageKey | (string & {}), ...args: unknown[]) => string;

type I18nValue = {
  lang: Lang;
  setLang: (lang: Lang) => void;
  t: Translate;
};

const I18nContext = createContext<I18nValue | null>(null);

export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(() => readLang());

  const setLang = useCallback((next: Lang) => {
    setLangState(next);
    try { localStorage.setItem(LANG_KEY, next); } catch (_) {}
  }, []);

  const t = useCallback<Translate>((key, ...args) => {
    let out = translate(lang, String(key));
    args.forEach((value, index) => {
      out = out.split(`{${index}}`).join(String(value));
    });
    return out;
  }, [lang]);

  const value = useMemo(() => ({ lang, setLang, t }), [lang, setLang, t]);

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

export function useI18n() {
  const value = useContext(I18nContext);
  if (!value) throw new Error('useI18n must be used inside I18nProvider');
  return value;
}
