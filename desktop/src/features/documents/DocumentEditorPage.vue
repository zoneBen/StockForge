<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import DocumentLinesEditor from './DocumentLinesEditor.vue';
import DocumentEditorSidebar from './DocumentEditorSidebar.vue';
import DocumentLineage from './DocumentLineage.vue';
import DocumentRelations from './DocumentRelations.vue';
import DocumentMediaPanel from './DocumentMediaPanel.vue';
import CourierManager from '@/features/couriers/CourierManager.vue';
import PrintPreviewDrawer from '@/features/printing/PrintPreviewDrawer.vue';
import LabelPrintDrawer from '@/features/printing/LabelPrintDrawer.vue';
import type { LabelLineOption } from '@/features/printing/LabelPrintDrawer.vue';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { logisticsExpandedByDefault } from '@/stores/uiPreferences';
import { useDocumentEditor } from './useDocumentEditor';
import {
  PAYMENT_METHOD_OPTIONS,
  documentStatusLabel,
  documentStatusTone,
  documentTypeLabel,
  fulfillmentStatusLabel,
  fulfillmentStatusTone,
  partnerKindLabel,
} from './documentModel';
import { formatDate } from '@/utils/date';
import { decimalSum } from '@/utils/decimal';
import { listStock } from '@/api/client';
import { listCouriers } from '@/api/couriers';
import type { DocumentTransition } from '@/api/client';
import type { Courier, Partner, UserOption, Warehouse } from '@/api/types';

const editor = useDocumentEditor();
const {
  docType,
  behavior,
  form,
  metadata,
  products,
  warehouses,
  userOptions,
  accountOptions,
  canViewAccounts,
  sourceDocument,
  sourceLoading,
  sourceError,
  loading,
  loadError,
  optionsError,
  saving,
  busyAction,
  formError,
  validationErrors,
  fieldErrors,
  warnings,
  notice,
  noticeTone,
  conflict,
  priceMasked,
  editable,
  canCreate,
  canEdit,
  canApprove,
  canVoid,
  partnerOptions,
  warehouseOptions,
  sourceOptions,
  title,
  subtitle,
  sourceLabel,
  load,
  setLines,
  applySourceDocument,
  clearSource,
  loadSourceCandidates,
  saveDraft,
  runTransition,
  reload,
  dismissNotice,
  dismissConflict,
  dismissWarnings,
  metaLabel,
} = editor;

const pendingAction = ref<DocumentTransition | null>(null);
const printOpen = ref(false);
const printTemplateCode = ref('');
const capabilities = useCapabilitiesStore();
const labelOpen = ref(false);
const logisticsOpen = ref(logisticsExpandedByDefault.value);
const couriers = ref<Courier[]>([]);
const couriersError = ref('');
const courierManagerOpen = ref(false);

const isSalesDelivery = computed(() => form.value.doc_type === 'SALES_DELIVERY');

/* Stock sufficiency shown per line for warehouse-outbound documents. */
const stockApplicable = computed(() => {
  const effect = behavior.value?.effect;
  return Boolean(form.value.warehouse_id) && (effect === 'OUT' || effect === 'BOTH');
});
const stockMap = ref<Record<string, string>>({});
let stockRequestSeq = 0;

watch(
  () => [
    form.value.warehouse_id,
    form.value.doc_type,
    form.value.lines
      .map((line) => `${line.product_id}|${line.sku_id}`)
      .join(','),
  ] as const,
  () => {
    void loadStock();
  },
  { immediate: true },
);

/** Maximum products queried per refresh; larger documents show gaps. */
const STOCK_PRODUCT_LIMIT = 100;

async function loadStock(): Promise<void> {
  const seq = ++stockRequestSeq;
  if (!stockApplicable.value) {
    stockMap.value = {};
    return;
  }
  const productIds = Array.from(
    new Set(form.value.lines.map((line) => line.product_id).filter(Boolean)),
  ).slice(0, STOCK_PRODUCT_LIMIT);
  if (productIds.length === 0) {
    stockMap.value = {};
    return;
  }
  try {
    // Page size is capped server-side at 200, so query one product at a time
    // rather than risk missing SKUs in a busy warehouse.
    const results = await Promise.all(
      productIds.map((productId) =>
        listStock({
          warehouseId: form.value.warehouse_id,
          productId,
          page: 1,
          pageSize: 200,
        }),
      ),
    );
    if (seq !== stockRequestSeq) {
      return;
    }
    const next: Record<string, string> = {};
    for (const result of results) {
      for (const row of result.items) {
        const key = `${row.product_id}|${row.sku_id || '0'}`;
        next[key] = decimalSum([next[key] ?? '0', row.quantity], 6);
      }
    }
    stockMap.value = next;
  } catch {
    // Missing inventory.stock.view hides the indicator rather than blocking
    // the document; approval still validates stock server-side.
    if (seq === stockRequestSeq) {
      stockMap.value = {};
    }
  }
}

/** Evidence media stays editable after approval, unlike the document body. */
const mediaEditable = computed(
  () =>
    Boolean(form.value.id) &&
    form.value.status !== 'VOID' &&
    (capabilities.can('sales.sales_delivery.edit') ||
      capabilities.can('sales.sales_delivery.approve')),
);
const RELATION_DOC_TYPES = new Set([
  'SALES_ORDER',
  'SALES_DELIVERY',
  'SALES_RETURN',
  'PURCHASE_RECEIPT',
  'PURCHASE_RETURN',
  'RETAIL_SALE',
  'RETAIL_RETURN',
]);
const showRelations = computed(
  () => Boolean(form.value.id) && RELATION_DOC_TYPES.has(form.value.doc_type),
);
const logisticsSummary = computed(() => {
  const parts = [form.value.logistics_company, form.value.logistics_no]
    .map((value) => value.trim())
    .filter(Boolean);
  return parts.length ? parts.join(' · ') : '可选填';
});
const labelScene = computed<
  'SALES_ORDER' | 'SALES_DELIVERY' | 'PURCHASE_RECEIPT' | null
>(() => {
  if (form.value.doc_type === 'SALES_ORDER') {
    return 'SALES_ORDER';
  }
  if (form.value.doc_type === 'SALES_DELIVERY') {
    return 'SALES_DELIVERY';
  }
  if (form.value.doc_type === 'PURCHASE_RECEIPT') {
    return 'PURCHASE_RECEIPT';
  }
  return null;
});
const showLabelPrint = computed(
  () =>
    Boolean(form.value.id && labelScene.value) &&
    capabilities.can('printing.print.execute'),
);
const labelLines = computed<LabelLineOption[]>(() =>
  form.value.lines.map((line) => ({
    product_id: line.product_id,
    product_code: line.product_code,
    product_name: line.product_name,
    spec: line.spec,
    unit_name: line.unit_name,
    quantity: line.quantity,
  })),
);
const courierSelectOptions = computed(() => {
  const options = [...couriers.value];
  const current = form.value.logistics_company.trim();
  if (current && !options.some((courier) => courier.name === current)) {
    options.unshift({
      id: current,
      code: '',
      name: current,
      phone: '',
      enabled: true,
    });
  }
  return options;
});

const status = computed(() => form.value.status);
const isCreate = computed(() => !form.value.id);
const canSave = computed(() => {
  if (!editable.value) {
    return false;
  }
  return isCreate.value ? canCreate.value : canEdit.value;
});
const showSubmit = computed(
  () => status.value === 'DRAFT' && Boolean(form.value.id) && canEdit.value,
);
const showApprove = computed(
  () => status.value === 'SUBMITTED' && canApprove.value,
);
const showUnapprove = computed(
  () => status.value === 'APPROVED' && form.value.can_unapprove,
);
const showVoid = computed(
  () =>
    Boolean(form.value.id) &&
    ['DRAFT', 'SUBMITTED', 'APPROVED'].includes(status.value) &&
    canVoid.value,
);
const showPrint = computed(() => {
  const current = behavior.value;
  return (
    Boolean(form.value.id && current) &&
    capabilities.can('printing.print.execute') &&
    capabilities.can(`${current?.resource}.view`)
  );
});
const busy = computed(() => saving.value || busyAction.value !== null);
const actionInFlight = computed(() => busyAction.value !== null);
const inventoryEffect = computed(
  () => metadata.value?.inventory_effect ?? behavior.value?.effect ?? 'NONE',
);
const partnerLabel = computed(() =>
  metaLabel('partner_id', partnerKindLabel(behavior.value?.partnerKind ?? null)),
);
const warehouseLabel = computed(() =>
  metaLabel('warehouse_id', behavior.value?.nextWarehouse ? '调出仓库' : '仓库'),
);
const sourceLocked = computed(() => Boolean(form.value.source_doc_id));

const partnerSelectOptions = computed<Partner[]>(() => {
  const options = [...partnerOptions.value];
  if (form.value.partner_id && !options.some((item) => item.id === form.value.partner_id)) {
    options.push({
      id: form.value.partner_id,
      code: '',
      name: `当前${partnerKindLabel(behavior.value?.partnerKind ?? null)}`,
      partner_type: behavior.value?.partnerKind ?? 'CUSTOMER',
      enabled: true,
      contact: null,
      phone: null,
      address: null,
      tax_no: null,
      bank_name: null,
      bank_account: null,
      credit_limit: '0',
      payment_days: 0,
    });
  }
  return options;
});

const warehouseSelectOptions = computed<Warehouse[]>(() => {
  const options = [...warehouseOptions.value];
  if (
    form.value.warehouse_id &&
    !options.some((item) => item.id === form.value.warehouse_id)
  ) {
    options.push({
      id: form.value.warehouse_id,
      code: '',
      name: '当前仓库',
      address: null,
      is_default: false,
      enabled: true,
    });
  }
  return options;
});

function ensureCurrentUser(
  options: readonly UserOption[],
  id: string,
  name: string,
): UserOption[] {
  const mapped = options.map((user) => ({
    id: user.id,
    display_name: user.display_name,
  }));
  if (id && !mapped.some((user) => user.id === id)) {
    mapped.unshift({ id, display_name: name || '当前用户' });
  }
  return mapped;
}

const salespersonSelectOptions = computed(() =>
  ensureCurrentUser(
    userOptions.value,
    form.value.salesperson_id,
    form.value.salesperson_name,
  ),
);

const handlerSelectOptions = computed(() =>
  ensureCurrentUser(
    userOptions.value,
    form.value.handler_id,
    form.value.handler_name,
  ),
);

const accountSelectOptions = computed(() => {
  const options = accountOptions.value.map((account) => ({
    id: account.id,
    label: `${account.name} · ${account.account_type}`,
  }));
  if (
    form.value.account_id &&
    !options.some((option) => option.id === form.value.account_id)
  ) {
    options.unshift({
      id: form.value.account_id,
      label: form.value.account_name || '当前收款账户',
    });
  }
  return options;
});

const sourceSelectOptions = computed(() => {
  const options = sourceOptions.value.map((candidate) => ({
    id: candidate.id,
    label: `${candidate.doc_no} · ${candidate.partner?.name ?? '—'} · ${documentStatusLabel(
      candidate.status,
    )} · ${formatDate(candidate.doc_date)}`,
  }));
  if (
    form.value.source_doc_id &&
    !options.some((option) => option.id === form.value.source_doc_id)
  ) {
    options.unshift({
      id: form.value.source_doc_id,
      label: form.value.source_doc_no || '当前源单',
    });
  }
  return options;
});

const listRoute = computed(() => ({
  name: 'documents',
  query: { doc_type: form.value.doc_type },
}));

const confirmMessage = computed(() => {
  const effect = inventoryEffect.value;
  const postsStock = effect !== 'NONE';
  switch (pendingAction.value) {
    case 'approve':
      return postsStock
        ? '审核后将写入库存台账，并使单据进入已审核状态。确认审核？'
        : '审核后单据进入已审核状态，库存不发生变化。确认审核？';
    case 'unapprove':
      return postsStock
        ? '反审核将冲销已写入的库存台账，并把单据退回草稿。确认反审核？'
        : '反审核将把单据退回草稿。确认反审核？';
    case 'void':
      return postsStock
        ? '作废后不可恢复；如果单据已审核，库存会被冲销。确认作废？'
        : '作废后不可恢复。确认作废？';
    default:
      return '';
  }
});

onMounted(() => {
  void load();
  void loadCourierOptions();
});

async function loadCourierOptions(): Promise<void> {
  couriersError.value = '';
  try {
    couriers.value = await listCouriers(true);
  } catch (error) {
    couriersError.value =
      error instanceof Error ? error.message : '快递公司列表加载失败';
  }
}

function handlePartnerChange(event: Event): void {
  const partnerId = (event.target as HTMLSelectElement).value;
  form.value.partner_id = partnerId;
  if (!isSalesDelivery.value) {
    return;
  }
  const partner = partnerOptions.value.find((item) => item.id === partnerId);
  if (!partner) {
    return;
  }
  if (!form.value.recipient_name.trim()) {
    form.value.recipient_name = (partner.contact || partner.name || '').trim();
  }
  if (!form.value.recipient_phone.trim()) {
    form.value.recipient_phone = (partner.phone ?? '').trim();
  }
  if (!form.value.recipient_company.trim()) {
    form.value.recipient_company = partner.name ?? '';
  }
  if (!form.value.recipient_address.trim()) {
    form.value.recipient_address = (partner.address ?? '').trim();
  }
}

async function handleCourierManagerClosed(): Promise<void> {
  courierManagerOpen.value = false;
  await loadCourierOptions();
}

async function handleSave(): Promise<void> {
  if (!canSave.value) {
    return;
  }
  await saveDraft();
}

function openPrint(templateCode?: string): void {
  printTemplateCode.value = templateCode ?? '';
  printOpen.value = true;
}

function handleSourceChange(event: Event): void {
  const value = (event.target as HTMLSelectElement).value;
  void applySourceDocument(value);
}

function requestAction(action: DocumentTransition): void {
  if (action === 'approve' || action === 'unapprove' || action === 'void') {
    pendingAction.value = action;
    return;
  }
  void runTransition(action);
}

async function confirmAction(): Promise<void> {
  const action = pendingAction.value;
  if (!action) {
    return;
  }
  pendingAction.value = null;
  await runTransition(action);
}

function cancelAction(): void {
  pendingAction.value = null;
}

function fieldError(field: string): string | undefined {
  return fieldErrors.value.find((item) => item.field === field)?.message;
}
</script>

<template>
  <section class="editor-page">
    <PageHeader
      :eyebrow="`${docType} / DOCUMENT`"
      :title="title"
      :description="subtitle"
    >
      <template #actions>
        <div class="header-actions">
          <span class="status-pill" :class="documentStatusTone(status)">
            {{ documentStatusLabel(status) }}
          </span>
          <span
            v-if="form.fulfillment_status && form.fulfillment_status !== 'NONE'"
            class="status-pill"
            :class="fulfillmentStatusTone(form.fulfillment_status)"
          >
            {{ fulfillmentStatusLabel(form.fulfillment_status) }}
          </span>
          <RouterLink :to="listRoute" class="back-link">← 返回列表</RouterLink>
        </div>
      </template>
    </PageHeader>

    <div v-if="loading" class="state-block">
      <div class="spinner" />
      <strong>正在加载单据</strong>
      <p>读取表头、明细、往来单位、仓库与商品选项。</p>
    </div>

    <div v-else-if="loadError" class="state-block state-block--error">
      <strong>单据加载失败</strong>
      <p>{{ loadError }}</p>
      <div class="state-actions">
        <button type="button" class="ghost-button" @click="load">重新加载</button>
        <RouterLink to="/documents" class="text-link">返回列表</RouterLink>
      </div>
    </div>

    <template v-else>
      <div v-if="optionsError" class="inline-warning">
        <span>部分选项未加载：{{ optionsError }}</span>
        <button type="button" @click="load">重试</button>
      </div>

      <div v-if="formError" class="notice-banner notice-banner--error" role="alert">
        <div>
          <strong>{{ formError }}</strong>
          <ul v-if="validationErrors.length">
            <li v-for="item in validationErrors" :key="item">{{ item }}</li>
          </ul>
          <ul v-else-if="fieldErrors.length">
            <li v-for="item in fieldErrors" :key="`${item.field}-${item.message}`">
              {{ item.field }}：{{ item.message }}
            </li>
          </ul>
        </div>
      </div>

      <div v-if="conflict" class="notice-banner notice-banner--error" role="alert">
        <div>
          <strong>版本冲突 / 状态已变化</strong>
          <span>
            服务端上的单据已被其他操作修改。可以重新加载服务端最新版本，或保留当前本地修改并稍后另存。
          </span>
        </div>
        <div class="conflict-actions">
          <button type="button" @click="reload">重新加载</button>
          <button type="button" @click="dismissConflict">保留本地修改</button>
        </div>
      </div>

      <div v-if="warnings.length" class="notice-banner notice-banner--warning" role="status">
        <div>
          <strong>服务端提示</strong>
          <ul>
            <li v-for="item in warnings" :key="item">{{ item }}</li>
          </ul>
        </div>
        <button type="button" @click="dismissWarnings">关闭</button>
      </div>

      <div
        v-if="notice"
        class="notice-banner"
        :class="{
          'notice-banner--success': noticeTone === 'success',
          'notice-banner--error': noticeTone === 'error',
        }"
        role="status"
      >
        <span>{{ notice }}</span>
        <button type="button" @click="dismissNotice">关闭</button>
      </div>

      <div class="split-layout">
        <div class="editor-main">
          <section class="panel document-sheet">
            <div class="sheet-head">
              <div>
                <p class="eyebrow">HEADER / 表头</p>
                <h2>{{ metadata?.name ?? documentTypeLabel(form.doc_type) }}</h2>
              </div>
              <div class="sheet-meta">
                <span class="tag">{{ form.doc_type }}</span>
                <span class="tag">{{ isCreate ? 'NEW' : `v${form.version}` }}</span>
                <span class="mono">{{ form.doc_no || '未编号草稿' }}</span>
              </div>
            </div>

            <div class="form-grid">
              <label class="form-field">
                <span>{{ metaLabel('doc_date', '单据日期') }} <em>*</em></span>
                <input v-model="form.doc_date" type="date" :disabled="!editable" />
                <span v-if="fieldError('doc_date')" class="form-error">
                  {{ fieldError('doc_date') }}
                </span>
              </label>

              <label v-if="behavior?.partnerKind" class="form-field">
                <span>{{ partnerLabel }} <em>*</em></span>
                <select
                  v-model="form.partner_id"
                  :disabled="!editable"
                  @change="handlePartnerChange"
                >
                  <option value="">请选择{{ partnerLabel }}</option>
                  <option
                    v-for="partner in partnerSelectOptions"
                    :key="partner.id"
                    :value="partner.id"
                  >
                    {{ partner.code ? `${partner.code} · ` : '' }}{{ partner.name }}{{
                      partner.enabled ? '' : '（停用）'
                    }}
                  </option>
                </select>
                <span v-if="fieldError('partner_id')" class="form-error">
                  {{ fieldError('partner_id') }}
                </span>
              </label>

              <label v-if="behavior?.sourceType" class="form-field form-field--full">
                <span>
                  {{ metaLabel('source_doc_id', sourceLabel) }}
                  <em>*</em>
                  <span v-if="sourceLoading" class="inline-spinner" />
                </span>
                <div class="source-control">
                  <select
                    :value="form.source_doc_id"
                    :disabled="!editable || sourceLoading"
                    @change="handleSourceChange"
                  >
                    <option value="">请选择{{ sourceLabel }}</option>
                    <option
                      v-for="option in sourceSelectOptions"
                      :key="option.id"
                      :value="option.id"
                    >
                      {{ option.label }}
                    </option>
                  </select>
                  <button
                    v-if="editable && form.source_doc_id"
                    type="button"
                    class="ghost-button small-button"
                    @click="clearSource"
                  >
                    清除源单
                  </button>
                  <button
                    v-if="editable"
                    type="button"
                    class="ghost-button small-button"
                    :disabled="sourceLoading"
                    @click="loadSourceCandidates"
                  >
                    刷新候选
                  </button>
                </div>
                <span v-if="sourceError" class="form-error">{{ sourceError }}</span>
                <span class="form-hint">
                  仅列出已审核的{{ sourceLabel }}；选择后自动带出剩余数量与源单行。
                  <template v-if="form.doc_type === 'SALES_DELIVERY'">
                    审核后按源单行累计回写销售订单履约状态；未关联源单的出库不会更新订单。
                  </template>
                </span>
              </label>

              <label class="form-field">
                <span>{{ warehouseLabel }} <em>*</em></span>
                <select v-model="form.warehouse_id" :disabled="!editable">
                  <option value="">请选择{{ warehouseLabel }}</option>
                  <option
                    v-for="warehouse in warehouseSelectOptions"
                    :key="warehouse.id"
                    :value="warehouse.id"
                  >
                    {{ warehouse.code ? `${warehouse.code} · ` : '' }}{{ warehouse.name }}
                  </option>
                </select>
                <span v-if="fieldError('warehouse_id')" class="form-error">
                  {{ fieldError('warehouse_id') }}
                </span>
              </label>

              <div class="form-field">
                <span>销售人员</span>
                <select
                  v-if="editable"
                  v-model="form.salesperson_id"
                >
                  <option value="">留空默认当前用户</option>
                  <option
                    v-for="user in salespersonSelectOptions"
                    :key="user.id"
                    :value="user.id"
                  >
                    {{ user.display_name }}
                  </option>
                </select>
                <p v-else class="readonly-value">
                  {{ form.salesperson_name || '—' }}
                </p>
              </div>

              <div class="form-field">
                <span>出库人员</span>
                <select
                  v-if="editable"
                  v-model="form.handler_id"
                >
                  <option value="">未指定</option>
                  <option
                    v-for="user in handlerSelectOptions"
                    :key="user.id"
                    :value="user.id"
                  >
                    {{ user.display_name }}
                  </option>
                </select>
                <p v-else class="readonly-value">
                  {{ form.handler_name || '—' }}
                </p>
              </div>

              <label v-if="behavior?.retail" class="form-field">
                <span>{{ metaLabel('payment_method', '收款方式') }}</span>
                <select v-model="form.payment_method" :disabled="!editable">
                  <option value="">
                    {{ behavior.code === 'RETAIL_RETURN' ? '随源零售单' : '现金（默认）' }}
                  </option>
                  <option
                    v-for="option in PAYMENT_METHOD_OPTIONS"
                    :key="option.value"
                    :value="option.value"
                  >
                    {{ option.label }}
                  </option>
                </select>
                <span class="form-hint">
                  {{
                    behavior.code === 'RETAIL_RETURN'
                      ? '留空时继承源零售单的收款方式。'
                      : '零售出库审核后视为已收款，应收为零。'
                  }}
                </span>
              </label>

              <div v-if="behavior?.retail && canViewAccounts" class="form-field">
                <span>{{ metaLabel('account_id', '收款账户') }}</span>
                <select v-if="editable" v-model="form.account_id">
                  <option value="">留空自动匹配收款方式</option>
                  <option
                    v-for="account in accountSelectOptions"
                    :key="account.id"
                    :value="account.id"
                  >
                    {{ account.label }}
                  </option>
                </select>
                <p v-else class="readonly-value">
                  {{ form.account_name || '自动匹配' }}
                </p>
                <span class="form-hint">
                  {{
                    behavior.code === 'RETAIL_RETURN'
                      ? '留空时继承源零售单账户或按收款方式自动匹配。'
                      : '留空时服务端按收款方式自动匹配收款账户。'
                  }}
                </span>
              </div>

              <label class="form-field form-field--full">
                <span>{{ metaLabel('remark', '备注') }}</span>
                <textarea
                  v-model="form.remark"
                  :disabled="!editable"
                  rows="2"
                  maxlength="1000"
                />
              </label>
            </div>
          </section>

          <section v-if="isSalesDelivery" class="panel logistics-panel">
            <button
              type="button"
              class="logistics-toggle"
              :aria-expanded="logisticsOpen"
              @click="logisticsOpen = !logisticsOpen"
            >
              <div>
                <p class="eyebrow">LOGISTICS / 物流</p>
                <h2>物流与收件信息</h2>
              </div>
              <div class="logistics-toggle__meta">
                <span class="tag">{{ logisticsSummary }}</span>
                <span class="logistics-toggle__action">
                  {{ logisticsOpen ? '收起' : '展开' }}
                </span>
              </div>
            </button>

            <div v-show="logisticsOpen" class="logistics-body">
            <div class="form-grid">
              <div class="form-field">
                <span>物流 / 快递公司</span>
                <div class="source-control">
                  <select v-model="form.logistics_company" :disabled="!editable">
                    <option value="">未选择</option>
                    <option
                      v-for="courier in courierSelectOptions"
                      :key="courier.id"
                      :value="courier.name"
                    >
                      {{ courier.name }}{{ courier.phone ? ` · ${courier.phone}` : '' }}
                    </option>
                  </select>
                  <button
                    v-if="editable"
                    type="button"
                    class="ghost-button small-button"
                    @click="courierManagerOpen = true"
                  >
                    维护快递
                  </button>
                </div>
                <span v-if="couriersError" class="form-error">{{ couriersError }}</span>
              </div>

              <label class="form-field">
                <span>快递单号</span>
                <input
                  v-model="form.logistics_no"
                  :disabled="!editable"
                  maxlength="64"
                  placeholder="物流 / 快递单号"
                />
              </label>

              <label class="form-field">
                <span>收件人</span>
                <input
                  v-model="form.recipient_name"
                  :disabled="!editable"
                  maxlength="64"
                  placeholder="默认带出客户联系人"
                />
              </label>

              <label class="form-field">
                <span>收件电话</span>
                <input
                  v-model="form.recipient_phone"
                  :disabled="!editable"
                  maxlength="32"
                  placeholder="默认带出客户电话"
                />
              </label>

              <label class="form-field">
                <span>收件公司</span>
                <input
                  v-model="form.recipient_company"
                  :disabled="!editable"
                  maxlength="128"
                  placeholder="默认带出客户名称"
                />
              </label>

              <label class="form-field">
                <span>快递费用</span>
                <input
                  v-model="form.shipping_fee"
                  :disabled="!editable"
                  inputmode="decimal"
                  placeholder="0.00"
                />
              </label>

              <label class="form-field form-field--full">
                <span>收件地址</span>
                <input
                  v-model="form.recipient_address"
                  :disabled="!editable"
                  maxlength="255"
                  placeholder="默认带出客户地址"
                />
              </label>
            </div>
            <span class="form-hint">
              选择客户后自动带出联系人、电话与地址；所有字段均为可选，可手工覆盖。
            </span>
            </div>
          </section>

          <section class="panel lines-panel">
            <div class="lines-head">
              <div>
                <p class="eyebrow">LINES / 明细</p>
                <h2>明细行 <span class="mono">{{ form.lines.length }}</span></h2>
              </div>
              <div class="lines-head__badges">
                <span v-if="priceMasked" class="policy-badge">单价 / 金额已屏蔽</span>
                <span v-if="behavior?.counted" class="policy-badge">
                  {{ behavior.effect === 'NONE' ? '仅记录实盘' : '按差异调整' }}
                </span>
                <span v-if="behavior?.nextWarehouse" class="policy-badge">逐行调入仓库</span>
                <button
                  v-if="showLabelPrint"
                  type="button"
                  class="ghost-button small-button"
                  @click="labelOpen = true"
                >
                  打印标签
                </button>
              </div>
            </div>

            <DocumentLinesEditor
              :lines="form.lines"
              :products="products"
              :warehouses="warehouses"
              :disabled="!editable"
              :price-masked="priceMasked"
              :doc-type="form.doc_type"
              :source-locked="sourceLocked"
              :partner-id="form.partner_id || undefined"
              :stock-applicable="stockApplicable"
              :stock-map="stockMap"
              @update:lines="setLines"
            />
          </section>

          <DocumentRelations v-if="showRelations && form.id" :doc-id="form.id" />

          <DocumentLineage
            v-if="form.id && inventoryEffect !== 'NONE'"
            :doc-type="form.doc_type"
            :doc-id="form.id"
            :effect="inventoryEffect"
          />

          <DocumentMediaPanel
            v-if="isSalesDelivery && form.id"
            :document-id="form.id"
            :editable="mediaEditable"
          />
        </div>

        <DocumentEditorSidebar
          :form="form"
          :behavior="behavior"
          :metadata="metadata"
          :source-document="sourceDocument"
          :inventory-effect="inventoryEffect"
          :can-save="canSave"
          :editable="editable"
          :show-submit="showSubmit"
          :show-approve="showApprove"
          :show-unapprove="showUnapprove"
          :show-void="showVoid"
          :busy="busy"
          :saving="saving"
          :busy-action="busyAction"
          :can-print="showPrint"
          @save="handleSave"
          @action="requestAction"
          @print="openPrint"
        />
      </div>
    </template>

    <PrintPreviewDrawer
      v-if="showPrint"
      :open="printOpen"
      :doc-type="form.doc_type"
      :doc-id="form.id ?? ''"
      :doc-no="form.doc_no"
      :template-doc-type="metadata?.print?.template_doc_type || ''"
      :initial-template-code="printTemplateCode"
      @close="printOpen = false"
    />

    <LabelPrintDrawer
      v-if="labelOpen && labelScene"
      :open="labelOpen"
      :scene="labelScene"
      :document-id="form.id ?? ''"
      :lines="labelLines"
      @close="labelOpen = false"
    />

    <CourierManager
      v-if="courierManagerOpen"
      @close="handleCourierManagerClosed"
    />

    <div v-if="pendingAction" class="confirm-scrim" role="presentation">
      <div class="confirm-dialog" role="alertdialog" aria-modal="true">
        <p class="eyebrow">CONFIRM</p>
        <h3>{{ confirmMessage }}</h3>
        <div class="confirm-actions">
          <button type="button" class="ghost-button" :disabled="actionInFlight" @click="cancelAction">
            取消
          </button>
          <button
            type="button"
            :class="pendingAction === 'void' ? 'danger-button' : 'primary-button'"
            :disabled="actionInFlight"
            @click="confirmAction"
          >
            确认
          </button>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.editor-page {
  width: 100%;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.back-link {
  color: var(--ink-muted);
  font-size: 0.76rem;
  font-weight: 620;
}

.back-link:hover {
  color: var(--ink-strong);
}

.state-actions {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 14px;
}

.editor-main {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 16px;
}

.document-sheet,
.logistics-panel {
  padding: clamp(20px, 2.4vw, 28px);
}

.logistics-toggle {
  display: flex;
  width: 100%;
  align-items: flex-start;
  justify-content: space-between;
  gap: 18px;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  text-align: left;
  cursor: pointer;
}

.logistics-toggle h2 {
  margin: 5px 0 0;
  color: var(--ink-strong);
  font-size: 1.12rem;
  font-weight: 680;
}

.logistics-toggle__meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 10px;
}

.logistics-toggle__action {
  color: var(--ink-muted);
  font-size: 0.76rem;
  font-weight: 620;
}

.logistics-body {
  margin-top: 18px;
  padding-top: 18px;
  border-top: 1px solid var(--line);
}

.logistics-panel .form-grid {
  gap: 16px 18px;
}

.logistics-panel .form-field > input,
.logistics-panel .form-field > select,
.logistics-panel .form-field .source-control > select {
  width: 100%;
  min-width: 0;
}

.logistics-panel .form-hint {
  display: block;
  margin-top: 12px;
}

.sheet-head,
.lines-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 18px;
  margin-bottom: 20px;
}

.sheet-head h2,
.lines-head h2 {
  margin: 5px 0 0;
  color: var(--ink-strong);
  font-size: 1.12rem;
  font-weight: 680;
}

.lines-head h2 span {
  color: var(--ink-faint);
  font-size: 0.8rem;
  font-weight: 500;
}

.sheet-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  justify-content: flex-end;
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.lines-panel {
  overflow: hidden;
}

.lines-head {
  margin: 0;
  padding: 18px 20px 14px;
}

.lines-head__badges {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  justify-content: flex-end;
}

.source-control {
  display: flex;
  align-items: center;
  gap: 8px;
}

.notice-banner--warning {
  border-left-color: var(--forge-orange);
  background: var(--forge-orange-wash);
}

.source-control select {
  flex: 1;
  min-width: 0;
}

.form-hint {
  color: var(--ink-faint);
  font-size: 0.62rem;
  line-height: 1.4;
}

.readonly-value {
  margin: 0;
  padding: 8px 0;
  color: var(--ink-strong);
  font-size: 0.82rem;
  font-weight: 600;
}

.inline-spinner {
  display: inline-block;
  width: 10px;
  height: 10px;
  margin-left: 6px;
  border: 1.5px solid var(--line-strong);
  border-top-color: var(--forge-orange);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

.conflict-actions {
  display: flex;
  gap: 12px;
  white-space: nowrap;
}

.confirm-scrim {
  position: fixed;
  inset: 0;
  z-index: 80;
  display: grid;
  background: rgba(20, 26, 31, 0.42);
  backdrop-filter: blur(2px);
  place-items: center;
}

.confirm-dialog {
  width: min(440px, calc(100vw - 40px));
  padding: 24px;
  border-radius: var(--radius-lg);
  background: var(--surface);
  box-shadow: var(--shadow-lg);
}

.confirm-dialog h3 {
  margin: 8px 0 20px;
  color: var(--ink-strong);
  font-size: 0.95rem;
  font-weight: 620;
  line-height: 1.55;
}

.confirm-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}

@media (max-width: 720px) {
  .sheet-head {
    flex-direction: column;
  }

  .sheet-meta {
    justify-content: flex-start;
  }
}
</style>
