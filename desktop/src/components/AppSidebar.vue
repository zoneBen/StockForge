<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { useSessionStore } from '@/stores/session';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { useNotificationsStore } from '@/stores/notifications';
import { getDashboardTodos } from '@/api/client';
import { APP_VERSION_LABEL } from '@/app/version';
import { t } from '@/i18n';
import type { MessageKey } from '@/i18n/messages/zh-CN';
import NavIcon from './NavIcon.vue';
import type { NavIconName } from './navIconModel';

interface NavItem {
  labelKey: MessageKey;
  path: string;
  query?: Record<string, string>;
  icon: NavIconName;
  permission?: string;
  permissions?: string[];
}

interface NavSection {
  labelKey: MessageKey;
  items: NavItem[];
}

defineProps<{
  open: boolean;
  collapsed?: boolean;
}>();

const emit = defineEmits<{
  close: [];
  toggle: [];
}>();

const navSections: NavSection[] = [
  {
    labelKey: 'nav.overview',
    items: [
      { labelKey: 'nav.dashboard', path: '/dashboard', icon: 'dashboard' },
      {
        labelKey: 'nav.todos',
        path: '/todos',
        icon: 'todo',
        permission: 'reporting.dashboard.view',
      },
      { labelKey: 'nav.notifications', path: '/notifications', icon: 'bell' },
    ],
  },
  {
    labelKey: 'nav.purchase',
    items: [
      {
        labelKey: 'nav.purchaseReceipt',
        path: '/documents',
        query: { doc_type: 'PURCHASE_RECEIPT' },
        icon: 'import',
        permission: 'purchasing.purchase_receipt.view',
      },
      {
        labelKey: 'nav.purchaseReturn',
        path: '/documents',
        query: { doc_type: 'PURCHASE_RETURN' },
        icon: 'export',
        permission: 'purchasing.purchase_return.view',
      },
    ],
  },
  {
    labelKey: 'nav.sales',
    items: [
      {
        labelKey: 'nav.salesOrder',
        path: '/documents',
        query: { doc_type: 'SALES_ORDER' },
        icon: 'cart',
        permission: 'sales.sales_order.view',
      },
      {
        labelKey: 'nav.salesDelivery',
        path: '/documents',
        query: { doc_type: 'SALES_DELIVERY' },
        icon: 'truck',
        permission: 'sales.sales_delivery.view',
      },
      {
        labelKey: 'nav.salesReturn',
        path: '/documents',
        query: { doc_type: 'SALES_RETURN' },
        icon: 'return',
        permission: 'sales.sales_return.view',
      },
      {
        labelKey: 'nav.partnerPrices',
        path: '/sales/prices',
        icon: 'tag',
        permission: 'sales.partner_price.view',
      },
    ],
  },
  {
    labelKey: 'nav.retail',
    items: [
      {
        labelKey: 'nav.cashier',
        path: '/retail',
        icon: 'shop',
        permission: 'sales.retail_sale.view',
      },
      {
        labelKey: 'nav.retailDocs',
        path: '/retail/documents',
        icon: 'receipt',
        permission: 'sales.retail_sale.view',
      },
      {
        labelKey: 'nav.dailyClose',
        path: '/retail/daily-close',
        icon: 'calendar',
        permission: 'sales.retail_sale.view',
      },
    ],
  },
  {
    labelKey: 'nav.inventory',
    items: [
      {
        labelKey: 'nav.stock',
        path: '/inventory',
        icon: 'search',
        permission: 'inventory.stock.view',
      },
      {
        labelKey: 'nav.transfer',
        path: '/documents',
        query: { doc_type: 'TRANSFER' },
        icon: 'swap',
        permission: 'inventory.transfer.view',
      },
      {
        labelKey: 'nav.stocktake',
        path: '/documents',
        query: { doc_type: 'STOCKTAKE_ENTRY' },
        icon: 'audit',
        permission: 'inventory.stocktake.view',
      },
    ],
  },
  {
    labelKey: 'nav.mfg',
    items: [
      {
        labelKey: 'nav.bom',
        path: '/manufacturing/bom',
        icon: 'layers',
        permission: 'manufacturing.bom.view',
      },
      {
        labelKey: 'nav.workOrders',
        path: '/manufacturing/work-orders',
        icon: 'tool',
        permission: 'manufacturing.work_order.view',
      },
      {
        labelKey: 'nav.productionDocs',
        path: '/documents',
        query: { doc_type: 'PRODUCTION_ISSUE' },
        icon: 'factory',
        permission: 'manufacturing.work_order.view',
      },
    ],
  },
  {
    labelKey: 'nav.masterData',
    items: [
      {
        labelKey: 'nav.products',
        path: '/masterdata',
        query: { tab: 'products' },
        icon: 'tag',
        permission: 'masterdata.product.view',
      },
      {
        labelKey: 'nav.partners',
        path: '/masterdata',
        query: { tab: 'partners' },
        icon: 'users',
        permission: 'masterdata.partner.view',
      },
      {
        labelKey: 'nav.warehouses',
        path: '/masterdata',
        query: { tab: 'warehouses' },
        icon: 'warehouse',
        permission: 'masterdata.warehouse.view',
      },
      {
        labelKey: 'nav.units',
        path: '/masterdata',
        query: { tab: 'foundation' },
        icon: 'grid',
        permissions: ['masterdata.unit.view', 'masterdata.category.view'],
      },
    ],
  },
  {
    labelKey: 'nav.finance',
    items: [
      {
        labelKey: 'nav.accounts',
        path: '/finance/accounts',
        icon: 'wallet',
        permission: 'finance.account.view',
      },
      {
        labelKey: 'nav.payments',
        path: '/finance/payments',
        icon: 'money',
        permission: 'finance.payment.view',
      },
      {
        labelKey: 'nav.arap',
        path: '/finance/ar-ap',
        icon: 'list',
        permission: 'finance.ar_ap.view',
      },
      {
        labelKey: 'nav.partner_statements',
        path: '/finance/partner-statements',
        icon: 'book',
        permission: 'finance.ar_ap.view',
      },
      {
        labelKey: 'nav.general_ledger',
        path: '/finance/general-ledger',
        icon: 'chart',
        permission: 'finance.account.view',
      },
    ],
  },
  {
    labelKey: 'nav.config',
    items: [
      {
        labelKey: 'nav.printing',
        path: '/printing',
        icon: 'printer',
        permission: 'printing.template.view',
      },
      {
        labelKey: 'nav.company',
        path: '/system/company',
        icon: 'building',
        permission: 'system.company.view',
      },
      {
        labelKey: 'nav.roles',
        path: '/system/roles',
        icon: 'shield',
        permission: 'system.role.view',
      },
      {
        labelKey: 'nav.notificationSettings',
        path: '/system/notifications',
        icon: 'bell',
        permission: 'system.notification.view',
      },
      {
        labelKey: 'nav.license',
        path: '/system/license',
        icon: 'tag',
        permission: 'system.license.view',
      },
      {
        labelKey: 'nav.system',
        path: '/system',
        icon: 'settings',
        permission: 'system.user.view',
      },
    ],
  },
];

const route = useRoute();
const session = useSessionStore();
const capabilities = useCapabilitiesStore();
const notifications = useNotificationsStore();

const FAVORITES_KEY = 'stockforge.sidebar.favorites';
const THEME_KEY = 'stockforge.sidebar.theme';
const MAX_FAVORITES = 5;

type SidebarTheme = 'dark' | 'light';

function readFavorites(): string[] {
  if (typeof window === 'undefined') {
    return [];
  }
  try {
    const raw = window.localStorage.getItem(FAVORITES_KEY);
    const parsed = raw ? JSON.parse(raw) : [];
    return Array.isArray(parsed)
      ? parsed.filter((value): value is string => typeof value === 'string').slice(0, MAX_FAVORITES)
      : [];
  } catch {
    return [];
  }
}

function readTheme(): SidebarTheme {
  if (typeof window === 'undefined') {
    return 'dark';
  }
  try {
    return window.localStorage.getItem(THEME_KEY) === 'light' ? 'light' : 'dark';
  } catch {
    return 'dark';
  }
}

const favoriteKeys = ref<string[]>(readFavorites());
const sidebarTheme = ref<SidebarTheme>(readTheme());
const todoCount = ref(0);

const serverHost = computed(() => {
  if (!session.serverUrl) {
    return '未配置服务器';
  }
  try {
    return new URL(session.serverUrl).host;
  } catch {
    return session.serverUrl;
  }
});

const connectionOk = computed(() => session.authenticated && capabilities.loaded);
const connectionLabel = computed(() => (connectionOk.value ? '已连接' : '连接异常'));
const unreadBadge = computed(() =>
  notifications.unread > 0 ? notifications.unreadBadge : '',
);
const todoBadge = computed(() =>
  todoCount.value > 0 ? (todoCount.value > 99 ? '99+' : String(todoCount.value)) : '',
);

watch(
  () => capabilities.loaded,
  async (loaded) => {
    if (!loaded || !capabilities.can('reporting.dashboard.view')) {
      todoCount.value = 0;
      return;
    }
    try {
      const todos = await getDashboardTodos();
      todoCount.value = todos.items.reduce((sum, item) => sum + item.count, 0);
    } catch {
      todoCount.value = 0;
    }
  },
  { immediate: true },
);

/** Hide an entire section when every item is permission-gated away. */
const visibleSections = computed(() =>
  navSections
    .map((section) => ({
      ...section,
      items: section.items.filter((item) => isVisible(item)),
    }))
    .filter((section) => section.items.length > 0),
);

const allItems = computed(() => navSections.flatMap((section) => section.items));

const favoriteItems = computed(() =>
  favoriteKeys.value
    .map((key) => allItems.value.find((item) => item.labelKey === key))
    .filter((item): item is NavItem => Boolean(item) && isVisible(item as NavItem))
    .slice(0, MAX_FAVORITES),
);

const displaySections = computed<NavSection[]>(() => {
  const sections: NavSection[] = [];
  if (favoriteItems.value.length > 0) {
    sections.push({ labelKey: 'nav.favorites', items: favoriteItems.value });
  }
  sections.push(...visibleSections.value);
  return sections;
});

function isVisible(item: NavItem): boolean {
  if (item.permission) {
    return capabilities.can(item.permission);
  }
  if (item.permissions?.length) {
    return capabilities.canAny(item.permissions);
  }
  return true;
}

function isFavorite(item: NavItem): boolean {
  return favoriteKeys.value.includes(item.labelKey);
}

function toggleFavorite(item: NavItem): void {
  const key = item.labelKey;
  const next = isFavorite(item)
    ? favoriteKeys.value.filter((value) => value !== key)
    : [...favoriteKeys.value.filter((value) => value !== key), key].slice(-MAX_FAVORITES);
  favoriteKeys.value = next;
  try {
    if (typeof window !== 'undefined') {
      window.localStorage.setItem(FAVORITES_KEY, JSON.stringify(next));
    }
  } catch {
    // Persistence is optional.
  }
}

function toggleTheme(): void {
  sidebarTheme.value = sidebarTheme.value === 'dark' ? 'light' : 'dark';
  try {
    if (typeof window !== 'undefined') {
      window.localStorage.setItem(THEME_KEY, sidebarTheme.value);
    }
  } catch {
    // Persistence is optional.
  }
}

function badgeFor(item: NavItem): string {
  if (item.labelKey === 'nav.notifications') {
    return unreadBadge.value;
  }
  if (item.labelKey === 'nav.todos') {
    return todoBadge.value;
  }
  return '';
}

function navTarget(item: NavItem): { path: string; query?: Record<string, string> } {
  return item.query ? { path: item.path, query: item.query } : { path: item.path };
}

function isActive(item: NavItem): boolean {
  if (route.path !== item.path) {
    return false;
  }
  if (item.query) {
    if (
      item.path === '/masterdata' &&
      item.query.tab === 'products' &&
      !route.query.tab
    ) {
      return true;
    }
    return Object.entries(item.query).every(
      ([key, value]) => route.query[key] === value,
    );
  }
  return true;
}
</script>

<template>
  <aside
    class="shell-sidebar"
    :class="{
      'is-open': open,
      'is-collapsed': collapsed,
      'is-light': sidebarTheme === 'light',
    }"
  >
    <div class="brand">
      <span class="brand__mark">SF</span>
      <span class="brand__copy">
        <strong>StockForge</strong>
        <small>进销存 · 轻生产</small>
      </span>
      <button
        class="collapse-toggle"
        type="button"
        :aria-label="collapsed ? '展开侧边栏' : '折叠侧边栏'"
        @click="emit('toggle')"
      >
        {{ collapsed ? '»' : '«' }}
      </button>
      <button
        class="sidebar-close"
        type="button"
        aria-label="关闭菜单"
        @click="emit('close')"
      >
        ×
      </button>
    </div>

    <div class="workspace">
      <NavIcon name="building" class="workspace__icon" />
      <span class="workspace__meta">
        <strong>{{ session.roleLabel }}</strong>
        <small>{{ session.displayName }}</small>
      </span>
      <span class="workspace__chevron" aria-hidden="true">⌄</span>
    </div>

    <nav class="nav" aria-label="主导航">
      <section v-for="section in displaySections" :key="section.labelKey" class="nav__section">
        <p class="nav__label">{{ t(section.labelKey) }}</p>
        <div v-for="item in section.items" :key="item.labelKey" class="nav-item">
          <RouterLink
            :to="navTarget(item)"
            class="nav-link"
            :class="{ 'is-active': isActive(item) }"
            :title="collapsed ? t(item.labelKey) : undefined"
            @click="emit('close')"
          >
            <NavIcon :name="item.icon" class="nav-link__icon" />
            <span class="nav-link__label">{{ t(item.labelKey) }}</span>
            <span v-if="badgeFor(item)" class="nav-link__badge">{{ badgeFor(item) }}</span>
          </RouterLink>
          <button
            type="button"
            class="nav-star"
            :class="{ 'is-favorite': isFavorite(item) }"
            :aria-label="isFavorite(item) ? `取消收藏${t(item.labelKey)}` : `收藏${t(item.labelKey)}`"
            :title="isFavorite(item) ? '取消常用' : '加入常用'"
            @click.stop.prevent="toggleFavorite(item)"
          >
            {{ isFavorite(item) ? '★' : '☆' }}
          </button>
        </div>
      </section>
    </nav>

    <footer class="sidebar-foot">
      <span
        class="foot-status"
        :class="{ 'is-ok': connectionOk }"
        :title="connectionLabel"
      >
        <span class="foot-dot" />
        <span class="foot-text">
          {{ connectionLabel }} · {{ APP_VERSION_LABEL }} · {{ serverHost }}
        </span>
      </span>
      <button
        type="button"
        class="theme-toggle"
        :title="sidebarTheme === 'dark' ? '切换浅色侧栏' : '切换深色侧栏'"
        :aria-label="sidebarTheme === 'dark' ? '切换浅色侧栏' : '切换深色侧栏'"
        @click="toggleTheme"
      >
        {{ sidebarTheme === 'dark' ? '☀' : '☾' }}
      </button>
    </footer>
  </aside>
</template>

<style scoped src="./AppSidebar.css"></style>
