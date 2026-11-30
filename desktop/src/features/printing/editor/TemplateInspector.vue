<script setup lang="ts">
import { computed } from 'vue';
import type { CompanyAsset } from '@/api/companyAssets';
import {
  pageBoundsMm,
  layerTypeLabel,
  type PrintLayer,
} from '../templateLayers';
import {
  ALIGN_OPTIONS,
  TABLE_SOURCES,
  isImageVariable,
  variableGroups,
} from './templateCatalog';
import {
  BLOCK_TYPES,
  blockTypeLabel,
  createBlock,
  describeLocation,
  getBlockAt,
  getBlockList,
  type BlockListPath,
  type BlockLocation,
  type BlockRecord,
  type BlockType,
} from './templateBlocks';
import {
  colorError,
  cssLengthError,
  numberError,
  parseNumber,
  readNumber,
} from './inspector/fieldValidation';
import LayerInspector from './inspector/LayerInspector.vue';
import RowColumnEditor from './inspector/RowColumnEditor.vue';
import TableColumnEditor from './inspector/TableColumnEditor.vue';
import VariableTextField from './inspector/VariableTextField.vue';
import PageThemePanel from './PageThemePanel.vue';

type BlockSelection = { kind: 'block'; location: BlockLocation; blockType: string };
type LayerSelection = { kind: 'layer'; id: string };
type TemplateSelection = BlockSelection | LayerSelection | null;

const SIGNATURE_SIDES = ['left', 'right'] as const;

const props = withDefaults(
  defineProps<{
    model: Record<string, unknown>;
    selection: TemplateSelection;
    layers: PrintLayer[];
    readonly?: boolean;
    companyAssets?: CompanyAsset[];
  }>(),
  {
    readonly: false,
    companyAssets: () => [],
  },
);

const emit = defineEmits<{
  'update-block': [
    location: BlockLocation,
    patch: Record<string, unknown>,
    coalesceKey?: string,
  ];
  'delete-block': [location: BlockLocation];
  'move-block': [location: BlockLocation, delta: -1 | 1];
  'select-list': [path: BlockListPath];
  'replace-block': [location: BlockLocation, block: Record<string, unknown>];
  'update-layer': [id: string, patch: Partial<PrintLayer>];
  'delete-layer': [id: string];
  'update-page': [patch: Record<string, unknown>];
  'update-theme': [patch: Record<string, unknown>];
  'select-layer': [id: string];
}>();

const blockSelection = computed<BlockSelection | null>(() =>
  props.selection && props.selection.kind === 'block' ? props.selection : null,
);
const layerSelection = computed<LayerSelection | null>(() =>
  props.selection && props.selection.kind === 'layer' ? props.selection : null,
);

const block = computed<BlockRecord | undefined>(() =>
  blockSelection.value
    ? getBlockAt(props.model, blockSelection.value.location)
    : undefined,
);
const blockType = computed(() => {
  if (blockSelection.value) {
    return blockSelection.value.blockType;
  }
  return typeof block.value?.type === 'string' ? block.value.type : '';
});
const typeLabel = computed(() => blockTypeLabel(blockType.value));
const selectedLayer = computed<PrintLayer | undefined>(() => {
  const selection = layerSelection.value;
  if (!selection) {
    return undefined;
  }
  return props.layers.find((layer) => layer.id === selection.id);
});

const page = computed<Record<string, unknown>>(() => asRecord(props.model.page));
const theme = computed<Record<string, unknown>>(() => asRecord(props.model.theme));
const bounds = computed(() => pageBoundsMm(props.model.page));
const style = computed<Record<string, unknown>>(() => asRecord(block.value?.style));
const columns = computed<Record<string, unknown>[]>(() =>
  asRecordArray(block.value?.columns),
);
const childCount = computed(() =>
  Array.isArray(block.value?.blocks) ? block.value.blocks.length : 0,
);
const siblings = computed(() =>
  blockSelection.value
    ? getBlockList(props.model, blockSelection.value.location.path)
    : [],
);
const canMoveUp = computed(() =>
  blockSelection.value ? blockSelection.value.location.index > 0 : false,
);
const canMoveDown = computed(() =>
  blockSelection.value
    ? blockSelection.value.location.index < siblings.value.length - 1
    : false,
);
const locationLabel = computed(() =>
  blockSelection.value
    ? describeLocation(props.model, blockSelection.value.location)
    : '',
);
const locationKey = computed(() =>
  blockSelection.value ? JSON.stringify(blockSelection.value.location) : 'none',
);
const childListPath = computed<BlockListPath>(() => {
  const selection = blockSelection.value;
  if (!selection) {
    return [];
  }
  return [
    ...selection.location.path,
    { blockIndex: selection.location.index, via: 'blocks' as const },
  ];
});

const imageSourceValue = computed(() => stringOf(block.value?.source));
const imageSourceOptions = computed(() => {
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
const imageSourceKnown = computed(() =>
  imageSourceOptions.value.some((option) => option.value === imageSourceValue.value),
);

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function asRecord(value: unknown): Record<string, unknown> {
  return isRecord(value) ? value : {};
}

function asRecordArray(value: unknown): Record<string, unknown>[] {
  return Array.isArray(value) ? value.filter(isRecord) : [];
}

function stringOf(value: unknown, fallback = ''): string {
  return typeof value === 'string' ? value : fallback;
}

function boolOf(value: unknown, fallback = false): boolean {
  return typeof value === 'boolean' ? value : fallback;
}

function eventValue(event: Event): string {
  return (event.target as HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement)
    .value;
}

function eventChecked(event: Event): boolean {
  return (event.target as HTMLInputElement).checked;
}

function update(patch: Record<string, unknown>, coalesceKey?: string): void {
  if (!blockSelection.value || props.readonly) {
    return;
  }
  emit('update-block', blockSelection.value.location, patch, coalesceKey);
}

function updateStyle(patch: Record<string, unknown>, coalesceKey?: string): void {
  update({ style: { ...style.value, ...patch } }, coalesceKey);
}

function updateString(field: string, event: Event): void {
  update({ [field]: eventValue(event) }, field);
}

function updateNumber(field: string, event: Event): void {
  const parsed = parseNumber(eventValue(event));
  if (parsed !== null) {
    update({ [field]: parsed }, field);
  }
}

function updateBoolean(field: string, event: Event): void {
  update({ [field]: eventChecked(event) }, field);
}

function updateStyleString(field: string, event: Event): void {
  updateStyle({ [field]: eventValue(event) }, `style-${field}`);
}

function updateStyleNumber(field: string, event: Event): void {
  const parsed = parseNumber(eventValue(event));
  if (parsed !== null) {
    updateStyle({ [field]: parsed }, `style-${field}`);
  }
}

function updateStyleBoolean(field: string, event: Event): void {
  updateStyle({ [field]: eventChecked(event) }, `style-${field}`);
}

function barcodeSizeError(value: unknown, label: string): string | null {
  const parsed = readNumber(value, 0);
  if (parsed === 0) {
    return null;
  }
  return parsed < 5 || parsed > 120
    ? `${label}必须在 0（默认）或 5–120 mm 之间`
    : null;
}

function onImageSourceSelect(event: Event): void {
  const value = eventValue(event);
  if (value) {
    update({ source: value }, 'image-source');
  }
}

function onRowColumns(next: Record<string, unknown>[]): void {
  update({ columns: next });
}

function onTableColumns(next: Record<string, unknown>[], coalesceKey?: string): void {
  update({ columns: next }, coalesceKey);
}

function selectRowColumn(columnIndex: number): void {
  const selection = blockSelection.value;
  if (!selection) {
    return;
  }
  emit('select-list', [
    ...selection.location.path,
    {
      blockIndex: selection.location.index,
      via: 'column',
      columnIndex,
    },
  ]);
}

function selectChildList(): void {
  if (blockSelection.value) {
    emit('select-list', childListPath.value);
  }
}

function moveBlock(delta: -1 | 1): void {
  if (blockSelection.value && !props.readonly) {
    emit('move-block', blockSelection.value.location, delta);
  }
}

function deleteBlock(): void {
  if (blockSelection.value && !props.readonly) {
    emit('delete-block', blockSelection.value.location);
  }
}

function resetBlock(): void {
  const selection = blockSelection.value;
  if (!selection || props.readonly) {
    return;
  }
  const type = blockType.value as BlockType;
  if (!BLOCK_TYPES.includes(type)) {
    return;
  }
  if (
    typeof window !== 'undefined' &&
    !window.confirm('重置该区块为默认内容？当前内容将被覆盖。')
  ) {
    return;
  }
  emit('replace-block', selection.location, createBlock(type));
}

function signatureSlot(side: 'left' | 'right'): Record<string, unknown> {
  return asRecord(block.value?.[side]);
}

function hasSignatureSlot(side: 'left' | 'right'): boolean {
  return isRecord(block.value?.[side]);
}

function updateSignature(
  side: 'left' | 'right',
  key: 'label' | 'image',
  value: string,
): void {
  update(
    { [side]: { ...signatureSlot(side), [key]: value } },
    `signature-${side}-${key}`,
  );
}

function addSignatureSlot(side: 'left' | 'right'): void {
  update({ [side]: { label: side === 'left' ? '制单人' : '审核人' } });
}

function removeSignatureSlot(side: 'left' | 'right'): void {
  const selection = blockSelection.value;
  const current = block.value;
  if (!selection || !current || props.readonly) {
    return;
  }
  const next = { ...current };
  delete next[side];
  emit('replace-block', selection.location, next);
}

function onLayerUpdate(patch: Partial<PrintLayer>): void {
  if (layerSelection.value && !props.readonly) {
    emit('update-layer', layerSelection.value.id, patch);
  }
}

function onLayerDelete(): void {
  if (layerSelection.value && !props.readonly) {
    emit('delete-layer', layerSelection.value.id);
  }
}

function onUpdatePage(patch: Record<string, unknown>): void {
  emit('update-page', patch);
}

function onUpdateTheme(patch: Record<string, unknown>): void {
  emit('update-theme', patch);
}

function onSelectLayer(event: Event): void {
  const value = (event.target as HTMLSelectElement).value;
  if (value) {
    emit('select-layer', value);
  }
}
</script>

<template>
  <aside class="template-inspector" aria-label="模板属性">
    <template v-if="!blockSelection && !layerSelection">
      <header class="inspector-head">
        <div>
          <span class="inspector-eyebrow">PAGE &amp; THEME</span>
          <h2>页面与主题</h2>
          <p class="inspector-path">未选择区块</p>
        </div>
      </header>
      <PageThemePanel
        :page="page"
        :theme="theme"
        :readonly="readonly"
        @update-page="onUpdatePage"
        @update-theme="onUpdateTheme"
      />
      <p class="inspector-empty">选择一个区块或图层以编辑属性</p>
    </template>

    <template v-else-if="layerSelection">
      <header class="inspector-head">
        <div>
          <span class="inspector-eyebrow">LAYER</span>
          <h2>{{ selectedLayer ? layerTypeLabel(selectedLayer.type) : '图层' }}</h2>
          <p class="inspector-path">
            {{ layerSelection.id }} · {{ bounds.width }} × {{ bounds.height }} mm
          </p>
        </div>
      </header>
      <label v-if="layers.length > 0" class="form-field">
        <span>选择图层</span>
        <select :value="layerSelection.id" @change="onSelectLayer">
          <option v-for="item in layers" :key="item.id" :value="item.id">
            {{ layerTypeLabel(item.type) }} · {{ item.id }}
          </option>
        </select>
      </label>
      <LayerInspector
        v-if="selectedLayer"
        :layer="selectedLayer"
        :page="model.page"
        :company-assets="companyAssets"
        :readonly="readonly"
        @update="onLayerUpdate"
        @delete="onLayerDelete"
      />
      <p v-else class="inspector-empty">图层不存在或已被删除。</p>
    </template>

    <template v-else-if="blockSelection">
      <header class="inspector-head">
        <div>
          <span class="inspector-eyebrow">BLOCK · {{ typeLabel }}</span>
          <h2>{{ typeLabel }}</h2>
          <p class="inspector-path">{{ locationLabel }}</p>
        </div>
        <div v-if="!readonly" class="inspector-actions">
          <button
            type="button"
            class="ghost-button small-button"
            :disabled="!canMoveUp"
            aria-label="上移区块"
            @click="moveBlock(-1)"
          >
            ↑
          </button>
          <button
            type="button"
            class="ghost-button small-button"
            :disabled="!canMoveDown"
            aria-label="下移区块"
            @click="moveBlock(1)"
          >
            ↓
          </button>
          <button type="button" class="ghost-button small-button" @click="resetBlock">
            重置
          </button>
          <button type="button" class="danger-button small-button" @click="deleteBlock">
            删除
          </button>
        </div>
      </header>

      <p v-if="!block" class="inspector-empty">区块不存在或已被删除。</p>

      <template v-else>
        <template v-if="blockType === 'header' || blockType === 'body' || blockType === 'footer'">
          <p class="inspector-note">该容器当前包含 {{ childCount }} 个子区块。</p>
          <button type="button" class="ghost-button small-button" @click="selectChildList">
            选择子区块列表
          </button>
        </template>

        <template v-else-if="blockType === 'text'">
          <VariableTextField
            label="内容"
            multiline
            :model-value="stringOf(block.content)"
            :readonly="readonly"
            :maxlength="10000"
            :rows="4"
            placeholder="支持 {{变量}}"
            @update:model-value="update({ content: $event }, 'text-content')"
          />
          <div class="form-section-title"><span>文本样式</span></div>
          <div class="form-grid">
            <label class="form-field">
              <span>字号（pt，0 = 继承）</span>
              <input
                type="number"
                min="0"
                max="72"
                step="0.5"
                :value="readNumber(style.font_size, 0)"
                :disabled="readonly"
                @input="updateStyleNumber('font_size', $event)"
              />
              <small
                v-if="numberError(readNumber(style.font_size, 0), { min: 0, max: 72, label: '字号', unit: ' pt' })"
                class="form-error"
                role="alert"
              >
                {{ numberError(readNumber(style.font_size, 0), { min: 0, max: 72, label: '字号', unit: ' pt' }) }}
              </small>
            </label>
            <label class="form-field">
              <span>对齐</span>
              <select
                :value="stringOf(style.align)"
                :disabled="readonly"
                @change="updateStyleString('align', $event)"
              >
                <option value="">继承</option>
                <option v-for="option in ALIGN_OPTIONS" :key="option.value" :value="option.value">
                  {{ option.label }}
                </option>
              </select>
            </label>
            <label class="form-check">
              <input
                type="checkbox"
                :checked="boolOf(style.bold)"
                :disabled="readonly"
                @change="updateStyleBoolean('bold', $event)"
              />
              加粗
            </label>
            <label class="form-check">
              <input
                type="checkbox"
                :checked="boolOf(style.italic)"
                :disabled="readonly"
                @change="updateStyleBoolean('italic', $event)"
              />
              斜体
            </label>
            <label class="form-field form-field--full">
              <span>文字颜色</span>
              <div class="inspector-color">
                <input
                  type="color"
                  class="inspector-color-pick"
                  :value="stringOf(style.color, '#333333')"
                  :disabled="readonly"
                  aria-label="选择文字颜色"
                  @input="updateStyleString('color', $event)"
                />
                <input
                  type="text"
                  maxlength="9"
                  :value="stringOf(style.color)"
                  :disabled="readonly"
                  placeholder="#333333"
                  :aria-invalid="colorError(style.color, { label: '文字颜色' }) ? 'true' : undefined"
                  @input="updateStyleString('color', $event)"
                />
              </div>
              <small v-if="colorError(style.color, { label: '文字颜色' })" class="form-error" role="alert">
                {{ colorError(style.color, { label: '文字颜色' }) }}
              </small>
            </label>
          </div>
        </template>

        <template v-else-if="blockType === 'image'">
          <label class="form-field">
            <span>快捷来源</span>
            <select
              :value="imageSourceKnown ? imageSourceValue : ''"
              :disabled="readonly"
              @change="onImageSourceSelect"
            >
              <option value="">自定义 / 变量</option>
              <option v-for="option in imageSourceOptions" :key="option.value" :value="option.value">
                {{ option.label }}（{{ option.value }}）
              </option>
            </select>
          </label>
          <VariableTextField
            label="图片来源"
            image-mode
            :model-value="stringOf(block.source)"
            :readonly="readonly"
            :company-assets="companyAssets"
            placeholder="company.logo 或 data:image/..."
            @update:model-value="update({ source: $event }, 'image-source')"
          />
          <div class="form-grid">
            <label class="form-field">
              <span>宽度</span>
              <input
                type="number"
                min="0"
                max="500"
                step="1"
                :value="readNumber(block.width, 0)"
                :disabled="readonly"
                @input="updateNumber('width', $event)"
              />
              <small v-if="numberError(readNumber(block.width, 0), { min: 0, max: 500, label: '宽度' })" class="form-error" role="alert">
                {{ numberError(readNumber(block.width, 0), { min: 0, max: 500, label: '宽度' }) }}
              </small>
            </label>
            <label class="form-field">
              <span>高度</span>
              <input
                type="number"
                min="0"
                max="500"
                step="1"
                :value="readNumber(block.height, 0)"
                :disabled="readonly"
                @input="updateNumber('height', $event)"
              />
              <small v-if="numberError(readNumber(block.height, 0), { min: 0, max: 500, label: '高度' })" class="form-error" role="alert">
                {{ numberError(readNumber(block.height, 0), { min: 0, max: 500, label: '高度' }) }}
              </small>
            </label>
            <label class="form-field">
              <span>缩放方式</span>
              <select :value="stringOf(block.fit)" :disabled="readonly" @change="updateString('fit', $event)">
                <option value="">默认</option>
                <option value="contain">完整显示（contain）</option>
                <option value="cover">铺满裁切（cover）</option>
                <option value="fill">拉伸填充（fill）</option>
              </select>
            </label>
          </div>
        </template>

        <template v-else-if="blockType === 'row'">
          <div class="form-grid">
            <label class="form-field">
              <span>间距</span>
              <input
                type="number"
                min="0"
                max="100"
                step="1"
                :value="readNumber(block.gap, 0)"
                :disabled="readonly"
                @input="updateNumber('gap', $event)"
              />
              <small v-if="numberError(readNumber(block.gap, 0), { min: 0, max: 100, label: '间距' })" class="form-error" role="alert">
                {{ numberError(readNumber(block.gap, 0), { min: 0, max: 100, label: '间距' }) }}
              </small>
            </label>
            <label class="form-field">
              <span>对齐</span>
              <select :value="stringOf(block.align)" :disabled="readonly" @change="updateString('align', $event)">
                <option value="">默认</option>
                <option v-for="option in ALIGN_OPTIONS" :key="option.value" :value="option.value">
                  {{ option.label }}
                </option>
              </select>
            </label>
          </div>
          <div class="form-section-title"><span>分栏</span></div>
          <RowColumnEditor
            :key="locationKey"
            :model-value="columns"
            :readonly="readonly"
            @update:model-value="onRowColumns"
            @select-column-list="selectRowColumn"
          />
        </template>

        <template v-else-if="blockType === 'column'">
          <label class="form-field">
            <span>列宽</span>
            <input
              type="text"
              maxlength="20"
              :value="stringOf(block.width)"
              :disabled="readonly"
              placeholder="如 50%"
              :aria-invalid="cssLengthError(stringOf(block.width), '列宽') ? 'true' : undefined"
              @input="updateString('width', $event)"
            />
            <small v-if="cssLengthError(stringOf(block.width), '列宽')" class="form-error" role="alert">
              {{ cssLengthError(stringOf(block.width), '列宽') }}
            </small>
          </label>
          <p class="inspector-note">该分栏包含 {{ childCount }} 个子区块。</p>
          <button type="button" class="ghost-button small-button" @click="selectChildList">
            选择子区块列表
          </button>
        </template>

        <template v-else-if="blockType === 'spacer'">
          <label class="form-field">
            <span>高度</span>
            <input
              type="number"
              min="0"
              max="500"
              step="1"
              :value="readNumber(block.height, 0)"
              :disabled="readonly"
              @input="updateNumber('height', $event)"
            />
            <small v-if="numberError(readNumber(block.height, 0), { min: 0, max: 500, label: '高度' })" class="form-error" role="alert">
              {{ numberError(readNumber(block.height, 0), { min: 0, max: 500, label: '高度' }) }}
            </small>
          </label>
        </template>

        <template v-else-if="blockType === 'divider'">
          <div class="form-grid">
            <label class="form-field">
              <span>颜色</span>
              <div class="inspector-color">
                <input
                  type="color"
                  class="inspector-color-pick"
                  :value="stringOf(block.color, '#d0d7de')"
                  :disabled="readonly"
                  aria-label="选择分隔线颜色"
                  @input="updateString('color', $event)"
                />
                <input
                  type="text"
                  maxlength="9"
                  :value="stringOf(block.color)"
                  :disabled="readonly"
                  placeholder="#d0d7de"
                  :aria-invalid="colorError(block.color, { label: '分隔线颜色' }) ? 'true' : undefined"
                  @input="updateString('color', $event)"
                />
              </div>
              <small v-if="colorError(block.color, { label: '分隔线颜色' })" class="form-error" role="alert">
                {{ colorError(block.color, { label: '分隔线颜色' }) }}
              </small>
            </label>
            <label class="form-field">
              <span>粗细</span>
              <input
                type="number"
                min="0"
                max="10"
                step="0.5"
                :value="readNumber(block.thickness, 0.5)"
                :disabled="readonly"
                @input="updateNumber('thickness', $event)"
              />
              <small v-if="numberError(readNumber(block.thickness, 0.5), { min: 0, max: 10, label: '粗细' })" class="form-error" role="alert">
                {{ numberError(readNumber(block.thickness, 0.5), { min: 0, max: 10, label: '粗细' }) }}
              </small>
            </label>
          </div>
        </template>

        <template v-else-if="blockType === 'table'">
          <div class="form-grid">
            <label class="form-field">
              <span>数据来源</span>
              <select :value="stringOf(block.source)" :disabled="readonly" @change="updateString('source', $event)">
                <option value="">请选择来源</option>
                <option v-for="option in TABLE_SOURCES" :key="option.value" :value="option.value">
                  {{ option.label }}（{{ option.value }}）
                </option>
              </select>
            </label>
            <label class="form-field">
              <span>行高</span>
              <input
                type="number"
                min="0"
                max="100"
                step="1"
                :value="readNumber(block.row_height, 0)"
                :disabled="readonly"
                @input="updateNumber('row_height', $event)"
              />
              <small v-if="numberError(readNumber(block.row_height, 0), { min: 0, max: 100, label: '行高' })" class="form-error" role="alert">
                {{ numberError(readNumber(block.row_height, 0), { min: 0, max: 100, label: '行高' }) }}
              </small>
            </label>
            <label class="form-check form-field--full">
              <input
                type="checkbox"
                :checked="boolOf(block.header_repeat)"
                :disabled="readonly"
                @change="updateBoolean('header_repeat', $event)"
              />
              跨页时重复表头
            </label>
          </div>
          <div class="form-section-title"><span>表格列</span></div>
          <TableColumnEditor
            :key="locationKey"
            :model-value="columns"
            :source="stringOf(block.source)"
            :readonly="readonly"
            @update:model-value="onTableColumns"
          />
        </template>

        <template v-else-if="blockType === 'signature'">
          <label class="form-field">
            <span>高度</span>
            <input
              type="number"
              min="0"
              max="500"
              step="1"
              :value="readNumber(block.height, 0)"
              :disabled="readonly"
              @input="updateNumber('height', $event)"
            />
            <small v-if="numberError(readNumber(block.height, 0), { min: 0, max: 500, label: '高度' })" class="form-error" role="alert">
              {{ numberError(readNumber(block.height, 0), { min: 0, max: 500, label: '高度' }) }}
            </small>
          </label>
          <div class="signature-grid">
            <section v-for="side in SIGNATURE_SIDES" :key="side" class="signature-slot">
              <header>
                <span>{{ side === 'left' ? '左侧签章' : '右侧签章' }}</span>
                <button
                  v-if="!readonly && hasSignatureSlot(side)"
                  type="button"
                  class="ghost-button small-button"
                  @click="removeSignatureSlot(side)"
                >
                  移除
                </button>
              </header>
              <template v-if="hasSignatureSlot(side)">
                <VariableTextField
                  label="标签"
                  :model-value="stringOf(signatureSlot(side).label)"
                  :readonly="readonly"
                  @update:model-value="updateSignature(side, 'label', $event)"
                />
                <VariableTextField
                  label="图片"
                  image-mode
                  :model-value="stringOf(signatureSlot(side).image)"
                  :readonly="readonly"
                  :company-assets="companyAssets"
                  @update:model-value="updateSignature(side, 'image', $event)"
                />
              </template>
              <button
                v-else-if="!readonly"
                type="button"
                class="ghost-button small-button"
                @click="addSignatureSlot(side)"
              >
                添加{{ side === 'left' ? '左侧' : '右侧' }}签章
              </button>
            </section>
          </div>
        </template>

        <template v-else-if="blockType === 'page_number'">
          <VariableTextField
            label="页码格式"
            :model-value="stringOf(block.format)"
            :readonly="readonly"
            :maxlength="10000"
            placeholder="第 {{page.current}} / {{page.total}} 页"
            @update:model-value="update({ format: $event }, 'page-number-format')"
          />
          <p class="form-hint">页码渲染在页脚预留区域；可在“页面与主题”调整页脚参考线。</p>
        </template>

        <template v-else-if="blockType === 'watermark'">
          <VariableTextField
            label="水印文字"
            :model-value="stringOf(block.text)"
            :readonly="readonly"
            :maxlength="200"
            @update:model-value="update({ text: $event }, 'watermark-text')"
          />
          <div class="form-grid">
            <label class="form-field">
              <span>不透明度</span>
              <input
                type="number"
                min="0"
                max="1"
                step="0.05"
                :value="readNumber(block.opacity, 0.1)"
                :disabled="readonly"
                @input="updateNumber('opacity', $event)"
              />
              <small v-if="numberError(readNumber(block.opacity, 0.1), { min: 0, max: 1, label: '不透明度' })" class="form-error" role="alert">
                {{ numberError(readNumber(block.opacity, 0.1), { min: 0, max: 1, label: '不透明度' }) }}
              </small>
            </label>
            <label class="form-field">
              <span>角度</span>
              <input
                type="number"
                min="-360"
                max="360"
                step="1"
                :value="readNumber(block.angle, -30)"
                :disabled="readonly"
                @input="updateNumber('angle', $event)"
              />
              <small v-if="numberError(readNumber(block.angle, -30), { min: -360, max: 360, label: '角度', unit: '°' })" class="form-error" role="alert">
                {{ numberError(readNumber(block.angle, -30), { min: -360, max: 360, label: '角度', unit: '°' }) }}
              </small>
            </label>
          </div>
        </template>

        <template v-else-if="blockType === 'barcode'">
          <VariableTextField
            label="内容"
            :model-value="stringOf(block.content)"
            :readonly="readonly"
            :maxlength="256"
            placeholder="{{document.no}}"
            @update:model-value="update({ content: $event }, 'barcode-content')"
          />
          <div class="form-grid">
            <label class="form-field">
              <span>条形码类型</span>
              <select :value="stringOf(block.barcode_type, 'CODE128')" :disabled="readonly" @change="updateString('barcode_type', $event)">
                <option value="CODE128">CODE128</option>
                <option value="CODE39">CODE39</option>
                <option value="EAN13">EAN13（12 或 13 位数字）</option>
              </select>
            </label>
            <label class="form-check">
              <input
                type="checkbox"
                :checked="boolOf(block.show_text, true)"
                :disabled="readonly"
                @change="updateBoolean('show_text', $event)"
              />
              显示可读文字
            </label>
            <label class="form-field">
              <span>宽度（mm）</span>
              <input
                type="number"
                min="0"
                max="120"
                step="1"
                :value="readNumber(block.width, 0)"
                :disabled="readonly"
                placeholder="0 = 默认"
                @input="updateNumber('width', $event)"
              />
              <small v-if="barcodeSizeError(block.width, '宽度')" class="form-error" role="alert">
                {{ barcodeSizeError(block.width, '宽度') }}
              </small>
            </label>
            <label class="form-field">
              <span>高度（mm）</span>
              <input
                type="number"
                min="0"
                max="120"
                step="1"
                :value="readNumber(block.height, 0)"
                :disabled="readonly"
                placeholder="0 = 默认"
                @input="updateNumber('height', $event)"
              />
              <small v-if="barcodeSizeError(block.height, '高度')" class="form-error" role="alert">
                {{ barcodeSizeError(block.height, '高度') }}
              </small>
            </label>
          </div>
        </template>

        <template v-else-if="blockType === 'qrcode'">
          <VariableTextField
            label="内容"
            :model-value="stringOf(block.content)"
            :readonly="readonly"
            :maxlength="1024"
            placeholder="{{document.no}}"
            @update:model-value="update({ content: $event }, 'qrcode-content')"
          />
          <div class="form-grid">
            <label class="form-field">
              <span>宽度（mm）</span>
              <input
                type="number"
                min="0"
                max="120"
                step="1"
                :value="readNumber(block.width, 0)"
                :disabled="readonly"
                placeholder="0 = 默认"
                @input="updateNumber('width', $event)"
              />
              <small v-if="barcodeSizeError(block.width, '宽度')" class="form-error" role="alert">
                {{ barcodeSizeError(block.width, '宽度') }}
              </small>
            </label>
            <label class="form-field">
              <span>高度（mm）</span>
              <input
                type="number"
                min="0"
                max="120"
                step="1"
                :value="readNumber(block.height, 0)"
                :disabled="readonly"
                placeholder="0 = 默认"
                @input="updateNumber('height', $event)"
              />
              <small v-if="barcodeSizeError(block.height, '高度')" class="form-error" role="alert">
                {{ barcodeSizeError(block.height, '高度') }}
              </small>
            </label>
          </div>
        </template>

        <template v-else-if="blockType === 'page_break'">
          <p class="inspector-note">分页符会在此处结束当前页，后续内容从新页开始。</p>
        </template>
      </template>
    </template>
  </aside>
</template>

<style scoped>
.template-inspector {
  display: flex;
  min-height: 0;
  flex-direction: column;
  gap: 12px;
  padding: 14px;
  overflow-y: auto;
  background: var(--surface);
}

.inspector-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.inspector-eyebrow {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.55rem;
  font-weight: 700;
  letter-spacing: 0.12em;
  text-transform: uppercase;
}

.inspector-head h2 {
  margin: 3px 0 0;
  color: var(--ink-strong);
  font-size: 0.95rem;
}

.inspector-path {
  margin: 3px 0 0;
  overflow: hidden;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.inspector-actions {
  display: flex;
  flex: 0 0 auto;
  flex-wrap: wrap;
  gap: 4px;
}

.inspector-empty {
  padding: 16px;
  border: 1px dashed var(--line-strong);
  border-radius: var(--radius-lg);
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-size: 0.72rem;
  text-align: center;
}

.inspector-note {
  margin: 0;
  color: var(--ink-muted);
  font-size: 0.7rem;
  line-height: 1.45;
}

.inspector-color {
  display: flex;
  gap: 6px;
}

.inspector-color-pick {
  width: 38px;
  height: 34px;
  flex: 0 0 auto;
  padding: 2px;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background: var(--surface-raised);
  cursor: pointer;
}

.inspector-color input[type='text'] {
  flex: 1;
  min-width: 0;
}

.signature-grid {
  display: grid;
  gap: 8px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.signature-slot {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 6px;
  padding: 9px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.signature-slot header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

@media (max-width: 720px) {
  .signature-grid {
    grid-template-columns: 1fr;
  }
}
</style>
