<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { RouterView, useRoute, useRouter } from 'vue-router';
import AppSidebar from './AppSidebar.vue';
import AppTopbar from './AppTopbar.vue';
import { requestData } from '@/api/client';
import { useSessionStore } from '@/stores/session';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { useNotificationsStore } from '@/stores/notifications';

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const capabilities = useCapabilitiesStore();
const notifications = useNotificationsStore();

const menuOpen = ref(false);
const sidebarCollapsed = ref(false);
const loggingOut = ref(false);
const statementsEnsured = ref(false);

// Monthly partner statements are generated from the previous month backwards
// on the first app open. The server endpoint is idempotent, so a retry is safe.
watch(
  () => capabilities.loaded,
  (loaded) => {
    if (!loaded || statementsEnsured.value) {
      return;
    }
    statementsEnsured.value = true;
    if (!capabilities.can('finance.ar_ap.view')) {
      return;
    }
    void requestData<unknown>({
      method: 'POST',
      path: '/api/v1/finance/partner-statements/ensure',
    }).catch(() => undefined);
  },
  { immediate: true },
);

// Realtime notifications follow the session: start after a login or session
// restore, and stop before the next user can see a stale unread badge.
watch(
  () => session.authenticated,
  (authenticated) => {
    if (authenticated) {
      void notifications.startRealtime();
      void notifications.loadUnread();
    } else {
      void notifications.stopRealtime();
      notifications.reset();
    }
  },
  { immediate: true },
);

const pageTitle = computed(() => {
  const title = route.meta.title;
  return typeof title === 'string' ? title : 'StockForge';
});
const capabilityLabel = computed(() => {
  if (capabilities.loading) {
    return '能力集同步中';
  }
  if (capabilities.loaded) {
    return `能力集 v${capabilities.permissionVersion}`;
  }
  return '能力集未同步';
});

watch(
  () => route.fullPath,
  () => {
    menuOpen.value = false;
  },
);

async function handleLogout(): Promise<void> {
  if (loggingOut.value) {
    return;
  }
  loggingOut.value = true;
  try {
    await session.logout();
    await router.replace({ name: 'login' });
  } finally {
    loggingOut.value = false;
  }
}

async function retryCapabilities(): Promise<void> {
  await session.loadCapabilitiesSafely();
}
</script>

<template>
  <div class="shell" :class="{ 'is-collapsed': sidebarCollapsed }">
    <button
      v-if="menuOpen"
      class="shell-scrim"
      aria-label="关闭菜单"
      type="button"
      @click="menuOpen = false"
    />

    <AppSidebar :open="menuOpen" :collapsed="sidebarCollapsed" @close="menuOpen = false" @toggle="sidebarCollapsed = !sidebarCollapsed" />

    <div class="shell-main">
      <AppTopbar
        :page-title="pageTitle"
        :capability-label="capabilityLabel"
        :capability-ready="capabilities.loaded"
        :logging-out="loggingOut"
        :menu-expanded="menuOpen"
        @open-menu="menuOpen = true"
        @logout="handleLogout"
      />

      <div v-if="session.capabilityWarning" class="shell-banner" role="status">
        <div>
          <strong>能力集未同步</strong>
          <span>
            {{ session.capabilityWarning }}。受权限控制的入口暂时隐藏，服务端权限仍然生效。
          </span>
        </div>
        <button
          type="button"
          class="shell-banner__action"
          :disabled="capabilities.loading"
          @click="retryCapabilities"
        >
          重试
        </button>
      </div>

      <main class="shell-content">
        <RouterView v-slot="{ Component }">
          <Transition name="fade-slide" mode="out-in">
            <component :is="Component" :key="route.path" />
          </Transition>
        </RouterView>
      </main>
    </div>
  </div>
</template>

<style scoped>
.shell {
  display: grid;
  min-height: 100vh;
  grid-template-columns: var(--sidebar-width) minmax(0, 1fr);
  transition: grid-template-columns 220ms var(--ease-out);
}

.shell.is-collapsed {
  grid-template-columns: 64px minmax(0, 1fr);
}

.shell-main {
  display: flex;
  min-width: 0;
  flex-direction: column;
}

.shell-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  margin: 16px var(--page-x) 0;
  padding: 12px 16px;
  border: 1px solid rgba(168, 106, 23, 0.28);
  border-radius: var(--radius-md);
  background: var(--warning-wash);
  color: var(--warning);
}

.shell-banner div {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 10px;
  font-size: 0.78rem;
}

.shell-banner strong {
  font-weight: 700;
}

.shell-banner span {
  color: var(--ink-muted);
}

.shell-banner__action {
  flex: 0 0 auto;
  padding: 5px 12px;
  border: 1px solid rgba(168, 106, 23, 0.45);
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--warning);
  font-size: 0.72rem;
  font-weight: 650;
  cursor: pointer;
}

.shell-content {
  flex: 1;
  padding: clamp(24px, 3vw, 42px) var(--page-x) 56px;
}

.shell-scrim {
  display: none;
}

@media (max-width: 980px) {
  .shell {
    grid-template-columns: 1fr;
  }

  .shell-scrim {
    position: fixed;
    inset: 0;
    z-index: 40;
    display: block;
    border: 0;
    background: rgba(20, 26, 31, 0.46);
    backdrop-filter: blur(2px);
  }
}

@media (max-width: 680px) {
  .shell-content {
    padding-inline: 16px;
  }

  .shell-banner {
    margin-inline: 16px;
  }
}
</style>
