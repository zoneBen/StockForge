import type {
  AgingBuckets,
  FinancePaymentType,
  FinanceStatus,
} from '@/api/types';
import type { PartnerKind } from '@/features/documents/documentModel';

/**
 * Pure presentation/validation rules for the finance workspace. Anything that
 * is authoritative (balances, allocations, state transitions) stays on the
 * server; this module only shapes labels and pre-flight validation.
 */

export interface FinanceOption<T extends string = string> {
  value: T;
  label: string;
}

export const ACCOUNT_TYPE_OPTIONS: readonly FinanceOption[] = [
  { value: 'CASH', label: '现金' },
  { value: 'BANK', label: '银行账户' },
  { value: 'WECHAT', label: '微信' },
  { value: 'ALIPAY', label: '支付宝' },
  { value: 'OTHER', label: '其他' },
];

const ACCOUNT_TYPE_LABELS: Record<string, string> = Object.fromEntries(
  ACCOUNT_TYPE_OPTIONS.map((option) => [option.value, option.label]),
);

const ACCOUNT_TYPE_TONES: Record<string, string> = {
  CASH: 'warn',
  BANK: 'info',
  WECHAT: 'ok',
  ALIPAY: 'ok',
  OTHER: '',
};

export function accountTypeLabel(type: string | null | undefined): string {
  if (!type) {
    return '—';
  }
  return ACCOUNT_TYPE_LABELS[type] ?? type;
}

export function accountTypeTone(type: string | null | undefined): string {
  return (type && ACCOUNT_TYPE_TONES[type]) || '';
}

/* ------------------------------------------------------------------ */
/* Payments                                                           */
/* ------------------------------------------------------------------ */

export const PAYMENT_TYPE_OPTIONS: readonly FinanceOption[] = [
  { value: 'RECEIPT', label: '收款' },
  { value: 'PAYMENT', label: '付款' },
  { value: 'TRANSFER_FUND', label: '转账' },
];

const PAYMENT_TYPE_LABELS: Record<string, string> = Object.fromEntries(
  PAYMENT_TYPE_OPTIONS.map((option) => [option.value, option.label]),
);

const PAYMENT_TYPE_TONES: Record<string, string> = {
  RECEIPT: 'ok',
  PAYMENT: 'warn',
  TRANSFER_FUND: 'info',
};

export function paymentTypeLabel(type: FinancePaymentType | null | undefined): string {
  if (!type) {
    return '—';
  }
  return PAYMENT_TYPE_LABELS[type] ?? type;
}

export function paymentTypeTone(type: FinancePaymentType | null | undefined): string {
  return (type && PAYMENT_TYPE_TONES[type]) || '';
}

export const PAYMENT_STATUS_OPTIONS: readonly FinanceOption[] = [
  { value: 'DRAFT', label: '草稿' },
  { value: 'APPROVED', label: '已审核' },
  { value: 'VOID', label: '已作废' },
];

const PAYMENT_STATUS_LABELS: Record<string, string> = Object.fromEntries(
  PAYMENT_STATUS_OPTIONS.map((option) => [option.value, option.label]),
);

const PAYMENT_STATUS_TONES: Record<string, string> = {
  DRAFT: 'warn',
  APPROVED: 'ok',
  VOID: 'danger',
};

export function paymentStatusLabel(status: FinanceStatus | null | undefined): string {
  if (!status) {
    return '—';
  }
  return PAYMENT_STATUS_LABELS[status] ?? status;
}

export function paymentStatusTone(status: FinanceStatus | null | undefined): string {
  return (status && PAYMENT_STATUS_TONES[status]) || '';
}

export type PaymentAction = 'view' | 'create' | 'edit' | 'approve' | 'void';

/**
 * Mirrors server-side `finance.PermissionFor`: transfers have dedicated
 * create/approve codes but reuse payment edit/void/view.
 */
export function permissionForPaymentType(
  type: FinancePaymentType,
  action: PaymentAction,
): string {
  if (type === 'TRANSFER_FUND') {
    if (action === 'create') {
      return 'finance.transfer.create';
    }
    if (action === 'approve') {
      return 'finance.transfer.approve';
    }
    if (action === 'view') {
      return 'finance.payment.view';
    }
    return `finance.payment.${action}`;
  }
  return `finance.payment.${action}`;
}

/** Partner kind accepted by a payment type; transfers have no partner. */
export function paymentPartnerKind(
  type: FinancePaymentType | null | undefined,
): PartnerKind | null {
  if (type === 'RECEIPT') {
    return 'CUSTOMER';
  }
  if (type === 'PAYMENT') {
    return 'SUPPLIER';
  }
  return null;
}

/** AR/AP family that a receipt/payment allocates against. */
export function allocationFamily(
  type: FinancePaymentType | null | undefined,
): 'AR' | 'AP' | null {
  if (type === 'RECEIPT') {
    return 'AR';
  }
  if (type === 'PAYMENT') {
    return 'AP';
  }
  return null;
}

export const DIRECTION_LABELS: Record<string, string> = {
  IN: '收入',
  OUT: '支出',
};

export function directionLabel(direction: string | null | undefined): string {
  if (!direction) {
    return '—';
  }
  return DIRECTION_LABELS[direction] ?? direction;
}

export function directionTone(direction: string | null | undefined): string {
  if (direction === 'IN') {
    return 'ok';
  }
  if (direction === 'OUT') {
    return 'warn';
  }
  return '';
}

/* ------------------------------------------------------------------ */
/* Amount parsing and allocation pre-flight validation                */
/* ------------------------------------------------------------------ */

/** Money is stored with four decimal places server-side. */
const SCALE = 10_000;
const DECIMAL_PATTERN = /^\d+(?:\.\d{1,4})?$/;

/** Parses a non-negative decimal string into 1/10000 minor units. */
export function parseDecimalMinor(
  raw: string | number | null | undefined,
): number | null {
  if (raw === null || raw === undefined) {
    return null;
  }
  const text = String(raw).trim();
  if (!text || !DECIMAL_PATTERN.test(text)) {
    return null;
  }
  const value = Number(text);
  if (!Number.isFinite(value) || value < 0) {
    return null;
  }
  return Math.round(value * SCALE);
}

export function parsePositiveMinor(
  raw: string | number | null | undefined,
): number | null {
  const minor = parseDecimalMinor(raw);
  return minor !== null && minor > 0 ? minor : null;
}

export function parseNonNegativeMinor(
  raw: string | number | null | undefined,
): number | null {
  return parseDecimalMinor(raw);
}

export interface AllocationDraftLine {
  billId: string;
  amount: string;
  /** Bill open debt at picker time; null when masked by policy. */
  openDebt: string | number | null;
  /** Return credit applied on top of cash; absent means none. */
  credit?: string;
}

export interface AllocationValidation {
  ok: boolean;
  errors: string[];
  warnings: string[];
  allocatedMinor: number;
  creditMinor: number;
  remainingMinor: number;
}

/**
 * Validates allocation rows against the payment amount and each bill's open
 * debt. `creditPoolMinor` is the total return credit available to the
 * partner; cash plus credit may not exceed a bill's open debt. The server
 * repeats every check inside the approve transaction.
 */
export function validateAllocations(
  amount: string | number | null | undefined,
  lines: readonly AllocationDraftLine[],
  creditPoolMinor: number | null = null,
): AllocationValidation {
  const errors: string[] = [];
  const warnings: string[] = [];
  const totalMinor = parsePositiveMinor(amount);
  if (totalMinor === null) {
    errors.push('单据金额必须是大于 0 的金额（最多 4 位小数）');
  }

  const seen = new Set<string>();
  let allocatedMinor = 0;
  let creditMinor = 0;

  lines.forEach((line, index) => {
    const rowLabel = `第 ${index + 1} 行`;
    if (seen.has(line.billId)) {
      errors.push(`${rowLabel}重复选择了同一张账单`);
    }
    seen.add(line.billId);

    const rowMinor = parsePositiveMinor(line.amount);
    if (rowMinor === null) {
      errors.push(`${rowLabel}核销金额必须是大于 0 的金额`);
      return;
    }

    let rowCredit: number | null = 0;
    if (line.credit !== undefined && line.credit !== '') {
      rowCredit = parseDecimalMinor(line.credit);
      if (rowCredit === null) {
        errors.push(`${rowLabel}退货抵扣金额不合法`);
        return;
      }
    }

    const openMinor = parseDecimalMinor(line.openDebt);
    if (openMinor === null) {
      errors.push(`${rowLabel}无法读取账单未结金额`);
      return;
    }
    if (rowMinor + (rowCredit ?? 0) > openMinor) {
      errors.push(`${rowLabel}核销金额加退货抵扣超过账单未结金额`);
    }
    allocatedMinor += rowMinor;
    creditMinor += rowCredit ?? 0;
  });

  if (creditPoolMinor !== null && creditMinor > creditPoolMinor) {
    errors.push('退货抵扣合计超过可抵扣退货金额');
  }

  if (totalMinor !== null && allocatedMinor > totalMinor) {
    errors.push('核销合计超过单据金额');
  } else if (totalMinor !== null && allocatedMinor < totalMinor && lines.length > 0) {
    warnings.push('核销合计小于单据金额，差额将作为预收 / 预付款');
  }

  return {
    ok: errors.length === 0,
    errors,
    warnings,
    allocatedMinor,
    creditMinor,
    remainingMinor: totalMinor === null ? 0 : totalMinor - allocatedMinor,
  };
}

/** Formats 1/10000 minor units back to a trimmed decimal string. */
export function formatMinorAmount(minor: number): string {
  const text = (minor / SCALE).toFixed(4);
  return text.replace(/\.?0+$/, '') || '0';
}

export interface CreditTargetRequest {
  billId: string;
  creditMinor: number;
}

export interface CreditSource {
  billId: string;
  availableMinor: number;
}

export interface CreditLink {
  returnBillId: string;
  targetBillId: string;
  amountMinor: number;
}

/**
 * Distributes each target bill's credit across the available return bills in
 * date order. Totals are validated before this runs, so leftovers only happen
 * when the caller sent inconsistent state.
 */
export function allocateReturnCredits(
  targets: readonly CreditTargetRequest[],
  sources: readonly CreditSource[],
): CreditLink[] {
  const remaining = sources.map((source) => ({
    billId: source.billId,
    left: Math.max(0, source.availableMinor),
  }));
  const links: CreditLink[] = [];
  for (const target of targets) {
    let left = target.creditMinor;
    if (left <= 0) {
      continue;
    }
    for (const source of remaining) {
      if (left <= 0) {
        break;
      }
      if (source.left <= 0) {
        continue;
      }
      const take = Math.min(left, source.left);
      links.push({
        returnBillId: source.billId,
        targetBillId: target.billId,
        amountMinor: take,
      });
      source.left -= take;
      left -= take;
    }
  }
  return links;
}

/* ------------------------------------------------------------------ */
/* AR/AP aging                                                        */
/* ------------------------------------------------------------------ */

export type AgingBucketKey = keyof Omit<AgingBuckets, 'total'>;

export const AGING_BUCKETS: readonly {
  key: AgingBucketKey;
  label: string;
}[] = [
  { key: 'bucket_0_30', label: '0-30 天' },
  { key: 'bucket_31_60', label: '31-60 天' },
  { key: 'bucket_61_90', label: '61-90 天' },
  { key: 'bucket_over_90', label: '90 天以上' },
];

export const AR_AP_TABS = [
  { value: 'AR' as const, label: '应收', description: '客户欠款与账龄' },
  { value: 'AP' as const, label: '应付', description: '供应商欠款与账龄' },
];
