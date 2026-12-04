<script setup lang="ts">
import { computed, onActivated, onMounted, ref, watch } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import BatchPrintDrawer from '@/features/printing/BatchPrintDrawer.vue';
import {
  errorMessage,
  listDocumentTypes,
  listDocuments,
  listPartners,
  listWarehouses,
} from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate, formatDateTime } from '@/utils/date';
import { formatQuantity } from '@/utils/money';
import {
  DOCUMENT_STATUS_OPTIONS,
  PURCHASE_RECEIPT,
  PRODUCTION_DOC_TYPES,
  SUPPORTED_DOC_TYPES,
  documentBehavior,
  isProductionDocType,
  documentStatusLabel,
  documentStatusTone,
  documentTypeGroupLabel,
  documentTypeLabel,
  fulfillmentStatusLabel,
  fulfillmentStatusTone,
  partnerKindLabel,
  partnerMatchesKind,
  permissionForDocType,
  policyResourceForDocType,
} from './documentModel';
import { listProductionDocuments } from '@/api/manufacturing';
import type {
  DocumentSummary,
  DocumentTypeSummary,
  Partner,
  Warehouse,
} from '@/api/types';

const PAGE_SIZE = 20;

const route = useRoute();
const router = useRouter();
const capabilities = useCapabilitiesStore();

const documentTypes = ref<DocumentTypeSummary[]>([]);
const partners = ref<Partner[]>([]);
const warehouses = ref<Warehouse[]>([]);
const optionsErrors = ref<string[]>([]);

const selectedStatus = ref(queryString(route.query.status));
const partnerId = ref(queryString(route.query.partner_id));
const warehouseId = ref(queryString(route.query.warehouse_id));
const fromDate = ref(queryString(route.query.from));
const toDate = ref(queryString(route.query.to));
const searchText = ref(queryString(route.query.q));
const page = ref(initialPage(route.query.page));

const documents = ref<DocumentSummary[]>([]);
const selectedIds = ref<string[]>([]);
const batchOpen = ref(false);
const total = ref(0);
const loading = ref(false);
const listError = ref<string | null>(null);

const selectedDocType = computed(
  () => queryString(route.query.doc_type).toUpperCase() || PURCHASE_RECEIPT,
);
const behavior = computed(() => documentBehavior(selectedDocType.value));
const production = computed(() => isProductionDocType(selectedDocType.value));
const supportedDocType = computed(
  () => behavior.value !== null || production.value,
);
const selectedResource = computed(() =>
  policyResourceForDocType(selectedDocType.value),
);
const canView = computed(() =>
  production.value
    ? capabilities.can('manufacturing.work_order.view')
    : capabilities.can(permissionForDocType(selectedDocType.value, 'view')),
);
const canCreate = computed(
  () =>
    !production.value &&
    supportedDocType.value &&
    capabilities.can(permissionForDocType(selectedDocType.value, 'create')),
);
const canEdit = computed(
  () =>
    !production.value &&
    capabilities.can(permissionForDocType(selectedDocType.value, 'edit')),
);
const canCreateDelivery = computed(() =>
  capabilities.can('sales.sales_delivery.create'),
);
/** Only order-like documents have a meaningful fulfillment status. */
const showsFulfillment = computed(() => selectedDocType.value === 'SALES_ORDER');
const selectedTypeName = computed(() => typeName(selectedDocType.value));
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
const hasFilters = computed(
  () =>
    Boolean(
      selectedStatus.value ||
        partnerId.value ||
        warehouseId.value ||
        fromDate.value ||
        toDate.value ||
        searchText.value.trim(),
    ),
);
const partnerLabel = computed(() =>
  partnerKindLabel(behavior.value?.partnerKind ?? null),
);
const partnerOptions = computed(() => {
  const kind = behavior.value?.partnerKind ?? null;
  if (!kind) {
    return [];
  }
  return partners.value.filter((partner) =>
    partnerMatchesKind(partner.partner_type, kind),
  );
});
const warehouseOptions = computed(() =>
  [...warehouses.value].sort((left, right) => {
    if (left.is_default === right.is_default) {
      return left.code.localeCompare(right.code);
    }
    return left.is_default ? -1 : 1;
  }),
);
const amountResource = computed(() => selectedResource.value);
const canPrint = computed(() => capabilities.can('printing.print.execute'));
const canBatch = computed(
  () => canPrint.value && supportedDocType.value && canView.value,
);
const columnCount = computed(
  () => 15 + (canBatch.value ? 1 : 0) + (showsFulfillment.value ? 1 : 0),
);
const allSelected = computed(
  () =>
    documents.value.length > 0 &&
    documents.value.every((document) => selectedIds.value.includes(document.id)),
);

const visibleTypes = computed(() => {
  const regular = SUPPORTED_DOC_TYPES.filter((type) =>
    capabilities.can(permissionForDocType(type, 'view')),
  ).map((type) => ({
    code: type,
    label: typeName(type),
    group: documentTypeGroupLabel(type),
  }));
  if (!capabilities.can('manufacturing.work_order.view')) {
    return regular;
  }
  return [
    ...regular,
    ...PRODUCTION_DOC_TYPES.map((type) => ({
      code: type,
      label: typeName(type),
      group: documentTypeGroupLabel(type),
    })),
  ];
});

onMounted(async () => {
  await Promise.all([loadTypes(), loadPartners(), loadWarehouses()]);
  if (canView.value) {
    await loadDocuments();
  }
});

// When the editor is closed and the cached list is shown again, reload so a
// newly approved delivery/order is reflected without a manual refresh.
onActivated(() => {
  if (canView.value && !loading.value) {
    void loadDocuments();
  }
});

watch(selectedDocType, async () => {
  page.value = 1;
  selectedIds.value = [];
  if (
    partnerId.value &&
    !partnerOptions.value.some((partner) => partner.id === partnerId.value)
  ) {
    partnerId.value = '';
  }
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

async function loadTypes(): Promise<void> {
  try {
    documentTypes.value = await listDocumentTypes();
  } catch {
    // Warehouse users lack meta.document_type.view; fall back to local labels.
    documentTypes.value = [];
  }
}

async function loadPartners(): Promise<void> {
  try {
    const result = await listPartners({ page: 1, pageSize: 200 });
    partners.value = result.items;
  } catch (error: unknown) {
    partners.value = [];
    optionsErrors.value = [
      ...optionsErrors.value,
      `往来单位：${errorMessage(error)}`,
    ];
  }
}

async function loadWarehouses(): Promise<void> {
  try {
    const result = await listWarehouses({ page: 1, pageSize: 200 });
    warehouses.value = result.items;
  } catch (error: unknown) {
    warehouses.value = [];
    optionsErrors.value = [...optionsErrors.value, `仓库：${errorMessage(error)}`];
  }
}

async function retryOptions(): Promise<void> {
  optionsErrors.value = [];
  await Promise.all([loadPartners(), loadWarehouses()]);
}

async function loadDocuments(): Promise<void> {
  if (!supportedDocType.value || !canView.value) {
    documents.value = [];
    total.value = 0;
    return;
  }
  loading.value = true;
  listError.value = null;
  try {
    const result = production.value
      ? await listProductionDocuments({
          docType: selectedDocType.value,
          status: selectedStatus.value || undefined,
          warehouseId: warehouseId.value || undefined,
          from: fromDate.value || undefined,
          to: toDate.value || undefined,
          q: searchText.value.trim() || undefined,
          page: page.value,
          pageSize: PAGE_SIZE,
        })
      : await listDocuments({
          docType: selectedDocType.value,
          status: selectedStatus.value || undefined,
          partnerId: partnerId.value || undefined,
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
  partnerId.value = '';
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
  const query: Record<string, string> = { doc_type: selectedDocType.value };
  if (selectedStatus.value) {
    query.status = selectedStatus.value;
  }
  if (partnerId.value) {
    query.partner_id = partnerId.value;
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

function toggleAll(): void {
  selectedIds.value = allSelected.value
    ? []
    : documents.value.map((document) => document.id);
}

function toggleOne(id: string): void {
  selectedIds.value = selectedIds.value.includes(id)
    ? selectedIds.value.filter((value) => value !== id)
    : [...selectedIds.value, id];
}

function openBatch(): void {
  if (selectedIds.value.length === 0) {
    return;
  }
  batchOpen.value = true;
}

function closeBatch(): void {
  batchOpen.value = false;
}

function typeName(docType: string | undefined): string {
  if (!docType) {
    return documentTypeLabel(PURCHASE_RECEIPT);
  }
  const found = documentTypes.value.find((item) => item.doc_type === docType);
  return found?.name ?? documentTypeLabel(docType);
}

function tabRoute(docType: string): { path: string; query: Record<string, string> } {
  return { path: '/documents', query: { doc_type: docType } };
}

function createDeliveryRoute(
  document: DocumentSummary,
): { name: string; params: Record<string, string>; query: Record<string, string> } {
  return {
    name: 'document-create',
    params: { docType: 'SALES_DELIVERY' },
    query: { source: document.id },
  };
}

function detailRoute(
  document: DocumentSummary,
):
  | { name: string; params: Record<string, string> }
  | { name: string; params: Record<string, string>; query: Record<string, string> } {
  if (isProductionDocType(document.doc_type)) {
    return {
      name: 'production-document',
      params: { documentId: document.id },
      query: { doc_type: document.doc_type },
    };
  }
  return {
    name: 'document-edit',
    params: {
      docType: document.doc_type || selectedDocType.value,
      documentId: document.id,
    },
  };
}

function createRoute(): { name: string; params: Record<string, string> } {
  return {
    name: 'document-create',
    params: { docType: selectedDocType.value },
  };
}

function sourceRoute(
  document: DocumentSummary,
): { name: string; params: Record<string, string> } | null {
  const sourceType = documentBehavior(document.doc_type)?.sourceType;
  if (!sourceType || !document.source_doc_id) {
    return null;
  }
  return {
    name: 'document-edit',
    params: { docType: sourceType, documentId: document.source_doc_id },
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
      :eyebrow="`${documentTypeGroupLabel(selectedDocType)} / DOCUMENTS`"
      :title="selectedTypeName"
      description="共享单据中心：订单、出入库、退货、调拨与盘点共用同一套列表与状态机。金额按字段策略投影，无权限账号只看到屏蔽值。"
    >
      <template #actions>
        <RouterLink v-if="canCreate" :to="createRoute()" class="primary-button">
          新建{{ selectedTypeName }} <span aria-hidden="true">→</span>
        </RouterLink>
        <span v-else class="create-hint">
          {{
            production
              ? '生产单据由工作单生成，只读'
              : supportedDocType && canView
              ? '当前账号无创建权限'
              : '当前账号无该单据查看权限'
          }}
        </span>
      </template>
    </PageHeader>

    <nav class="type-tabs" aria-label="单据类型">
      <RouterLink
        v-for="type in visibleTypes"
        :key="type.code"
        :to="tabRoute(type.code)"
        class="type-tab"
        :class="{ 'is-active': type.code === selectedDocType }"
      >
        <span class="type-tab__group">{{ type.group }}</span>
        <span>{{ type.label }}</span>
      </RouterLink>
    </nav>

    <div v-if="!supportedDocType" class="notice-banner notice-banner--error">
      <span>
        不支持的单据类型 <code>{{ selectedDocType }}</code>。
      </span>
      <RouterLink :to="tabRoute(PURCHASE_RECEIPT)">返回采购入库</RouterLink>
    </div>

    <div v-else-if="!canView" class="notice-banner notice-banner--error">
      <span>当前账号无 {{ selectedTypeName }} 的查看权限。</span>
    </div>

    <div v-if="optionsErrors.length" class="inline-warning">
      <span>{{ optionsErrors.join('；') }}</span>
      <button type="button" @click="retryOptions">重试</button>
    </div>

    <form v-if="supportedDocType && canView" class="filter-bar" @submit.prevent="applyFilters">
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
      <label v-if="behavior?.partnerKind" class="filter-field filter-field--wide">
        <span>{{ partnerLabel }}</span>
        <select v-model="partnerId">
          <option value="">全部{{ partnerLabel }}</option>
          <option v-for="partner in partnerOptions" :key="partner.id" :value="partner.id">
            {{ partner.code }} · {{ partner.name }}
          </option>
        </select>
      </label>
      <label class="filter-field filter-field--wide">
        <span>仓库</span>
        <select v-model="warehouseId">
          <option value="">全部仓库</option>
          <option v-for="warehouse in warehouseOptions" :key="warehouse.id" :value="warehouse.id">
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

    <p v-if="selectedDocType === 'SALES_DELIVERY'" class="form-hint">
      销售出库必须选择源销售订单并在明细中对应源单行；审核后才会按数量回写订单履约状态。未关联源单的出库只扣库存并形成应收，不会更新任何销售订单。
    </p>

    <div v-if="listError" class="notice-banner notice-banner--error">
      <div>
        <strong>单据列表加载失败</strong>
        <span>{{ listError }}</span>
      </div>
      <button type="button" @click="loadDocuments">重新加载</button>
    </div>

    <section v-else-if="supportedDocType && canView" class="data-panel">
      <div class="data-head">
        <div>
          <p class="eyebrow">{{ documentTypeGroupLabel(selectedDocType) }}</p>
          <h2>{{ selectedTypeName }}</h2>
        </div>
        <div class="data-head__actions">
          <span class="data-count">{{ total }} records</span>
          <button
            v-if="canBatch && selectedIds.length > 0"
            type="button"
            class="primary-button small-button"
            @click="openBatch"
          >
            批量打印（{{ selectedIds.length }}）
          </button>
        </div>
      </div>

      <div class="table-scroll">
        <table class="data-table documents-table">
          <thead>
            <tr>
              <th v-if="canBatch" class="select-cell">
                <input
                  type="checkbox"
                  :checked="allSelected"
                  aria-label="全选当前页"
                  @change="toggleAll"
                />
              </th>
              <th>单据号</th>
              <th>业务日期</th>
              <th>{{ partnerLabel }}</th>
              <th>仓库</th>
              <th>源单</th>
              <th>状态</th>
              <th
                v-if="showsFulfillment"
                title="销售订单按已审核的关联销售出库累计回写；没有出库或出库未关联源单时保持未履约"
              >
                履约
              </th>
              <th class="align-right">数量合计</th>
              <th class="align-right">金额</th>
              <th
                class="align-right"
                title="单据审核后形成的未收/未付金额；销售订单不产生应收应付，显示 —"
              >
                未结金额
              </th>
              <th>操作人</th>
              <th>审核人</th>
              <th>销售人员</th>
              <th>出库人员</th>
              <th>更新时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td :colspan="columnCount" class="table-empty">
                <span class="table-loading"><span class="spinner" />正在读取单据…</span>
              </td>
            </tr>
            <template v-else>
              <tr v-for="document in documents" :key="document.id">
                <td v-if="canBatch" class="select-cell">
                  <input
                    type="checkbox"
                    :checked="selectedIds.includes(document.id)"
                    :aria-label="`选择 ${document.doc_no}`"
                    @change="toggleOne(document.id)"
                  />
                </td>
                <td>
                  <RouterLink :to="detailRoute(document)" class="doc-link">
                    {{ document.doc_no || document.id }}
                  </RouterLink>
                </td>
                <td class="mono-cell">{{ formatDate(document.doc_date) }}</td>
                <td>{{ document.partner?.name || '—' }}</td>
                <td class="muted-cell">{{ document.warehouse?.name || '—' }}</td>
                <td>
                  <RouterLink
                    v-if="sourceRoute(document)"
                    :to="sourceRoute(document) ?? tabRoute(selectedDocType)"
                    class="source-link"
                  >
                    {{ document.source_doc_no || document.source_doc_id }}
                  </RouterLink>
                  <span v-else class="muted-cell">—</span>
                </td>
                <td>
                  <span class="status-pill" :class="documentStatusTone(document.status)">
                    {{ documentStatusLabel(document.status) }}
                  </span>
                </td>
                <td v-if="showsFulfillment">
                  <span
                    v-if="document.fulfillment_status && document.fulfillment_status !== 'NONE'"
                    class="status-pill"
                    :class="fulfillmentStatusTone(document.fulfillment_status)"
                  >
                    {{ fulfillmentStatusLabel(document.fulfillment_status) }}
                  </span>
                  <span
                    v-else
                    class="muted-cell"
                    title="该订单还没有已审核且关联源单的销售出库"
                  >
                    {{ fulfillmentStatusLabel(document.fulfillment_status) }}
                  </span>
                </td>
                <td class="align-right mono-cell">{{ formatQuantity(document.total_qty) }}</td>
                <td class="align-right">
                  <MoneyText
                    :value="document.total_amount"
                    :resource="amountResource"
                    field="total_amount"
                  />
                </td>
                <td class="align-right">
                  <span
                    v-if="selectedDocType === 'SALES_ORDER'"
                    class="muted-cell"
                    title="销售订单不产生应收应付，实际未结金额在销售出库后形成"
                  >
                    —
                  </span>
                  <MoneyText
                    v-else
                    :value="document.debt_amount"
                    :resource="amountResource"
                    field="debt_amount"
                  />
                </td>
                <td class="muted-cell">{{ document.created_by_name || '—' }}</td>
                <td class="muted-cell">{{ document.approved_by_name || '—' }}</td>
                <td class="muted-cell">{{ document.salesperson?.name || '—' }}</td>
                <td class="muted-cell">{{ document.handler?.name || '—' }}</td>
                <td class="muted-cell">
                  {{ document.updated_at ? formatDateTime(document.updated_at) : '—' }}
                </td>
                <td>
                  <div class="row-actions">
                    <RouterLink :to="detailRoute(document)" class="row-link">查看</RouterLink>
                    <RouterLink
                      v-if="canEdit && document.status === 'DRAFT'"
                      :to="detailRoute(document)"
                      class="row-link row-link--accent"
                    >
                      编辑
                    </RouterLink>
                    <RouterLink
                      v-if="
                        canCreateDelivery &&
                        document.doc_type === 'SALES_ORDER' &&
                        document.status === 'APPROVED' &&
                        document.fulfillment_status !== 'COMPLETE'
                      "
                      :to="createDeliveryRoute(document)"
                      class="row-link row-link--accent"
                    >
                      生成出库
                    </RouterLink>
                  </div>
                </td>
              </tr>
            </template>
            <tr v-if="!loading && documents.length === 0">
              <td :colspan="columnCount" class="table-empty">
                <div class="empty-copy">
                  <span class="empty-copy__mark">∅</span>
                  <strong>{{ hasFilters ? '没有符合条件的单据' : `还没有${selectedTypeName}单据` }}</strong>
                  <p>
                    {{
                      hasFilters
                        ? '调整筛选条件，或清除筛选查看全部。'
                        : canCreate
                          ? `点击右上角“新建${selectedTypeName}”开始第一张单据。`
                          : '当前账号没有创建该单据的权限。'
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

    <BatchPrintDrawer
      :open="batchOpen"
      :doc-type="selectedDocType"
      :doc-ids="selectedIds"
      :label="selectedTypeName"
      @close="closeBatch"
    />
  </section>
</template>

<style scoped>
.documents-table {
  min-width: 1240px;
}

.data-head__actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.select-cell {
  width: 34px;
  text-align: center;
}

.select-cell input {
  width: 15px;
  height: 15px;
  accent-color: var(--forge-orange);
}
.create-hint {
  color: var(--ink-faint);
  font-size: 0.72rem;
}

.type-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-bottom: 16px;
  padding: 6px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
}

.type-tab {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 12px;
  border-radius: 6px;
  color: var(--ink-muted);
  font-size: 0.76rem;
  font-weight: 600;
  transition:
    background var(--duration-fast),
    color var(--duration-fast);
}

.type-tab:hover {
  background: var(--surface-muted);
  color: var(--ink-strong);
}

.type-tab.is-active {
  background: var(--steel-deep);
  color: var(--ink-inverse);
}

.type-tab__group {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.52rem;
  letter-spacing: 0.1em;
}

.type-tab.is-active .type-tab__group {
  color: var(--forge-orange-soft);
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

code {
  padding: 1px 5px;
  border-radius: 3px;
  background: rgba(179, 50, 50, 0.08);
  font-family: var(--font-mono);
  font-size: 0.68rem;
}

@media (max-width: 720px) {
  .type-tab__group {
    display: none;
  }
}
</style>
