import { describe, expect, it } from 'vitest';
import {
  ALIGN_OPTIONS,
  FILTER_OPTIONS,
  FONT_PRESET_OPTIONS,
  FORMAT_OPTIONS,
  ORIENTATION_OPTIONS,
  PAGE_SIZE_OPTIONS,
  PRINTER_TYPE_OPTIONS,
  TABLE_SOURCES,
  VARIABLE_GROUPS,
  filterLabel,
  filterOptions,
  isFormPageSize,
  isImageVariable,
  lineFieldsForSource,
  tableSources,
  variableGroups,
  variableLabel,
} from './templateCatalog';

describe('variable registry', () => {
  it('exposes the expected groups and non-empty variables', () => {
    const groups = variableGroups();
    expect(groups.map((group) => group.key)).toEqual([
      'company',
      'partner',
      'document',
      'product',
      'page',
      'user',
      'system',
      'terms',
      'statement',
    ]);
    expect(variableGroups()).toBe(VARIABLE_GROUPS);
    for (const group of groups) {
      expect(group.variables.length).toBeGreaterThan(0);
    }
  });

  it('has no duplicate variable paths', () => {
    const paths = VARIABLE_GROUPS.flatMap((group) =>
      group.variables.map((variable) => variable.path),
    );
    expect(new Set(paths).size).toBe(paths.length);
  });

  it('looks up labels and marks sensitive entries', () => {
    expect(variableLabel('company.name')).toBe('公司名称');
    expect(variableLabel('unknown.path')).toBeNull();
    const totalAmount = VARIABLE_GROUPS.flatMap((group) => group.variables).find(
      (variable) => variable.path === 'document.total_amount',
    );
    expect(totalAmount?.sensitive).toBe(true);
  });

  it('marks static and dynamic image variables', () => {
    expect(isImageVariable('company.logo')).toBe(true);
    expect(isImageVariable('company.seal')).toBe(true);
    expect(isImageVariable('partner.seal')).toBe(true);
    expect(isImageVariable('.company.asset.wechat')).toBe(true);
    expect(isImageVariable('company.name')).toBe(false);
  });
});

describe('table sources', () => {
  it('exposes document and statement line sources', () => {
    expect(tableSources()).toBe(TABLE_SOURCES);
    expect(TABLE_SOURCES.map((source) => source.value)).toEqual([
      'document.lines',
      'statement.lines',
    ]);
  });

  it('returns the statement fields with Chinese labels', () => {
    const fields = lineFieldsForSource('statement.lines');
    expect(fields).toEqual([
      { field: 'date', label: '日期' },
      { field: 'doc_no', label: '单号' },
      { field: 'type', label: '类型' },
      { field: 'type_name', label: '类型名称' },
      { field: 'summary', label: '摘要' },
      { field: 'increase', label: '增加' },
      { field: 'decrease', label: '减少' },
      { field: 'balance', label: '余额' },
    ]);
  });

  it('returns document line fields and an empty list for unknown sources', () => {
    const fields = lineFieldsForSource('document.lines');
    expect(fields.map((field) => field.field)).toContain('product_name');
    expect(fields.map((field) => field.field)).toContain('amount');
    expect(lineFieldsForSource('unknown.lines')).toEqual([]);
  });
});

describe('filters and option sets', () => {
  it('exposes filters with argument rules', () => {
    expect(filterOptions()).toBe(FILTER_OPTIONS);
    expect(FILTER_OPTIONS.length).toBeGreaterThan(0);
    const fallback = FILTER_OPTIONS.find((filter) => filter.name === 'default');
    expect(fallback).toMatchObject({ acceptsArgument: true, requiresArgument: true });
    const money = FILTER_OPTIONS.find((filter) => filter.name === 'money');
    expect(money).toMatchObject({ acceptsArgument: false, requiresArgument: false });
    for (const name of ['truncate', 'cut', 'pad', 'replace']) {
      expect(FILTER_OPTIONS.find((filter) => filter.name === name)).toMatchObject({
        acceptsArgument: true,
        requiresArgument: true,
      });
    }
    for (const name of ['trim', 'lower', 'firstline']) {
      expect(FILTER_OPTIONS.find((filter) => filter.name === name)).toMatchObject({
        acceptsArgument: false,
        requiresArgument: false,
      });
    }
    expect(filterLabel('money')).toBe('金额（千分位）');
    expect(filterLabel('mystery')).toBe('mystery');
  });

  it('exposes non-empty align, format, page and font options', () => {
    expect(ALIGN_OPTIONS.map((option) => option.value)).toEqual([
      'left',
      'center',
      'right',
      'justify',
    ]);
    expect(FORMAT_OPTIONS.map((option) => option.value)).toContain('amount_cn');
    expect(PAGE_SIZE_OPTIONS.map((option) => option.value)).toEqual([
      'A4',
      'A5',
      'A3',
      'LETTER',
      '241X279',
      '241X140',
      '241X93',
      '381X279',
      '381X140',
      '381X93',
      '58MM',
      '80MM',
      '40X30',
      '50X30',
      '60X40',
      '70X40',
      '80X50',
      '100X60',
      '100X80',
      '100X100',
      '100X150',
    ]);
    expect(PRINTER_TYPE_OPTIONS.map((option) => option.value)).toEqual([
      'STANDARD',
      'DOT_MATRIX',
    ]);
    expect(isFormPageSize('241x140')).toBe(true);
    expect(isFormPageSize('A4')).toBe(false);
    expect(ORIENTATION_OPTIONS.map((option) => option.value)).toEqual([
      'PORTRAIT',
      'LANDSCAPE',
    ]);
    expect(FONT_PRESET_OPTIONS.length).toBeGreaterThan(0);
    for (const preset of FONT_PRESET_OPTIONS) {
      expect(preset.fontFamily.length).toBeGreaterThan(0);
    }
  });
});
