<script setup lang="ts">
import { computed, ref } from 'vue';
import type { CompanyAsset } from '@/api/companyAssets';
import {
  COMPANY_LOGO_LABEL,
  COMPANY_LOGO_SOURCE,
  PRINT_BARCODE_TYPE_OPTIONS,
  PRINT_LAYER_PAGE_OPTIONS,
  createDefaultLayer,
  layerContentLabel,
  layerOpacityLabel,
  layerPageLabel,
  layerRotationLabel,
  layerSizeLabel,
  layerTypeLabel,
  pageBoundsMm,
  validateLayer,
  type PrintBarcodeType,
  type PrintLayer,
  type PrintLayerPage,
  type PrintLayerType,
} from './templateLayers';

const props = defineProps<{
  layers: PrintLayer[];
  readonly?: boolean;
  companyAssets: CompanyAsset[];
  companyAssetsLoading: boolean;
  companyAssetsError?: string | null;
  /** Optional page spec used to bound layer positions/sizes to the paper. */
  page?: unknown;
  /** Highlighted layer id (reported by the canvas/inspector selection). */
  selectedId?: string;
}>();

const emit = defineEmits<{
  'update:layers': [layers: PrintLayer[]];
  change: [];
  select: [id: string];
}>();

const bounds = computed(() => pageBoundsMm(props.page));

/**
 * The modal edits a draft with required string fields; `fromDraft` drops the
 * fields that do not belong to the selected layer type before saving.
 */
interface LayerDraft {
  id: string;
  type: PrintLayerType;
  page: PrintLayerPage;
  x: number;
  y: number;
  width: number;
  height: number;
  opacity: number;
  rotation: number;
  content: string;
  barcode_type: PrintBarcodeType;
  show_text: boolean;
  source: string;
}

const layerEditorOpen = ref(false);
const layerEditingIndex = ref<number | null>(null);
const layerDraft = ref<LayerDraft>(toDraft(createDefaultLayer('barcode')));
const layerFieldErrors = ref<Record<string, string>>({});
const layerError = ref<string | null>(null);

const layerCount = computed(() => props.layers.length);
const draftTypeLabel = computed(() => layerTypeLabel(layerDraft.value.type));
const isFreeSizeDraft = computed(
  () => layerDraft.value.type === 'image' || layerDraft.value.type === 'seal',
);
const draftImageMissing = computed(() => {
  const source = layerDraft.value.source.trim();
  return (
    Boolean(source) &&
    source !== COMPANY_LOGO_SOURCE &&
    !props.companyAssets.some((asset) => companyAssetValue(asset.code) === source)
  );
});

function toDraft(layer: PrintLayer): LayerDraft {
  return {
    id: layer.id,
    type: layer.type,
    page: layer.page,
    x: layer.x,
    y: layer.y,
    width: layer.width,
    height: layer.height,
    opacity: layer.opacity,
    rotation: layer.rotation,
    content: layer.content ?? '',
    barcode_type: layer.barcode_type ?? 'CODE128',
    show_text: layer.show_text ?? true,
    source: layer.source ?? '',
  };
}

/** Numeric inputs may hold '' or a numeric string while being edited. */
function numeric(value: unknown, fallback: number): number {
  const parsed = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(parsed) ? parsed : fallback;
}

function fromDraft(draft: LayerDraft): PrintLayer {
  const layer: PrintLayer = {
    id: draft.id,
    type: draft.type,
    page: draft.page,
    x: numeric(draft.x, 0),
    y: numeric(draft.y, 0),
    width: numeric(draft.width, 0),
    height: numeric(draft.height, 0),
    opacity: numeric(draft.opacity, 1),
    rotation: numeric(draft.rotation, 0),
  };
  if (draft.type === 'barcode') {
    layer.content = draft.content.trim();
    layer.barcode_type = draft.barcode_type;
    layer.show_text = draft.show_text;
  } else if (draft.type === 'qrcode') {
    layer.content = draft.content.trim();
  } else if (draft.type === 'image') {
    layer.source = draft.source.trim();
  }
  return layer;
}

function companyAssetValue(assetCode: string): string {
  return `company.asset.${assetCode}`;
}

function companyAssetLabel(asset: CompanyAsset): string {
  return `${asset.name}（${companyAssetValue(asset.code)}）`;
}

function openLayerEditor(type: PrintLayerType, index: number | null): void {
  if (props.readonly) {
    return;
  }
  layerError.value = null;
  layerFieldErrors.value = {};
  layerEditingIndex.value = index;
  layerDraft.value =
    index === null ? toDraft(createDefaultLayer(type, props.layers)) : toDraft(props.layers[index]);
  layerEditorOpen.value = true;
}

function addLayer(type: PrintLayerType): void {
  openLayerEditor(type, null);
}

function editLayer(index: number): void {
  const layer = props.layers[index];
  if (layer) {
    openLayerEditor(layer.type, index);
  }
}

function closeLayerEditor(): void {
  layerEditorOpen.value = false;
  layerEditingIndex.value = null;
  layerFieldErrors.value = {};
  layerError.value = null;
}

function commit(next: PrintLayer[]): void {
  emit('update:layers', next);
  emit('change');
}

function saveLayerDraft(): void {
  const layer = fromDraft(layerDraft.value);
  const validation = validateLayer(layer, bounds.value);
  layerFieldErrors.value = validation.errors;
  if (!validation.ok) {
    layerError.value = '请修正图层字段后再保存';
    return;
  }
  const index = layerEditingIndex.value;
  const next =
    index === null
      ? [...props.layers, layer]
      : props.layers.map((item, itemIndex) => (itemIndex === index ? layer : item));
  closeLayerEditor();
  commit(next);
}

function deleteLayer(index: number): void {
  if (props.readonly) {
    return;
  }
  commit(props.layers.filter((_, itemIndex) => itemIndex !== index));
}

function selectLayer(layer: PrintLayer): void {
  emit('select', layer.id);
}
</script>

<template>
  <div class="layer-section">
    <div class="form-section-title">
      <span>图层 · {{ layerCount }} 个</span>
    </div>
    <p class="form-hint">
      图层是叠加在 PDF 上的打印元素，坐标以物理纸张左上角为原点（mm），可重叠正文。
      旧模板中的签章与顶层条形码/二维码/图片会自动迁移到此表；保存后写入
      <code>layers</code>。
    </p>
    <div v-if="!readonly" class="layer-add-bar">
      <button type="button" class="ghost-button small-button" @click="addLayer('barcode')">
        添加条形码
      </button>
      <button type="button" class="ghost-button small-button" @click="addLayer('qrcode')">
        添加二维码
      </button>
      <button type="button" class="ghost-button small-button" @click="addLayer('image')">
        添加图片
      </button>
      <button type="button" class="ghost-button small-button" @click="addLayer('seal')">
        添加签章
      </button>
    </div>

    <div v-if="layers.length === 0" class="layer-empty">
      尚无图层。使用上方按钮添加条形码、二维码、图片或签章。
    </div>
    <div v-else class="layer-table-wrap">
      <table class="layer-table">
        <thead>
          <tr>
            <th>类型</th>
            <th>内容 / 来源</th>
            <th>页面</th>
            <th>X / Y</th>
            <th>尺寸</th>
            <th>旋转</th>
            <th>不透明度</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(layer, index) in layers"
            :key="layer.id"
            :class="{ 'is-selected': layer.id === selectedId }"
            tabindex="0"
            :aria-selected="layer.id === selectedId"
            @click="selectLayer(layer)"
            @keydown.enter.prevent="selectLayer(layer)"
            @keydown.space.prevent="selectLayer(layer)"
          >
            <td>
              <span class="layer-badge" :class="`layer-badge--${layer.type}`">
                {{ layerTypeLabel(layer.type) }}
              </span>
            </td>
            <td class="layer-content">
              <span class="layer-content-text">{{ layerContentLabel(layer) }}</span>
              <small v-if="layer.type === 'barcode'" class="layer-subtle">
                {{ layer.barcode_type ?? 'CODE128' }}
              </small>
            </td>
            <td>{{ layerPageLabel(layer.page) }}</td>
            <td class="layer-coords">{{ layer.x }} / {{ layer.y }}</td>
            <td>{{ layerSizeLabel(layer) }}</td>
            <td class="layer-coords">{{ layerRotationLabel(layer) }}</td>
            <td>{{ layerOpacityLabel(layer) }}</td>
            <td class="layer-actions">
              <template v-if="!readonly">
                <button
                  type="button"
                  class="ghost-button small-button"
                  @click.stop="editLayer(index)"
                >
                  编辑
                </button>
                <button
                  type="button"
                  class="danger-button small-button"
                  @click.stop="deleteLayer(index)"
                >
                  删除
                </button>
              </template>
              <span v-else class="layer-subtle">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="layerEditorOpen" class="modal-mask" @click.self="closeLayerEditor">
      <div class="modal-card layer-modal" role="dialog" aria-modal="true">
        <h3>
          {{ layerEditingIndex === null ? '添加' : '编辑' }}{{ draftTypeLabel }}图层
        </h3>
        <p v-if="layerError" class="form-error" role="alert">{{ layerError }}</p>

        <div class="form-grid">
          <label class="form-field">
            <span>页面</span>
            <select v-model="layerDraft.page">
              <option
                v-for="option in PRINT_LAYER_PAGE_OPTIONS"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
              </option>
            </select>
            <small v-if="layerFieldErrors.page" class="form-error">
              {{ layerFieldErrors.page }}
            </small>
          </label>
          <label class="form-field">
            <span>不透明度</span>
            <input
              v-model.number="layerDraft.opacity"
              type="number"
              min="0.1"
              max="1"
              step="0.05"
            />
            <small v-if="layerFieldErrors.opacity" class="form-error">
              {{ layerFieldErrors.opacity }}
            </small>
          </label>
          <label class="form-field">
            <span>旋转（度）</span>
            <input
              v-model.number="layerDraft.rotation"
              type="number"
              min="-180"
              max="180"
              step="1"
              placeholder="0"
            />
            <small v-if="layerFieldErrors.rotation" class="form-error">
              {{ layerFieldErrors.rotation }}
            </small>
            <small v-else class="form-hint">0 度保持条形码 / 二维码水平正向。</small>
          </label>
          <label class="form-field">
            <span>X（mm）</span>
            <input v-model.number="layerDraft.x" type="number" min="0" max="1000" step="1" />
            <small v-if="layerFieldErrors.x" class="form-error">
              {{ layerFieldErrors.x }}
            </small>
          </label>
          <label class="form-field">
            <span>Y（mm）</span>
            <input v-model.number="layerDraft.y" type="number" min="0" max="1000" step="1" />
            <small v-if="layerFieldErrors.y" class="form-error">
              {{ layerFieldErrors.y }}
            </small>
          </label>
          <label class="form-field">
            <span>宽度（mm）</span>
            <input
              v-model.number="layerDraft.width"
              type="number"
              :min="isFreeSizeDraft ? 0 : 5"
              max="200"
              :placeholder="isFreeSizeDraft ? '0 = 按原比例' : ''"
              step="1"
            />
            <small v-if="layerFieldErrors.width" class="form-error">
              {{ layerFieldErrors.width }}
            </small>
          </label>
          <label class="form-field">
            <span>高度（mm）</span>
            <input
              v-model.number="layerDraft.height"
              type="number"
              :min="isFreeSizeDraft ? 0 : 5"
              max="200"
              :placeholder="isFreeSizeDraft ? '0 = 按原比例' : ''"
              step="1"
            />
            <small v-if="layerFieldErrors.height" class="form-error">
              {{ layerFieldErrors.height }}
            </small>
          </label>
        </div>

        <template v-if="layerDraft.type === 'barcode'">
          <div class="form-grid layer-type-fields">
            <label class="form-field">
              <span>条形码类型</span>
              <select v-model="layerDraft.barcode_type">
                <option
                  v-for="option in PRINT_BARCODE_TYPE_OPTIONS"
                  :key="option.value"
                  :value="option.value"
                >
                  {{ option.label }}
                </option>
              </select>
              <small v-if="layerFieldErrors.barcode_type" class="form-error">
                {{ layerFieldErrors.barcode_type }}
              </small>
            </label>
            <label class="form-field">
              <span>内容</span>
              <input
                v-model="layerDraft.content"
                maxlength="256"
                placeholder="{{document.no}}"
              />
              <small v-if="layerFieldErrors.content" class="form-error">
                {{ layerFieldErrors.content }}
              </small>
            </label>
          </div>
          <label class="form-check">
            <input v-model="layerDraft.show_text" type="checkbox" />
            显示可读文字
          </label>
        </template>

        <label v-else-if="layerDraft.type === 'qrcode'" class="form-field layer-type-fields">
          <span>内容</span>
          <input v-model="layerDraft.content" maxlength="1024" placeholder="{{document.no}}" />
          <small v-if="layerFieldErrors.content" class="form-error">
            {{ layerFieldErrors.content }}
          </small>
        </label>

        <label v-else-if="layerDraft.type === 'image'" class="form-field layer-type-fields">
          <span>公司打印图片</span>
          <select v-model="layerDraft.source" :disabled="companyAssetsLoading">
            <option value="">
              {{ companyAssetsLoading ? '读取中…' : '请选择' }}
            </option>
            <option :value="COMPANY_LOGO_SOURCE">{{ COMPANY_LOGO_LABEL }}</option>
            <option
              v-for="asset in companyAssets"
              :key="asset.id"
              :value="companyAssetValue(asset.code)"
            >
              {{ companyAssetLabel(asset) }}
            </option>
            <option v-if="draftImageMissing" :value="layerDraft.source">
              {{ layerDraft.source }}（未找到）
            </option>
          </select>
          <small v-if="layerFieldErrors.source" class="form-error">
            {{ layerFieldErrors.source }}
          </small>
          <small v-if="companyAssetsError" class="form-error">{{ companyAssetsError }}</small>
          <small v-else-if="companyAssets.length === 0" class="form-hint">
            请先在“公司信息 → 打印图片”中添加图片。
          </small>
          <small class="form-hint">宽度留空或填 0 时按原图比例缩放。</small>
        </label>

        <p v-else class="form-hint layer-type-fields">
          签章使用“公司信息”中上传的签章图片；宽度留空或填 0 时按原图比例缩放。
        </p>

        <div class="modal-actions">
          <button type="button" class="ghost-button" @click="closeLayerEditor">取消</button>
          <button type="button" class="primary-button" @click="saveLayerDraft">
            {{ layerEditingIndex === null ? '添加图层' : '保存图层' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.layer-section code {
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--surface-muted);
  font-family: var(--font-mono);
  font-size: 0.66rem;
}

.layer-add-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin: 10px 0 12px;
}

.layer-empty {
  padding: 18px;
  border: 1px dashed var(--line-strong);
  border-radius: 8px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-size: 0.72rem;
  text-align: center;
}

.layer-table-wrap {
  overflow-x: auto;
  border: 1px solid var(--line);
  border-radius: 8px;
}

.layer-table {
  width: 100%;
  min-width: 640px;
  border-collapse: collapse;
  font-size: 0.7rem;
}

.layer-table th,
.layer-table td {
  padding: 9px 10px;
  border-bottom: 1px solid var(--line);
  text-align: left;
  vertical-align: middle;
  white-space: nowrap;
}

.layer-table th {
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  font-weight: 650;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.layer-table tbody tr:last-child td {
  border-bottom: 0;
}

.layer-table tbody tr:hover {
  background: var(--forge-orange-wash);
}

.layer-table tbody tr {
  cursor: pointer;
}

.layer-table tbody tr:focus-visible {
  outline: 2px solid var(--forge-orange);
  outline-offset: -2px;
}

.layer-table tbody tr.is-selected {
  background: var(--forge-orange-soft);
}

.layer-table tbody tr.is-selected:hover {
  background: var(--forge-orange-soft);
}

.layer-content {
  max-width: 210px;
}

.layer-content-text {
  display: block;
  overflow: hidden;
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 0.66rem;
  text-overflow: ellipsis;
}

.layer-subtle {
  display: block;
  color: var(--ink-faint);
  font-size: 0.6rem;
}

.layer-coords {
  font-family: var(--font-mono);
  font-size: 0.66rem;
}

.layer-actions {
  display: flex;
  gap: 6px;
}

.layer-badge {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: 999px;
  background: var(--surface-muted);
  color: var(--ink-muted);
  font-size: 0.62rem;
  font-weight: 650;
}

.layer-badge--barcode {
  background: var(--forge-orange-soft);
  color: var(--forge-orange-deep);
}

.layer-badge--qrcode {
  background: var(--success-wash);
  color: var(--success);
}

.layer-badge--image {
  background: var(--warning-wash);
  color: var(--warning);
}

.layer-badge--seal {
  background: var(--danger-wash);
  color: var(--danger);
}

.layer-type-fields {
  margin-top: 16px;
}

.modal-mask {
  position: fixed;
  inset: 0;
  z-index: 1200;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(15, 23, 42, 0.38);
}

.layer-modal {
  width: min(600px, 96vw);
  max-height: 90vh;
  padding: 24px;
  overflow-y: auto;
  border-radius: 10px;
  background: var(--surface-raised);
  box-shadow: var(--shadow-md);
}

.layer-modal h3 {
  margin: 0 0 18px;
  color: var(--ink-strong);
  font-size: 1rem;
}

.modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 20px;
}
</style>
