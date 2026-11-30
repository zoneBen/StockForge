<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { useSessionStore } from '@/stores/session';
import { formatDate, weekdayLabel } from '@/utils/date';
import { availableLocales, locale, setLocale, t, type Locale } from '@/i18n';
import NotificationBell from './NotificationBell.vue';

interface Props {
  pageTitle: string;
  capabilityLabel: string;
  capabilityReady: boolean;
  loggingOut: boolean;
  menuExpanded: boolean;
}

defineProps<Props>();

const emit = defineEmits<{
  'open-menu': [];
  logout: [];
}>();

const session = useSessionStore();

const nameInitial = computed(() => session.displayName.slice(0, 1) || 'S');
const today = computed(() => formatDate(new Date()));
const weekday = computed(() => weekdayLabel(new Date()));
function onLocaleChange(event: Event): void {
  const target = event.target as HTMLSelectElement;
  setLocale(target.value as Locale);
}

const compact = ref(false);

function applyDensity(next: boolean): void {
  compact.value = next;
  document.documentElement.classList.toggle('density-compact', next);
  try {
    window.localStorage.setItem('stockforge.density', next ? 'compact' : 'comfortable');
  } catch {
    // Storage is optional.
  }
}

onMounted(() => {
  let stored = '';
  try {
    stored = window.localStorage.getItem('stockforge.density') ?? '';
  } catch {
    stored = '';
  }
  applyDensity(stored === 'compact');
});
</script>

<template>
  <header class="topbar">
    <div class="topbar__left">
      <button
        class="menu-toggle"
        type="button"
        :aria-label="t('topbar.openMenu')"
        :aria-expanded="menuExpanded"
        @click="emit('open-menu')"
      >
        <span />
        <span />
      </button>
      <div class="topbar__crumb">
        <strong>{{ pageTitle }}</strong>
      </div>
    </div>

    <div class="topbar__right">
      <button
        class="density-toggle"
        type="button"
        :title="compact ? '切换为宽松模式' : '切换为紧凑模式'"
        @click="applyDensity(!compact)"
      >
        {{ compact ? '宽松' : '紧凑' }}
      </button>
      <div class="date-stamp">
        <strong>{{ today }}</strong>
        <span>{{ weekday }}</span>
      </div>

      <span
        class="status-pill"
        :class="capabilityReady ? 'status-pill--ok' : 'status-pill--warn'"
      >
        {{ capabilityLabel }}
      </span>

      <NotificationBell />

      <details class="user-menu">
        <summary>
          <span class="avatar">{{ nameInitial }}</span>
          <span class="user-menu__meta">
            <strong>{{ session.displayName }}</strong>
            <small>{{ session.user?.roles[0] ?? t('topbar.waitingCapabilities') }}</small>
          </span>
          <span class="user-menu__chevron" aria-hidden="true">⌄</span>
        </summary>
        <div class="user-menu__panel">
          <p class="user-menu__server">{{ session.serverUrl || t('topbar.noServer') }}</p>
          <label class="user-menu__lang">
            <span>{{ t('topbar.language') }}</span>
            <select :value="locale" @change="onLocaleChange">
              <option v-for="option in availableLocales" :key="option.value" :value="option.value">
                {{ option.label }}
              </option>
            </select>
          </label>
          <button
            type="button"
            class="user-menu__action"
            :disabled="loggingOut"
            @click="emit('logout')"
          >
            {{ loggingOut ? t('topbar.loggingOut') : t('common.logout') }}
          </button>
        </div>
      </details>
    </div>
  </header>
</template>

<style scoped>
.topbar {
  position: sticky;
  top: 0;
  z-index: 20;
  display: flex;
  min-height: var(--topbar-height);
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  padding: 0 var(--page-x);
  border-bottom: 1px solid var(--line);
  background: rgba(247, 243, 234, 0.84);
  backdrop-filter: blur(14px);
}

.density-toggle {
  padding: 5px 10px;
  border: 1px solid var(--line);
  border-radius: var(--radius-sm);
  background: var(--surface);
  color: var(--ink-muted);
  font-size: 0.72rem;
  cursor: pointer;
}

.density-toggle:hover {
  border-color: var(--forge-orange);
  color: var(--forge-orange);
}

.topbar__left,
.topbar__right {
  display: flex;
  align-items: center;
  gap: 18px;
}

.topbar__crumb {
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.topbar__crumb span {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  letter-spacing: 0.1em;
}

.topbar__crumb strong {
  color: var(--ink-strong);
  font-size: 0.9rem;
  font-weight: 670;
}

.date-stamp {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 1px;
  font-family: var(--font-mono);
}

.date-stamp strong {
  color: var(--ink);
  font-size: 0.72rem;
  font-weight: 620;
}

.date-stamp span {
  color: var(--ink-faint);
  font-size: 0.58rem;
}

.user-menu {
  position: relative;
}

.user-menu summary {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 5px 7px;
  border-radius: var(--radius-md);
  cursor: pointer;
  list-style: none;
  transition: background var(--duration-fast);
}

.user-menu summary::-webkit-details-marker {
  display: none;
}

.user-menu summary:hover {
  background: rgba(47, 58, 69, 0.05);
}

.avatar {
  display: grid;
  width: 32px;
  height: 32px;
  border-radius: 50%;
  background: var(--steel);
  color: var(--paper);
  font-size: 0.76rem;
  font-weight: 700;
  place-items: center;
}

.user-menu__meta {
  display: flex;
  max-width: 130px;
  flex-direction: column;
  line-height: 1.25;
}

.user-menu__meta strong {
  overflow: hidden;
  color: var(--ink-strong);
  font-size: 0.76rem;
  font-weight: 650;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.user-menu__meta small {
  overflow: hidden;
  color: var(--ink-faint);
  font-size: 0.62rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.user-menu__chevron {
  color: var(--ink-faint);
  font-size: 0.7rem;
}

.user-menu__panel {
  position: absolute;
  top: calc(100% + 8px);
  right: 0;
  width: 230px;
  padding: 10px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-raised);
  box-shadow: var(--shadow-md);
}

.user-menu__server {
  overflow: hidden;
  margin: 0 0 8px;
  padding: 7px 8px;
  border-radius: 5px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.user-menu__lang {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
  padding: 4px 8px;
  color: var(--ink-muted);
  font-size: 0.7rem;
}

.user-menu__lang select {
  padding: 4px 6px;
  border: 1px solid var(--line);
  border-radius: 4px;
  background: var(--surface);
  color: var(--ink);
  font-size: 0.68rem;
}

.user-menu__action {
  width: 100%;
  padding: 8px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--danger);
  font-size: 0.78rem;
  font-weight: 620;
  text-align: left;
  cursor: pointer;
}

.user-menu__action:hover {
  background: var(--danger-wash);
}

.user-menu__action:disabled {
  opacity: 0.55;
  cursor: wait;
}

.menu-toggle {
  display: none;
  width: 34px;
  height: 34px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 5px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--surface);
  cursor: pointer;
}

.menu-toggle span {
  width: 14px;
  height: 1.5px;
  background: var(--steel);
}

@media (max-width: 980px) {
  .topbar {
    padding-inline: 18px;
  }

  .menu-toggle {
    display: flex;
  }

  .date-stamp {
    display: none;
  }
}

@media (max-width: 680px) {
  .topbar__right > .status-pill {
    display: none;
  }

  .user-menu__meta {
    display: none;
  }
}
</style>
