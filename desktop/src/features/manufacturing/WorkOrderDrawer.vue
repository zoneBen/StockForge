<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import PrintPreviewDrawer from '@/features/printing/PrintPreviewDrawer.vue';
import { errorMessage, getDocument, listDocuments } from '@/api/client';
import {
  completeWorkOrder,
  createWorkOrder,
  deleteWorkOrder,
  getWorkOrder,
  issueMaterials,
  listBoms,
  reportOperation,
  returnMaterials,
  transitionWorkOrder,
  updateWorkOrder,
  type WorkOrderAction,
} from '@/api/manufacturing';
import { useCapabilitiesStore } from '@/stores/capabilities';
import {
  completionPercent,
  costModeLabel,
  operationStatusLabel,
  operationStatusTone,
  operationTypeLabel,
  operationTypeTone,
  workOrderActions,
  workOrderStatusLabel,
  workOrderStatusTone,
} from './manufacturingModel';
import { formatDate } from '@/utils/date';
import { decimalSubtract, decimalToTrimmed } from '@/utils/decimal';
import type {
  BomSummary,
  DocumentSummary,
  Product,
  Warehouse,
  WorkOrderDetail,
  WorkOrderMaterial,
  WorkOrderOperation,
  ProductionDocRef,
} from '@/api/types';

const props = defineProps<{
  open: boolean;
  workOrderId: string | null;
  products: Product[];
  warehouses: Warehouse[];
}>();

const emit = defineEmits<{
  close: [];
  saved: [];
  changed: [];
}>();

const capabilities = useCapabilitiesStore();
const canCreate = computed(() => capabilities.can('manufacturing.work_order.create'));
const canEdit = computed(() => capabilities.can('manufacturing.work_order.edit'));
const canRelease = computed(() => capabilities.can('manufacturing.work_order.release'));
const canIssue = computed(() => capabilities.can('manufacturing.work_order.issue'));
const canReport = computed(() => capabilities.can('manufacturing.work_order.report'));
const canComplete = computed(() => capabilities.can('manufacturing.work_order.complete'));
const canClose = computed(() => capabilities.can('manufacturing.work_order.close'));
const canViewCost = computed(() => capabilities.can('manufacturing.bom.view_cost'));

const loading = ref(false);
const saving = ref(false);
const error = ref<string | null>(null);
const workOrder = ref<WorkOrderDetail | null>(null);
const editing = ref(false);

const form = reactive({
  productId: '',
  bomId: '',
  warehouseId: '',
  plannedQty: '1',
  plannedStart: '',
  plannedEnd: '',
  laserText: '',
  logoFile: '',
  remark: '',
  sourceDocId: '',
});
const boms = ref<BomSummary[]>([]);
const orders = ref<DocumentSummary[]>([]);

const mode = ref<'view' | 'issue' | 'return' | 'report' | 'complete'>('view');
const printDoc = ref<ProductionDocRef | null>(null);
const printOpen = ref(false);
const actionError = ref<string | null>(null);
const actionBusy = ref(false);
const movementWarehouse = ref('');
const movementLines = ref<{ materialId: string; quantity: string; batchNo: string }[]>([]);
const reportForm = reactive({ operationId: '', goodQty: '', scrapQty: '', remark: '' });
const completeForm = reactive({ quantity: '', warehouseId: '', batchNo: '', remark: '' });

const isCreate = computed(() => !props.workOrderId);
const title = computed(() => {
  if (isCreate.value) {
    return '新建工作单';
  }
  return workOrder.value ? `工作单 · ${workOrder.value.doc_no}` : '工作单';
});
const allowed = computed(() => workOrderActions(workOrder.value?.status ?? 'DRAFT'));
const hasIssueableMaterials = computed(() =>
  (workOrder.value?.materials ?? []).some((material) => Number(material.remaining_qty) > 0),
);
const hasReturnableMaterials = computed(() =>
  (workOrder.value?.materials ?? []).some((material) => Number(material.issued_qty) > 0),
);
const remainingToComplete = computed(() => {
  const current = workOrder.value;
  if (!current) {
    return '';
  }
  return decimalToTrimmed(
    decimalSubtract(current.planned_qty, current.completed_qty) ?? '0',
    6,
  );
});
const productOptions = computed(() =>
  props.products.filter(
    (product) =>
      product.enabled &&
      (product.product_type === 'SEMI' || product.product_type === 'FINISHED'),
  ),
);
const trackBatch = computed(() => {
  const map = new Map<string, boolean>();
  for (const product of props.products) {
    map.set(product.id, product.track_batch);
  }
  return map;
});

watch(
  () => props.open,
  (open) => {
    if (open) {
      void initialise();
    }
  },
  { immediate: true },
);

async function initialise(): Promise<void> {
  error.value = null;
  actionError.value = null;
  mode.value = 'view';
  editing.value = false;
  printOpen.value = false;
  printDoc.value = null;
  workOrder.value = null;
  if (isCreate.value) {
    resetCreateForm();
    await Promise.all([loadOrders(), loadProductsBoms('')]);
    return;
  }
  await load();
}

function resetCreateForm(): void {
  form.productId = '';
  form.bomId = '';
  form.warehouseId = props.warehouses.find((item) => item.is_default)?.id ??
    props.warehouses[0]?.id ?? '';
  form.plannedQty = '1';
  form.plannedStart = '';
  form.plannedEnd = '';
  form.laserText = '';
  form.logoFile = '';
  form.remark = '';
  form.sourceDocId = '';
  boms.value = [];
}

async function load(): Promise<void> {
  if (!props.workOrderId) {
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    const detail = await getWorkOrder(props.workOrderId);
    workOrder.value = detail;
    hydrateForm(detail);
    await loadProductsBoms(detail.product_id);
  } catch (loadError: unknown) {
    error.value = errorMessage(loadError);
  } finally {
    loading.value = false;
  }
}

function hydrateForm(detail: WorkOrderDetail): void {
  form.productId = detail.product_id;
  form.bomId = detail.bom_id ?? '';
  form.warehouseId = detail.materials[0]?.warehouse_id ?? '';
  form.plannedQty = detail.planned_qty;
  form.plannedStart = detail.planned_start ?? '';
  form.plannedEnd = detail.planned_end ?? '';
  form.laserText =
    typeof detail.custom_fields?.laser_text === 'string'
      ? detail.custom_fields.laser_text
      : '';
  form.logoFile =
    typeof detail.custom_fields?.logo_file === 'string'
      ? detail.custom_fields.logo_file
      : '';
  form.remark = detail.remark;
  form.sourceDocId = detail.source_doc_id ?? '';
}

async function loadProductsBoms(productId: string): Promise<void> {
  if (!productId) {
    boms.value = [];
    return;
  }
  try {
    boms.value = await listBoms({ productId });
  } catch {
    boms.value = [];
  }
}

async function loadOrders(): Promise<void> {
  if (!capabilities.can('sales.sales_order.view')) {
    orders.value = [];
    return;
  }
  try {
    const result = await listDocuments({
      docType: 'SALES_ORDER',
      status: 'APPROVED',
      page: 1,
      pageSize: 100,
    });
    orders.value = result.items;
  } catch {
    orders.value = [];
  }
}

async function onProductChange(): Promise<void> {
  form.bomId = '';
  await loadProductsBoms(form.productId);
  const active = boms.value.find((bom) => bom.status === 'ACTIVE');
  if (active) {
    form.bomId = active.id;
  }
}

async function onSourceOrderChange(): Promise<void> {
  if (!form.sourceDocId) {
    return;
  }
  try {
    const doc = await getDocument(form.sourceDocId);
    const line = doc.lines[0];
    if (line) {
      form.productId = line.product_id;
      form.plannedQty = doc.total_qty || line.quantity;
      await loadProductsBoms(form.productId);
    }
    if (doc.warehouse) {
      form.warehouseId = doc.warehouse.id;
    }
  } catch (loadError: unknown) {
    actionError.value = errorMessage(loadError);
  }
}

function onLogoSelected(event: Event): void {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) {
    return;
  }
  if (!file.type.startsWith('image/')) {
    actionError.value = 'logo 必须是图片文件';
    return;
  }
  if (file.size > 1024 * 1024) {
    actionError.value = 'logo 图片不能超过 1 MiB';
    return;
  }
  const reader = new FileReader();
  reader.addEventListener('load', () => {
    form.logoFile = typeof reader.result === 'string' ? reader.result : '';
  });
  reader.addEventListener('error', () => {
    actionError.value = '读取 logo 文件失败';
  });
  reader.readAsDataURL(file);
}

function customFields(): Record<string, unknown> | undefined {
  const fields: Record<string, unknown> = { ...(workOrder.value?.custom_fields ?? {}) };
  if (form.laserText.trim()) {
    fields.laser_text = form.laserText.trim();
  } else {
    delete fields.laser_text;
  }
  if (form.logoFile) {
    fields.logo_file = form.logoFile;
  } else {
    delete fields.logo_file;
  }
  return Object.keys(fields).length > 0 ? fields : undefined;
}

async function saveCreate(): Promise<void> {
  if (saving.value) {
    return;
  }
  error.value = null;
  if (!form.productId) {
    error.value = '请选择成品';
    return;
  }
  if (!form.warehouseId) {
    error.value = '请选择领料仓库';
    return;
  }
  saving.value = true;
  try {
    await createWorkOrder({
      product_id: form.productId,
      bom_id: form.bomId || undefined,
      warehouse_id: form.warehouseId,
      source_doc_id: form.sourceDocId || undefined,
      planned_qty: form.plannedQty || '1',
      planned_start: form.plannedStart || undefined,
      planned_end: form.plannedEnd || undefined,
      custom_fields: customFields(),
      remark: form.remark.trim() || undefined,
    });
    emit('saved');
  } catch (saveError: unknown) {
    error.value = errorMessage(saveError);
  } finally {
    saving.value = false;
  }
}

async function saveEdit(): Promise<void> {
  if (!workOrder.value || saving.value) {
    return;
  }
  saving.value = true;
  error.value = null;
  try {
    const updated = await updateWorkOrder(workOrder.value.id, {
      planned_qty: form.plannedQty,
      planned_start: form.plannedStart || undefined,
      planned_end: form.plannedEnd || undefined,
      custom_fields: customFields(),
      remark: form.remark.trim(),
      version: workOrder.value.version,
    });
    workOrder.value = updated;
    editing.value = false;
    hydrateForm(updated);
    emit('changed');
  } catch (saveError: unknown) {
    error.value = errorMessage(saveError);
  } finally {
    saving.value = false;
  }
}

async function removeDraft(): Promise<void> {
  if (!workOrder.value || !confirm('确认删除该草稿工作单？')) {
    return;
  }
  saving.value = true;
  try {
    await deleteWorkOrder(workOrder.value.id);
    emit('saved');
  } catch (removeError: unknown) {
    error.value = errorMessage(removeError);
  } finally {
    saving.value = false;
  }
}

async function runAction(action: WorkOrderAction): Promise<void> {
  if (!workOrder.value || actionBusy.value) {
    return;
  }
  actionBusy.value = true;
  actionError.value = null;
  try {
    const updated = await transitionWorkOrder(workOrder.value.id, action);
    workOrder.value = updated;
    emit('changed');
  } catch (actionFailure: unknown) {
    actionError.value = errorMessage(actionFailure);
  } finally {
    actionBusy.value = false;
  }
}

function beginIssue(kind: 'issue' | 'return'): void {
  const current = workOrder.value;
  if (!current) {
    return;
  }
  mode.value = kind;
  movementWarehouse.value = current.materials[0]?.warehouse_id ?? '';
  movementLines.value = current.materials
    .filter((material) =>
      kind === 'issue' ? Number(material.remaining_qty) > 0 : Number(material.issued_qty) > 0,
    )
    .map((material) => ({
      materialId: material.id,
      quantity: kind === 'issue' ? material.remaining_qty : material.issued_qty,
      batchNo: '',
    }));
  if (movementLines.value.length === 0) {
    mode.value = 'view';
    actionError.value = kind === 'issue' ? '所有物料已领完' : '没有可退的物料';
  }
}

async function submitMovement(): Promise<void> {
  const current = workOrder.value;
  if (!current || actionBusy.value) {
    return;
  }
  const lines = movementLines.value
    .filter((line) => line.quantity && !/^0+(\.0+)?$/.test(line.quantity))
    .map((line) => ({
      material_id: line.materialId,
      quantity: line.quantity,
      batch_no: line.batchNo || undefined,
    }));
  if (lines.length === 0) {
    actionError.value = '请填写至少一行数量';
    return;
  }
  actionBusy.value = true;
  actionError.value = null;
  try {
    const input = {
      warehouse_id: movementWarehouse.value || undefined,
      lines,
    };
    const updated =
      mode.value === 'issue'
        ? await issueMaterials(current.id, input)
        : await returnMaterials(current.id, input);
    workOrder.value = updated;
    mode.value = 'view';
    emit('changed');
  } catch (failure: unknown) {
    actionError.value = errorMessage(failure);
  } finally {
    actionBusy.value = false;
  }
}

function beginReport(): void {
  const current = workOrder.value;
  if (!current) {
    return;
  }
  mode.value = 'report';
  const op = current.operations.find((item) => item.status !== 'DONE') ?? current.operations[0];
  reportForm.operationId = op?.id ?? '';
  reportForm.goodQty = '';
  reportForm.scrapQty = '';
  reportForm.remark = '';
}

async function submitReport(): Promise<void> {
  const current = workOrder.value;
  if (!current || actionBusy.value) {
    return;
  }
  if (!reportForm.operationId) {
    actionError.value = '请选择工序';
    return;
  }
  actionBusy.value = true;
  actionError.value = null;
  try {
    const updated = await reportOperation(current.id, {
      operation_id: reportForm.operationId,
      good_qty: reportForm.goodQty || '0',
      scrap_qty: reportForm.scrapQty || '0',
      remark: reportForm.remark.trim() || undefined,
    });
    workOrder.value = updated;
    mode.value = 'view';
    emit('changed');
  } catch (failure: unknown) {
    actionError.value = errorMessage(failure);
  } finally {
    actionBusy.value = false;
  }
}

function beginComplete(): void {
  const current = workOrder.value;
  if (!current) {
    return;
  }
  mode.value = 'complete';
  completeForm.quantity = remainingToComplete.value;
  completeForm.warehouseId = current.materials[0]?.warehouse_id ?? '';
  completeForm.batchNo = '';
  completeForm.remark = '';
}

async function submitComplete(): Promise<void> {
  const current = workOrder.value;
  if (!current || actionBusy.value) {
    return;
  }
  actionBusy.value = true;
  actionError.value = null;
  try {
    const updated = await completeWorkOrder(current.id, {
      quantity: completeForm.quantity,
      warehouse_id: completeForm.warehouseId,
      batch_no: completeForm.batchNo || undefined,
      remark: completeForm.remark.trim() || undefined,
    });
    workOrder.value = updated;
    mode.value = 'view';
    emit('changed');
  } catch (failure: unknown) {
    actionError.value = errorMessage(failure);
  } finally {
    actionBusy.value = false;
  }
}

function openPrint(doc: ProductionDocRef): void {
  printDoc.value = doc;
  printOpen.value = true;
}

function percent(): number {
  return completionPercent(workOrder.value?.completed_qty, workOrder.value?.planned_qty);
}

function findMaterial(id: string): WorkOrderMaterial | undefined {
  return workOrder.value?.materials.find((item) => item.id === id);
}

function materialBatchById(id: string): boolean {
  const material = findMaterial(id);
  return material ? trackBatch.value.get(material.product_id) === true : false;
}

function operationLabel(op: WorkOrderOperation): string {
  return `${op.seq_no} · ${op.name}`;
}
</script>

<template>
  <SideDrawer :open="open" :title="title" eyebrow="WORK ORDER" width="min(1020px, 97vw)" @close="emit('close')">
    <div v-if="loading" class="table-loading"><span class="spinner" />正在读取工作单…</div>
    <p v-else-if="error" class="notice-banner notice-banner--error">
      <span>{{ error }}</span>
      <button v-if="!isCreate" type="button" @click="load">重试</button>
    </p>

    <template v-else-if="isCreate">
      <p v-if="!canCreate" class="notice-banner notice-banner--error">
        <span>当前账号没有 manufacturing.work_order.create。</span>
      </p>
      <div class="form-grid form-grid--three">
        <label class="form-field form-field--full">
          <span>来源销售订单（可选）</span>
          <select v-model="form.sourceDocId" @change="onSourceOrderChange">
            <option value="">手工创建 / 按库存生产</option>
            <option v-for="order in orders" :key="order.id" :value="order.id">
              {{ order.doc_no }} · {{ order.partner?.name ?? '' }} · {{ order.total_qty }}
            </option>
          </select>
        </label>
        <label class="form-field">
          <span>成品 <em>*</em></span>
          <select v-model="form.productId" @change="onProductChange">
            <option value="">请选择半成品 / 成品</option>
            <option v-for="product in productOptions" :key="product.id" :value="product.id">
              {{ product.code }} · {{ product.name }}
            </option>
          </select>
        </label>
        <label class="form-field">
          <span>BOM 版本</span>
          <select v-model="form.bomId">
            <option value="">自动使用生效版本</option>
            <option v-for="bom in boms" :key="bom.id" :value="bom.id">
              {{ bom.version }} · {{ bom.status }}
            </option>
          </select>
        </label>
        <label class="form-field">
          <span>计划数量 <em>*</em></span>
          <input v-model="form.plannedQty" inputmode="decimal" />
        </label>
        <label class="form-field">
          <span>领料 / 完工仓库 <em>*</em></span>
          <select v-model="form.warehouseId">
            <option value="">请选择仓库</option>
            <option v-for="warehouse in warehouses" :key="warehouse.id" :value="warehouse.id">
              {{ warehouse.code }} · {{ warehouse.name }}
            </option>
          </select>
        </label>
        <label class="form-field">
          <span>计划开始</span>
          <input v-model="form.plannedStart" type="date" />
        </label>
        <label class="form-field">
          <span>计划结束</span>
          <input v-model="form.plannedEnd" type="date" />
        </label>
        <label class="form-field form-field--full">
          <span>激光文字 / 定制要求</span>
          <input v-model="form.laserText" maxlength="200" placeholder="如 A 公司 logo；激光工序完工前必填" />
        </label>
        <div class="form-field form-field--full">
          <span>logo 图片（PNG/JPEG/WebP/GIF，≤ 1 MiB）</span>
          <div class="logo-row">
            <input type="file" accept="image/*" @change="onLogoSelected" />
            <button
              v-if="form.logoFile"
              type="button"
              class="ghost-button small-button"
              @click="form.logoFile = ''"
            >
              清除 logo
            </button>
          </div>
          <img v-if="form.logoFile" :src="form.logoFile" alt="logo 预览" class="logo-preview" />
        </div>
        <label class="form-field form-field--full">
          <span>备注</span>
          <input v-model="form.remark" maxlength="500" />
        </label>
      </div>
    </template>

    <template v-else-if="workOrder">
      <div class="wo-hero">
        <div>
          <p class="wo-product">
            {{ workOrder.product_code }} · {{ workOrder.product_name }}
          </p>
          <p class="wo-sub">
            {{ workOrder.bom_version ? `BOM ${workOrder.bom_version}` : '无 BOM' }}
            <span v-if="workOrder.source_doc_no"> · 源单 {{ workOrder.source_doc_no }}</span>
            <span v-if="workOrder.partner_name"> · {{ workOrder.partner_name }}</span>
          </p>
        </div>
        <span class="status-pill" :class="`status-pill--${workOrderStatusTone(workOrder.status)}`">
          {{ workOrderStatusLabel(workOrder.status) }}
        </span>
      </div>

      <div class="progress-row">
        <div class="progress-track">
          <div class="progress-fill" :style="{ width: `${percent()}%` }" />
        </div>
        <span class="mono-cell">{{ workOrder.completed_qty }} / {{ workOrder.planned_qty }}</span>
      </div>

      <div v-if="canViewCost" class="cost-cards">
        <div class="cost-card"><span>材料成本</span><strong>¥{{ workOrder.cost.material_cost }}</strong></div>
        <div class="cost-card"><span>工序成本</span><strong>¥{{ workOrder.cost.operation_cost }}</strong></div>
        <div class="cost-card"><span>合计成本</span><strong>¥{{ workOrder.cost.total_cost }}</strong></div>
        <div class="cost-card cost-card--accent"><span>单位成本</span><strong>¥{{ workOrder.cost.unit_cost }}</strong></div>
      </div>

      <p v-if="actionError" class="notice-banner notice-banner--error">
        <span>{{ actionError }}</span>
        <button type="button" @click="actionError = null">关闭</button>
      </p>

      <div v-if="mode === 'view'" class="wo-actions">
        <template v-if="editing">
          <button type="button" class="primary-button" :disabled="saving" @click="saveEdit">
            {{ saving ? '保存中…' : '保存修改' }}
          </button>
          <button type="button" class="ghost-button" @click="editing = false">取消编辑</button>
        </template>
        <template v-else>
          <button
            v-if="allowed.canEdit && canEdit"
            type="button"
            class="ghost-button"
            @click="editing = true"
          >
            编辑
          </button>
          <button v-if="allowed.canRelease && canRelease" type="button" class="primary-button" :disabled="actionBusy" @click="runAction('release')">
            下达工作单
          </button>
          <button v-if="allowed.canStart && canIssue" type="button" class="ghost-button" :disabled="actionBusy" @click="runAction('start')">
            开始生产
          </button>
          <button v-if="allowed.canIssue && canIssue" type="button" class="ghost-button" :disabled="actionBusy || !hasIssueableMaterials" @click="beginIssue('issue')">
            领料
          </button>
          <button v-if="allowed.canIssue && canIssue" type="button" class="ghost-button" :disabled="actionBusy || !hasReturnableMaterials" @click="beginIssue('return')">
            退料
          </button>
          <button v-if="allowed.canReport && canReport" type="button" class="ghost-button" :disabled="actionBusy" @click="beginReport">
            报工
          </button>
          <button v-if="allowed.canComplete && canComplete" type="button" class="primary-button" :disabled="actionBusy" @click="beginComplete">
            完工入库
          </button>
          <button v-if="allowed.canClose && canClose" type="button" class="ghost-button" :disabled="actionBusy" @click="runAction('close')">
            关闭工作单
          </button>
          <button v-if="allowed.canDelete && canEdit" type="button" class="danger-button" :disabled="saving" @click="removeDraft">
            删除草稿
          </button>
        </template>
      </div>

      <div v-if="editing" class="form-grid form-grid--three edit-panel">
        <label class="form-field">
          <span>计划数量</span>
          <input v-model="form.plannedQty" inputmode="decimal" />
        </label>
        <label class="form-field">
          <span>计划开始</span>
          <input v-model="form.plannedStart" type="date" />
        </label>
        <label class="form-field">
          <span>计划结束</span>
          <input v-model="form.plannedEnd" type="date" />
        </label>
        <label class="form-field form-field--full">
          <span>激光文字 / 定制要求</span>
          <input v-model="form.laserText" maxlength="200" />
        </label>
        <div class="form-field form-field--full">
          <span>logo 图片（PNG/JPEG/WebP/GIF，≤ 1 MiB）</span>
          <div class="logo-row">
            <input type="file" accept="image/*" @change="onLogoSelected" />
            <button
              v-if="form.logoFile"
              type="button"
              class="ghost-button small-button"
              @click="form.logoFile = ''"
            >
              清除 logo
            </button>
          </div>
          <img v-if="form.logoFile" :src="form.logoFile" alt="logo 预览" class="logo-preview" />
        </div>
        <label class="form-field form-field--full">
          <span>备注</span>
          <input v-model="form.remark" maxlength="500" />
        </label>
      </div>

      <section v-if="mode === 'issue' || mode === 'return'" class="action-panel">
        <div class="form-section-title">
          <span>{{ mode === 'issue' ? 'ISSUE · 领料' : 'RETURN · 退料' }}</span>
          <button type="button" class="ghost-button small-button" @click="mode = 'view'">取消</button>
        </div>
        <label class="form-field">
          <span>仓库</span>
          <select v-model="movementWarehouse">
            <option value="">按物料默认仓库</option>
            <option v-for="warehouse in warehouses" :key="warehouse.id" :value="warehouse.id">
              {{ warehouse.code }} · {{ warehouse.name }}
            </option>
          </select>
        </label>
        <div class="table-scroll action-table">
          <table class="data-table">
            <thead>
              <tr><th>组件</th><th class="align-right">需求 / 已领</th><th>本次数量</th><th>批次</th></tr>
            </thead>
            <tbody>
              <tr v-for="line in movementLines" :key="line.materialId">
                <td>{{ findMaterial(line.materialId)?.product_name }}</td>
                <td class="align-right mono-cell">
                  {{ findMaterial(line.materialId)?.required_qty }} /
                  {{ findMaterial(line.materialId)?.issued_qty }}
                </td>
                <td><input v-model="line.quantity" inputmode="decimal" /></td>
                <td>
                  <input
                    v-if="materialBatchById(line.materialId)"
                    v-model="line.batchNo"
                    placeholder="批次必填"
                  />
                  <span v-else class="muted-cell">—</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <button type="button" class="primary-button" :disabled="actionBusy" @click="submitMovement">
          {{ actionBusy ? '提交中…' : mode === 'issue' ? '确认领料' : '确认退料' }}
        </button>
      </section>

      <section v-if="mode === 'report'" class="action-panel">
        <div class="form-section-title">
          <span>REPORT · 报工</span>
          <button type="button" class="ghost-button small-button" @click="mode = 'view'">取消</button>
        </div>
        <div class="form-grid form-grid--three">
          <label class="form-field">
            <span>工序</span>
            <select v-model="reportForm.operationId">
              <option v-for="op in workOrder.operations" :key="op.id" :value="op.id">
                {{ operationLabel(op) }}
              </option>
            </select>
          </label>
          <label class="form-field">
            <span>合格数量</span>
            <input v-model="reportForm.goodQty" inputmode="decimal" />
          </label>
          <label class="form-field">
            <span>报废数量</span>
            <input v-model="reportForm.scrapQty" inputmode="decimal" />
          </label>
          <label class="form-field form-field--full">
            <span>备注</span>
            <input v-model="reportForm.remark" maxlength="500" />
          </label>
        </div>
        <button type="button" class="primary-button" :disabled="actionBusy" @click="submitReport">
          {{ actionBusy ? '提交中…' : '确认报工' }}
        </button>
      </section>

      <section v-if="mode === 'complete'" class="action-panel">
        <div class="form-section-title">
          <span>COMPLETE · 完工入库</span>
          <button type="button" class="ghost-button small-button" @click="mode = 'view'">取消</button>
        </div>
        <div class="form-grid form-grid--three">
          <label class="form-field">
            <span>完工数量</span>
            <input v-model="completeForm.quantity" inputmode="decimal" />
          </label>
          <label class="form-field">
            <span>入库仓库</span>
            <select v-model="completeForm.warehouseId">
              <option value="">请选择</option>
              <option v-for="warehouse in warehouses" :key="warehouse.id" :value="warehouse.id">
                {{ warehouse.code }} · {{ warehouse.name }}
              </option>
            </select>
          </label>
          <label class="form-field">
            <span>批次</span>
            <input v-model="completeForm.batchNo" maxlength="64" />
          </label>
          <label class="form-field form-field--full">
            <span>备注</span>
            <input v-model="completeForm.remark" maxlength="500" />
          </label>
        </div>
        <p class="form-hint">单位成本 =（已领材料成本 + 已报工工序成本）÷ 计划数量；分批完工沿用该成本。</p>
        <button type="button" class="primary-button" :disabled="actionBusy" @click="submitComplete">
          {{ actionBusy ? '提交中…' : '确认完工入库' }}
        </button>
      </section>

      <div class="form-section-title"><span>MATERIALS · 组件需求</span></div>
      <div class="table-scroll">
        <table class="data-table">
          <thead>
            <tr>
              <th>组件</th>
              <th class="align-right">需求</th>
              <th class="align-right">已领</th>
              <th class="align-right">剩余</th>
              <th v-if="canViewCost" class="align-right">已领成本</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="material in workOrder.materials" :key="material.id">
              <td>
                <span class="mono-cell">{{ material.product_code }}</span>
                <span class="muted-cell"> · {{ material.product_name }}</span>
              </td>
              <td class="align-right mono-cell">{{ material.required_qty }}</td>
              <td class="align-right mono-cell">{{ material.issued_qty }}</td>
              <td class="align-right mono-cell">{{ material.remaining_qty }}</td>
              <td v-if="canViewCost" class="align-right mono-cell">¥{{ material.issued_amount }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="form-section-title"><span>OPERATIONS · 工序</span></div>
      <div class="table-scroll">
        <table class="data-table">
          <thead>
            <tr>
              <th>顺序</th>
              <th>类型</th>
              <th>名称</th>
              <th>状态</th>
              <th class="align-right">合格 / 报废</th>
              <th class="align-right">工时</th>
              <th v-if="canViewCost" class="align-right">成本</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="op in workOrder.operations" :key="op.id">
              <td class="mono-cell">{{ op.seq_no }}</td>
              <td>
                <span class="status-pill" :class="`status-pill--${operationTypeTone(op.operation_type)}`">
                  {{ operationTypeLabel(op.operation_type) }}
                </span>
              </td>
              <td>{{ op.name }}</td>
              <td>
                <span class="status-pill" :class="`status-pill--${operationStatusTone(op.status)}`">
                  {{ operationStatusLabel(op.status) }}
                </span>
              </td>
              <td class="align-right mono-cell">{{ op.good_qty }} / {{ op.scrap_qty }}</td>
              <td class="align-right mono-cell">
                {{ op.setup_minutes }} + {{ op.run_minutes }}/件 · {{ costModeLabel(op.cost_mode) }}
              </td>
              <td v-if="canViewCost" class="align-right mono-cell">¥{{ op.cost }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="form-section-title"><span>PRODUCTION DOCUMENTS · 生产单据</span></div>
      <div v-if="workOrder.production_docs.length === 0" class="form-hint">尚无领料、退料或完工单据。</div>
      <div v-else class="doc-chips">
        <button
          v-for="doc in workOrder.production_docs"
          :key="doc.id"
          type="button"
          class="doc-chip doc-chip--action"
          @click="openPrint(doc)"
        >
          {{ doc.doc_type_name }} · {{ doc.doc_no }} · {{ doc.total_qty }} · {{ formatDate(doc.doc_date) }}
          <span class="doc-chip__print">打印</span>
        </button>
      </div>

      <PrintPreviewDrawer
        v-if="printDoc"
        :open="printOpen"
        :doc-type="printDoc.doc_type"
        :doc-id="printDoc.id"
        :doc-no="printDoc.doc_no"
        @close="printOpen = false"
      />
    </template>

    <template #footer>
      <span class="drawer-foot-note">
        <template v-if="workOrder">版本 v{{ workOrder.version }} · {{ workOrderStatusLabel(workOrder.status) }}</template>
        <template v-else>工作单下达后组件需求冻结，BOM 修改不回溯</template>
      </span>
      <button type="button" class="ghost-button" :disabled="saving" @click="emit('close')">关闭</button>
      <button
        v-if="isCreate"
        type="button"
        class="primary-button"
        :disabled="saving || !canCreate"
        @click="saveCreate"
      >
        {{ saving ? '创建中…' : '创建工作单' }}
      </button>
    </template>
  </SideDrawer>
</template>

<style scoped>
.wo-hero {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 12px;
}

.wo-product {
  margin: 0;
  color: var(--ink-strong);
  font-size: 1rem;
  font-weight: 700;
}

.wo-sub {
  margin: 4px 0 0;
  color: var(--ink-muted);
  font-size: 0.72rem;
}

.progress-row {
  display: flex;
  align-items: center;
  gap: 14px;
  margin: 10px 0 16px;
}

.progress-track {
  height: 7px;
  flex: 1;
  overflow: hidden;
  border-radius: var(--radius-pill);
  background: var(--surface-muted);
}

.progress-fill {
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, var(--forge-orange), var(--flow-blue));
  transition: width var(--duration-normal) var(--ease-out);
}

.cost-cards {
  display: grid;
  gap: 9px;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  margin-bottom: 16px;
}

.cost-card {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 11px 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-raised);
}

.cost-card span {
  color: var(--ink-faint);
  font-size: 0.6rem;
}

.cost-card strong {
  color: var(--ink-strong);
  font-family: var(--font-money);
  font-size: 0.86rem;
}

.cost-card--accent {
  border-color: rgba(228, 87, 46, 0.3);
  background: var(--forge-orange-wash);
}

.wo-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 16px;
}

.edit-panel,
.action-panel {
  margin-bottom: 18px;
  padding: 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.action-table {
  margin-bottom: 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-raised);
}

.action-table input {
  width: 100%;
  height: 30px;
  padding: 0 8px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  font-size: 0.72rem;
}

.doc-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.doc-chip {
  padding: 5px 10px;
  border: 1px solid var(--line);
  border-radius: var(--radius-pill);
  background: var(--surface-raised);
  color: var(--ink-muted);
  font-family: var(--font-mono);
  font-size: 0.62rem;
}

.logo-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.logo-preview {
  max-width: 160px;
  max-height: 100px;
  margin-top: 8px;
  border: 1px solid var(--line);
  border-radius: 8px;
  object-fit: contain;
  background: #fff;
}

.doc-chip--action {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
}

.doc-chip--action:hover {
  border-color: var(--forge-orange);
  color: var(--ink-strong);
}

.doc-chip__print {
  color: var(--flow-blue);
  font-family: var(--font-sans);
  font-weight: 700;
}

.drawer-foot-note {
  margin-right: auto;
  color: var(--ink-faint);
  font-size: 0.65rem;
}

@media (max-width: 900px) {
  .cost-cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
