import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import type { NotificationDTO } from '@/api/notifications';

const api = vi.hoisted(() => ({
  listNotifications: vi.fn(),
  getUnreadNotificationCount: vi.fn(),
  markNotificationRead: vi.fn(),
  markAllNotificationsRead: vi.fn(),
  issueWsTicket: vi.fn(),
}));

vi.mock('@/api/notifications', () => api);
vi.mock('@/api/client', () => ({
  errorMessage: (error: unknown) =>
    error instanceof Error ? error.message : String(error),
}));
vi.mock('@/api/transport', () => ({
  getServerUrl: () => 'http://127.0.0.1:8080',
  isTauriRuntime: () => false,
}));

import { useNotificationsStore } from './notifications';

function notification(overrides: Partial<NotificationDTO> = {}): NotificationDTO {
  return {
    id: 'n1',
    kind: 'EVENT',
    title: '单据已审核',
    body: '单号：SO-001',
    severity: 'SUCCESS',
    created_at: '2026-11-30T10:00:00Z',
    unread: true,
    ...overrides,
  };
}

describe('notifications store', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.clearAllMocks();
  });

  it('loads a page and total', async () => {
    api.listNotifications.mockResolvedValue({
      items: [notification()],
      total: 3,
      page: 1,
      pageSize: 20,
    });
    const store = useNotificationsStore();
    await store.load(1);
    expect(api.listNotifications).toHaveBeenCalledWith({
      page: 1,
      pageSize: 20,
      unread: false,
    });
    expect(store.items).toHaveLength(1);
    expect(store.total).toBe(3);
    expect(store.loaded).toBe(true);
  });

  it('deduplicates realtime notifications by id', () => {
    const store = useNotificationsStore();
    store.items = [notification({ id: 'a', unread: true })];
    store.unread = 1;

    expect(store.prepend(notification({ id: 'a', title: '更新后的标题' }))).toBe(
      false,
    );
    expect(store.items).toHaveLength(1);
    expect(store.items[0].title).toBe('更新后的标题');
    expect(store.unread).toBe(1);

    expect(store.prepend(notification({ id: 'b', unread: true }))).toBe(true);
    expect(store.items).toHaveLength(2);
    expect(store.unread).toBe(2);
  });

  it('handles websocket frames with and without an envelope', () => {
    const store = useNotificationsStore();
    store.realtimeActive = true;
    store.handleRealtimePayload({
      type: 'notification',
      data: notification({ id: 'enveloped' }),
    });
    store.handleRealtimePayload(notification({ id: 'direct' }));
    expect(store.items.map((item) => item.id)).toEqual(['direct', 'enveloped']);
    expect(store.lastEvent?.id).toBe('direct');
  });

  it('marks one notification read optimistically', async () => {
    api.markNotificationRead.mockResolvedValue(undefined);
    const store = useNotificationsStore();
    store.items = [notification({ id: 'a' }), notification({ id: 'b' })];
    store.unread = 2;

    await store.markRead('a');
    expect(api.markNotificationRead).toHaveBeenCalledWith('a');
    expect(store.items[0].unread).toBe(false);
    expect(store.unread).toBe(1);
  });

  it('reverts an optimistic read when the server rejects it', async () => {
    api.markNotificationRead.mockRejectedValue(new Error('离线'));
    const store = useNotificationsStore();
    store.items = [notification({ id: 'a' })];
    store.unread = 1;

    await store.markRead('a');
    expect(store.items[0].unread).toBe(true);
    expect(store.unread).toBe(1);
    expect(store.error).toContain('离线');
  });

  it('marks all read and restores the snapshot on failure', async () => {
    api.markAllNotificationsRead.mockResolvedValueOnce(2);
    const store = useNotificationsStore();
    store.items = [notification({ id: 'a' }), notification({ id: 'b' })];
    store.unread = 2;
    await store.markAllRead();
    expect(store.unread).toBe(0);
    expect(store.items.every((item) => !item.unread)).toBe(true);

    api.markAllNotificationsRead.mockRejectedValueOnce(new Error('失败'));
    store.items = [notification({ id: 'c' })];
    store.unread = 1;
    await store.markAllRead();
    expect(store.unread).toBe(1);
    expect(store.items[0].unread).toBe(true);
    expect(store.error).toContain('失败');
  });

  it('resets the inbox on logout', () => {
    const store = useNotificationsStore();
    store.items = [notification()];
    store.unread = 1;
    store.error = 'x';
    store.reset();
    expect(store.items).toEqual([]);
    expect(store.unread).toBe(0);
    expect(store.error).toBeNull();
    expect(store.loaded).toBe(false);
  });
});
