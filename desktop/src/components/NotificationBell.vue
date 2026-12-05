<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import { useNotificationsStore } from '@/stores/notifications';
import {
  resolveNotificationLink,
  severityMeta,
} from '@/features/notifications/model';
import type { NotificationDTO } from '@/api/notifications';
import { isTauriRuntime } from '@/api/transport';
import { formatDateTime } from '@/utils/date';
import { t } from '@/i18n';

const router = useRouter();
const store = useNotificationsStore();

const open = ref(false);
const root = ref<HTMLElement | null>(null);
const opening = ref(false);

const items = computed(() => store.latest);
const hasUnread = computed(() => store.unread > 0);

function toggle(): void {
  open.value = !open.value;
  if (open.value) {
    void refresh();
  }
}

async function refresh(): Promise<void> {
  if (opening.value) {
    return;
  }
  opening.value = true;
  try {
    await Promise.all([store.load(1), store.loadUnread()]);
  } finally {
    opening.value = false;
  }
}

async function openNotification(item: NotificationDTO): Promise<void> {
  if (item.unread) {
    void store.markRead(item.id);
  }
  const target = resolveNotificationLink(item.link);
  if (target.kind === 'internal') {
    open.value = false;
    // Unknown/legacy links only mark the notification read; never bounce to
    // an unrelated page such as the dashboard.
    if (router.resolve(target.path).matched.length === 0) {
      return;
    }
    await router.push(target.path);
    return;
  }
  if (target.kind === 'external') {
    try {
      if (isTauriRuntime()) {
        const { invoke } = await import('@tauri-apps/api/core');
        await invoke('open_external_url', { url: target.url });
      } else {
        window.open(target.url, '_blank', 'noopener');
      }
      open.value = false;
    } catch {
      store.error = t('notifications.openFailed');
    }
  }
}

function markRead(event: MouseEvent, item: NotificationDTO): void {
  event.stopPropagation();
  void store.markRead(item.id);
}

async function markAll(): Promise<void> {
  await store.markAllRead();
}

async function viewAll(): Promise<void> {
  open.value = false;
  await router.push({ name: 'notifications' });
}

function severityOf(item: NotificationDTO): ReturnType<typeof severityMeta> {
  return severityMeta(item.severity);
}

function onDocumentPointer(event: MouseEvent): void {
  if (!open.value) {
    return;
  }
  const target = event.target as Node | null;
  if (root.value && target && !root.value.contains(target)) {
    open.value = false;
  }
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && open.value) {
    open.value = false;
  }
}

onMounted(() => {
  document.addEventListener('click', onDocumentPointer);
  document.addEventListener('keydown', onKeydown);
  void store.loadUnread();
});

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentPointer);
  document.removeEventListener('keydown', onKeydown);
});
</script>

<template>
  <div ref="root" class="bell">
    <button
      type="button"
      class="bell__trigger"
      :class="{ 'is-open': open }"
      :aria-label="t('notifications.bell')"
      :aria-expanded="open"
      aria-haspopup="true"
      @click="toggle"
    >
      <svg viewBox="0 0 24 24" width="19" height="19" aria-hidden="true">
        <path
          d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9"
          fill="none"
          stroke="currentColor"
          stroke-width="1.7"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
        <path
          d="M10 21a2.4 2.4 0 0 0 4 0"
          fill="none"
          stroke="currentColor"
          stroke-width="1.7"
          stroke-linecap="round"
        />
      </svg>
      <span v-if="hasUnread" class="bell__badge">{{ store.unreadBadge }}</span>
    </button>

    <div v-if="open" class="bell__panel" role="dialog" :aria-label="t('notifications.bell')">
      <header class="bell__head">
        <div>
          <strong>{{ t('notifications.bell') }}</strong>
          <span class="bell__live" :class="{ 'is-live': store.wsConnected }">
            {{ store.wsConnected ? t('notifications.connected') : t('notifications.disconnected') }}
          </span>
        </div>
        <button
          type="button"
          class="bell__text-action"
          :disabled="!hasUnread"
          @click="markAll"
        >
          {{ t('notifications.markAll') }}
        </button>
      </header>

      <div class="bell__body">
        <p v-if="store.loading && !items.length" class="bell__state">
          {{ t('notifications.loading') }}
        </p>
        <div v-else-if="store.error && !items.length" class="bell__state bell__state--error">
          <span>{{ store.error || t('notifications.error') }}</span>
          <button type="button" @click="refresh">{{ t('common.retry') }}</button>
        </div>
        <p v-else-if="!items.length" class="bell__state">
          {{ t('notifications.empty') }}
        </p>
        <ul v-else class="bell__list">
          <li v-for="item in items" :key="item.id">
            <div
              class="bell-item"
              :class="[severityOf(item).className, { 'is-unread': item.unread }]"
            >
              <button
                type="button"
                class="bell-item__main"
                @click="openNotification(item)"
              >
                <span class="bell-item__dot" aria-hidden="true" />
                <span class="bell-item__copy">
                  <span class="bell-item__title">{{ item.title }}</span>
                  <span class="bell-item__body">{{ item.body }}</span>
                  <span class="bell-item__meta">
                    <span>{{ t(severityOf(item).labelKey) }}</span>
                    <span>{{ formatDateTime(item.created_at) }}</span>
                  </span>
                </span>
              </button>
              <button
                v-if="item.unread"
                type="button"
                class="bell-item__read"
                :title="t('notifications.markRead')"
                :aria-label="t('notifications.markRead')"
                @click="markRead($event, item)"
              >
                ✓
              </button>
            </div>
          </li>
        </ul>
      </div>

      <footer class="bell__foot">
        <button type="button" class="bell__view-all" @click="viewAll">
          {{ t('notifications.viewAll') }}
          <span aria-hidden="true">→</span>
        </button>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.bell {
  position: relative;
}

.bell__trigger {
  position: relative;
  display: grid;
  width: 34px;
  height: 34px;
  border: 1px solid transparent;
  border-radius: var(--radius-md);
  background: transparent;
  color: var(--ink-muted);
  cursor: pointer;
  place-items: center;
  transition:
    background var(--duration-fast),
    color var(--duration-fast),
    border-color var(--duration-fast);
}

.bell__trigger:hover,
.bell__trigger.is-open {
  border-color: var(--line);
  background: var(--surface);
  color: var(--forge-orange);
}

.bell__badge {
  position: absolute;
  top: 2px;
  right: 1px;
  display: grid;
  min-width: 17px;
  height: 17px;
  padding: 0 4px;
  border: 2px solid var(--paper);
  border-radius: var(--radius-pill);
  background: var(--danger);
  color: #fff;
  font-family: var(--font-mono);
  font-size: 0.56rem;
  font-weight: 700;
  line-height: 1;
  place-items: center;
}

.bell__panel {
  position: absolute;
  top: calc(100% + 9px);
  right: 0;
  z-index: 60;
  display: flex;
  width: min(372px, calc(100vw - 32px));
  max-height: min(560px, calc(100vh - 110px));
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface-raised);
  box-shadow: var(--shadow-lg);
}

.bell__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 16px 12px;
  border-bottom: 1px solid var(--line);
}

.bell__head strong {
  display: block;
  color: var(--ink-strong);
  font-size: 0.88rem;
  font-weight: 680;
}

.bell__live {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-top: 2px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  letter-spacing: 0.04em;
}

.bell__live::before {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--ink-faint);
  content: '';
}

.bell__live.is-live {
  color: var(--success);
}

.bell__live.is-live::before {
  background: var(--success);
  box-shadow: 0 0 0 3px rgba(60, 140, 94, 0.12);
}

.bell__text-action {
  border: 0;
  background: transparent;
  color: var(--flow-blue);
  font-size: 0.7rem;
  font-weight: 620;
  cursor: pointer;
}

.bell__text-action:disabled {
  color: var(--ink-faint);
  cursor: default;
}

.bell__body {
  flex: 1;
  overflow-y: auto;
}

.bell__state {
  display: flex;
  min-height: 120px;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  gap: 10px;
  margin: 0;
  padding: 22px;
  color: var(--ink-faint);
  font-size: 0.76rem;
  text-align: center;
}

.bell__state--error {
  color: var(--danger);
}

.bell__state button {
  padding: 4px 10px;
  border: 1px solid var(--line);
  border-radius: var(--radius-pill);
  background: var(--surface);
  color: var(--ink-muted);
  font-size: 0.68rem;
  cursor: pointer;
}

.bell__list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.bell__list li + li {
  border-top: 1px solid var(--line);
}

.bell-item {
  display: flex;
  width: 100%;
  align-items: flex-start;
  gap: 4px;
  border-left: 2px solid transparent;
  transition: background var(--duration-fast);
}

.bell-item:hover {
  background: var(--surface-muted);
}

.bell-item.is-unread {
  background: rgba(43, 90, 156, 0.035);
}

.bell-item.is-unread:hover {
  background: rgba(43, 90, 156, 0.07);
}

.bell-item__main {
  display: flex;
  min-width: 0;
  flex: 1;
  align-items: flex-start;
  gap: 10px;
  padding: 12px 6px 12px 13px;
  border: 0;
  background: transparent;
  text-align: left;
  cursor: pointer;
}

.bell-item__dot {
  width: 7px;
  height: 7px;
  flex: 0 0 auto;
  margin-top: 6px;
  border-radius: 50%;
  background: var(--info);
}

.severity--success .bell-item__dot {
  background: var(--success);
}

.severity--warning .bell-item__dot {
  background: var(--warning);
}

.severity--error .bell-item__dot,
.severity--critical .bell-item__dot {
  background: var(--danger);
}

.severity--critical {
  border-left-color: var(--danger) !important;
}

.bell-item__copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 3px;
}

.bell-item__title {
  overflow: hidden;
  color: var(--ink-strong);
  font-size: 0.79rem;
  font-weight: 620;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.bell-item.is-unread .bell-item__title {
  font-weight: 700;
}

.bell-item__body {
  display: -webkit-box;
  overflow: hidden;
  color: var(--ink-muted);
  font-size: 0.71rem;
  line-height: 1.45;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.bell-item__meta {
  display: flex;
  gap: 8px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
}

.bell-item__read {
  display: grid;
  width: 20px;
  height: 20px;
  flex: 0 0 auto;
  margin: 12px 10px 0 0;
  padding: 0;
  border: 1px solid var(--line-strong);
  border-radius: 50%;
  background: transparent;
  color: transparent;
  cursor: pointer;
  font-size: 0.6rem;
  place-items: center;
  transition:
    color var(--duration-fast),
    border-color var(--duration-fast),
    background var(--duration-fast);
}

.bell-item__read:hover,
.bell-item__read:focus-visible {
  border-color: var(--success);
  background: var(--success-wash);
  color: var(--success);
}

.bell__foot {
  padding: 8px 10px;
  border-top: 1px solid var(--line);
  background: var(--surface-muted);
}

.bell__view-all {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 7px;
  border: 0;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--flow-blue);
  font-size: 0.73rem;
  font-weight: 650;
  cursor: pointer;
}

.bell__view-all:hover {
  background: var(--surface);
}
</style>
