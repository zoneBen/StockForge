import { describe, expect, it } from 'vitest';
import {
  bomStatusLabel,
  bomStatusTone,
  completionPercent,
  costModeLabel,
  operationStatusLabel,
  operationTypeLabel,
  operationTypeTone,
  workOrderActions,
  workOrderStatusLabel,
  workOrderStatusTone,
} from '@/features/manufacturing/manufacturingModel';

describe('manufacturing labels', () => {
  it('maps BOM and work-order statuses', () => {
    expect(bomStatusLabel('ACTIVE')).toBe('启用');
    expect(bomStatusLabel('inactive')).toBe('停用');
    expect(bomStatusTone('ACTIVE')).toBe('ok');
    expect(bomStatusTone('INACTIVE')).toBe('danger');
    expect(workOrderStatusLabel('IN_PROGRESS')).toBe('生产中');
    expect(workOrderStatusLabel('COMPLETED')).toBe('已完工');
    expect(workOrderStatusTone('IN_PROGRESS')).toBe('info');
    expect(workOrderStatusTone('CLOSED')).toBe('');
  });

  it('maps operation types and cost modes', () => {
    expect(operationTypeLabel('LASER')).toBe('激光');
    expect(operationTypeTone('LASER')).toBe('warn');
    expect(operationStatusLabel('RUNNING')).toBe('进行中');
    expect(costModeLabel('PIECE')).toBe('按件');
    expect(costModeLabel('FIXED')).toBe('固定费用');
  });
});

describe('completionPercent', () => {
  it('computes a clamped percentage', () => {
    expect(completionPercent('5.000000', '10.000000')).toBe(50);
    expect(completionPercent('10.000000', '10.000000')).toBe(100);
    expect(completionPercent('12.000000', '10.000000')).toBe(100);
    expect(completionPercent('1.000000', '0.000000')).toBe(0);
    expect(completionPercent(null, '10')).toBe(0);
  });
});

describe('workOrderActions', () => {
  it('follows the documented state machine', () => {
    expect(workOrderActions('DRAFT')).toMatchObject({
      canEdit: true,
      canDelete: true,
      canRelease: true,
      canIssue: false,
      canClose: false,
    });
    expect(workOrderActions('RELEASED')).toMatchObject({
      canEdit: false,
      canStart: true,
      canIssue: true,
      canReport: true,
      canComplete: true,
      canClose: false,
    });
    expect(workOrderActions('IN_PROGRESS')).toMatchObject({
      canIssue: true,
      canComplete: true,
      canClose: false,
    });
    expect(workOrderActions('COMPLETED')).toMatchObject({
      canIssue: false,
      canClose: true,
    });
    expect(workOrderActions('CLOSED').canIssue).toBe(false);
  });
});
