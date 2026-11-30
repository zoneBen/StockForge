import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import {
  getUnreadNotificationCount,
  issueWsTicket,
  listNotifications,
  markAllNotificationsRead,
  markNotificationRead,
} from '@/api/notifications';
import type { NotificationDTO } from '@/api/notifications';
import { errorMessage } from '@/api/client';
import { getServerUrl, isTauriRuntime } from '@/api/transport';
import {
  markAllNotificationsReadLocally,
  markNotificationReadLocally,
  upsertNotification,
} from '@/features/notifications/model';

const DEFAULT_PAGE_SIZE = 20;
const RECONNECT_BASE_MS = 1000;
const RECONNECT_MAX_MS = 30_000;

export const useNotificationsStore = defineStore('notifications', () => {
  const items = ref<NotificationDTO[]>([]);
  const unread = ref(0);
  const loading = ref(false);
  const error = ref<string | null>(null);
  const wsConnected = ref(false);
  const lastEvent = ref<NotificationDTO | null>(null);
  const page = ref(1);
  const pageSize = ref(DEFAULT_PAGE_SIZE);
  const total = ref(0);
  const unreadOnly = ref(false);
  const loaded = ref(false);
  const realtimeActive = ref(false);

  let generation = 0;
  let unlisten: (() => void) | null = null;
  let browserSocket: WebSocket | null = null;
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  let reconnectAttempt = 0;
  let unreadTimer: ReturnType<typeof setTimeout> | null = null;

  const hasMore = computed(
    () => page.value * pageSize.value < total.value,
  );
  const latest = computed(() => items.value.slice(0, 8));
  const unreadBadge = computed(() => (unread.value > 99 ? '99+' : String(unread.value)));

  async function load(targetPage = 1): Promise<void> {
    loading.value = true;
    error.value = null;
    try {
      const result = await listNotifications({
        page: targetPage,
        pageSize: pageSize.value,
        unread: unreadOnly.value,
      });
      items.value = result.items;
      total.value = result.total;
      page.value = result.page > 0 ? result.page : targetPage;
      loaded.value = true;
    } catch (loadError: unknown) {
      error.value = errorMessage(loadError);
    } finally {
      loading.value = false;
    }
  }

  async function loadUnread(): Promise<void> {
    try {
      unread.value = await getUnreadNotificationCount();
    } catch (loadError: unknown) {
      error.value = errorMessage(loadError);
    }
  }

  async function setUnreadFilter(value: boolean): Promise<void> {
    if (unreadOnly.value === value) {
      return;
    }
    unreadOnly.value = value;
    await load(1);
  }

  async function markRead(id: string): Promise<void> {
    const before = items.value.find((item) => item.id === id);
    if (!before || !before.unread) {
      return;
    }
    items.value = markNotificationReadLocally(items.value, id);
    unread.value = Math.max(0, unread.value - 1);
    try {
      await markNotificationRead(id);
    } catch (markError: unknown) {
      error.value = errorMessage(markError);
      items.value = items.value.map((item) => (item.id === id ? before : item));
      unread.value += 1;
    }
  }

  async function markAllRead(): Promise<void> {
    const snapshot = items.value;
    const previousUnread = unread.value;
    items.value = markAllNotificationsReadLocally(items.value);
    unread.value = 0;
    try {
      await markAllNotificationsRead();
    } catch (markError: unknown) {
      error.value = errorMessage(markError);
      items.value = snapshot;
      unread.value = previousUnread;
    }
  }

  /** Adds a realtime notification, de-duplicating by id. */
  function prepend(notification: NotificationDTO): boolean {
    if (!notification?.id) {
      return false;
    }
    const existed = items.value.some((item) => item.id === notification.id);
    items.value = upsertNotification(items.value, notification);
    lastEvent.value = notification;
    if (!existed) {
      total.value += 1;
    }
    if (notification.unread && !existed) {
      unread.value += 1;
    }
    scheduleUnreadRefresh();
    return !existed;
  }

  function handleRealtimePayload(payload: unknown): void {
    if (!realtimeActive.value || !payload || typeof payload !== 'object') {
      return;
    }
    const record = payload as Record<string, unknown>;
    const candidate =
      record.type === 'notification' && record.data
        ? (record.data as Record<string, unknown>)
        : record.data && typeof record.data === 'object'
          ? (record.data as Record<string, unknown>)
          : record;
    if (typeof candidate.id !== 'string' || typeof candidate.title !== 'string') {
      return;
    }
    prepend(candidate as unknown as NotificationDTO);
  }

  async function startRealtime(): Promise<void> {
    if (realtimeActive.value) {
      return;
    }
    realtimeActive.value = true;
    generation += 1;
    const token = generation;
    reconnectAttempt = 0;
    error.value = null;
    await connect(token);
  }

  async function connect(token: number): Promise<void> {
    if (!realtimeActive.value || token !== generation) {
      return;
    }
    try {
      if (isTauriRuntime()) {
        await connectTauri(token);
      } else {
        await connectBrowser(token);
      }
    } catch (connectError: unknown) {
      wsConnected.value = false;
      error.value = errorMessage(connectError);
      scheduleReconnect(token);
    }
  }

  /** Rust owns the socket and its reconnect loop in the desktop client. */
  async function connectTauri(token: number): Promise<void> {
    const [{ invoke }, { listen }] = await Promise.all([
      import('@tauri-apps/api/core'),
      import('@tauri-apps/api/event'),
    ]);
    if (token !== generation) {
      return;
    }
    if (!unlisten) {
      unlisten = await listen<unknown>('notification', (event) => {
        handleRealtimePayload(event.payload);
      });
    }
    if (token !== generation) {
      unlisten?.();
      unlisten = null;
      return;
    }
    await invoke('start_notification_stream');
    // A logout can race the IPC call; make sure a late start does not leave an
    // orphaned stream after stopRealtime() has already run.
    if (token !== generation) {
      await invoke('stop_notification_stream').catch(() => undefined);
      return;
    }
    wsConnected.value = true;
    reconnectAttempt = 0;
  }

  /** Browser fallback for UI development; production CSP blocks this path. */
  async function connectBrowser(token: number): Promise<void> {
    const ticket = await issueWsTicket();
    if (!realtimeActive.value || token !== generation) {
      return;
    }
    const socket = new WebSocket(buildWsUrl(ticket.ticket));
    browserSocket = socket;
    socket.onopen = () => {
      if (token === generation) {
        wsConnected.value = true;
        reconnectAttempt = 0;
      }
    };
    socket.onmessage = (message) => {
      if (token !== generation) {
        return;
      }
      try {
        handleRealtimePayload(JSON.parse(String(message.data)));
      } catch {
        // Ignore malformed frames; the socket stays open.
      }
    };
    socket.onerror = () => {
      socket.close();
    };
    socket.onclose = () => {
      if (browserSocket === socket) {
        browserSocket = null;
      }
      if (token === generation && realtimeActive.value) {
        wsConnected.value = false;
        scheduleReconnect(token);
      }
    };
  }

  function scheduleReconnect(token: number): void {
    if (reconnectTimer || !realtimeActive.value || token !== generation) {
      return;
    }
    const delay = Math.min(
      RECONNECT_BASE_MS * 2 ** reconnectAttempt,
      RECONNECT_MAX_MS,
    );
    reconnectAttempt += 1;
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null;
      void connect(token);
    }, delay);
  }

  function scheduleUnreadRefresh(): void {
    if (unreadTimer) {
      return;
    }
    unreadTimer = setTimeout(() => {
      unreadTimer = null;
      void loadUnread();
    }, 700);
  }

  async function stopRealtime(): Promise<void> {
    realtimeActive.value = false;
    generation += 1;
    wsConnected.value = false;
    reconnectAttempt = 0;
    if (reconnectTimer) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
    if (unreadTimer) {
      clearTimeout(unreadTimer);
      unreadTimer = null;
    }
    if (browserSocket) {
      browserSocket.onclose = null;
      browserSocket.close();
      browserSocket = null;
    }
    if (unlisten) {
      try {
        unlisten();
      } catch {
        // The webview may already be torn down during app exit.
      }
      unlisten = null;
    }
    if (isTauriRuntime()) {
      try {
        const { invoke } = await import('@tauri-apps/api/core');
        await invoke('stop_notification_stream');
      } catch {
        // Stopping is best effort; a missing stream is harmless.
      }
    }
  }

  function reset(): void {
    items.value = [];
    unread.value = 0;
    loading.value = false;
    error.value = null;
    wsConnected.value = false;
    lastEvent.value = null;
    page.value = 1;
    total.value = 0;
    unreadOnly.value = false;
    loaded.value = false;
  }

  return {
    items,
    unread,
    loading,
    error,
    wsConnected,
    lastEvent,
    page,
    pageSize,
    total,
    unreadOnly,
    loaded,
    realtimeActive,
    hasMore,
    latest,
    unreadBadge,
    load,
    loadUnread,
    setUnreadFilter,
    markRead,
    markAllRead,
    prepend,
    handleRealtimePayload,
    startRealtime,
    stopRealtime,
    reset,
  };
});

function buildWsUrl(ticket: string): string {
  const base = getServerUrl().replace(/\/+$/, '');
  const wsBase = base.replace(/^https:/i, 'wss:').replace(/^http:/i, 'ws:');
  return `${wsBase}/api/v1/ws?ticket=${encodeURIComponent(ticket)}`;
}
