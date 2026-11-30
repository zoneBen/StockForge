import type {
  NotificationDTO,
  NotificationRule,
  NotificationSeverity,
} from '@/api/notifications';
import type { MessageKey } from '@/i18n/messages/zh-CN';

export const NOTIFICATION_LIST_LIMIT = 60;

const SEVERITIES: NotificationSeverity[] = [
  'INFO',
  'SUCCESS',
  'WARNING',
  'ERROR',
  'CRITICAL',
];

/** Normalizes arbitrary server values to a known severity. */
export function normalizeSeverity(value: unknown): NotificationSeverity {
  if (typeof value !== 'string') {
    return 'INFO';
  }
  const upper = value.trim().toUpperCase();
  return SEVERITIES.includes(upper as NotificationSeverity)
    ? (upper as NotificationSeverity)
    : 'INFO';
}

export interface SeverityMeta {
  labelKey: MessageKey;
  className: string;
}

/** Stable i18n key/class pair used by the bell and the notification list. */
export function severityMeta(value: unknown): SeverityMeta {
  switch (normalizeSeverity(value)) {
    case 'SUCCESS':
      return { labelKey: 'notifications.severitySuccess', className: 'severity--success' };
    case 'WARNING':
      return { labelKey: 'notifications.severityWarning', className: 'severity--warning' };
    case 'ERROR':
      return { labelKey: 'notifications.severityError', className: 'severity--error' };
    case 'CRITICAL':
      return { labelKey: 'notifications.severityCritical', className: 'severity--critical' };
    default:
      return { labelKey: 'notifications.severityInfo', className: 'severity--info' };
  }
}

/**
 * Inserts one notification at the head of the list, de-duplicating by id.
 * An already-read copy is never flipped back to unread by a late realtime
 * frame; the newest payload otherwise wins. The list is capped so a long
 * session cannot grow it without bound.
 */
export function upsertNotification(
  items: readonly NotificationDTO[],
  incoming: NotificationDTO,
  limit = NOTIFICATION_LIST_LIMIT,
): NotificationDTO[] {
  if (!incoming?.id) {
    return items.slice();
  }
  const existing = items.find((item) => item.id === incoming.id);
  const merged: NotificationDTO = existing
    ? {
        ...existing,
        ...incoming,
        unread: Boolean(existing.unread && incoming.unread),
        read_at: incoming.read_at ?? existing.read_at ?? null,
      }
    : incoming;
  const next = [merged, ...items.filter((item) => item.id !== incoming.id)];
  return next.length > limit ? next.slice(0, limit) : next;
}

/** Marks one notification read without mutating the input array. */
export function markNotificationReadLocally(
  items: readonly NotificationDTO[],
  id: string,
  readAt = new Date().toISOString(),
): NotificationDTO[] {
  return items.map((item) =>
    item.id === id && item.unread
      ? { ...item, unread: false, read_at: item.read_at ?? readAt }
      : item,
  );
}

/** Marks every notification read, preserving already-read timestamps. */
export function markAllNotificationsReadLocally(
  items: readonly NotificationDTO[],
  readAt = new Date().toISOString(),
): NotificationDTO[] {
  return items.map((item) =>
    item.unread ? { ...item, unread: false, read_at: item.read_at ?? readAt } : item,
  );
}

export function countUnread(items: readonly NotificationDTO[]): number {
  return items.reduce((total, item) => (item.unread ? total + 1 : total), 0);
}

export interface RuleGroup {
  entityType: string;
  label: string;
  items: NotificationRule[];
}

/** Groups the flat rule catalogue by entity type in server order. */
export function groupRulesByEntity(
  rules: readonly NotificationRule[],
): RuleGroup[] {
  const groups: RuleGroup[] = [];
  const byType = new Map<string, RuleGroup>();
  for (const rule of rules) {
    let group = byType.get(rule.entity_type);
    if (!group) {
      group = {
        entityType: rule.entity_type,
        label: entityLabel(rule),
        items: [],
      };
      byType.set(rule.entity_type, group);
      groups.push(group);
    }
    group.items.push(rule);
  }
  return groups;
}

function entityLabel(rule: NotificationRule): string {
  const sample = rule.label ?? '';
  if (!sample) {
    return rule.entity_type;
  }
  // `label` is "单据已审核"; the entity prefix is the readable part before
  // the action suffix. Falling back to the raw type keeps grouping stable.
  const actionSuffixes = [
    '已创建',
    '已更新',
    '已删除',
    '已提交',
    '已审核',
    '已反审核',
    '已作废',
    '已恢复',
    '已完成',
    '已打印',
    '已导出',
    '登录',
    '退出',
  ];
  for (const suffix of actionSuffixes) {
    if (sample.endsWith(suffix) && sample.length > suffix.length) {
      return sample.slice(0, -suffix.length);
    }
  }
  return rule.entity_type;
}

/** Internal app links are routed; anything else is left to the OS browser. */
export type NotificationLinkTarget =
  | { kind: 'internal'; path: string }
  | { kind: 'external'; url: string }
  | { kind: 'none' };

export function resolveNotificationLink(
  link: string | null | undefined,
): NotificationLinkTarget {
  const raw = (link ?? '').trim();
  if (!raw) {
    return { kind: 'none' };
  }
  if (raw.startsWith('/') && !raw.startsWith('//')) {
    return { kind: 'internal', path: raw };
  }
  if (/^https?:\/\//i.test(raw)) {
    return { kind: 'external', url: raw };
  }
  return { kind: 'none' };
}

/** One-line summary for the admin event log payload cell. */
export function summarizePayload(payload: unknown, maxLength = 160): string {
  if (payload === null || payload === undefined) {
    return '—';
  }
  let text: string;
  try {
    text = typeof payload === 'string' ? payload : JSON.stringify(payload);
  } catch {
    text = String(payload);
  }
  if (!text) {
    return '—';
  }
  return text.length > maxLength ? `${text.slice(0, maxLength)}…` : text;
}
