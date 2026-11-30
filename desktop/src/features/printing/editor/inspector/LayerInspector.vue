<script setup lang="ts">
import { computed } from 'vue';
import type { CompanyAsset } from '@/api/companyAssets';
import {
  PRINT_BARCODE_TYPE_OPTIONS,
  PRINT_LAYER_PAGE_OPTIONS,
  effectiveLayerBoxMm,
  layerTypeLabel,
  pageBoundsMm,
  validateLayer,
  type PrintBarcodeType,
  type PrintLayer,
  type PrintLayerPage,
} from '../../templateLayers';
import { isImageVariable, variableGroups } from '../templateCatalog';
import { parseNumber } from './fieldValidation';
import VariableTextField from './VariableTextField.vue';

const props = withDefaults(
  defineProps<{
    layer: PrintLayer;
    page?: unknown;
    companyAssets?: CompanyAsset[];
    readonly?: boolean;
  }>(),
  {
    companyAssets: () => [],
    readonly: false,
  },
);

const emit = defineEmits<{
  update: [patch: Partial<PrintLayer>];
  delete: [];
}>();

const bounds = computed(() => pageBoundsMm(props.page));
const errors = computed(() => validateLayer(props.layer, bounds.value).errors);
const isBarcode = computed(() => props.layer.type === 'barcode');
const isQrCode = computed(() => props.layer.type === 'qrcode');
const isImage = computed(() => props.layer.type === 'image');
const isSeal = computed(() => props.layer.type === 'seal');
const isFreeSize = computed(() => isImage.value || isSeal.value);

const box = computed(() => effectiveLayerBoxMm(props.layer));

const boxLabel = computed(() => {
  const layer = props.layer;
  if (isImage.value) {
    if (layer.width <= 0) {
      return '按原图比例';
    }
    if (layer.height <= 0) {
      return `${round(layer.width)} × 按比例 mm`;
    }
    return `${round(layer.width)} × ${round(layer.height)} mm`;
  }
  if (isSeal.value && layer.width <= 0) {
    return `默认 ${round(box.value.width)} × ${round(box.value.height)} mm`;
  }
  return `${round(box.value.width)} × ${round(box.value.height)} mm`;
});

const contentMax = computed(() => (isBarcode.value ? 256 : 1024));

const imageSources = computed(() => {
  const options: { value: string; label: string }[] = [];
  const seen = new Set<string>();
  for (const group of variableGroups()) {
    for (const variable of group.variables) {
      if (!isImageVariable(variable.path) || seen.has(variable.path)) {
        continue;
      }
      seen.add(variable.path);
      options.push({ value: variable.path, label: variable.label });
    }
  }
  for (const asset of props.companyAssets) {
    const value = `company.asset.${asset.code}`;
    if (seen.has(value)) {
      continue;
    }
    seen.add(value);
    options.push({ value, label: asset.name });
  }
  return options;
});

const sourceValue = computed(() => props.layer.source ?? '');
const sourceIsKnown = computed(() =>
  imageSources.value.some((option) => option.value === sourceValue.value),
);

function round(value: number): number {
  return Number.isFinite(value) ? Math.round(value * 100) / 100 : 0;
}

function update(patch: Partial<PrintLayer>): void {
  if (props.readonly) {
    return;
  }
  emit('update', patch);
}

function onNumber(
  field: 'x' | 'y' | 'width' | 'height' | 'rotation' | 'opacity',
  event: Event,
): void {
  const parsed = parseNumber((event.target as HTMLInputElement).value);
  if (parsed !== null) {
    update({ [field]: parsed });
  }
}

function onPage(event: Event): void {
  update({ page: (event.target as HTMLSelectElement).value as PrintLayerPage });
}

function onBarcodeType(event: Event): void {
  update({ barcode_type: (event.target as HTMLSelectElement).value as PrintBarcodeType });
}

function onShowText(event: Event): void {
  update({ show_text: (event.target as HTMLInputElement).checked });
}

function onContent(value: string): void {
  update({ content: value });
}

function onSource(value: string): void {
  update({ source: value });
}

function onQuickSource(event: Event): void {
  const value = (event.target as HTMLSelectElement).value;
  if (value) {
    onSource(value);
  }
}

function remove(): void {
  if (props.readonly) {
    return;
  }
  emit('delete');
}
</script>

<template>
  <div class="layer-inspector">
    <div class="layer-inspector-head">
      <span class="layer-type-badge" :class="`layer-type-badge--${layer.type}`">
        {{ layerTypeLabel(layer.type) }}
      </span>
      <span class="layer-box">{{ boxLabel }}</span>
    </div>

    <div v-if="!Object.keys(errors).length" class="layer-ok" role="status">
      图层参数有效。
    </div>
    <p v-else class="form-error" role="alert">
      请修正下方标红的字段后再保存。
    </p>

    <div class="form-grid layer-grid">
      <label class="form-field">
        <span>页面</span>
        <select :value="layer.page" :disabled="readonly" @change="onPage">
          <option v-for="option in PRINT_LAYER_PAGE_OPTIONS" :key="option.value" :value="option.value">
            {{ option.label }}
          </option>
        </select>
        <small v-if="errors.page" class="form-error" role="alert">{{ errors.page }}</small>
      </label>

      <label class="form-field">
        <span>不透明度</span>
        <input
          type="number"
          min="0.1"
          max="1"
          step="0.05"
          :value="layer.opacity"
          :disabled="readonly"
          @input="onNumber('opacity', $event)"
        />
        <small v-if="errors.opacity" class="form-error" role="alert">{{ errors.opacity }}</small>
      </label>

      <label class="form-field">
        <span>X 坐标（mm）</span>
        <input
          type="number"
          min="0"
          :max="bounds.width"
          step="1"
          :value="layer.x"
          :disabled="readonly"
          :aria-invalid="errors.x ? 'true' : undefined"
          @input="onNumber('x', $event)"
        />
        <small v-if="errors.x" class="form-error" role="alert">{{ errors.x }}</small>
      </label>

      <label class="form-field">
        <span>Y 坐标（mm）</span>
        <input
          type="number"
          min="0"
          :max="bounds.height"
          step="1"
          :value="layer.y"
          :disabled="readonly"
          :aria-invalid="errors.y ? 'true' : undefined"
          @input="onNumber('y', $event)"
        />
        <small v-if="errors.y" class="form-error" role="alert">{{ errors.y }}</small>
      </label>

      <label class="form-field">
        <span>宽度（mm）</span>
        <input
          type="number"
          :min="isFreeSize ? 0 : 5"
          max="200"
          step="1"
          :value="layer.width"
          :disabled="readonly"
          :placeholder="isFreeSize ? '0 = 按原比例' : ''"
          :aria-invalid="errors.width ? 'true' : undefined"
          @input="onNumber('width', $event)"
        />
        <small v-if="errors.width" class="form-error" role="alert">{{ errors.width }}</small>
      </label>

      <label class="form-field">
        <span>高度（mm）</span>
        <input
          type="number"
          :min="isFreeSize ? 0 : 5"
          max="200"
          step="1"
          :value="layer.height"
          :disabled="readonly"
          :placeholder="isFreeSize ? '0 = 保持宽高比' : ''"
          :aria-invalid="errors.height ? 'true' : undefined"
          @input="onNumber('height', $event)"
        />
        <small v-if="errors.height" class="form-error" role="alert">{{ errors.height }}</small>
      </label>

      <label class="form-field">
        <span>旋转（度）</span>
        <input
          type="number"
          min="-180"
          max="180"
          step="1"
          :value="layer.rotation"
          :disabled="readonly"
          @input="onNumber('rotation', $event)"
        />
        <small v-if="errors.rotation" class="form-error" role="alert">{{ errors.rotation }}</small>
      </label>
    </div>

    <p v-if="isImage || isSeal" class="layer-natural-note">
      宽度填 0 时按原图比例缩放；高度填 0 时保持宽高比。
      <template v-if="isSeal">签章宽度 0 时服务端使用默认 42 mm。</template>
    </p>

    <div class="layer-separator" aria-hidden="true"></div>

    <template v-if="isBarcode || isQrCode">
      <VariableTextField
        label="内容"
        :model-value="layer.content ?? ''"
        :readonly="readonly"
        :maxlength="contentMax"
        placeholder="{{document.no}}"
        @update:model-value="onContent"
      />
      <small v-if="errors.content" class="form-error" role="alert">{{ errors.content }}</small>

      <div v-if="isBarcode" class="form-grid layer-grid layer-type-grid">
        <label class="form-field">
          <span>条形码类型</span>
          <select
            :value="layer.barcode_type ?? 'CODE128'"
            :disabled="readonly"
            @change="onBarcodeType"
          >
            <option
              v-for="option in PRINT_BARCODE_TYPE_OPTIONS"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </option>
          </select>
          <small v-if="errors.barcode_type" class="form-error" role="alert">
            {{ errors.barcode_type }}
          </small>
        </label>
        <label class="form-check layer-check">
          <input
            type="checkbox"
            :checked="layer.show_text ?? true"
            :disabled="readonly"
            @change="onShowText"
          />
          显示可读文字
        </label>
      </div>
      <p v-if="isBarcode" class="form-hint">
        叠加层不栅格化可读文字，show_text 仅用于兼容流程条形码区块。
      </p>
    </template>

    <template v-else-if="isImage">
      <label class="form-field">
        <span>快捷来源</span>
        <select
          :value="sourceIsKnown ? sourceValue : ''"
          :disabled="readonly"
          @change="onQuickSource"
        >
          <option value="">自定义 / 变量</option>
          <option v-for="option in imageSources" :key="option.value" :value="option.value">
            {{ option.label }}（{{ option.value }}）
          </option>
        </select>
      </label>
      <VariableTextField
        label="图片来源"
        image-mode
        :model-value="sourceValue"
        :readonly="readonly"
        :company-assets="companyAssets"
        placeholder="company.logo 或 company.asset.xxx"
        @update:model-value="onSource"
      />
      <small v-if="errors.source" class="form-error" role="alert">{{ errors.source }}</small>
    </template>

    <p v-else-if="isSeal" class="form-hint">
      签章图层始终使用公司信息中上传的电子签章（company.seal）。
    </p>

    <div class="layer-inspector-foot">
      <button
        v-if="!readonly"
        type="button"
        class="danger-button"
        @click="remove"
      >
        删除图层
      </button>
    </div>
  </div>
</template>

<style scoped>
.layer-inspector {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.layer-inspector-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.layer-type-badge {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--surface-muted);
  color: var(--ink-muted);
  font-size: 0.64rem;
  font-weight: 650;
}

.layer-type-badge--barcode {
  background: var(--forge-orange-soft);
  color: var(--forge-orange-deep);
}

.layer-type-badge--qrcode {
  background: var(--success-wash);
  color: var(--success);
}

.layer-type-badge--image {
  background: var(--warning-wash);
  color: var(--warning);
}

.layer-type-badge--seal {
  background: var(--danger-wash);
  color: var(--danger);
}

.layer-box {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.63rem;
}

.layer-ok {
  padding: 6px 9px;
  border-radius: var(--radius-sm);
  background: var(--success-wash);
  color: var(--success);
  font-size: 0.65rem;
}

.layer-grid {
  gap: 10px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.layer-grid .form-field > span {
  font-size: 0.64rem;
}

.layer-grid .form-field input,
.layer-grid .form-field select {
  height: 31px;
  font-size: 0.73rem;
}

.layer-type-grid {
  margin-top: 2px;
}

.layer-check {
  align-self: end;
  min-height: 31px;
  font-size: 0.71rem;
}

.layer-natural-note {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.61rem;
  line-height: 1.45;
}

.layer-separator {
  height: 1px;
  background: var(--line);
}

.layer-inspector-foot {
  display: flex;
  justify-content: flex-end;
  margin-top: 2px;
}
</style>
