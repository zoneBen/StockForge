import { describe, expect, it } from 'vitest';
import { formatMoney, formatQuantity } from '../src/utils/money';

describe('formatMoney', () => {
  it('formats decimal strings with grouping and two fraction digits', () => {
    expect(formatMoney('1234.5')).toBe('¥1,234.50');
  });

  it('keeps negative sign outside the currency symbol', () => {
    expect(formatMoney('-12.345')).toBe('-¥12.35');
  });

  it('supports non-CNY currencies', () => {
    expect(formatMoney('99', { currency: 'USD' })).toBe('$99.00');
  });

  it('returns a dash for missing or invalid values', () => {
    expect(formatMoney(null)).toBe('—');
    expect(formatMoney('not-a-number')).toBe('—');
  });
});

describe('formatQuantity', () => {
  it('does not force fractional zeros', () => {
    expect(formatQuantity('12.000000')).toBe('12');
  });

  it('keeps up to six decimal places', () => {
    expect(formatQuantity('0.125')).toBe('0.125');
  });
});
