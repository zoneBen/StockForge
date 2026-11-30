import { describe, expect, it } from 'vitest';
import {
  defaultTableColumns,
  isKnownTableField,
  moveColumn,
  newTableColumn,
  remapTableColumns,
  tableFieldNames,
} from './tableColumns';

describe('table field registries', () => {
  it('exposes the active source fields', () => {
    expect(tableFieldNames('document.lines').has('product_name')).toBe(true);
    expect(tableFieldNames('document.lines').has('summary')).toBe(false);
    expect(tableFieldNames('statement.lines').has('summary')).toBe(true);
    expect(tableFieldNames('unknown').size).toBe(0);
  });

  it('checks known fields', () => {
    expect(isKnownTableField('document.lines', 'quantity')).toBe(true);
    expect(isKnownTableField('document.lines', 'balance')).toBe(false);
    expect(isKnownTableField('document.lines', 3)).toBe(false);
  });
});

describe('remapTableColumns', () => {
  it('keeps compatible columns and reports removed ones', () => {
    const result = remapTableColumns(
      [
        { field: 'product_name', title: '商品' },
        { field: 'summary', title: '摘要' },
        { field: '', title: '空列' },
      ],
      'document.lines',
    );
    expect(result.kept).toEqual([{ field: 'product_name', title: '商品' }]);
    expect(result.removed).toEqual([
      { field: 'summary', title: '摘要' },
      { field: '', title: '空列' },
    ]);
  });

  it('keeps every compatible column in order', () => {
    const columns = [
      { field: 'date' },
      { field: 'summary' },
      { field: 'line_no' },
    ];
    const result = remapTableColumns(columns, 'statement.lines');
    expect(result.kept).toEqual([{ field: 'date' }, { field: 'summary' }]);
    expect(result.removed).toEqual([{ field: 'line_no', title: 'line_no' }]);
  });
});

describe('defaultTableColumns', () => {
  it('returns valid columns for both sources', () => {
    for (const source of ['document.lines', 'statement.lines']) {
      const columns = defaultTableColumns(source);
      expect(columns.length).toBeGreaterThan(0);
      const names = tableFieldNames(source);
      for (const column of columns) {
        expect(names.has(String(column.field))).toBe(true);
      }
    }
    expect(defaultTableColumns('unknown')).toEqual([]);
  });

  it('does not share objects between calls', () => {
    const first = defaultTableColumns('document.lines');
    first[0].title = 'changed';
    expect(defaultTableColumns('document.lines')[0].title).not.toBe('changed');
  });
});

describe('newTableColumn', () => {
  it('binds the first source field', () => {
    expect(newTableColumn('document.lines')).toMatchObject({ field: 'line_no' });
    expect(newTableColumn('statement.lines')).toMatchObject({ field: 'date' });
    expect(newTableColumn('unknown')).toBeNull();
  });
});

describe('moveColumn', () => {
  it('moves immutably and ignores invalid indices', () => {
    const source = ['a', 'b', 'c'];
    expect(moveColumn(source, 0, 2)).toEqual(['b', 'c', 'a']);
    expect(source).toEqual(['a', 'b', 'c']);
    expect(moveColumn(source, -1, 2)).toBe(source);
    expect(moveColumn(source, 0, 9)).toBe(source);
    expect(moveColumn(source, 1, 1)).toBe(source);
  });
});
