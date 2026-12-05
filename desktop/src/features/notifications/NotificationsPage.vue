<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import { useNotificationsStore } from '@/stores/notifications';
import {
  resolveNotificationLink,
  severityMeta,
} from './model';
import type { NotificationDTO } from '@/api/notifications';
import { isTauriRuntime } from '@/api/transport';
import { formatDateTime } from '@/utils/date';
import { t } from '@/i18n';

const router = useRouter();
const store = useNotificationsStore();
const linkError = ref<string | null>(null);

const pageCount = computed(() =>
  Math.max(1, Math.ceil(store.total / store.pageSize)),
);
const canPrev = computed(() => store.page > 1 && !store.loading);
const canNext = computed(() => store.hasMore && !store.loading);

onMounted(() => {
  void store.load(1);
  void store.loadUnread();
});

async function reload(): Promise<void> {
  await store.load(store.page);
  await store.loadUnread();
}

async function setFilter(unread: boolean): Promise<void> {
  await store.setUnreadFilter(unread);
}

async function changePage(delta: number): Promise<void> {
  const next = store.page + delta;
  if (next < 1 || next > pageCount.value) {
    return;
  }
  await store.load(next);
}

async function openNotification(item: NotificationDTO): Promise<void> {
  linkError.value = null;
  if (item.unread) {
    void store.markRead(item.id);
  }
  const target = resolveNotificationLink(item.link);
  if (target.kind === 'internal') {
    // Only navigate when the target route actually exists. Old notifications
    // may point at a detail page that has since been removed; in that case the
    // notification is simply marked read instead of bouncing to the dashboard.
    if (router.resolve(target.path).matched.length === 0) {
      linkError.value = '该通知没有对应的详情页面，已标记为已读。';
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
    } catch {
      linkError.value = t('notifications.openFailed');
    }
  }
}

function severityOf(item: NotificationDTO): ReturnType<typeof severityMeta> {
  return severityMeta(item.severity);
}
</script>

<template>
  <section class="notifications-page">
    <PageHeader
      :title="t('notifications.title')"
      :description="t('notifications.description')"
    >
      <template #actions>
        <span class="status-pill" :class="store.wsConnected ? 'status-pill--ok' : 'status-pill--warn'">
          {{ store.wsConnected ? t('notifications.connected') : t('notifications.disconnected') }}
        </span>
      </template>
    </PageHeader>

    <div class="notifications-panel panel">
      <header class="notifications-toolbar">
        <div class="filter-group" role="group" aria-label="filter">
          <button
            type="button"
            :class="{ 'is-active': !store.unreadOnly }"
            @click="setFilter(false)"
          >
            {{ t('notifications.all') }}
          </button>
          <button
            type="button"
            :class="{ 'is-active': store.unreadOnly }"
            @click="setFilter(true)"
          >
            {{ t('notifications.unreadOnly') }}
            <span v-if="store.unread" class="filter-count">{{ store.unread }}</span>
          </button>
        </div>
        <div class="toolbar-actions">
          <button type="button" class="ghost-button" :disabled="store.loading" @click="reload">
            {{ t('common.refresh') }}
          </button>
          <button
            type="button"
            class="primary-button"
            :disabled="!store.unread || store.loading"
            @click="store.markAllRead()"
          >
            {{ t('notifications.markAll') }}
          </button>
        </div>
      </header>

      <p v-if="linkError" class="inline-error">{{ linkError }}</p>

      <div v-if="store.loading && !store.items.length" class="list-state">
        {{ t('notifications.loading') }}
      </div>
      <div v-else-if="store.error && !store.items.length" class="list-state list-state--error">
        <span>{{ store.error }}</span>
        <button type="button" @click="reload">{{ t('common.retry') }}</button>
      </div>
      <div v-else-if="!store.items.length" class="list-state">
        {{ t('notifications.empty') }}
      </div>

      <ul v-else class="notification-list">
        <li
          v-for="item in store.items"
          :key="item.id"
          class="notification-row"
          :class="[severityOf(item).className, { 'is-unread': item.unread }]"
        >
          <button type="button" class="notification-row__main" @click="openNotification(item)">
            <span class="notification-row__dot" aria-hidden="true" />
            <span class="notification-row__copy">
              <span class="notification-row__title">
                {{ item.title }}
                <span class="severity-tag">{{ t(severityOf(item).labelKey) }}</span>
                <span v-if="item.unread" class="unread-tag">{{ t('notifications.unread') }}</span>
              </span>
              <span class="notification-row__body">{{ item.body }}</span>
              <span class="notification-row__meta">
                <span>{{ formatDateTime(item.created_at) }}</span>
                <span v-if="item.link" class="notification-row__link">
                  {{ t('notifications.open') }} ↗
                </span>
              </span>
            </span>
          </button>
          <button
            v-if="item.unread"
            type="button"
            class="ghost-button notification-row__read"
            @click="store.markRead(item.id)"
          >
            {{ t('notifications.markRead') }}
          </button>
        </li>
      </ul>

      <footer class="notifications-footer">
        <span class="page-info">
          {{ t('notifications.pageInfo', { page: store.page, pages: pageCount, total: store.total }) }}
        </span>
        <div class="pager">
          <button type="button" :disabled="!canPrev" @click="changePage(-1)">
            {{ t('notifications.pagePrev') }}
          </button>
          <button type="button" :disabled="!canNext" @click="changePage(1)">
            {{ t('notifications.pageNext') }}
          </button>
        </div>
      </footer>
    </div>
  </section>
</template>

<style scoped>
.notifications-page {
  width: 100%;
}

.notifications-panel {
  overflow: hidden;
}

.notifications-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 18px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
}

.filter-group {
  display: inline-flex;
  padding: 3px;
  border: 1px solid var(--line);
  border-radius: var(--radius-pill);
  background: var(--surface);
}

.filter-group button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 14px;
  border: 0;
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--ink-muted);
  font-size: 0.73rem;
  font-weight: 620;
  cursor: pointer;
}

.filter-group button.is-active {
  background: var(--steel);
  color: var(--paper);
}

.filter-count {
  display: grid;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: var(--radius-pill);
  background: rgba(255, 255, 255, 0.18);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  place-items: center;
}

.filter-group button:not(.is-active) .filter-count {
  background: var(--danger-wash);
  color: var(--danger);
}

.toolbar-actions {
  display: flex;
  gap: 8px;
}

.ghost-button,
.primary-button {
  padding: 6px 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-pill);
  background: var(--surface);
  color: var(--ink-muted);
  font-size: 0.72rem;
  font-weight: 620;
  cursor: pointer;
}

.ghost-button:hover:not(:disabled) {
  border-color: var(--flow-blue);
  color: var(--flow-blue);
}

.primary-button {
  border-color: var(--steel);
  background: var(--steel);
  color: var(--paper);
}

.primary-button:hover:not(:disabled) {
  background: var(--steel-deep);
}

.ghost-button:disabled,
.primary-button:disabled {
  opacity: 0.45;
  cursor: default;
}

.inline-error {
  margin: 0;
  padding: 9px 18px;
  border-bottom: 1px solid rgba(194, 75, 75, 0.18);
  background: var(--danger-wash);
  color: var(--danger);
  font-size: 0.72rem;
}

.list-state {
  display: grid;
  min-height: 220px;
  padding: 28px;
  color: var(--ink-faint);
  font-size: 0.8rem;
  place-content: center;
  gap: 12px;
  text-align: center;
}

.list-state--error {
  color: var(--danger);
}

.list-state button {
  justify-self: center;
  padding: 5px 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius-pill);
  background: var(--surface);
  color: var(--ink-muted);
  font-size: 0.7rem;
  cursor: pointer;
}

.notification-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.notification-row {
  display: flex;
  align-items: center;
  gap: 8px;
  border-left: 3px solid transparent;
  border-bottom: 1px solid var(--line);
  transition: background var(--duration-fast);
}

.notification-row.is-unread {
  background: rgba(43, 90, 156, 0.03);
}

.notification-row:hover {
  background: var(--surface-muted);
}

.notification-row.severity--success {
  border-left-color: rgba(60, 140, 94, 0.5);
}

.notification-row.severity--warning {
  border-left-color: rgba(197, 138, 42, 0.6);
}

.notification-row.severity--error,
.notification-row.severity--critical {
  border-left-color: rgba(194, 75, 75, 0.65);
}

.notification-row__main {
  display: flex;
  min-width: 0;
  flex: 1;
  align-items: flex-start;
  gap: 12px;
  padding: 16px 10px 16px 17px;
  border: 0;
  background: transparent;
  text-align: left;
  cursor: pointer;
}

.notification-row__dot {
  width: 8px;
  height: 8px;
  flex: 0 0 auto;
  margin-top: 6px;
  border-radius: 50%;
  background: var(--info);
}

.severity--success .notification-row__dot {
  background: var(--success);
}

.severity--warning .notification-row__dot {
  background: var(--warning);
}

.severity--error .notification-row__dot,
.severity--critical .notification-row__dot {
  background: var(--danger);
}

.notification-row__copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 5px;
}

.notification-row__title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  color: var(--ink-strong);
  font-size: 0.88rem;
  font-weight: 620;
}

.notification-row.is-unread .notification-row__title {
  font-weight: 720;
}

.severity-tag,
.unread-tag {
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-size: 0.58rem;
  font-weight: 650;
  letter-spacing: 0.04em;
}

.unread-tag {
  background: var(--info-wash);
  color: var(--info);
}

.notification-row__body {
  color: var(--ink-muted);
  font-size: 0.78rem;
  line-height: 1.6;
  white-space: pre-wrap;
}

.notification-row__meta {
  display: flex;
  gap: 14px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
}

.notification-row__link {
  color: var(--flow-blue);
}

.notification-row__read {
  margin-right: 16px;
  flex: 0 0 auto;
}

.notifications-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 18px;
  background: var(--surface-muted);
}

.page-info {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.64rem;
}

.pager {
  display: flex;
  gap: 8px;
}

.pager button {
  padding: 5px 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--ink-muted);
  font-size: 0.7rem;
  cursor: pointer;
}

.pager button:disabled {
  opacity: 0.4;
  cursor: default;
}

@media (max-width: 720px) {
  .notifications-toolbar,
  .notifications-footer {
    align-items: flex-start;
    flex-direction: column;
  }

  .notification-row__read {
    margin-right: 10px;
  }
}
</style>
