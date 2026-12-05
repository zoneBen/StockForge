import { ref } from 'vue';

/**
 * Non-secret desktop UI preferences. They are stored per machine in
 * localStorage; when storage is unavailable the in-memory defaults still work.
 */
const LOGISTICS_EXPANDED_KEY = 'stockforge.ui.logisticsExpandedByDefault';

function readBoolean(key: string, fallback: boolean): boolean {
  if (typeof window === 'undefined') {
    return fallback;
  }
  try {
    const raw = window.localStorage.getItem(key);
    if (raw === null) {
      return fallback;
    }
    return raw === '1' || raw === 'true';
  } catch {
    return fallback;
  }
}

function writeBoolean(key: string, value: boolean): void {
  if (typeof window === 'undefined') {
    return;
  }
  try {
    window.localStorage.setItem(key, value ? '1' : '0');
  } catch {
    // WebView storage can be disabled; the in-memory value still applies.
  }
}

export const logisticsExpandedByDefault = ref(
  readBoolean(LOGISTICS_EXPANDED_KEY, false),
);

export function setLogisticsExpandedByDefault(value: boolean): void {
  logisticsExpandedByDefault.value = value;
  writeBoolean(LOGISTICS_EXPANDED_KEY, value);
}
