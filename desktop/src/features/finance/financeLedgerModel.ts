/**
 * Pure presentation helpers for partner ledgers, monthly statements and
 * account balance corrections. Authoritative balances and transitions stay
 * on the server; this module only shapes labels and pre-flight validation.
 */

const STATEMENT_STATUS_LABELS: Record<string, string> = {
  PENDING: '待审核',
  APPROVED: '已审核',
};

const STATEMENT_STATUS_TONES: Record<string, string> = {
  PENDING: 'warn',
  APPROVED: 'ok',
};

export function statementStatusLabel(status: string | null | undefined): string {
  if (!status) {
    return '—';
  }
  return STATEMENT_STATUS_LABELS[status] ?? status;
}

export function statementStatusTone(status: string | null | undefined): string {
  return (status && STATEMENT_STATUS_TONES[status]) || '';
}

const ADJUSTMENT_DIRECTION_LABELS: Record<string, string> = {
  IN: '增加余额',
  OUT: '减少余额',
};

export function adjustmentDirectionLabel(
  direction: string | null | undefined,
): string {
  if (!direction) {
    return '—';
  }
  return ADJUSTMENT_DIRECTION_LABELS[direction] ?? direction;
}

const ADJUSTMENT_STATUS_LABELS: Record<string, string> = {
  APPROVED: '已生效',
  REVERSED: '已冲正',
};

const ADJUSTMENT_STATUS_TONES: Record<string, string> = {
  APPROVED: 'ok',
  REVERSED: 'danger',
};

export function adjustmentStatusLabel(status: string | null | undefined): string {
  if (!status) {
    return '—';
  }
  return ADJUSTMENT_STATUS_LABELS[status] ?? status;
}

export function adjustmentStatusTone(status: string | null | undefined): string {
  return (status && ADJUSTMENT_STATUS_TONES[status]) || '';
}

const SOURCE_KIND_LABELS: Record<string, string> = {
  DOCUMENT: '业务单据',
  PAYMENT: '收付款',
  ADJUSTMENT: '余额修正',
};

export function ledgerSourceLabel(sourceKind: string | null | undefined): string {
  if (!sourceKind) {
    return '—';
  }
  return SOURCE_KIND_LABELS[sourceKind] ?? sourceKind;
}

export function ledgerSourceTone(sourceKind: string | null | undefined): string {
  if (sourceKind === 'ADJUSTMENT') {
    return 'warn';
  }
  if (sourceKind === 'PAYMENT') {
    return 'info';
  }
  return '';
}

export function isDocumentSource(sourceKind: string | null | undefined): boolean {
  return sourceKind === 'DOCUMENT';
}

/* ------------------------------------------------------------------ */
/* Account correction form helpers                                    */
/* ------------------------------------------------------------------ */

/** Builds the signed decimal string the adjustment endpoint expects. */
export function signedAdjustmentAmount(
  direction: string,
  amount: string,
): string {
  const trimmed = amount.trim().replace(/^\+/, '');
  if (!trimmed) {
    return '';
  }
  return direction === 'OUT' ? `-${trimmed}` : trimmed;
}

/** Minimum correction reason length enforced by the form. */
export const ADJUSTMENT_REASON_MIN_LENGTH = 2;

export function adjustmentReasonError(reason: string): string | null {
  if (reason.trim().length < ADJUSTMENT_REASON_MIN_LENGTH) {
    return `请填写至少 ${ADJUSTMENT_REASON_MIN_LENGTH} 个字符的修正原因`;
  }
  return null;
}

/**
 * Display-only preview of the account balance after a correction. Returns
 * null when the balance is masked or the amount is not a positive number.
 */
export function previewBalanceAfter(
  balance: string | null | undefined,
  direction: string,
  amount: string,
): string | null {
  if (balance === null || balance === undefined || balance === '') {
    return null;
  }
  const balanceNumber = Number(balance);
  const amountNumber = Number(amount);
  if (
    !Number.isFinite(balanceNumber) ||
    !Number.isFinite(amountNumber) ||
    amountNumber <= 0
  ) {
    return null;
  }
  const after =
    direction === 'OUT' ? balanceNumber - amountNumber : balanceNumber + amountNumber;
  return after.toFixed(4);
}
