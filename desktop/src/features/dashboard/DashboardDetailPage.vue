<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import { errorMessage } from '@/api/client';
import {
  getDashboardCashAccounts,
  getDashboardPurchaseDocuments,
  getDashboardReceivables,
  getDashboardSalesDocuments,
  getDashboardStockAlerts,
  getDashboardWorkOrders,
} from '@/api/dashboard';
import { listShortage } from '@/api/manufacturing';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate, todayIso } from '@/utils/date';
import { formatMoney, formatQuantity } from '@/utils/money';
import { documentStatusLabel, documentTypeLabel } from '@/features/documents/documentModel';
import { isoDaysAgo, sortShortageRows } from './dashboardModel';
import type {
  DashboardCashAccounts,
  DashboardDocumentPage,
  DashboardReceivablesPage,
  DashboardStockAlertsPage,
  DashboardWorkOrdersPage,
  ShortageRow,
} from '@/api/types';

type DetailKind =
  | 'sales'
  | 'purchases'
  | 'receivables'
  | 'stock-alerts'
  | 'work-orders'
  | 'cash';

interface KindMeta {
  title: string;
  description: string;
  hasRange: boolean;
}

const KINDS: Record<DetailKind, KindMeta> = {
  sales: {
    title: '销售额明细',
    description: '组成该时段销售额的销售出库单与零售单，按同一数据范围与权限过滤。',
    hasRange: true,
  },
  purchases: {
    title: '采购额明细',
    description: '组成该时段采购额的采购入库单。',
    hasRange: true,
  },
  receivables: {
    title: '应收未收',
    description: '截至当前仍未结清的应收单据；逾期天数按客户账期计算。',
    hasRange: false,
  },
  'stock-alerts': {
    title: '库存预警',
    description: '当前库存低于商品安全库存的商品，显示当前库存、安全库存与缺口。',
    hasRange: false,
  },
  'work-orders': {
    title: '在制工作单',
    description: '尚未完成或关闭的工作单，显示计划数量、已完工数量与进度。',
    hasRange: false,
  },
  cash: {
    title: '资金余额',
    description: '资金账户余额合计减去应付欠款后的净现金。',
    hasRange: false,
  },
};

const route = useRoute();
const router = useRouter();
const capabilities = useCapabilitiesStore();
const PAGE_SIZE = 20;

const kind = computed<DetailKind>(() => {
  const raw = String(route.params.kind ?? '');
  return raw in KINDS ? (raw as DetailKind) : 'sales';
});
const meta = computed(() => KINDS[kind.value]);

const query = ref(String(route.query.q ?? ''));
const from = ref(String(route.query.from ?? isoDaysAgo(13)));
const to = ref(String(route.query.to ?? todayIso()));
const page = ref(1);

const documents = ref<DashboardDocumentPage | null>(null);
const receivables = ref<DashboardReceivablesPage | null>(null);
const stockAlerts = ref<DashboardStockAlertsPage | null>(null);
const workOrders = ref<DashboardWorkOrdersPage | null>(null);
const cash = ref<DashboardCashAccounts | null>(null);
const shortage = ref<ShortageRow[]>([]);
const shortageError = ref<string | null>(null);
const loading = ref(false);
const loadError = ref<string | null>(null);

const canViewShortage = computed(() =>
  capabilities.can('manufacturing.work_order.view'),
);
const shortageRows = computed(() =>
  sortShortageRows(shortage.value).filter((row) => {
    const qty = Number(row.shortage_qty);
    return Number.isFinite(qty) && qty > 0;
  }),
);
const shortageTotal = computed(() => shortageRows.value.length);
const safetyStockItems = computed(() => stockAlerts.value?.items ?? []);
const showsShortageBlock = computed(
  () =>
    canViewShortage.value &&
    (shortageRows.value.length > 0 || Boolean(shortageError.value)),
);
const noStockAlertsAtAll = computed(
  () =>
    kind.value === 'stock-alerts' &&
    !loading.value &&
    !shortageError.value &&
    shortageRows.value.length === 0 &&
    safetyStockItems.value.length === 0,
);

const totalPages = computed(() => {
  const pagination =
    documents.value?.pagination ??
    receivables.value?.pagination ??
    stockAlerts.value?.pagination ??
    workOrders.value?.pagination;
  if (!pagination) {
    return 1;
  }
  return Math.max(1, Math.ceil(pagination.total / PAGE_SIZE));
});

const rangeLabel = computed(
  () => `${formatDate(from.value)} — ${formatDate(to.value)}`,
);

onMounted(async () => {
  if (!capabilities.loaded) {
    await capabilities.load().catch(() => undefined);
  }
  await load();
});

watch(kind, () => {
  page.value = 1;
  query.value = String(route.query.q ?? '');
  from.value = String(route.query.from ?? isoDaysAgo(13));
  to.value = String(route.query.to ?? todayIso());
  void load();
});

async function load(): Promise<void> {
  if (meta.value.hasRange && (!from.value || !to.value)) {
    return;
  }
  loading.value = true;
  loadError.value = null;
  shortageError.value = null;
  try {
    switch (kind.value) {
      case 'sales':
        documents.value = await getDashboardSalesDocuments({
          from: from.value,
          to: to.value,
          q: query.value.trim() || undefined,
          page: page.value,
          pageSize: PAGE_SIZE,
        });
        break;
      case 'purchases':
        documents.value = await getDashboardPurchaseDocuments({
          from: from.value,
          to: to.value,
          q: query.value.trim() || undefined,
          page: page.value,
          pageSize: PAGE_SIZE,
        });
        break;
      case 'receivables':
        receivables.value = await getDashboardReceivables({
          q: query.value.trim() || undefined,
          page: page.value,
          pageSize: PAGE_SIZE,
        });
        break;
      case 'stock-alerts': {
        shortage.value = [];
        const shortageTask = canViewShortage.value
          ? listShortage()
          : Promise.resolve<ShortageRow[]>([]);
        const [alertsResult, shortageResult] = await Promise.allSettled([
          getDashboardStockAlerts({
            q: query.value.trim() || undefined,
            page: page.value,
            pageSize: PAGE_SIZE,
          }),
          shortageTask,
        ]);
        if (alertsResult.status === 'rejected') {
          throw alertsResult.reason;
        }
        stockAlerts.value = alertsResult.value;
        if (shortageResult.status === 'fulfilled') {
          shortage.value = shortageResult.value;
        } else {
          shortageError.value = errorMessage(shortageResult.reason);
        }
        break;
      }
      case 'work-orders':
        workOrders.value = await getDashboardWorkOrders({
          q: query.value.trim() || undefined,
          page: page.value,
          pageSize: PAGE_SIZE,
        });
        break;
      case 'cash':
        cash.value = await getDashboardCashAccounts();
        break;
    }
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
    documents.value = null;
    receivables.value = null;
    stockAlerts.value = null;
    workOrders.value = null;
    cash.value = null;
    shortage.value = [];
    shortageError.value = null;
  } finally {
    loading.value = false;
  }
}

function applyFilters(): void {
  page.value = 1;
  const next: Record<string, string> = {};
  if (query.value.trim()) {
    next.q = query.value.trim();
  }
  if (meta.value.hasRange) {
    next.from = from.value;
    next.to = to.value;
  }
  void router.replace({ path: route.path, query: next });
  void load();
}

function goToPage(next: number): void {
  page.value = Math.min(totalPages.value, Math.max(1, next));
  void load();
}

function workOrderProgress(value: number): string {
  return `${Math.min(100, Math.max(0, value))}%`;
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader :title="meta.title" :description="meta.description">
      <template #actions>
        <RouterLink to="/" class="ghost-button">返回看板</RouterLink>
      </template>
    </PageHeader>

    <form v-if="meta.hasRange || kind !== 'cash'" class="filter-bar" @submit.prevent="applyFilters">
      <label v-if="meta.hasRange" class="filter-field">
        <span>开始日期</span>
        <input v-model="from" type="date" />
      </label>
      <label v-if="meta.hasRange" class="filter-field">
        <span>结束日期</span>
        <input v-model="to" type="date" />
      </label>
      <label v-if="kind !== 'cash'" class="filter-field filter-field--wide">
        <span>搜索</span>
        <input
          v-model="query"
          type="search"
          :placeholder="kind === 'receivables' ? '单号 / 客户' : '单号 / 商品 / 往来单位'"
        />
      </label>
      <div class="filter-actions">
        <button type="submit" class="primary-button">查询</button>
        <span v-if="meta.hasRange" class="filter-hint">{{ rangeLabel }}</span>
      </div>
    </form>

    <div v-if="loadError" class="notice-banner notice-banner--error">
      <div>
        <strong>明细加载失败</strong>
        <span>{{ loadError }}</span>
      </div>
      <button type="button" @click="load">重新加载</button>
    </div>

    <section v-else-if="kind === 'cash'" class="data-panel">
      <div class="data-head">
        <div>
          <p class="eyebrow">CASH</p>
          <h2>资金账户</h2>
        </div>
        <span class="data-count">{{ cash?.as_of ? `截至 ${formatDate(cash.as_of)}` : '读取中…' }}</span>
      </div>
      <div v-if="cash" class="cash-summary">
        <div>
          <span>账户余额合计</span>
          <strong>{{ formatMoney(cash.totals.total_balance) }}</strong>
        </div>
        <div>
          <span>应付欠款</span>
          <strong>{{ cash.totals.payables === null ? '无权限' : formatMoney(cash.totals.payables) }}</strong>
        </div>
        <div class="cash-summary__net">
          <span>净现金</span>
          <strong>{{ formatMoney(cash.totals.net_cash) }}</strong>
        </div>
      </div>
      <div class="table-scroll">
        <table class="data-table">
          <thead>
            <tr>
              <th>账户</th>
              <th>类型</th>
              <th class="align-right">当前余额</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="3" class="table-empty">正在读取资金账户…</td>
            </tr>
            <tr v-else-if="!cash || cash.accounts.length === 0">
              <td colspan="3" class="table-empty">没有可见的资金账户。</td>
            </tr>
            <tr v-for="account in cash?.accounts ?? []" :key="account.id">
              <td><strong>{{ account.name }}</strong></td>
              <td class="muted-cell">{{ account.account_type }}</td>
              <td class="align-right">
                <MoneyText :value="account.balance" resource="finance.account" field="balance" />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <footer class="data-foot">
        <span>净现金 = 账户余额合计 − 应付欠款</span>
        <RouterLink to="/finance/accounts" class="ghost-button">打开资金账户</RouterLink>
      </footer>
    </section>

    <section v-else class="data-panel">
      <div class="data-head">
        <div>
          <p class="eyebrow">DETAIL</p>
          <h2>{{ meta.title }}</h2>
        </div>
        <span class="data-count">
          <template v-if="kind === 'sales' || kind === 'purchases'">
            合计 {{ formatMoney(documents?.totals.amount) }} · {{ documents?.totals.count ?? 0 }} 张
          </template>
          <template v-else-if="kind === 'receivables'">
            未收 {{ formatMoney(receivables?.totals.open_amount) }} · 逾期
            {{ formatMoney(receivables?.totals.overdue_amount) }}
          </template>
          <template v-else-if="kind === 'stock-alerts'">
            <template v-if="canViewShortage">缺料 {{ shortageTotal }} 种 · </template>
            安全库存 {{ stockAlerts?.totals.alert_count ?? 0 }} 个
          </template>
          <template v-else-if="kind === 'work-orders'">
            在制 {{ workOrders?.totals.open_count ?? 0 }} · 进行中
            {{ workOrders?.totals.in_progress_count ?? 0 }} · 逾期
            {{ workOrders?.totals.overdue_count ?? 0 }}
          </template>
        </span>
      </div>

      <template v-if="kind === 'stock-alerts'">
        <div v-if="noStockAlertsAtAll" class="stock-calm-empty">
          <span class="empty-copy__mark">✓</span>
          <strong>当前没有缺料或低于安全库存的商品</strong>
          <p>库存与在制工作单的物料需求都处于充足状态。</p>
        </div>

        <section v-if="showsShortageBlock" class="data-section data-section--shortage">
          <div class="data-head data-head--nested">
            <div>
              <p class="eyebrow">SHORTAGE</p>
              <h2>工单缺料分析</h2>
            </div>
            <span class="data-count">共 {{ shortageTotal }} 种物料缺料</span>
          </div>
          <div v-if="shortageError" class="notice-banner notice-banner--error data-notice">
            <div>
              <strong>缺料分析加载失败</strong>
              <span>{{ shortageError }}</span>
            </div>
            <button type="button" @click="load">重试</button>
          </div>
          <div v-else class="table-scroll">
            <table class="data-table">
              <thead>
                <tr>
                  <th>物料</th>
                  <th>规格</th>
                  <th>仓库</th>
                  <th class="align-right">需求数量</th>
                  <th class="align-right">已领数量</th>
                  <th class="align-right">可用数量</th>
                  <th class="align-right">缺料数量</th>
                  <th class="align-right">影响工单</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="loading">
                  <td colspan="8" class="table-empty">正在读取工单缺料…</td>
                </tr>
                <tr v-else-if="shortageRows.length === 0">
                  <td colspan="8" class="table-empty">暂无缺料</td>
                </tr>
                <tr v-for="row in shortageRows" :key="`${row.sku_id}-${row.warehouse_id}`">
                  <td>
                    <strong>{{ row.product_name }}</strong>
                    <span class="sub-line mono">{{ row.product_code }}</span>
                  </td>
                  <td class="muted-cell">{{ row.spec || '—' }}</td>
                  <td>{{ row.warehouse_name || '全部仓库' }}</td>
                  <td class="align-right mono-cell">{{ formatQuantity(row.required_qty) }}</td>
                  <td class="align-right mono-cell">{{ formatQuantity(row.issued_qty) }}</td>
                  <td class="align-right mono-cell">{{ formatQuantity(row.available_qty) }}</td>
                  <td class="align-right mono-cell">
                    <span class="status-pill status-pill--danger">
                      {{ formatQuantity(row.shortage_qty) }}
                    </span>
                  </td>
                  <td class="align-right">{{ row.work_order_count }} 张</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <div v-if="!noStockAlertsAtAll" class="data-head data-head--nested">
          <div>
            <p class="eyebrow">SAFETY STOCK</p>
            <h2>安全库存预警</h2>
          </div>
          <span class="data-count">{{ stockAlerts?.totals.alert_count ?? 0 }} 个预警商品</span>
        </div>
      </template>

      <div class="table-scroll">
        <table v-if="kind === 'sales' || kind === 'purchases'" class="data-table">
          <thead>
            <tr>
              <th>单号</th>
              <th>日期</th>
              <th>类型</th>
              <th>往来单位</th>
              <th>仓库</th>
              <th class="align-right">金额</th>
              <th class="align-right">未结</th>
              <th>状态</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="8" class="table-empty">正在读取单据…</td>
            </tr>
            <tr v-else-if="(documents?.items.length ?? 0) === 0">
              <td colspan="8" class="table-empty">该时段没有可见单据。</td>
            </tr>
            <tr v-for="row in documents?.items ?? []" :key="row.id">
              <td>
                <RouterLink :to="`/documents/${row.doc_type}/${row.id}`" class="strong-link">
                  {{ row.doc_no }}
                </RouterLink>
              </td>
              <td class="muted-cell">{{ formatDate(row.doc_date) }}</td>
              <td>{{ documentTypeLabel(row.doc_type) }}</td>
              <td>{{ row.partner_name || '—' }}</td>
              <td class="muted-cell">{{ row.warehouse_name || '—' }}</td>
              <td class="align-right">{{ formatMoney(row.total_amount) }}</td>
              <td class="align-right">{{ formatMoney(row.debt_amount) }}</td>
              <td class="muted-cell">{{ documentStatusLabel(row.status) }}</td>
            </tr>
          </tbody>
        </table>

        <table v-else-if="kind === 'receivables'" class="data-table">
          <thead>
            <tr>
              <th>单号</th>
              <th>日期</th>
              <th>客户</th>
              <th class="align-right">应收金额</th>
              <th class="align-right">已收</th>
              <th class="align-right">未收</th>
              <th>到期日</th>
              <th class="align-right">逾期</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="8" class="table-empty">正在读取应收单据…</td>
            </tr>
            <tr v-else-if="(receivables?.items.length ?? 0) === 0">
              <td colspan="8" class="table-empty">当前没有未结清应收。</td>
            </tr>
            <tr v-for="row in receivables?.items ?? []" :key="row.id">
              <td>
                <RouterLink :to="`/documents/${row.doc_type}/${row.id}`" class="strong-link">
                  {{ row.doc_no }}
                </RouterLink>
              </td>
              <td class="muted-cell">{{ formatDate(row.doc_date) }}</td>
              <td>{{ row.customer || '—' }}</td>
              <td class="align-right">{{ formatMoney(row.total_amount) }}</td>
              <td class="align-right">{{ formatMoney(row.paid_amount) }}</td>
              <td class="align-right"><strong>{{ formatMoney(row.debt_amount) }}</strong></td>
              <td class="muted-cell">{{ formatDate(row.due_date) }}</td>
              <td class="align-right">
                <span v-if="row.overdue_days > 0" class="status-pill status-pill--danger">
                  {{ row.overdue_days }} 天
                </span>
                <span v-else class="muted-cell">—</span>
              </td>
            </tr>
          </tbody>
        </table>

        <table v-else-if="kind === 'stock-alerts' && !noStockAlertsAtAll" class="data-table">
          <thead>
            <tr>
              <th>商品</th>
              <th>规格</th>
              <th>仓库</th>
              <th class="align-right">当前库存</th>
              <th class="align-right">安全库存</th>
              <th class="align-right">缺口</th>
              <th>单位</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="7" class="table-empty">正在读取库存预警…</td>
            </tr>
            <tr v-else-if="(stockAlerts?.items.length ?? 0) === 0">
              <td colspan="7" class="table-empty">当前没有低于安全库存的商品。</td>
            </tr>
            <tr v-for="row in stockAlerts?.items ?? []" :key="row.product_id">
              <td>
                <RouterLink :to="`/inventory?q=${encodeURIComponent(row.product_code)}`" class="strong-link">
                  {{ row.product_name }}
                </RouterLink>
                <span class="sub-line mono">{{ row.product_code }}</span>
              </td>
              <td class="muted-cell">{{ row.spec || '—' }}</td>
              <td>{{ row.warehouse_name || '全部仓库' }}</td>
              <td class="align-right mono-cell">{{ formatQuantity(row.current_qty) }}</td>
              <td class="align-right mono-cell">{{ formatQuantity(row.safe_stock) }}</td>
              <td class="align-right mono-cell">
                <span class="status-pill status-pill--danger">
                  {{ formatQuantity(row.shortage) }}
                </span>
              </td>
              <td class="muted-cell">{{ row.unit }}</td>
            </tr>
          </tbody>
        </table>

        <table v-else-if="kind === 'work-orders'" class="data-table">
          <thead>
            <tr>
              <th>工作单</th>
              <th>成品</th>
              <th class="align-right">计划</th>
              <th class="align-right">完成</th>
              <th>进度</th>
              <th>状态</th>
              <th>计划完工</th>
              <th class="align-right">逾期</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="8" class="table-empty">正在读取工作单…</td>
            </tr>
            <tr v-else-if="(workOrders?.items.length ?? 0) === 0">
              <td colspan="8" class="table-empty">当前没有在制工作单。</td>
            </tr>
            <tr v-for="row in workOrders?.items ?? []" :key="row.id">
              <td>
                <RouterLink
                  :to="`/manufacturing/work-orders?q=${encodeURIComponent(row.doc_no)}`"
                  class="strong-link"
                >
                  {{ row.doc_no }}
                </RouterLink>
              </td>
              <td>
                {{ row.product_name }}
                <span class="sub-line mono">{{ row.product_code }}</span>
              </td>
              <td class="align-right mono-cell">{{ formatQuantity(row.planned_qty) }}</td>
              <td class="align-right mono-cell">{{ formatQuantity(row.completed_qty) }}</td>
              <td>
                <div class="progress">
                  <span :style="{ width: workOrderProgress(row.progress_percent) }" />
                </div>
                <small class="muted-cell">{{ workOrderProgress(row.progress_percent) }}</small>
              </td>
              <td class="muted-cell">{{ row.status }}</td>
              <td class="muted-cell">
                {{ row.planned_finish ? formatDate(row.planned_finish) : '—' }}
              </td>
              <td class="align-right">
                <span v-if="row.overdue" class="status-pill status-pill--danger">
                  {{ row.overdue_days }} 天
                </span>
                <span v-else class="muted-cell">—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <footer v-if="!(kind === 'stock-alerts' && noStockAlertsAtAll)" class="data-foot">
        <span>第 {{ page }} / {{ totalPages }} 页 · 每页 {{ PAGE_SIZE }} 条</span>
        <div class="pager">
          <button type="button" :disabled="page <= 1 || loading" @click="goToPage(page - 1)">
            上一页
          </button>
          <button
            type="button"
            :disabled="page >= totalPages || loading"
            @click="goToPage(page + 1)"
          >
            下一页
          </button>
        </div>
      </footer>
    </section>
  </section>
</template>

<style scoped>
.filter-hint {
  color: var(--ink-faint);
  font-size: 0.66rem;
}

.data-head--nested {
  padding: 16px 22px 10px;
}

.data-section--shortage .data-head--nested {
  background: var(--danger-wash);
  border-bottom: 1px solid var(--line);
}

.data-section--shortage .data-head h2 {
  color: var(--danger);
}

.data-notice {
  margin: 0;
  border: 0;
  border-radius: 0;
  border-top: 1px solid var(--line);
}

.stock-calm-empty {
  display: flex;
  align-items: center;
  flex-direction: column;
  gap: 6px;
  padding: 44px 24px;
  text-align: center;
}

.stock-calm-empty .empty-copy__mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  border-radius: 50%;
  background: var(--success-wash);
  color: var(--success);
  font-size: 1rem;
}

.stock-calm-empty strong {
  color: var(--ink-strong);
  font-size: 0.86rem;
}

.stock-calm-empty p {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.7rem;
}

.strong-link {
  color: var(--flow-blue);
  font-weight: 650;
  text-decoration: none;
}

.strong-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.sub-line {
  display: block;
  margin-top: 2px;
  color: var(--ink-faint);
  font-size: 0.62rem;
}

.cash-summary {
  display: grid;
  gap: 12px;
  padding: 18px;
  border-bottom: 1px solid var(--line);
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.cash-summary > div {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 14px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface-muted);
}

.cash-summary span {
  color: var(--ink-faint);
  font-size: 0.66rem;
}

.cash-summary strong {
  color: var(--ink-strong);
  font-family: var(--font-money);
  font-size: 1rem;
}

.cash-summary__net {
  background: var(--success-wash) !important;
}

.progress {
  width: 120px;
  height: 6px;
  border-radius: 999px;
  background: var(--surface-muted);
  overflow: hidden;
}

.progress span {
  display: block;
  height: 100%;
  border-radius: 999px;
  background: var(--flow-blue);
}

@media (max-width: 720px) {
  .cash-summary {
    grid-template-columns: 1fr;
  }
}
</style>
