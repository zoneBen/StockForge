export interface MoneyFormatOptions {
  currency?: string;
  locale?: string;
  minimumFractionDigits?: number;
  maximumFractionDigits?: number;
}

const CURRENCY_SYMBOLS: Record<string, string> = {
  CNY: '¥',
  USD: '$',
  EUR: '€',
  GBP: '£',
  JPY: '¥',
  HKD: 'HK$',
};

/**
 * Formats display-only money values. Business arithmetic belongs on the
 * server (`Decimal`); the client never re-totals authoritative amounts.
 */
export function formatMoney(
  value: string | number | null | undefined,
  options: MoneyFormatOptions = {},
): string {
  if (value === null || value === undefined || value === '') {
    return '—';
  }

  const numeric = typeof value === 'number' ? value : Number(value);
  if (!Number.isFinite(numeric)) {
    return '—';
  }

  const currency = (options.currency ?? 'CNY').toUpperCase();
  const locale = options.locale ?? 'zh-CN';
  const minimumFractionDigits = options.minimumFractionDigits ?? 2;
  const maximumFractionDigits = options.maximumFractionDigits ?? 2;

  const formatter = new Intl.NumberFormat(locale, {
    minimumFractionDigits,
    maximumFractionDigits,
    useGrouping: true,
  });

  const body = formatter.format(Math.abs(numeric));
  const symbol = CURRENCY_SYMBOLS[currency];
  const prefix = symbol ?? `${currency} `;
  return numeric < 0 ? `-${prefix}${body}` : `${prefix}${body}`;
}

export function formatQuantity(
  value: string | number | null | undefined,
): string {
  if (value === null || value === undefined || value === '') {
    return '—';
  }
  const numeric = typeof value === 'number' ? value : Number(value);
  if (!Number.isFinite(numeric)) {
    return '—';
  }
  return new Intl.NumberFormat('zh-CN', {
    minimumFractionDigits: 0,
    maximumFractionDigits: 6,
    useGrouping: true,
  }).format(numeric);
}
