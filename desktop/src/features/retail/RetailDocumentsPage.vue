<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import {
  errorMessage,
  listDocuments,
  listWarehouses,
} from '@/api/client';
import {
  DOCUMENT_STATUS_OPTIONS,
  documentStatusLabel,
  documentStatusTone,
  documentTypeLabel,
  paymentMethodLabel,
  permissionForDocType,
  policyResourceForDocType,
} from '@/features/documents/documentModel';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate } from '@/utils/date';
import { formatQuantity } from '@/utils/money';
import type { DocumentSummary, Warehouse } from '@/api/types';

const PAGE_SIZE = 20;

const RETAIL_TABS = [
  {
    type: 'RETAIL_SALE',
    label: '零售出库',
    permission: 'sales.retail_sale.view',
  },
  {
    type: 'RETAIL_RETURN',
    label: '零售退货',
    permission: 'sales.retail_return.view',
  },
] as const;

const route = useRoute();
const router = useRouter();
const capabilities = useCapabilitiesStore();

const warehouses = ref<Warehouse[]>([]);
const optionsError = ref<string | null>(null);

const selectedStatus = ref(queryString(route.query.status));
const warehouseId = ref(queryString(route.query.warehouse_id));
const fromDate = ref(queryString(route.query.from));
const toDate = ref(queryString(route.query.to));
const searchText = ref(queryString(route.query.q));
const page = ref(initialPage(route.query.page));

const documents = ref<DocumentSummary[]>([]);
const total = ref(0);
const loading = ref(false);
const listError = ref<string | null>(null);

const visibleTabs = computed(() =>
  RETAIL_TABS.filter((tab) => capabilities.can(tab.permission)),
);
const activeType = computed(() => {
  const raw = queryString(route.query.doc_type).toUpperCase();
  const requested = RETAIL_TABS.find((tab) => tab.type === raw);
  if (requested && capabilities.can(requested.permission)) {
    return requested.type;
  }
  return visibleTabs.value[0]?.type ?? 'RETAIL_SALE';
});
const activeTab = computed(
  () => RETAIL_TABS.find((tab) => tab.type === activeType.value) ?? RETAIL_TABS[0],
);
const selectedTypeName = computed(() => documentTypeLabel(activeType.value));
const resource = computed(() => policyResourceForDocType(activeType.value));
const canView = computed(() =>
  capabilities.can(permissionForDocType(activeType.value, 'view')),
);
const canCreate = computed(() =>
  capabilities.can(permissionForDocType(activeType.value, 'create')),
);
const canEdit = computed(() =>
  capabilities.can(permissionForDocType(activeType.value, 'edit')),
);
const canPrint = computed(() => capabilities.can('printing.print.execute'));
const totalPages = computed(() =>
  Math.max(1, Math.ceil(total.value / PAGE_SIZE)),
);
const warehouseOptions = computed(() =>
  [...warehouses.value].sort((left, right) => {
    if (left.is_default === right.is_default) {
      return left.code.localeCompare(right.code);
    }
    return left.is_default ? -1 : 1;
  }),
);
const hasFilters = computed(() =>
  Boolean(
    selectedStatus.value ||
      warehouseId.value ||
      fromDate.value ||
      toDate.value ||
      searchText.value.trim(),
  ),
);
const createRoute = computed(() =>
  activeType.value === 'RETAIL_RETURN'
    ? { name: 'document-create', params: { docType: 'RETAIL_RETURN' } }
    : { name: 'retail-cashier' },
);
const createLabel = computed(() =>
  activeType.value === 'RETAIL_RETURN' ? '新建零售退货' : '去收银台',
);

onMounted(async () => {
  await loadWarehouses();
  if (canView.value) {
    await loadDocuments();
  }
});

watch(activeType, async () => {
  page.value = 1;
  if (canView.value) {
    await loadDocuments();
  } else {
    documents.value = [];
    total.value = 0;
  }
});

watch(
  () => capabilities.loaded,
  async (loaded) => {
    if (loaded && canView.value && documents.value.length === 0) {
      await loadDocuments();
    }
  },
);

async function loadWarehouses(): Promise<void> {
  try {
    const result = await listWarehouses({ page: 1, pageSize: 200 });
    warehouses.value = result.items;
  } catch (error: unknown) {
    warehouses.value = [];
    optionsError.value = errorMessage(error);
  }
}

async function loadDocuments(): Promise<void> {
  if (!canView.value) {
    documents.value = [];
    total.value = 0;
    return;
  }
  loading.value = true;
  listError.value = null;
  try {
    const result = await listDocuments({
      docType: activeType.value,
      status: selectedStatus.value || undefined,
      warehouseId: warehouseId.value || undefined,
      from: fromDate.value || undefined,
      to: toDate.value || undefined,
      q: searchText.value.trim() || undefined,
      page: page.value,
      pageSize: PAGE_SIZE,
    });
    documents.value = result.items;
    total.value = result.total;
  } catch (error: unknown) {
    listError.value = errorMessage(error);
    documents.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

async function applyFilters(): Promise<void> {
  page.value = 1;
  await syncQuery();
  await loadDocuments();
}

async function resetFilters(): Promise<void> {
  selectedStatus.value = '';
  warehouseId.value = '';
  fromDate.value = '';
  toDate.value = '';
  searchText.value = '';
  page.value = 1;
  await syncQuery();
  await loadDocuments();
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await syncQuery();
  await loadDocuments();
}

async function syncQuery(): Promise<void> {
  const query: Record<string, string> = { doc_type: activeType.value };
  if (selectedStatus.value) {
    query.status = selectedStatus.value;
  }
  if (warehouseId.value) {
    query.warehouse_id = warehouseId.value;
  }
  if (fromDate.value) {
    query.from = fromDate.value;
  }
  if (toDate.value) {
    query.to = toDate.value;
  }
  if (searchText.value.trim()) {
    query.q = searchText.value.trim();
  }
  if (page.value > 1) {
    query.page = String(page.value);
  }
  await router.replace({ query });
}

function tabRoute(type: string): { path: string; query: Record<string, string> } {
  return { path: '/retail/documents', query: { doc_type: type } };
}

function detailRoute(
  document: DocumentSummary,
): { name: string; params: Record<string, string> } {
  return {
    name: 'document-edit',
    params: {
      docType: document.doc_type || activeType.value,
      documentId: document.id,
    },
  };
}

function sourceRoute(
  document: DocumentSummary,
): { name: string; params: Record<string, string> } | null {
  if (!document.source_doc_id) {
    return null;
  }
  return {
    name: 'document-edit',
    params: {
      docType: 'RETAIL_SALE',
      documentId: document.source_doc_id,
    },
  };
}

function queryString(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function initialPage(value: unknown): number {
  const parsed = Number(queryString(value));
  return Number.isInteger(parsed) && parsed > 0 ? parsed : 1;
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="RETAIL / DOCUMENTS"
      title="零售单据"
      description="零售出库与零售退货共用共享单据状态机。退货必须引用已审核的零售出库单，审核后回补库存并生成负数实收（退款）。"
    >
      <template #actions>
        <RouterLink v-if="canCreate" :to="createRoute" class="primary-button">
          {{ createLabel }} <span aria-hidden="true">→</span>
        </RouterLink>
        <span v-else class="create-hint">
          {{ canView ? '当前账号无创建权限' : '当前账号无该单据查看权限' }}
        </span>
      </template>
    </PageHeader>

    <nav class="workspace-tabs" aria-label="零售单据类型">
      <RouterLink
        v-for="tab in visibleTabs"
        :key="tab.type"
        :to="tabRoute(tab.type)"
        class="workspace-tab"
        :class="{ 'is-active': tab.type === activeType }"
      >
        {{ tab.label }}
      </RouterLink>
    </nav>

    <div v-if="!canView" class="notice-banner notice-banner--error">
      <span>当前账号无 {{ activeTab.label }} 查看权限。</span>
    </div>

    <div v-if="optionsError" class="inline-warning">
      <span>仓库：{{ optionsError }}</span>
      <button type="button" @click="loadWarehouses">重试</button>
    </div>

    <form v-if="canView" class="filter-bar" @submit.prevent="applyFilters">
      <label class="filter-field">
        <span>状态</span>
        <select v-model="selectedStatus">
          <option value="">全部状态</option>
          <option
            v-for="option in DOCUMENT_STATUS_OPTIONS"
            :key="option.value"
            :value="option.value"
          >
            {{ option.label }}
          </option>
        </select>
      </label>
      <label class="filter-field filter-field--wide">
        <span>仓库</span>
        <select v-model="warehouseId">
          <option value="">全部仓库</option>
          <option
            v-for="warehouse in warehouseOptions"
            :key="warehouse.id"
            :value="warehouse.id"
          >
            {{ warehouse.code }} · {{ warehouse.name }}
          </option>
        </select>
      </label>
      <label class="filter-field">
        <span>起始日期</span>
        <input v-model="fromDate" type="date" />
      </label>
      <label class="filter-field">
        <span>结束日期</span>
        <input v-model="toDate" type="date" />
      </label>
      <label class="filter-field filter-field--wide">
        <span>搜索</span>
        <input
          v-model="searchText"
          type="search"
          placeholder="单据号 / 源单号 / 备注"
          autocomplete="off"
        />
      </label>
      <div class="filter-actions">
        <button type="submit" class="primary-button">查询</button>
        <button type="button" class="ghost-button" @click="resetFilters">清除</button>
      </div>
    </form>

    <div v-if="listError" class="notice-banner notice-banner--error">
      <div>
        <strong>零售单据加载失败</strong>
        <span>{{ listError }}</span>
      </div>
      <button type="button" @click="loadDocuments">重新加载</button>
    </div>

    <section v-else-if="canView" class="data-panel">
      <div class="data-head">
        <div>
          <p class="eyebrow">{{ resource }}</p>
          <h2>{{ selectedTypeName }}</h2>
        </div>
        <div class="data-head__actions">
          <span class="data-count">{{ total }} records</span>
          <span v-if="canPrint" class="policy-badge">58mm 小票可用</span>
        </div>
      </div>

      <div class="table-scroll">
        <table class="data-table retail-documents-table">
          <thead>
            <tr>
              <th>单据号</th>
              <th>业务日期</th>
              <th>仓库</th>
              <th>收款方式</th>
              <th>收款账户</th>
              <th>操作人</th>
              <th>审核人</th>
              <th>销售人员</th>
              <th>出库人员</th>
              <th>状态</th>
              <th>源单</th>
              <th class="align-right">数量合计</th>
              <th class="align-right">金额</th>
              <th class="align-right">实收 / 退款</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="15" class="table-empty">
                <span class="table-loading"><span class="spinner" />正在读取零售单据…</span>
              </td>
            </tr>
            <template v-else>
              <tr v-for="document in documents" :key="document.id">
                <td>
                  <RouterLink :to="detailRoute(document)" class="doc-link">
                    {{ document.doc_no || document.id }}
                  </RouterLink>
                </td>
                <td class="mono-cell">{{ formatDate(document.doc_date) }}</td>
                <td class="muted-cell">{{ document.warehouse?.name || '—' }}</td>
                <td>{{ paymentMethodLabel(document.payment_method) }}</td>
                <td class="muted-cell">{{ document.account_name || '自动匹配' }}</td>
                <td class="muted-cell">{{ document.created_by_name || '—' }}</td>
                <td class="muted-cell">{{ document.approved_by_name || '—' }}</td>
                <td class="muted-cell">{{ document.salesperson?.name || '—' }}</td>
                <td class="muted-cell">{{ document.handler?.name || '—' }}</td>
                <td>
                  <span class="status-pill" :class="documentStatusTone(document.status)">
                    {{ documentStatusLabel(document.status) }}
                  </span>
                </td>
                <td>
                  <RouterLink
                    v-if="sourceRoute(document)"
                    :to="sourceRoute(document) ?? tabRoute(activeType)"
                    class="source-link"
                  >
                    {{ document.source_doc_no || document.source_doc_id }}
                  </RouterLink>
                  <span v-else class="muted-cell">—</span>
                </td>
                <td class="align-right mono-cell">
                  {{ formatQuantity(document.total_qty) }}
                </td>
                <td class="align-right">
                  <MoneyText
                    :value="document.total_amount"
                    :resource="resource"
                    field="total_amount"
                  />
                </td>
                <td class="align-right">
                  <MoneyText
                    :value="document.paid_amount ?? null"
                    :resource="resource"
                    field="paid_amount"
                  />
                </td>
                <td>
                  <div class="row-actions">
                    <RouterLink :to="detailRoute(document)" class="row-link">
                      查看
                    </RouterLink>
                    <RouterLink
                      v-if="canEdit && document.status === 'DRAFT'"
                      :to="detailRoute(document)"
                      class="row-link row-link--accent"
                    >
                      编辑
                    </RouterLink>
                  </div>
                </td>
              </tr>
            </template>
            <tr v-if="!loading && documents.length === 0">
              <td colspan="15" class="table-empty">
                <div class="empty-copy">
                  <span class="empty-copy__mark">∅</span>
                  <strong>
                    {{ hasFilters ? '没有符合条件的单据' : `还没有${selectedTypeName}单据` }}
                  </strong>
                  <p>
                    {{
                      hasFilters
                        ? '调整筛选条件，或清除筛选查看全部。'
                        : activeType === 'RETAIL_RETURN'
                          ? '退货单需从已审核的零售出库单生成。'
                          : '到收银台完成第一笔零售交易。'
                    }}
                  </p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <footer class="data-foot">
        <span>第 {{ page }} / {{ totalPages }} 页 · 每页 {{ PAGE_SIZE }} 条</span>
        <div class="pager">
          <button
            type="button"
            :disabled="page <= 1 || loading"
            @click="goToPage(page - 1)"
          >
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
.retail-documents-table {
  min-width: 1320px;
}

.data-head__actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.create-hint {
  color: var(--ink-faint);
  font-size: 0.72rem;
}

.doc-link {
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.73rem;
  font-weight: 620;
}

.doc-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.source-link {
  color: var(--ink-muted);
  font-family: var(--font-mono);
  font-size: 0.68rem;
  font-weight: 600;
}

.source-link:hover {
  color: var(--flow-blue);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.row-actions {
  display: flex;
  gap: 10px;
}

.row-link {
  color: var(--ink-muted);
  font-size: 0.71rem;
  font-weight: 620;
}

.row-link:hover {
  color: var(--ink-strong);
}

.row-link--accent {
  color: var(--forge-orange);
}
</style>
