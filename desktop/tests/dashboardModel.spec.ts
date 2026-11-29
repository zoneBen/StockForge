import { describe, expect, it } from 'vitest';
import type {
  DashboardSummary,
  DashboardTrendSeries,
  ShortageRow,
} from '@/api/types';
import {
  buildKpis,
  buildSeriesPath,
  chartAxis,
  chartXLabels,
  formatCompactMoney,
  niceCeiling,
  seriesMax,
  severityTone,
  sortShortageRows,
} from '@/features/dashboard/dashboardModel';

function series(code: string, values: number[]): DashboardTrendSeries {
  return {
    code,
    label: code,
    total: values.reduce((sum, value) => sum + value, 0).toFixed(4),
    points: values.map((value, index) => ({
      date: `2026-11-${String(20 + index).padStart(2, '0')}`,
      value: value.toFixed(4),
    })),
  };
}

describe('dashboardModel', () => {
  it('rounds chart maxima to readable steps', () => {
    expect(niceCeiling(0)).toBe(1);
    expect(niceCeiling(87)).toBe(100);
    expect(niceCeiling(1200)).toBe(2000);
    expect(niceCeiling(4600)).toBe(5000);
    expect(niceCeiling(123_000)).toBe(200_000);
  });

  it('computes the maximum across all series', () => {
    expect(seriesMax([series('SALES', [1, 80, 20]), series('PURCHASES', [5, 10])])).toBe(100);
  });

  it('builds line and closed area paths', () => {
    const path = buildSeriesPath(series('SALES', [0, 50, 100]), 100);
    expect(path.line.startsWith('M')).toBe(true);
    expect(path.line).toContain('L');
    expect(path.area.endsWith('Z')).toBe(true);
    expect(path.last?.y).toBeCloseTo(18, 1);
  });

  it('returns axis ticks and three x labels', () => {
    const data = series('SALES', [1, 2, 3, 4, 5]);
    const axis = chartAxis(100);
    expect(axis).toHaveLength(3);
    expect(axis[0].y).toBeGreaterThan(axis[2].y);
    const labels = chartXLabels([data]);
    expect(labels).toHaveLength(3);
    expect(labels[0].label).toBe('11-20');
    expect(labels[2].label).toBe('11-24');
  });

  it('formats compact amounts', () => {
    expect(formatCompactMoney('0')).toBe('¥0');
    expect(formatCompactMoney('12000')).toBe('1.2万');
    expect(formatCompactMoney('123000000')).toBe('1.23亿');
    expect(formatCompactMoney(null)).toBe('—');
  });

  it('keeps locked KPI cards visible but muted', () => {
    const summary: DashboardSummary = {
      period: { from: '2026-11-01', to: '2026-11-28' },
      sales: null,
      purchases: null,
      receivables: null,
      payables: null,
      stock: {
        sku_count: 12,
        low_stock_count: 3,
        stock_value: null,
      },
      manufacturing: null,
      cash: null,
      generated_at: '2026-11-28T10:00:00Z',
    };
    const kpis = buildKpis(summary);
    expect(kpis).toHaveLength(6);
    expect(kpis[0].muted).toBe(true);
    expect(kpis[0].detail).toBe('无销售报表权限');
    expect(kpis[3].value).toBe('3');
    expect(kpis[3].muted).toBe(false);
    expect(kpis[3].detail).toContain('12 个有货 SKU');
  });

  it('mentions shortage and safety-stock counts in the stock KPI detail', () => {
    const summary: DashboardSummary = {
      period: { from: '2026-11-01', to: '2026-11-28' },
      sales: null,
      purchases: null,
      receivables: null,
      payables: null,
      stock: {
        sku_count: 12,
        low_stock_count: 3,
        stock_value: null,
      },
      manufacturing: null,
      cash: null,
      generated_at: '2026-11-28T10:00:00Z',
    };
    const kpis = buildKpis(summary, { shortageCount: 4 });
    expect(kpis[3].value).toBe('3');
    expect(kpis[3].detail).toBe('缺料 4 种 · 安全库存 3');
  });

  it('sorts shortage rows by shortage quantity then work orders', () => {
    const row = (
      code: string,
      shortage: string,
      workOrders: number,
    ): ShortageRow => ({
      product_id: code,
      product_code: code,
      product_name: code,
      spec: null,
      sku_id: `sku-${code}`,
      warehouse_id: '1',
      warehouse_name: '主仓',
      required_qty: '10',
      issued_qty: '0',
      available_qty: '0',
      shortage_qty: shortage,
      work_order_count: workOrders,
    });
    const sorted = sortShortageRows([
      row('A', '2', 1),
      row('B', '5', 1),
      row('C', '5', 3),
      row('D', '1', 9),
    ]);
    expect(sorted.map((item) => item.product_code)).toEqual([
      'C',
      'B',
      'A',
      'D',
    ]);
  });

  it('maps severity tones', () => {
    expect(severityTone('danger')).toBe('danger');
    expect(severityTone('warning')).toBe('warning');
    expect(severityTone('info')).toBe('info');
    expect(severityTone('other')).toBe('info');
  });
});
