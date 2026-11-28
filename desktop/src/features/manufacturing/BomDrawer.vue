<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage } from '@/api/client';
import { createBom, getBom, updateBom } from '@/api/manufacturing';
import {
  COST_MODE_OPTIONS,
  OPERATION_TYPE_OPTIONS,
  bomStatusLabel,
} from './manufacturingModel';
import type { BomInput, Product } from '@/api/types';

interface DraftLine {
  key: number;
  productId: string;
  qtyPer: string;
  scrapRate: string;
  remark: string;
}

interface DraftOperation {
  key: number;
  seqNo: number;
  operationType: string;
  name: string;
  workCenter: string;
  setupMinutes: string;
  runMinutes: string;
  costMode: string;
  costRate: string;
  remark: string;
}

const props = defineProps<{
  open: boolean;
  bomId: string | null;
  products: Product[];
  readonly?: boolean;
}>();

const emit = defineEmits<{
  close: [];
  saved: [id: string];
}>();

let sequence = 0;
function rowKey(): number {
  sequence += 1;
  return sequence;
}

const loading = ref(false);
const saving = ref(false);
const loadError = ref<string | null>(null);
const formError = ref<string | null>(null);
const status = ref('DRAFT');
const versionNo = ref(0);

const form = reactive({
  productId: '',
  name: '',
  version: 'V1',
  baseQty: '1',
  effectiveFrom: '',
  effectiveTo: '',
  remark: '',
});

const lines = ref<DraftLine[]>([]);
const operations = ref<DraftOperation[]>([]);

const isEdit = computed(() => Boolean(props.bomId));
const productOptions = computed(() =>
  props.products.filter(
    (product) =>
      product.enabled &&
      (product.product_type === 'SEMI' || product.product_type === 'FINISHED'),
  ),
);
const componentOptions = computed(() =>
  props.products.filter((product) => product.enabled),
);
const productName = computed(() => {
  const product = props.products.find((item) => item.id === form.productId);
  return product ? `${product.code} · ${product.name}` : '—';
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
  formError.value = null;
  loadError.value = null;
  status.value = 'DRAFT';
  versionNo.value = 0;
  if (!props.bomId) {
    form.productId = '';
    form.name = '';
    form.version = 'V1';
    form.baseQty = '1';
    form.effectiveFrom = '';
    form.effectiveTo = '';
    form.remark = '';
    lines.value = [newLine()];
    operations.value = [newOperation(10)];
    return;
  }
  loading.value = true;
  try {
    const bom = await getBom(props.bomId);
    form.productId = bom.product_id;
    form.name = bom.name;
    form.version = bom.version;
    form.baseQty = bom.base_qty;
    form.effectiveFrom = bom.effective_from ?? '';
    form.effectiveTo = bom.effective_to ?? '';
    form.remark = bom.remark;
    status.value = bom.status;
    versionNo.value = bom.version_no;
    lines.value = bom.lines.map((line) => ({
      key: rowKey(),
      productId: line.product_id,
      qtyPer: line.qty_per,
      scrapRate: line.scrap_rate,
      remark: line.remark,
    }));
    operations.value = bom.operations.map((op) => ({
      key: rowKey(),
      seqNo: op.seq_no,
      operationType: op.operation_type,
      name: op.name,
      workCenter: op.work_center,
      setupMinutes: op.setup_minutes,
      runMinutes: op.run_minutes,
      costMode: op.cost_mode,
      costRate: op.cost_rate,
      remark: op.remark,
    }));
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
  } finally {
    loading.value = false;
  }
}

function newLine(): DraftLine {
  return { key: rowKey(), productId: '', qtyPer: '1', scrapRate: '0', remark: '' };
}

function newOperation(seqNo: number): DraftOperation {
  return {
    key: rowKey(),
    seqNo,
    operationType: 'ASSEMBLY',
    name: '',
    workCenter: '',
    setupMinutes: '0',
    runMinutes: '0',
    costMode: 'TIME',
    costRate: '0',
    remark: '',
  };
}

function addLine(): void {
  lines.value = [...lines.value, newLine()];
}

function removeLine(key: number): void {
  lines.value = lines.value.filter((line) => line.key !== key);
}

function addOperation(): void {
  const next = operations.value.length
    ? Math.max(...operations.value.map((op) => op.seqNo)) + 10
    : 10;
  operations.value = [...operations.value, newOperation(next)];
}

function removeOperation(key: number): void {
  operations.value = operations.value.filter((op) => op.key !== key);
}

async function save(): Promise<void> {
  if (saving.value) {
    return;
  }
  formError.value = null;
  if (!form.productId) {
    formError.value = '请选择成品';
    return;
  }
  if (!form.name.trim()) {
    formError.value = '请填写 BOM 名称';
    return;
  }
  const validLines = lines.value.filter((line) => line.productId);
  if (validLines.length === 0) {
    formError.value = '至少需要一个组件';
    return;
  }
  const payload: BomInput = {
    product_id: form.productId,
    version: form.version.trim() || 'V1',
    name: form.name.trim(),
    base_qty: form.baseQty || '1',
    effective_from: form.effectiveFrom || undefined,
    effective_to: form.effectiveTo || undefined,
    remark: form.remark.trim() || undefined,
    version_no: versionNo.value,
    lines: validLines.map((line) => ({
      product_id: line.productId,
      qty_per: line.qtyPer || '1',
      scrap_rate: line.scrapRate || '0',
      remark: line.remark || undefined,
    })),
    operations: operations.value
      .filter((op) => op.name.trim())
      .map((op) => ({
        seq_no: op.seqNo,
        operation_type: op.operationType,
        name: op.name.trim(),
        work_center: op.workCenter.trim() || undefined,
        setup_minutes: op.setupMinutes || '0',
        run_minutes: op.runMinutes || '0',
        cost_mode: op.costMode,
        cost_rate: op.costRate || '0',
        remark: op.remark || undefined,
      })),
  };
  saving.value = true;
  try {
    const saved = props.bomId
      ? await updateBom(props.bomId, payload)
      : await createBom({ ...payload, status: 'DRAFT' });
    emit('saved', saved.id);
  } catch (error: unknown) {
    formError.value = errorMessage(error);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <SideDrawer
    :open="open"
    :title="readonly ? '查看 BOM' : isEdit ? '编辑 BOM' : '新建 BOM'"
    eyebrow="BOM"
    width="min(960px, 96vw)"
    @close="emit('close')"
  >
    <div v-if="loading" class="table-loading"><span class="spinner" />正在读取 BOM…</div>
    <p v-else-if="loadError" class="notice-banner notice-banner--error">
      <span>{{ loadError }}</span>
      <button type="button" @click="initialise">重试</button>
    </p>

    <template v-else>
      <p v-if="formError" class="notice-banner notice-banner--error">
        <span>{{ formError }}</span>
        <button type="button" @click="formError = null">关闭</button>
      </p>

      <div class="form-grid form-grid--three">
        <label class="form-field">
          <span>成品 <em>*</em></span>
          <select v-model="form.productId" :disabled="isEdit || readonly">
            <option value="">请选择半成品 / 成品</option>
            <option v-for="product in productOptions" :key="product.id" :value="product.id">
              {{ product.code }} · {{ product.name }}
            </option>
          </select>
        </label>
        <label class="form-field">
          <span>版本</span>
          <input v-model="form.version" :disabled="isEdit || readonly" maxlength="16" />
        </label>
        <label class="form-field">
          <span>状态</span>
          <input :value="bomStatusLabel(status)" disabled />
        </label>
        <label class="form-field form-field--full">
          <span>名称 <em>*</em></span>
          <input v-model="form.name" :disabled="readonly" maxlength="128" />
        </label>
        <label class="form-field">
          <span>产出数量（base_qty）</span>
          <input v-model="form.baseQty" :disabled="readonly" inputmode="decimal" />
        </label>
        <label class="form-field">
          <span>生效开始</span>
          <input v-model="form.effectiveFrom" type="date" :disabled="readonly" />
        </label>
        <label class="form-field">
          <span>生效结束</span>
          <input v-model="form.effectiveTo" type="date" :disabled="readonly" />
        </label>
        <label class="form-field form-field--full">
          <span>备注</span>
          <input v-model="form.remark" :disabled="readonly" maxlength="500" />
        </label>
      </div>
      <p class="form-hint">成品：{{ productName }}</p>

      <div class="form-section-title">
        <span>COMPONENTS · 组件</span>
        <button v-if="!readonly" type="button" class="ghost-button small-button" @click="addLine">
          + 添加组件
        </button>
      </div>
      <div class="table-scroll component-table">
        <table class="data-table">
          <thead>
            <tr>
              <th>组件</th>
              <th>用量</th>
              <th>损耗率</th>
              <th>备注</th>
              <th v-if="!readonly" />
            </tr>
          </thead>
          <tbody>
            <tr v-for="line in lines" :key="line.key">
              <td>
                <select v-model="line.productId" :disabled="readonly">
                  <option value="">请选择组件</option>
                  <option
                    v-for="product in componentOptions"
                    :key="product.id"
                    :value="product.id"
                    :disabled="product.id === form.productId"
                  >
                    {{ product.code }} · {{ product.name }}
                  </option>
                </select>
              </td>
              <td><input v-model="line.qtyPer" :disabled="readonly" inputmode="decimal" /></td>
              <td><input v-model="line.scrapRate" :disabled="readonly" inputmode="decimal" /></td>
              <td><input v-model="line.remark" :disabled="readonly" maxlength="255" /></td>
              <td v-if="!readonly">
                <button type="button" class="row-link danger" @click="removeLine(line.key)">
                  删除
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="form-hint">用量按每 base_qty 成品计算；损耗率 0.02 = 2%。单位与 SKU 由服务端按商品默认值补齐。</p>

      <div class="form-section-title">
        <span>OPERATIONS · 工序</span>
        <button v-if="!readonly" type="button" class="ghost-button small-button" @click="addOperation">
          + 添加工序
        </button>
      </div>
      <div class="table-scroll component-table">
        <table class="data-table">
          <thead>
            <tr>
              <th>顺序</th>
              <th>类型</th>
              <th>名称</th>
              <th>准备/单件工时</th>
              <th>计价</th>
              <th>费率</th>
              <th v-if="!readonly" />
            </tr>
          </thead>
          <tbody>
            <tr v-for="op in operations" :key="op.key">
              <td><input v-model.number="op.seqNo" type="number" :disabled="readonly" /></td>
              <td>
                <select v-model="op.operationType" :disabled="readonly">
                  <option v-for="option in OPERATION_TYPE_OPTIONS" :key="option.value" :value="option.value">
                    {{ option.label }}
                  </option>
                </select>
              </td>
              <td><input v-model="op.name" :disabled="readonly" maxlength="64" /></td>
              <td class="minutes-cell">
                <input v-model="op.setupMinutes" :disabled="readonly" inputmode="decimal" />
                <input v-model="op.runMinutes" :disabled="readonly" inputmode="decimal" />
              </td>
              <td>
                <select v-model="op.costMode" :disabled="readonly">
                  <option v-for="option in COST_MODE_OPTIONS" :key="option.value" :value="option.value">
                    {{ option.label }}
                  </option>
                </select>
              </td>
              <td><input v-model="op.costRate" :disabled="readonly" inputmode="decimal" /></td>
              <td v-if="!readonly">
                <button type="button" class="row-link danger" @click="removeOperation(op.key)">
                  删除
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="form-hint">
        TIME：准备工时只收一次；PIECE：按合格数量计费；FIXED：每工作单固定费用。激光工序建议同时维护 logo/文字参数。
      </p>
    </template>

    <template #footer>
      <span class="drawer-foot-note">
        {{ isEdit ? `版本锁 v${versionNo} · ${bomStatusLabel(status)}` : '新建后为草稿，启用前需检查组件与工序' }}
      </span>
      <button type="button" class="ghost-button" :disabled="saving" @click="emit('close')">
        {{ readonly ? '关闭' : '取消' }}
      </button>
      <button
        v-if="!readonly"
        type="button"
        class="primary-button"
        :disabled="saving"
        @click="save"
      >
        {{ saving ? '保存中…' : '保存 BOM' }}
      </button>
    </template>
  </SideDrawer>
</template>

<style scoped>
.component-table {
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-raised);
}

.component-table .data-table {
  min-width: 680px;
}

.component-table select,
.component-table input {
  width: 100%;
  height: 30px;
  padding: 0 7px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  background: var(--surface-raised);
  color: var(--ink);
  font-size: 0.72rem;
}

.component-table .minutes-cell {
  display: flex;
  gap: 6px;
}

.row-link.danger {
  color: var(--danger);
}

.drawer-foot-note {
  margin-right: auto;
  color: var(--ink-faint);
  font-size: 0.65rem;
}
</style>
