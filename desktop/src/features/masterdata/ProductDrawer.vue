<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { createProduct, updateProduct } from '@/api/client';
import { describeError, fieldMessage } from '@/utils/errors';
import {
  PRODUCT_TYPE_OPTIONS,
  productTypeLabel,
} from '@/features/documents/documentModel';
import type { Category, FieldError, Product, ProductInput, Unit } from '@/api/types';

interface Props {
  open: boolean;
  product: Product | null;
  units: readonly Unit[];
  categories: readonly Category[];
}

const props = defineProps<Props>();

const emit = defineEmits<{
  close: [];
  saved: [product: Product];
}>();

interface ProductForm {
  code: string;
  name: string;
  category_id: string;
  product_type: string;
  base_unit_id: string;
  brand: string;
  model: string;
  spec: string;
  detail_note: string;
  barcode_default: string;
  track_batch: boolean;
  track_serial: boolean;
  shelf_life_days: string | number;
  low_safe_stock: string;
  high_safe_stock: string;
  purchase_price: string;
  retail_price: string;
  wholesale_price: string;
  min_price: string;
  enabled: boolean;
}

const form = reactive<ProductForm>(blankForm());
const saving = ref(false);
const formError = ref<string | null>(null);
const fields = ref<FieldError[]>([]);

watch(
  () => [props.open, props.product] as const,
  ([open, product]) => {
    if (!open) {
      return;
    }
    Object.assign(form, product ? fromProduct(product) : blankForm());
    formError.value = null;
    fields.value = [];
  },
  { immediate: true },
);

function blankForm(): ProductForm {
  return {
    code: '',
    name: '',
    category_id: '',
    product_type: 'FINISHED',
    base_unit_id: '',
    brand: '',
    model: '',
    spec: '',
    detail_note: '',
    barcode_default: '',
    track_batch: false,
    track_serial: false,
    shelf_life_days: '',
    low_safe_stock: '0',
    high_safe_stock: '',
    purchase_price: '0',
    retail_price: '0',
    wholesale_price: '0',
    min_price: '0',
    enabled: true,
  };
}

function fromProduct(product: Product): ProductForm {
  return {
    code: product.code,
    name: product.name,
    category_id: product.category_id ?? '',
    product_type: product.product_type,
    base_unit_id: product.base_unit_id,
    brand: product.brand ?? '',
    model: product.model ?? '',
    spec: product.spec ?? '',
    detail_note: product.detail_note ?? '',
    barcode_default: product.barcode_default ?? '',
    track_batch: product.track_batch,
    track_serial: product.track_serial,
    shelf_life_days:
      product.shelf_life_days === null ? '' : String(product.shelf_life_days),
    low_safe_stock: product.low_safe_stock || '0',
    high_safe_stock: product.high_safe_stock ?? '',
    purchase_price: product.purchase_price ?? '',
    retail_price: product.retail_price ?? '',
    wholesale_price: product.wholesale_price ?? '',
    min_price: product.min_price ?? '',
    enabled: product.enabled,
  };
}

function toInput(): ProductInput {
  const shelfLife = String(form.shelf_life_days ?? '').trim();
  const shelfLifeDays = shelfLife ? Number(shelfLife) : undefined;
  return {
    code: form.code.trim(),
    name: form.name.trim(),
    category_id: form.category_id || undefined,
    product_type: form.product_type,
    base_unit_id: form.base_unit_id,
    brand: form.brand.trim() || undefined,
    model: form.model.trim() || undefined,
    spec: form.spec.trim() || undefined,
    detail_note: form.detail_note.trim() || undefined,
    barcode_default: form.barcode_default.trim() || undefined,
    track_batch: form.track_batch,
    track_serial: form.track_serial,
    shelf_life_days:
      shelfLifeDays !== undefined && Number.isFinite(shelfLifeDays)
        ? shelfLifeDays
        : undefined,
    low_safe_stock: form.low_safe_stock.trim() || '0',
    high_safe_stock: form.high_safe_stock.trim() || undefined,
    enabled: form.enabled,
    purchase_price: form.purchase_price.trim() || '0',
    retail_price: form.retail_price.trim() || '0',
    wholesale_price: form.wholesale_price.trim() || '0',
    min_price: form.min_price.trim() || '0',
  };
}

async function submit(): Promise<void> {
  if (saving.value) {
    return;
  }
  formError.value = null;
  fields.value = [];
  if (!form.code.trim() || !form.name.trim()) {
    formError.value = '商品编码与名称必填';
    return;
  }
  if (!form.base_unit_id) {
    formError.value = '请选择基本单位';
    return;
  }
  saving.value = true;
  try {
    const input = toInput();
    const saved = props.product
      ? await updateProduct(props.product.id, input)
      : await createProduct(input);
    emit('saved', saved);
    emit('close');
  } catch (error: unknown) {
    const described = describeError(error);
    formError.value = described.message;
    fields.value = described.fields;
  } finally {
    saving.value = false;
  }
}

function errorFor(field: string): string | undefined {
  return fieldMessage(fields.value, field);
}
</script>

<template>
  <SideDrawer
    :open="open"
    :title="product ? `编辑商品 · ${product.code}` : '新建商品'"
    eyebrow="MASTERDATA / PRODUCT"
    @close="emit('close')"
  >
    <div v-if="formError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ formError }}</span>
    </div>

    <p class="form-section-title">基础信息</p>
    <div class="form-grid">
      <label class="form-field">
        <span>编码 <em>*</em></span>
        <input v-model="form.code" type="text" autocomplete="off" />
        <span v-if="errorFor('code')" class="form-error">{{ errorFor('code') }}</span>
      </label>
      <label class="form-field">
        <span>名称 <em>*</em></span>
        <input v-model="form.name" type="text" autocomplete="off" />
        <span v-if="errorFor('name')" class="form-error">{{ errorFor('name') }}</span>
      </label>
      <label class="form-field">
        <span>分类</span>
        <select v-model="form.category_id">
          <option value="">未分类</option>
          <option v-for="item in categories" :key="item.id" :value="item.id">
            {{ item.name }}
          </option>
        </select>
        <span v-if="errorFor('category_id')" class="form-error">
          {{ errorFor('category_id') }}
        </span>
      </label>
      <label class="form-field">
        <span>商品类型</span>
        <select v-model="form.product_type">
          <option v-for="option in PRODUCT_TYPE_OPTIONS" :key="option.value" :value="option.value">
            {{ productTypeLabel(option.value) }}
          </option>
        </select>
      </label>
      <label class="form-field">
        <span>基本单位 <em>*</em></span>
        <select v-model="form.base_unit_id">
          <option value="">请选择</option>
          <option v-for="unit in units" :key="unit.id" :value="unit.id">
            {{ unit.name }}
          </option>
        </select>
        <span v-if="errorFor('base_unit_id')" class="form-error">
          {{ errorFor('base_unit_id') }}
        </span>
      </label>
      <label class="form-field">
        <span>默认条码</span>
        <input v-model="form.barcode_default" type="text" autocomplete="off" />
        <span v-if="errorFor('barcode_default')" class="form-error">
          {{ errorFor('barcode_default') }}
        </span>
      </label>
      <label class="form-field">
        <span>品牌</span>
        <input v-model="form.brand" type="text" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>型号</span>
        <input v-model="form.model" type="text" autocomplete="off" />
      </label>
      <label class="form-field form-field--full">
        <span>规格</span>
        <input v-model="form.spec" type="text" autocomplete="off" />
      </label>
      <label class="form-field form-field--full">
        <span>详情说明</span>
        <textarea
          v-model="form.detail_note"
          maxlength="20000"
          rows="5"
          placeholder="商品卖点、使用说明、注意事项等（最多 20000 字）"
        />
        <span v-if="errorFor('detail_note')" class="form-error">
          {{ errorFor('detail_note') }}
        </span>
      </label>
    </div>

    <p class="form-section-title">价格与预警</p>
    <div class="form-grid form-grid--three">
      <label class="form-field">
        <span>采购价</span>
        <input v-model="form.purchase_price" type="text" inputmode="decimal" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>零售价</span>
        <input v-model="form.retail_price" type="text" inputmode="decimal" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>批发价</span>
        <input v-model="form.wholesale_price" type="text" inputmode="decimal" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>最低价</span>
        <input v-model="form.min_price" type="text" inputmode="decimal" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>安全库存下限</span>
        <input v-model="form.low_safe_stock" type="text" inputmode="decimal" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>安全库存上限</span>
        <input v-model="form.high_safe_stock" type="text" inputmode="decimal" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>保质期（天）</span>
        <input v-model="form.shelf_life_days" type="number" min="0" step="1" autocomplete="off" />
      </label>
    </div>

    <p class="form-section-title">追踪与状态</p>
    <div class="form-grid">
      <label class="form-check">
        <input v-model="form.track_batch" type="checkbox" />
        <span>按批次追踪</span>
      </label>
      <label class="form-check">
        <input v-model="form.track_serial" type="checkbox" />
        <span>按序列号追踪</span>
      </label>
      <label class="form-check">
        <input v-model="form.enabled" type="checkbox" />
        <span>启用该商品</span>
      </label>
    </div>

    <template #footer>
      <button class="ghost-button" type="button" :disabled="saving" @click="emit('close')">
        取消
      </button>
      <button class="primary-button" type="button" :disabled="saving" @click="submit">
        {{ saving ? '保存中…' : product ? '保存修改' : '创建商品' }}
      </button>
    </template>
  </SideDrawer>
</template>
