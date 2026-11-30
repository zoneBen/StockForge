import { describe, expect, it } from 'vitest';
import type { NotificationDTO, NotificationRule } from '@/api/notifications';
import {
  countUnread,
  groupRulesByEntity,
  markAllNotificationsReadLocally,
  markNotificationReadLocally,
  normalizeSeverity,
  resolveNotificationLink,
  severityMeta,
  summarizePayload,
  upsertNotification,
} from './model';

function notification(overrides: Partial<NotificationDTO> = {}): NotificationDTO {
  return {
    id: '1',
    kind: 'EVENT',
    title: '单据已审核',
    body: '单号：SO-001',
    severity: 'INFO',
    created_at: '2026-11-30T10:00:00Z',
    unread: true,
    ...overrides,
  };
}

function rule(overrides: Partial<NotificationRule> = {}): NotificationRule {
  return {
    event_key: 'biz_document.APPROVE',
    entity_type: 'biz_document',
    action: 'APPROVE',
    label: '单据已审核',
    record_enabled: true,
    broadcast_enabled: true,
    recipients: { all: true },
    channels: ['inapp'],
    title_template: '{{doc_type_label}}{{action_label}}',
    body_template: '单号：{{doc_no}}',
    severity: 'SUCCESS',
    defaults: {
      record_enabled: true,
      broadcast_enabled: true,
      recipients: { all: true },
      channels: ['inapp'],
      title_template: '',
      body_template: '',
      severity: 'SUCCESS',
    },
    ...overrides,
  };
}

describe('normalizeSeverity', () => {
  it('keeps known severities and falls back to INFO', () => {
    expect(normalizeSeverity('warning')).toBe('WARNING');
    expect(normalizeSeverity('CRITICAL')).toBe('CRITICAL');
    expect(normalizeSeverity('broken')).toBe('INFO');
    expect(normalizeSeverity(null)).toBe('INFO');
  });

  it('maps severities to i18n keys and classes', () => {
    expect(severityMeta('ERROR')).toEqual({
      labelKey: 'notifications.severityError',
      className: 'severity--error',
    });
    expect(severityMeta('unknown').className).toBe('severity--info');
  });
});

describe('upsertNotification', () => {
  it('prepends a new notification and caps the list', () => {
    const list = [notification({ id: 'a' }), notification({ id: 'b' })];
    const next = upsertNotification(list, notification({ id: 'c' }), 2);
    expect(next.map((item) => item.id)).toEqual(['c', 'a']);
  });

  it('deduplicates by id without flipping a read item back to unread', () => {
    const existing = notification({
      id: 'a',
      unread: false,
      read_at: '2026-11-30T11:00:00Z',
    });
    const next = upsertNotification([existing], notification({ id: 'a' }));
    expect(next).toHaveLength(1);
    expect(next[0].unread).toBe(false);
    expect(next[0].read_at).toBe('2026-11-30T11:00:00Z');
  });

  it('replaces the title of an existing notification', () => {
    const next = upsertNotification(
      [notification({ id: 'a', title: '旧标题' })],
      notification({ id: 'a', title: '新标题' }),
    );
    expect(next[0].title).toBe('新标题');
  });
});

describe('read helpers', () => {
  it('marks one item read with a timestamp', () => {
    const list = [notification({ id: 'a' }), notification({ id: 'b' })];
    const next = markNotificationReadLocally(list, 'a', '2026-11-30T12:00:00Z');
    expect(next[0]).toMatchObject({
      id: 'a',
      unread: false,
      read_at: '2026-11-30T12:00:00Z',
    });
    expect(next[1].unread).toBe(true);
    expect(list[0].unread).toBe(true);
  });

  it('marks all items read and counts unread', () => {
    const list = [notification({ id: 'a' }), notification({ id: 'b', unread: false })];
    expect(countUnread(list)).toBe(1);
    const next = markAllNotificationsReadLocally(list, '2026-11-30T12:00:00Z');
    expect(countUnread(next)).toBe(0);
  });
});

describe('groupRulesByEntity', () => {
  it('groups rules in server order and derives the readable entity label', () => {
    const groups = groupRulesByEntity([
      rule(),
      rule({ event_key: 'biz_document.VOID', label: '单据已作废' }),
      rule({ event_key: 'md_product.CREATE', entity_type: 'md_product', label: '商品已创建' }),
    ]);
    expect(groups.map((group) => group.entityType)).toEqual([
      'biz_document',
      'md_product',
    ]);
    expect(groups[0].label).toBe('单据');
    expect(groups[0].items).toHaveLength(2);
  });
});

describe('resolveNotificationLink', () => {
  it('classifies internal, external and empty links', () => {
    expect(resolveNotificationLink('/documents/SO-001')).toEqual({
      kind: 'internal',
      path: '/documents/SO-001',
    });
    expect(resolveNotificationLink('https://example.com/x')).toEqual({
      kind: 'external',
      url: 'https://example.com/x',
    });
    expect(resolveNotificationLink('//evil.example.com')).toEqual({ kind: 'none' });
    expect(resolveNotificationLink(null)).toEqual({ kind: 'none' });
  });
});

describe('summarizePayload', () => {
  it('serializes objects and truncates long values', () => {
    expect(summarizePayload({ doc_no: 'SO-001' })).toBe('{"doc_no":"SO-001"}');
    expect(summarizePayload({ text: 'x'.repeat(400) }, 20)).toHaveLength(21);
    expect(summarizePayload(null)).toBe('—');
  });
});
