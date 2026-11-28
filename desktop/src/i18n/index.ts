import { ref } from 'vue';
import enUS from './messages/en-US';
import zhCN from './messages/zh-CN';
import type { MessageKey } from './messages/zh-CN';

export type Locale = 'zh-CN' | 'en-US';

export interface LocaleOption {
  value: Locale;
  label: string;
}

export const availableLocales: LocaleOption[] = [
  { value: 'zh-CN', label: '简体中文' },
  { value: 'en-US', label: 'English' },
];

const STORAGE_KEY = 'stockforge.locale';
const FALLBACK: Locale = 'zh-CN';
const bundles: Record<Locale, Record<string, string>> = {
  'zh-CN': zhCN,
  'en-US': enUS as Record<string, string>,
};

function initialLocale(): Locale {
  try {
    const stored = window.localStorage.getItem(STORAGE_KEY);
    if (stored === 'zh-CN' || stored === 'en-US') {
      return stored;
    }
    return navigator.language.toLowerCase().startsWith('zh') ? 'zh-CN' : 'en-US';
  } catch {
    return FALLBACK;
  }
}

export const locale = ref<Locale>(initialLocale());

export function setLocale(next: Locale): void {
  locale.value = next;
  try {
    window.localStorage.setItem(STORAGE_KEY, next);
    document.documentElement.lang = next;
  } catch {
    // Storage is unavailable in some embedded contexts; the in-memory
    // locale still switches for this session.
  }
}

/** Translates a key, with `{name}` interpolation and zh-CN fallback. */
export function t(key: MessageKey, params?: Record<string, string | number>): string {
  const template = bundles[locale.value]?.[key] ?? bundles[FALLBACK][key] ?? key;
  if (!params) {
    return template;
  }
  return template.replace(/\{(\w+)\}/g, (match, name: string) =>
    name in params ? String(params[name]) : match,
  );
}

export function useI18n(): {
  locale: typeof locale;
  setLocale: typeof setLocale;
  t: typeof t;
  availableLocales: LocaleOption[];
} {
  return { locale, setLocale, t, availableLocales };
}
