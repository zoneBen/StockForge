<script setup lang="ts">
/**
 * Left-pane layer tab: a compact selectable list plus the existing
 * `TemplateLayerEditor` table/modal. Add/edit/delete stays in the editor; this
 * wrapper only forwards the layer list and selection to the shell.
 */

import type { CompanyAsset } from '@/api/companyAssets';
import TemplateLayerEditor from '../TemplateLayerEditor.vue';
import {
  layerContentLabel,
  layerPageLabel,
  layerSizeLabel,
  layerTypeLabel,
  type PrintLayer,
} from '../templateLayers';

const props = defineProps<{
  layers: PrintLayer[];
  readonly: boolean;
  companyAssets: CompanyAsset[];
  companyAssetsLoading: boolean;
  companyAssetsError: string | null;
  selectedId: string | null;
  page: unknown;
}>();

const emit = defineEmits<{
  'update:layers': [layers: PrintLayer[]];
  select: [id: string];
}>();
</script>

<template>
  <div class="layers-panel">
    <div class="layers-head">
      <span class="layers-title">图层 · {{ props.layers.length }}</span>
      <span class="layers-hint">可在画布上直接拖动</span>
    </div>

    <div v-if="props.layers.length === 0" class="layers-empty">
      尚无图层。使用下方按钮添加条形码、二维码、图片或签章。
    </div>
    <ul v-else class="layers-list">
      <li v-for="layer in props.layers" :key="layer.id">
        <button
          type="button"
          class="layer-row"
          :class="{ 'is-selected': layer.id === props.selectedId }"
          @click="emit('select', layer.id)"
        >
          <span class="layer-type" :class="`layer-type--${layer.type}`">
            {{ layerTypeLabel(layer.type) }}
          </span>
          <span class="layer-main">
            <span class="layer-content">{{ layerContentLabel(layer) }}</span>
            <span class="layer-meta">
              {{ layerPageLabel(layer.page) }} · {{ layerSizeLabel(layer) }}
            </span>
          </span>
          <span class="layer-id">{{ layer.id }}</span>
        </button>
      </li>
    </ul>

    <p class="layers-tip">
      选中图层后可在右侧属性面板精确编辑；在画布上拖动图层即可调整位置，松开后写入撤销记录。
    </p>

    <TemplateLayerEditor
      :layers="props.layers"
      :readonly="props.readonly"
      :company-assets="props.companyAssets"
      :company-assets-loading="props.companyAssetsLoading"
      :company-assets-error="props.companyAssetsError"
      :page="props.page"
      :selected-id="props.selectedId ?? undefined"
      @update:layers="emit('update:layers', $event)"
      @select="emit('select', $event)"
    />
  </div>
</template>

<style scoped>
.layers-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px 14px 20px;
}

.layers-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.layers-title {
  color: var(--ink-strong);
  font-size: 0.72rem;
  font-weight: 650;
}

.layers-hint {
  color: var(--ink-faint);
  font-size: 0.56rem;
}

.layers-empty {
  padding: 10px;
  border: 1px dashed var(--line-strong);
  border-radius: 5px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-size: 0.62rem;
  text-align: center;
}

.layers-list {
  display: flex;
  flex-direction: column;
  gap: 3px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.layer-row {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 7px;
  padding: 5px 7px;
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--surface-raised);
  color: var(--ink-muted);
  cursor: pointer;
  text-align: left;
}

.layer-row:hover {
  border-color: var(--forge-orange);
  background: var(--forge-orange-wash);
}

.layer-row.is-selected {
  border-color: var(--forge-orange);
  background: var(--forge-orange-wash);
  box-shadow: 0 0 0 1px var(--forge-orange) inset;
}

.layer-type {
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--surface-muted);
  color: var(--ink-muted);
  font-size: 0.55rem;
  font-weight: 650;
  white-space: nowrap;
}

.layer-type--barcode {
  background: var(--forge-orange-soft);
  color: var(--forge-orange-deep);
}

.layer-type--qrcode {
  background: var(--success-wash);
  color: var(--success);
}

.layer-type--image {
  background: var(--warning-wash);
  color: var(--warning);
}

.layer-type--seal {
  background: var(--danger-wash);
  color: var(--danger);
}

.layer-main {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 1px;
}

.layer-content {
  overflow: hidden;
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.layer-meta {
  color: var(--ink-faint);
  font-size: 0.54rem;
}

.layer-id {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.52rem;
}

.layers-tip {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.56rem;
  line-height: 1.5;
}
</style>
