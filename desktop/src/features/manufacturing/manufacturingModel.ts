import { decimalDivide, parseDecimal } from '@/utils/decimal';

/** Pure labels/tones for BOM and work-order UI. */

export interface ManufacturingOption<T extends string = string> {
  value: T;
  label: string;
}

export const BOM_STATUS_OPTIONS: readonly ManufacturingOption[] = [
  { value: 'DRAFT', label: '草稿' },
  { value: 'ACTIVE', label: '启用' },
  { value: 'INACTIVE', label: '停用' },
];

const BOM_STATUS_LABELS: Record<string, string> = Object.fromEntries(
  BOM_STATUS_OPTIONS.map((option) => [option.value, option.label]),
);

const BOM_STATUS_TONES: Record<string, string> = {
  DRAFT: 'warn',
  ACTIVE: 'ok',
  INACTIVE: 'danger',
};

export function bomStatusLabel(status: string | null | undefined): string {
  return status ? (BOM_STATUS_LABELS[status.toUpperCase()] ?? status) : '—';
}

export function bomStatusTone(status: string | null | undefined): string {
  return (status && BOM_STATUS_TONES[status.toUpperCase()]) || '';
}

export const WORK_ORDER_STATUS_OPTIONS: readonly ManufacturingOption[] = [
  { value: 'DRAFT', label: '草稿' },
  { value: 'RELEASED', label: '已下达' },
  { value: 'IN_PROGRESS', label: '生产中' },
  { value: 'COMPLETED', label: '已完工' },
  { value: 'CLOSED', label: '已关闭' },
];

const WO_STATUS_LABELS: Record<string, string> = Object.fromEntries(
  WORK_ORDER_STATUS_OPTIONS.map((option) => [option.value, option.label]),
);

const WO_STATUS_TONES: Record<string, string> = {
  DRAFT: 'warn',
  RELEASED: 'info',
  IN_PROGRESS: 'info',
  COMPLETED: 'ok',
  CLOSED: '',
};

export function workOrderStatusLabel(status: string | null | undefined): string {
  return status ? (WO_STATUS_LABELS[status.toUpperCase()] ?? status) : '—';
}

export function workOrderStatusTone(status: string | null | undefined): string {
  return (status && WO_STATUS_TONES[status.toUpperCase()]) || '';
}

export const OPERATION_TYPE_OPTIONS: readonly ManufacturingOption[] = [
  { value: 'ASSEMBLY', label: '组装' },
  { value: 'LASER', label: '激光' },
  { value: 'PACKING', label: '包装' },
  { value: 'QC', label: '质检' },
  { value: 'OTHER', label: '其他' },
];

const OP_TYPE_LABELS: Record<string, string> = Object.fromEntries(
  OPERATION_TYPE_OPTIONS.map((option) => [option.value, option.label]),
);

const OP_TYPE_TONES: Record<string, string> = {
  ASSEMBLY: 'info',
  LASER: 'warn',
  PACKING: '',
  QC: 'ok',
  OTHER: '',
};

export function operationTypeLabel(type: string | null | undefined): string {
  return type ? (OP_TYPE_LABELS[type.toUpperCase()] ?? type) : '—';
}

export function operationTypeTone(type: string | null | undefined): string {
  return (type && OP_TYPE_TONES[type.toUpperCase()]) || '';
}

export const COST_MODE_OPTIONS: readonly ManufacturingOption[] = [
  { value: 'TIME', label: '按工时（元/分钟）' },
  { value: 'PIECE', label: '按件' },
  { value: 'FIXED', label: '固定费用' },
];

const COST_MODE_LABELS: Record<string, string> = Object.fromEntries(
  COST_MODE_OPTIONS.map((option) => [option.value, option.label]),
);

export function costModeLabel(mode: string | null | undefined): string {
  return mode ? (COST_MODE_LABELS[mode.toUpperCase()] ?? mode) : '—';
}

export const OP_STATUS_LABELS: Record<string, string> = {
  PENDING: '待开始',
  RUNNING: '进行中',
  DONE: '已完成',
};

const OP_STATUS_TONES: Record<string, string> = {
  PENDING: '',
  RUNNING: 'info',
  DONE: 'ok',
};

export function operationStatusLabel(status: string | null | undefined): string {
  return status ? (OP_STATUS_LABELS[status.toUpperCase()] ?? status) : '—';
}

export function operationStatusTone(status: string | null | undefined): string {
  return (status && OP_STATUS_TONES[status.toUpperCase()]) || '';
}

/** Completion percentage clamped to 0..100 for progress bars. */
export function completionPercent(
  completed: string | null | undefined,
  planned: string | null | undefined,
): number {
  const plannedValue = parseDecimal(planned);
  if (!plannedValue || plannedValue.value <= 0n) {
    return 0;
  }
  const raw = decimalDivide(completed, planned, 2);
  const value = Number(raw);
  if (!Number.isFinite(value)) {
    return 0;
  }
  return Math.max(0, Math.min(100, value * 100));
}

/** Actions allowed by the work-order state machine. */
export function workOrderActions(status: string): {
  canEdit: boolean;
  canDelete: boolean;
  canRelease: boolean;
  canStart: boolean;
  canIssue: boolean;
  canReport: boolean;
  canComplete: boolean;
  canClose: boolean;
} {
  const current = status.toUpperCase();
  return {
    canEdit: current === 'DRAFT',
    canDelete: current === 'DRAFT',
    canRelease: current === 'DRAFT',
    canStart: current === 'RELEASED',
    canIssue: current === 'RELEASED' || current === 'IN_PROGRESS',
    canReport: current === 'RELEASED' || current === 'IN_PROGRESS',
    canComplete: current === 'RELEASED' || current === 'IN_PROGRESS',
    canClose: current === 'COMPLETED',
  };
}
