import { describe, expect, it } from 'vitest';
import {
  buildExpressionToken,
  colorError,
  cssLengthError,
  equalWidths,
  fontFamilyError,
  numberError,
  parseNumber,
  readNumber,
} from './fieldValidation';

describe('colorError', () => {
  it('accepts optional empty values and valid hex colours', () => {
    expect(colorError('')).toBeNull();
    expect(colorError('#fff')).toBeNull();
    expect(colorError('#1a5fb4')).toBeNull();
    expect(colorError('#1a5fb480')).toBeNull();
  });

  it('rejects non-hex input and required blanks', () => {
    expect(colorError('red')).toMatch('十六进制');
    expect(colorError('', { required: true })).toMatch('不能为空');
  });
});

describe('cssLengthError', () => {
  it('accepts empty and supported lengths', () => {
    for (const value of ['', '20%', '50mm', '12.5px', '1cm', '2in', '80']) {
      expect(cssLengthError(value)).toBeNull();
    }
  });

  it('rejects unsupported lengths', () => {
    expect(cssLengthError('auto')).toMatch('CSS 长度');
    expect(cssLengthError('50 %')).toMatch('CSS 长度');
  });
});

describe('fontFamilyError', () => {
  it('accepts the default CJK stack and rejects markup', () => {
    expect(
      fontFamilyError('"Noto Sans CJK SC", "Microsoft YaHei", sans-serif'),
    ).toBeNull();
    expect(fontFamilyError('')).toMatch('不能为空');
    expect(fontFamilyError('Arial; background:url(x)')).toMatch('不支持');
  });
});

describe('numberError', () => {
  it('parses numbers and falls back safely', () => {
    expect(parseNumber('12.5')).toBe(12.5);
    expect(parseNumber('')).toBeNull();
    expect(parseNumber(Number.NaN)).toBeNull();
    expect(readNumber('bad', 7)).toBe(7);
  });

  it('enforces min/max and integer rules', () => {
    expect(numberError(10, { min: 0, max: 100 })).toBeNull();
    expect(numberError(-1, { min: 0, max: 100, label: '间距' })).toMatch('不能小于 0');
    expect(numberError(101, { max: 100, label: '间距' })).toMatch('不能大于 100');
    expect(numberError(1.5, { integer: true, label: '数量' })).toMatch('整数');
    expect(numberError('x', { label: '宽度' })).toMatch('必须是数字');
  });
});

describe('equalWidths', () => {
  it('splits 100% evenly and keeps the sum exact', () => {
    const widths = equalWidths(3);
    expect(widths).toEqual(['33.33%', '33.33%', '33.34%']);
    const total = widths.reduce((sum, width) => sum + Number(width.replace('%', '')), 0);
    expect(total).toBeCloseTo(100, 6);
    expect(equalWidths(0)).toEqual([]);
    expect(equalWidths(-2)).toEqual([]);
    expect(equalWidths(1)).toEqual(['100%']);
  });
});

describe('buildExpressionToken', () => {
  it('builds plain and filtered expressions', () => {
    expect(buildExpressionToken('document.no')).toBe('{{document.no}}');
    expect(buildExpressionToken('.company.name')).toBe('{{company.name}}');
    expect(buildExpressionToken('document.total_amount', { name: 'money' })).toBe(
      '{{document.total_amount | money}}',
    );
    expect(buildExpressionToken('document.remark', { name: 'default', arg: '—' })).toBe(
      '{{document.remark | default(—)}}',
    );
    expect(buildExpressionToken('company.name', { name: '  ' })).toBe('{{company.name}}');
  });
});
