import { describe, expect, it } from 'vitest';
import {
  ADJUSTMENT_REASON_MIN_LENGTH,
  adjustmentDirectionLabel,
  adjustmentReasonError,
  adjustmentStatusLabel,
  adjustmentStatusTone,
  isDocumentSource,
  ledgerSourceLabel,
  ledgerSourceTone,
  previewBalanceAfter,
  signedAdjustmentAmount,
  statementStatusLabel,
  statementStatusTone,
} from '../src/features/finance/financeLedgerModel';

describe('partner statement labels', () => {
  it('maps statement statuses and tones with safe fallbacks', () => {
    expect(statementStatusLabel('PENDING')).toBe('待审核');
    expect(statementStatusLabel('APPROVED')).toBe('已审核');
    expect(statementStatusLabel('UNKNOWN')).toBe('UNKNOWN');
    expect(statementStatusLabel(null)).toBe('—');

    expect(statementStatusTone('PENDING')).toBe('warn');
    expect(statementStatusTone('APPROVED')).toBe('ok');
    expect(statementStatusTone(undefined)).toBe('');
  });
});

describe('account correction labels', () => {
  it('maps adjustment direction, status and source kinds', () => {
    expect(adjustmentDirectionLabel('IN')).toBe('增加余额');
    expect(adjustmentDirectionLabel('OUT')).toBe('减少余额');
    expect(adjustmentDirectionLabel(null)).toBe('—');

    expect(adjustmentStatusLabel('APPROVED')).toBe('已生效');
    expect(adjustmentStatusLabel('REVERSED')).toBe('已冲正');
    expect(adjustmentStatusTone('APPROVED')).toBe('ok');
    expect(adjustmentStatusTone('REVERSED')).toBe('danger');

    expect(ledgerSourceLabel('DOCUMENT')).toBe('业务单据');
    expect(ledgerSourceLabel('PAYMENT')).toBe('收付款');
    expect(ledgerSourceLabel('ADJUSTMENT')).toBe('余额修正');
    expect(ledgerSourceTone('ADJUSTMENT')).toBe('warn');
    expect(isDocumentSource('DOCUMENT')).toBe(true);
    expect(isDocumentSource('PAYMENT')).toBe(false);
  });
});

describe('account correction form helpers', () => {
  it('builds signed decimal strings from direction and amount', () => {
    expect(signedAdjustmentAmount('IN', '100.5')).toBe('100.5');
    expect(signedAdjustmentAmount('OUT', '100.5')).toBe('-100.5');
    expect(signedAdjustmentAmount('OUT', '  20 ')).toBe('-20');
    expect(signedAdjustmentAmount('IN', '')).toBe('');
  });

  it('requires a reason of at least two characters', () => {
    expect(ADJUSTMENT_REASON_MIN_LENGTH).toBe(2);
    expect(adjustmentReasonError('')).toContain('至少 2 个字符');
    expect(adjustmentReasonError(' ')).toContain('至少 2 个字符');
    expect(adjustmentReasonError('盘亏')).toBeNull();
  });

  it('previews the balance after a correction', () => {
    expect(previewBalanceAfter('100.0000', 'IN', '25.5')).toBe('125.5000');
    expect(previewBalanceAfter('100.0000', 'OUT', '25.5')).toBe('74.5000');
    expect(previewBalanceAfter(null, 'IN', '10')).toBeNull();
    expect(previewBalanceAfter('100', 'IN', '0')).toBeNull();
    expect(previewBalanceAfter('100', 'IN', 'abc')).toBeNull();
  });
});
