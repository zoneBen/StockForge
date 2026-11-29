import type {
  DashboardSummary,
  DashboardTodo,
  DashboardTrendSeries,
  ShortageRow,
} from '@/api/types';
import { formatMoney } from '@/utils/money';

export type KpiTone =
  | 'sales'
  | 'purchase'
  | 'receivable'
  | 'stock'
  | 'workorder'
  | 'cash'
  | 'muted';

export interface KpiCard {
  code: string;
  label: string;
  value: string;
  detail: string;
  tone: KpiTone;
  muted: boolean;
}

export interface SeriesStyle {
  color: string;
  dash?: string;
}

export const SERIES_STYLES: Record<string, SeriesStyle> = {
  SALES: { color: '#2b5a9c' },
  RETAIL: { color: '#c9a227' },
  PURCHASES: { color: '#2f6f6a', dash: '5 4' },
};

const CHART = { width: 760, height: 240, top: 18, right: 18, bottom: 30, left: 52 };

/** Rounds a maximum up to 1/2/5 × 10^n so axis labels stay readable. */
export function niceCeiling(value: number): number {
  if (!Number.isFinite(value) || value <= 0) {
    return 1;
  }
  const exponent = Math.pow(10, Math.floor(Math.log10(value)));
  const fraction = value / exponent;
  const nice = fraction <= 1 ? 1 : fraction <= 2 ? 2 : fraction <= 5 ? 5 : 10;
  return nice * exponent;
}

export function seriesMax(series: DashboardTrendSeries[]): number {
  let max = 0;
  for (const item of series) {
    for (const point of item.points) {
      const value = Number(point.value);
      if (Number.isFinite(value) && value > max) {
        max = value;
      }
    }
  }
  return niceCeiling(max);
}

function xAt(index: number, count: number): number {
  if (count <= 1) {
    return CHART.left;
  }
  return CHART.left + (index / (count - 1)) * (CHART.width - CHART.left - CHART.right);
}

function yAt(value: number, max: number): number {
  const ratio = max <= 0 ? 0 : Math.min(1, Math.max(0, value / max));
  return CHART.top + (1 - ratio) * (CHART.height - CHART.top - CHART.bottom);
}

/** X position of one point; used by the hover targets in the template. */
export function chartPointX(series: DashboardTrendSeries, index: number): number {
  return xAt(index, series.points.length);
}

/** Y position of one value. */
export function chartPointY(value: string, max: number): number {
  return yAt(Number(value), max);
}

/** Local calendar date `days` before `now`, formatted YYYY-MM-DD. */
export function isoDaysAgo(days: number, now = new Date()): string {
  const date = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  date.setDate(date.getDate() - days);
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

export interface ChartPath {
  line: string;
  area: string;
  last: { x: number; y: number } | null;
}

/** Maps one series to SVG line/area path data. */
export function buildSeriesPath(series: DashboardTrendSeries, max: number): ChartPath {
  const points = series.points.map((point, index) => ({
    x: xAt(index, series.points.length),
    y: yAt(Number(point.value), max),
  }));
  if (points.length === 0) {
    return { line: '', area: '', last: null };
  }
  const line = points
    .map((point, index) => `${index === 0 ? 'M' : 'L'}${point.x.toFixed(2)},${point.y.toFixed(2)}`)
    .join(' ');
  const baseline = CHART.height - CHART.bottom;
  const area = `${line} L${points[points.length - 1].x.toFixed(2)},${baseline} L${points[0].x.toFixed(2)},${baseline} Z`;
  return { line, area, last: points[points.length - 1] };
}

export function chartAxis(max: number): { y: number; label: string }[] {
  return [0, 0.5, 1].map((ratio) => ({
    y: yAt(max * ratio, max),
    label: formatCompactMoney(max * ratio),
  }));
}

export function chartXLabels(series: DashboardTrendSeries[]): { x: number; label: string }[] {
  const points = series[0]?.points ?? [];
  if (points.length === 0) {
    return [];
  }
  const indexes = [0, Math.floor((points.length - 1) / 2), points.length - 1].filter(
    (value, index, list) => list.indexOf(value) === index,
  );
  return indexes.map((index) => ({
    x: xAt(index, points.length),
    label: points[index].date.slice(5),
  }));
}

export function formatCompactMoney(value: string | number | null | undefined): string {
  if (value === null || value === undefined || value === '') {
    return '—';
  }
  const numeric = Number(value);
  if (!Number.isFinite(numeric)) {
    return '—';
  }
  const absolute = Math.abs(numeric);
  const sign = numeric < 0 ? '-' : '';
  if (absolute >= 100_000_000) {
    return `${sign}${(absolute / 100_000_000).toFixed(2)}亿`;
  }
  if (absolute >= 10_000) {
    return `${sign}${(absolute / 10_000).toFixed(1)}万`;
  }
  return formatMoney(numeric, { minimumFractionDigits: 0, maximumFractionDigits: 0 });
}

export interface KpiOptions {
  /** Work-order material shortage line count, when the user may view it. */
  shortageCount?: number | null;
}

/** Sorts shortage rows by shortage quantity descending, then work orders. */
export function sortShortageRows(rows: readonly ShortageRow[]): ShortageRow[] {
  return [...rows].sort((left, right) => {
    const shortageDiff = Number(right.shortage_qty) - Number(left.shortage_qty);
    if (Number.isFinite(shortageDiff) && shortageDiff !== 0) {
      return shortageDiff;
    }
    const orderDiff = right.work_order_count - left.work_order_count;
    if (orderDiff !== 0) {
      return orderDiff;
    }
    return left.product_code.localeCompare(right.product_code);
  });
}

/** Builds KPI cards; locked sections stay visible but muted. */
export function buildKpis(
  summary: DashboardSummary,
  options: KpiOptions = {},
): KpiCard[] {
  const sales = summary.sales;
  const purchases = summary.purchases;
  const receivables = summary.receivables;
  const stock = summary.stock;
  const manufacturing = summary.manufacturing;
  const cash = summary.cash;
  const shortageCount = options.shortageCount;

  return [
    {
      code: 'SALE',
      label: '销售额',
      value: sales ? formatMoney(sales.amount) : '—',
      detail: sales
        ? `${sales.doc_count} 张 · 零售 ${formatMoney(sales.retail_amount)}`
        : '无销售报表权限',
      tone: sales ? 'sales' : 'muted',
      muted: !sales,
    },
    {
      code: 'BUY',
      label: '采购额',
      value: purchases ? formatMoney(purchases.amount) : '—',
      detail: purchases
        ? `${purchases.doc_count} 张 · 退货 ${formatMoney(purchases.return_amount)}`
        : '无采购报表权限',
      tone: purchases ? 'purchase' : 'muted',
      muted: !purchases,
    },
    {
      code: 'AR',
      label: '应收未收',
      value: receivables ? formatMoney(receivables.open_amount) : '—',
      detail: receivables
        ? `${receivables.open_count} 张 · 逾期 ${receivables.overdue_count} 张`
        : '无应收应付权限',
      tone: receivables ? 'receivable' : 'muted',
      muted: !receivables,
    },
    {
      code: 'STK',
      label: '库存预警',
      value: stock ? String(stock.low_stock_count) : '—',
      detail: stock
        ? shortageCount != null
          ? `缺料 ${shortageCount} 种 · 安全库存 ${stock.low_stock_count}`
          : `${stock.sku_count} 个有货 SKU${
              stock.stock_value ? ` · 货值 ${formatCompactMoney(stock.stock_value)}` : ''
            }`
        : '无库存报表权限',
      tone: stock ? 'stock' : 'muted',
      muted: !stock,
    },
    {
      code: 'WO',
      label: '在制工作单',
      value: manufacturing ? String(manufacturing.open_count) : '—',
      detail: manufacturing
        ? `进行中 ${manufacturing.in_progress_count} · 逾期 ${manufacturing.overdue_count}`
        : '无生产权限',
      tone: manufacturing ? 'workorder' : 'muted',
      muted: !manufacturing,
    },
    {
      code: 'CASH',
      label: '资金余额',
      value: cash ? formatMoney(cash.net_balance) : '—',
      detail: cash
        ? cash.payables
          ? `账户 ${formatMoney(cash.balance)} · 应付 ${formatMoney(cash.payables)}`
          : '账户数据范围内合计'
        : '无资金账户权限',
      tone: cash ? 'cash' : 'muted',
      muted: !cash,
    },
  ];
}

export function severityTone(severity: string): 'info' | 'warning' | 'danger' {
  if (severity === 'danger') {
    return 'danger';
  }
  if (severity === 'warning') {
    return 'warning';
  }
  return 'info';
}

export function todoAmountLabel(todo: DashboardTodo): string {
  return todo.amount ? formatMoney(todo.amount) : '';
}

export const CHART_GEOMETRY = CHART;
