import { describe, expect, it } from 'vitest';
import {
  AGING_BUCKETS,
  accountTypeLabel,
  allocationFamily,
  directionLabel,
  directionTone,
  parseDecimalMinor,
  parsePositiveMinor,
  paymentPartnerKind,
  paymentStatusLabel,
  paymentStatusTone,
  paymentTypeLabel,
  paymentTypeTone,
  permissionForPaymentType,
  validateAllocations,
} from '../src/features/finance/financeModel';

describe('finance labels', () => {
  it('maps account and payment labels with safe fallbacks', () => {
    expect(accountTypeLabel('CASH')).toBe('现金');
    expect(accountTypeLabel('BANK')).toBe('银行账户');
    expect(accountTypeLabel('CRYPTO')).toBe('CRYPTO');
    expect(accountTypeLabel(null)).toBe('—');

    expect(paymentTypeLabel('RECEIPT')).toBe('收款');
    expect(paymentTypeLabel('PAYMENT')).toBe('付款');
    expect(paymentTypeLabel('TRANSFER_FUND')).toBe('转账');
    expect(paymentTypeLabel('OTHER')).toBe('OTHER');

    expect(paymentStatusLabel('DRAFT')).toBe('草稿');
    expect(paymentStatusLabel('APPROVED')).toBe('已审核');
    expect(paymentStatusLabel('VOID')).toBe('已作废');
    expect(paymentStatusTone('APPROVED')).toBe('ok');
    expect(paymentTypeTone('PAYMENT')).toBe('warn');
  });

  it('maps ledger direction labels and tones', () => {
    expect(directionLabel('IN')).toBe('收入');
    expect(directionLabel('OUT')).toBe('支出');
    expect(directionTone('IN')).toBe('ok');
    expect(directionTone('OUT')).toBe('warn');
    expect(directionTone(undefined)).toBe('');
  });

  it('exposes four aging buckets in order', () => {
    expect(AGING_BUCKETS.map((bucket) => bucket.key)).toEqual([
      'bucket_0_30',
      'bucket_31_60',
      'bucket_61_90',
      'bucket_over_90',
    ]);
  });
});

describe('payment permissions', () => {
  it('uses payment permissions for receipts and payments', () => {
    expect(permissionForPaymentType('RECEIPT', 'create')).toBe(
      'finance.payment.create',
    );
    expect(permissionForPaymentType('PAYMENT', 'approve')).toBe(
      'finance.payment.approve',
    );
    expect(permissionForPaymentType('PAYMENT', 'void')).toBe('finance.payment.void');
    expect(permissionForPaymentType('RECEIPT', 'view')).toBe('finance.payment.view');
  });

  it('uses dedicated transfer create/approve but shares edit/void/view', () => {
    expect(permissionForPaymentType('TRANSFER_FUND', 'create')).toBe(
      'finance.transfer.create',
    );
    expect(permissionForPaymentType('TRANSFER_FUND', 'approve')).toBe(
      'finance.transfer.approve',
    );
    expect(permissionForPaymentType('TRANSFER_FUND', 'edit')).toBe(
      'finance.payment.edit',
    );
    expect(permissionForPaymentType('TRANSFER_FUND', 'void')).toBe(
      'finance.payment.void',
    );
    expect(permissionForPaymentType('TRANSFER_FUND', 'view')).toBe(
      'finance.payment.view',
    );
  });

  it('maps partner kinds and allocation families', () => {
    expect(paymentPartnerKind('RECEIPT')).toBe('CUSTOMER');
    expect(paymentPartnerKind('PAYMENT')).toBe('SUPPLIER');
    expect(paymentPartnerKind('TRANSFER_FUND')).toBeNull();
    expect(allocationFamily('RECEIPT')).toBe('AR');
    expect(allocationFamily('PAYMENT')).toBe('AP');
    expect(allocationFamily('TRANSFER_FUND')).toBeNull();
  });
});

describe('amount parsing', () => {
  it('parses decimals with up to four places into minor units', () => {
    expect(parseDecimalMinor('12.3456')).toBe(123456);
    expect(parseDecimalMinor('0')).toBe(0);
    expect(parseDecimalMinor(' 100.5 ')).toBe(1005000);
    expect(parseDecimalMinor(30)).toBe(300000);
  });

  it('rejects negatives, excess precision and non-numeric input', () => {
    expect(parseDecimalMinor('-1')).toBeNull();
    expect(parseDecimalMinor('1.23456')).toBeNull();
    expect(parseDecimalMinor('abc')).toBeNull();
    expect(parseDecimalMinor('')).toBeNull();
    expect(parseDecimalMinor(null)).toBeNull();
  });

  it('requires positive values for payment amounts', () => {
    expect(parsePositiveMinor('0')).toBeNull();
    expect(parsePositiveMinor('0.0001')).toBe(1);
    expect(parsePositiveMinor('10')).toBe(100000);
  });
});

describe('allocation validation', () => {
  it('accepts a partial allocation and warns about the unallocated remainder', () => {
    const result = validateAllocations('100', [
      { billId: '1', amount: '40', openDebt: '100' },
    ]);
    expect(result.ok).toBe(true);
    expect(result.errors).toEqual([]);
    expect(result.allocatedMinor).toBe(400000);
    expect(result.remainingMinor).toBe(600000);
    expect(result.warnings).toHaveLength(1);
  });

  it('rejects allocations exceeding the payment amount', () => {
    const result = validateAllocations('100', [
      { billId: '1', amount: '60', openDebt: '100' },
      { billId: '2', amount: '50', openDebt: '100' },
    ]);
    expect(result.ok).toBe(false);
    expect(result.errors).toContain('核销合计超过单据金额');
  });

  it('rejects a row exceeding the bill open debt', () => {
    const result = validateAllocations('100', [
      { billId: '1', amount: '80', openDebt: '50' },
    ]);
    expect(result.ok).toBe(false);
    expect(result.errors).toContain('第 1 行核销金额超过账单未结金额');
  });

  it('allows an unallocated receipt (prepayment) without a warning', () => {
    const result = validateAllocations('100', []);
    expect(result.ok).toBe(true);
    expect(result.allocatedMinor).toBe(0);
    expect(result.remainingMinor).toBe(1000000);
    expect(result.warnings).toEqual([]);
  });

  it('rejects invalid, zero and duplicate rows', () => {
    const invalid = validateAllocations('100', [
      { billId: '1', amount: 'abc', openDebt: '100' },
    ]);
    expect(invalid.ok).toBe(false);

    const zero = validateAllocations('100', [
      { billId: '1', amount: '0', openDebt: '100' },
    ]);
    expect(zero.ok).toBe(false);

    const duplicate = validateAllocations('100', [
      { billId: '1', amount: '10', openDebt: '100' },
      { billId: '1', amount: '10', openDebt: '100' },
    ]);
    expect(duplicate.ok).toBe(false);
    expect(duplicate.errors).toContain('第 2 行重复选择了同一张账单');
  });

  it('rejects an invalid payment amount', () => {
    const result = validateAllocations('0', []);
    expect(result.ok).toBe(false);
    expect(result.errors[0]).toContain('单据金额');
  });
});
