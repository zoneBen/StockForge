<script setup lang="ts">
import { computed } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { useSessionStore } from '@/stores/session';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { isTauriRuntime } from '@/api/transport';
import { t } from '@/i18n';
import type { MessageKey } from '@/i18n/messages/zh-CN';

interface NavItem {
  labelKey: MessageKey;
  path: string;
  query?: Record<string, string>;
  code: string;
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
      { labelKey: 'nav.dashboard', path: '/dashboard', code: '01' },
      {
        labelKey: 'nav.todos',
        path: '/todos',
        code: '26',
        permission: 'reporting.dashboard.view',
      },
      {
        labelKey: 'nav.notifications',
        path: '/notifications',
        code: '31',
      },
    ],
  },
  {
    labelKey: 'nav.purchase',
    items: [
      {
        labelKey: 'nav.purchaseReceipt',
        path: '/documents',
        query: { doc_type: 'PURCHASE_RECEIPT' },
        code: '02',
        permission: 'purchasing.purchase_receipt.view',
      },
      {
        labelKey: 'nav.purchaseReturn',
        path: '/documents',
        query: { doc_type: 'PURCHASE_RETURN' },
        code: '03',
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
        code: '04',
        permission: 'sales.sales_order.view',
      },
      {
        labelKey: 'nav.salesDelivery',
        path: '/documents',
        query: { doc_type: 'SALES_DELIVERY' },
        code: '05',
        permission: 'sales.sales_delivery.view',
      },
      {
        labelKey: 'nav.salesReturn',
        path: '/documents',
        query: { doc_type: 'SALES_RETURN' },
        code: '06',
        permission: 'sales.sales_return.view',
      },
      {
        labelKey: 'nav.partnerPrices',
        path: '/sales/prices',
        code: '28',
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
        code: '23',
        permission: 'sales.retail_sale.view',
      },
      {
        labelKey: 'nav.retailDocs',
        path: '/retail/documents',
        code: '24',
        permission: 'sales.retail_sale.view',
      },
      {
        labelKey: 'nav.dailyClose',
        path: '/retail/daily-close',
        code: '25',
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
        code: '07',
        permission: 'inventory.stock.view',
      },
      {
        labelKey: 'nav.transfer',
        path: '/documents',
        query: { doc_type: 'TRANSFER' },
        code: '08',
        permission: 'inventory.transfer.view',
      },
      {
        labelKey: 'nav.stocktake',
        path: '/documents',
        query: { doc_type: 'STOCKTAKE_ENTRY' },
        code: '09',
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
        code: '20',
        permission: 'manufacturing.bom.view',
      },
      {
        labelKey: 'nav.workOrders',
        path: '/manufacturing/work-orders',
        code: '21',
        permission: 'manufacturing.work_order.view',
      },
      {
        labelKey: 'nav.productionDocs',
        path: '/documents',
        query: { doc_type: 'PRODUCTION_ISSUE' },
        code: '22',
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
        code: '10',
        permission: 'masterdata.product.view',
      },
      {
        labelKey: 'nav.partners',
        path: '/masterdata',
        query: { tab: 'partners' },
        code: '11',
        permission: 'masterdata.partner.view',
      },
      {
        labelKey: 'nav.warehouses',
        path: '/masterdata',
        query: { tab: 'warehouses' },
        code: '12',
        permission: 'masterdata.warehouse.view',
      },
      {
        labelKey: 'nav.units',
        path: '/masterdata',
        query: { tab: 'foundation' },
        code: '13',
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
        code: '15',
        permission: 'finance.account.view',
      },
      {
        labelKey: 'nav.payments',
        path: '/finance/payments',
        code: '16',
        permission: 'finance.payment.view',
      },
      {
        labelKey: 'nav.arap',
        path: '/finance/ar-ap',
        code: '17',
        permission: 'finance.ar_ap.view',
      },
      {
        labelKey: 'nav.partner_statements',
        path: '/finance/partner-statements',
        code: '30',
        permission: 'finance.ar_ap.view',
      },
      {
        labelKey: 'nav.general_ledger',
        path: '/finance/general-ledger',
        code: '18',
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
        code: '19',
        permission: 'printing.template.view',
      },
      {
        labelKey: 'nav.company',
        path: '/system/company',
        code: '29',
        permission: 'system.company.view',
      },
      {
        labelKey: 'nav.roles',
        path: '/system/roles',
        code: '18',
        permission: 'system.role.view',
      },
      {
        labelKey: 'nav.notificationSettings',
        path: '/system/notifications',
        code: '32',
        permission: 'system.notification.view',
      },
      {
        labelKey: 'nav.system',
        path: '/system',
        code: '27',
        permission: 'system.user.view',
      },
    ],
  },
];

const route = useRoute();

const session = useSessionStore();
const capabilities = useCapabilitiesStore();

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
const runtimeLabel = computed(() =>
  isTauriRuntime() ? '桌面客户端' : '浏览器调试',
);
const capabilityLabel = computed(() => {
  if (capabilities.loading) {
    return '能力集同步中';
  }
  if (capabilities.loaded) {
    return `能力集 v${capabilities.permissionVersion}`;
  }
  return '能力集未同步';
});

/** Hide an entire section when every item is permission-gated away. */
const visibleSections = computed(() =>
  navSections
    .map((section) => ({
      ...section,
      items: section.items.filter((item) => isVisible(item)),
    }))
    .filter((section) => section.items.length > 0),
);

function isVisible(item: NavItem): boolean {
  if (item.permission) {
    return capabilities.can(item.permission);
  }
  if (item.permissions?.length) {
    return capabilities.canAny(item.permissions);
  }
  return true;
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
  <aside class="shell-sidebar" :class="{ 'is-open': open, 'is-collapsed': collapsed }">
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
      <span class="workspace__label">当前工作空间</span>
      <strong>{{ session.displayName }}</strong>
      <small>{{ session.roleLabel }}</small>
    </div>

    <nav class="nav" aria-label="主导航">
      <section v-for="section in visibleSections" :key="section.labelKey" class="nav__section">
        <p class="nav__label">{{ t(section.labelKey) }}</p>
        <template v-for="item in section.items" :key="`${item.path}-${item.code}`">
          <RouterLink
            :to="navTarget(item)"
            class="nav-link"
            :class="{ 'is-active': isActive(item) }"
            @click="emit('close')"
          >
            <span class="nav-link__code">{{ item.code }}</span>
            <span>{{ t(item.labelKey) }}</span>
            <span class="nav-link__arrow" aria-hidden="true">↗</span>
          </RouterLink>
        </template>
      </section>
    </nav>

    <footer class="sidebar-foot">
      <div class="runtime">
        <span class="runtime__dot" />
        <span>{{ runtimeLabel }}</span>
      </div>
      <dl>
        <div>
          <dt>服务端</dt>
          <dd :title="session.serverUrl || '未配置'">{{ serverHost }}</dd>
        </div>
        <div>
          <dt>权限</dt>
          <dd>{{ capabilities.permissionCount }} / {{ capabilityLabel }}</dd>
        </div>
      </dl>
      <span class="version">v1.10.0</span>
    </footer>
  </aside>
</template>

<style scoped>
.shell-sidebar {
  position: sticky;
  top: 0;
  display: flex;
  height: 100vh;
  flex-direction: column;
  overflow: hidden;
  padding: 24px 18px 20px;
  background:
    linear-gradient(155deg, rgba(43, 90, 156, 0.14), transparent 28%),
    repeating-linear-gradient(
      0deg,
      rgba(255, 255, 255, 0.025) 0,
      rgba(255, 255, 255, 0.025) 1px,
      transparent 1px,
      transparent 4px
    ),
    var(--steel-deep);
  color: var(--ink-inverse);
}

.shell-sidebar::after {
  position: absolute;
  top: 0;
  right: 0;
  width: 3px;
  height: 100%;
  background: linear-gradient(
    180deg,
    var(--forge-orange) 0 18%,
    rgba(43, 90, 156, 0) 18% 70%,
    var(--flow-blue) 70% 100%
  );
  content: '';
}

.brand {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 0 6px 22px;
}

.collapse-toggle {
  margin-left: auto;
  border: 0;
  background: transparent;
  color: rgba(255, 255, 255, 0.55);
  font-size: 1rem;
  cursor: pointer;
}

.shell-sidebar.is-collapsed {
  padding-left: 8px;
  padding-right: 8px;
}

.shell-sidebar.is-collapsed .brand__copy,
.shell-sidebar.is-collapsed .workspace,
.shell-sidebar.is-collapsed .nav__label,
.shell-sidebar.is-collapsed .nav-link > span:not(.nav-link__code),
.shell-sidebar.is-collapsed .nav-link__arrow,
.shell-sidebar.is-collapsed .sidebar-foot {
  display: none;
}

.shell-sidebar.is-collapsed .brand {
  justify-content: center;
  padding-left: 0;
  padding-right: 0;
}

.shell-sidebar.is-collapsed .collapse-toggle {
  margin-left: 0;
}

.shell-sidebar.is-collapsed .nav-link {
  justify-content: center;
  padding: 10px 4px;
}

.brand__mark {
  display: grid;
  width: 42px;
  height: 42px;
  flex: 0 0 auto;
  border-radius: 10px 10px 10px 2px;
  background: var(--forge-orange);
  color: var(--paper);
  font-family: var(--font-mono);
  font-size: 0.82rem;
  font-weight: 800;
  letter-spacing: -0.06em;
  place-items: center;
  box-shadow: 0 8px 20px rgba(43, 90, 156, 0.28);
}

.brand__copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
}

.brand__copy strong {
  font-size: 1.05rem;
  font-weight: 720;
  letter-spacing: -0.03em;
}

.brand__copy small {
  color: rgba(247, 243, 234, 0.55);
  font-size: 0.68rem;
  letter-spacing: 0.1em;
}

.sidebar-close {
  display: none;
  margin-left: auto;
  border: 0;
  background: transparent;
  color: var(--ink-inverse);
  font-size: 1.5rem;
  cursor: pointer;
}

.workspace {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0 4px 26px;
  padding: 14px 14px 13px;
  border: 1px solid var(--line-inverse);
  border-radius: var(--radius-md);
  background: rgba(247, 243, 234, 0.045);
}

.workspace__label {
  color: rgba(247, 243, 234, 0.45);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  letter-spacing: 0.12em;
  text-transform: uppercase;
}

.workspace strong {
  overflow: hidden;
  margin-top: 2px;
  font-size: 0.9rem;
  font-weight: 650;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workspace small {
  overflow: hidden;
  color: rgba(247, 243, 234, 0.54);
  font-size: 0.7rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.nav {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 24px;
  overflow-y: auto;
}

.nav__section {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.nav__label {
  margin: 0 0 4px 12px;
  color: rgba(247, 243, 234, 0.36);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  letter-spacing: 0.16em;
  text-transform: uppercase;
}

.nav-link {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 10px;
  border-radius: 7px;
  color: rgba(247, 243, 234, 0.7);
  font-size: 0.84rem;
  font-weight: 560;
  transition:
    background var(--duration-fast) var(--ease-out),
    color var(--duration-fast) var(--ease-out),
    transform var(--duration-fast) var(--ease-out);
}

.nav-link:hover {
  background: rgba(247, 243, 234, 0.06);
  color: var(--ink-inverse);
  transform: translateX(2px);
}

.nav-link.is-active {
  background: linear-gradient(90deg, rgba(43, 90, 156, 0.23), rgba(43, 90, 156, 0.02));
  color: var(--ink-inverse);
  box-shadow: inset 2px 0 0 var(--forge-orange);
}

.nav-link__code {
  width: 22px;
  color: rgba(247, 243, 234, 0.32);
  font-family: var(--font-mono);
  font-size: 0.6rem;
}

.nav-link.is-active .nav-link__code {
  color: var(--forge-orange-soft);
}

.nav-link__arrow {
  margin-left: auto;
  opacity: 0;
  font-size: 0.7rem;
  transition: opacity var(--duration-fast);
}

.nav-link:hover .nav-link__arrow,
.nav-link.is-active .nav-link__arrow {
  opacity: 0.7;
}

.sidebar-foot {
  display: flex;
  flex-direction: column;
  gap: 16px;
  margin-top: 22px;
  padding: 16px 12px 0;
  border-top: 1px solid var(--line-inverse);
}

.runtime {
  display: flex;
  align-items: center;
  gap: 7px;
  color: rgba(247, 243, 234, 0.46);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  letter-spacing: 0.08em;
}

.runtime__dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--forge-orange);
  box-shadow: 0 0 0 3px rgba(43, 90, 156, 0.13);
}

.sidebar-foot dl {
  display: flex;
  flex-direction: column;
  gap: 7px;
  margin: 0;
}

.sidebar-foot dl > div {
  display: flex;
  justify-content: space-between;
  gap: 8px;
}

.sidebar-foot dt {
  color: rgba(247, 243, 234, 0.3);
  font-family: var(--font-mono);
  font-size: 0.54rem;
  letter-spacing: 0.1em;
}

.sidebar-foot dd {
  overflow: hidden;
  max-width: 130px;
  margin: 0;
  color: rgba(247, 243, 234, 0.58);
  font-size: 0.63rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.version {
  color: rgba(247, 243, 234, 0.24);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  letter-spacing: 0.08em;
}

@media (max-width: 980px) {
  .shell-sidebar {
    position: fixed;
    top: 0;
    bottom: 0;
    left: 0;
    z-index: 50;
    width: min(290px, 84vw);
    transform: translateX(-104%);
    transition: transform var(--duration-normal) var(--ease-out);
  }

  .shell-sidebar.is-open {
    transform: translateX(0);
  }

  .sidebar-close {
    display: block;
  }
}
</style>
