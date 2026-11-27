import { describe, expect, it } from 'vitest';
import {
  decimalDivide,
  decimalMultiply,
  decimalSum,
  decimalToFixed,
  decimalToTrimmed,
  parseDecimal,
} from '../src/utils/decimal';

describe('decimal helpers', () => {
  it('parses signed decimal strings', () => {
    expect(parseDecimal('-12.3400')).toEqual({ value: -123400n, scale: 4 });
    expect(parseDecimal('0')).toEqual({ value: 0n, scale: 0 });
    expect(parseDecimal('not-a-number')).toBeNull();
    expect(parseDecimal(null)).toBeNull();
  });

  it('multiplies without binary floating point drift', () => {
    expect(decimalMultiply('0.1', '0.2', 4)).toBe('0.0200');
    expect(decimalMultiply('3', '2.5', 4)).toBe('7.5000');
    expect(decimalMultiply('-2', '1.5', 2)).toBe('-3.00');
  });

  it('rounds half away from zero', () => {
    expect(decimalMultiply('1.005', '1', 2)).toBe('1.01');
    expect(decimalMultiply('1.0049', '1', 2)).toBe('1.00');
  });

  it('sums values with different scales', () => {
    expect(decimalSum(['7.5', '1.25', '0.25'], 4)).toBe('9.0000');
    expect(decimalSum([], 4)).toBe('0.0000');
  });

  it('divides and returns empty on zero divisor', () => {
    expect(decimalDivide('36', '3', 6)).toBe('12.000000');
    expect(decimalDivide('1', '8', 4)).toBe('0.1250');
    expect(decimalDivide('1', '0', 4)).toBe('');
  });

  it('formats fixed and trimmed values', () => {
    expect(decimalToFixed('3', 6)).toBe('3.000000');
    expect(decimalToTrimmed('3.000000')).toBe('3');
    expect(decimalToTrimmed('1.250000')).toBe('1.25');
  });
});
