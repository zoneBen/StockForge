<script setup lang="ts">
/**
 * Paper canvas: renders the flow block tree inside page/margin guides and the
 * overlay layers above it. Zoom is either a fixed factor or fit-to-width; the
 * paper is laid out at 96 CSS DPI and scaled with a CSS transform.
 */

import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import type { CompanyAsset } from '@/api/companyAssets';
import { useTemplateEditorContext } from './useTemplateEditorContext';
import BlockListView from './canvas/BlockListView.vue';
import LayerOverlay from './canvas/LayerOverlay.vue';
import { countBlocks } from './templateBlocks';
import {
  mmToPx,
  pageBoundsMm,
  type PageBoundsMm,
  type PrintLayer,
} from '../templateLayers';

const props = withDefaults(
  defineProps<{
    zoom: number | 'fit';
    readonly: boolean;
    selectedLayerId: string | null;
    companyAssets: CompanyAsset[];
    companyAssetsLoading: boolean;
    showZoomControls?: boolean;
  }>(),
  { showZoomControls: true },
);

const emit = defineEmits<{
  'update:zoom': [value: number | 'fit'];
  'select-layer': [id: string | null];
}>();

const ZOOM_OPTIONS = [0.5, 1, 1.5] as const;

const context = useTemplateEditorContext();

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function numberOr(value: unknown, fallback: number): number {
  const parsed =
    typeof value === 'number'
      ? value
      : typeof value === 'string' && value.trim()
        ? Number(value)
        : Number.NaN;
  return Number.isFinite(parsed) ? parsed : fallback;
}

const page = computed<Record<string, unknown>>(() => {
  const raw = context.model.value.page;
  return isRecord(raw) ? raw : {};
});

const bounds = computed<PageBoundsMm>(() => pageBoundsMm(page.value));

const pageWidthPx = computed(() => mmToPx(bounds.value.width));
const pageHeightPx = computed(() => mmToPx(bounds.value.height));

const margins = computed(() => {
  const raw = isRecord(page.value.margin) ? page.value.margin : {};
  return {
    top: mmToPx(numberOr(raw.top, 15)),
    right: mmToPx(numberOr(raw.right, 15)),
    bottom: mmToPx(numberOr(raw.bottom, 15)),
    left: mmToPx(numberOr(raw.left, 15)),
  };
});

const flowStyle = computed<Record<string, string>>(() => ({
  top: `${margins.value.top}px`,
  right: `${margins.value.right}px`,
  bottom: `${margins.value.bottom}px`,
  left: `${margins.value.left}px`,
}));

const stage = ref<HTMLElement | null>(null);
const stageWidth = ref(0);
let observer: ResizeObserver | null = null;

onMounted(() => {
  const host = stage.value;
  if (!host) {
    return;
  }
  stageWidth.value = host.clientWidth;
  if (typeof ResizeObserver !== 'undefined') {
    observer = new ResizeObserver((entries) => {
      const entry = entries[0];
      if (entry) {
        stageWidth.value = entry.contentRect.width;
      }
    });
    observer.observe(host);
  }
});

onBeforeUnmount(() => {
  observer?.disconnect();
  observer = null;
});

const fitScale = computed(() => {
  const width = pageWidthPx.value;
  if (width <= 0) {
    return 1;
  }
  const available = Math.max(stageWidth.value - 64, 220);
  return Math.min(1.5, Math.max(0.2, available / width));
});

const scale = computed(() => (props.zoom === 'fit' ? fitScale.value : props.zoom));

const scaledSize = computed(() => ({
  width: `${Math.round(pageWidthPx.value * scale.value)}px`,
  height: `${Math.round(pageHeightPx.value * scale.value)}px`,
}));

const paperStyle = computed(() => ({
  width: `${pageWidthPx.value}px`,
  height: `${pageHeightPx.value}px`,
  transform: `scale(${scale.value})`,
}));

const zoomPercent = computed(() => `${Math.round(scale.value * 100)}%`);

const blockCount = computed(() => countBlocks(context.model.value));
const layerCount = computed(() => context.layers.value.length);

function clearSelection(): void {
  context.select(null);
  emit('select-layer', null);
}

function onPaperClick(event: MouseEvent): void {
  const target = event.target as HTMLElement | null;
  if (target?.closest('[data-block-index]') || target?.closest('.layer-overlay')) {
    return;
  }
  clearSelection();
}

function onLayerBegin(id: string): void {
  if (props.readonly) {
    return;
  }
  context.beginLayerEdit(id);
}

function onLayerLive(id: string, patch: Partial<PrintLayer>): void {
  if (props.readonly) {
    return;
  }
  const layer = context.getLayers().find((item) => item.id === id);
  if (layer) {
    context.updateLayerLive({ ...layer, ...patch });
  }
}

function onLayerCommit(id: string, patch: Partial<PrintLayer>): void {
  if (props.readonly) {
    return;
  }
  const layer = context.getLayers().find((item) => item.id === id);
  if (layer) {
    context.updateLayerLive({ ...layer, ...patch });
  }
  context.commitLayerEdit();
}

function onLayerCancel(): void {
  context.cancelLayerEdit();
}
</script>

<template>
  <div class="canvas-shell">
    <div ref="stage" class="canvas-viewport" @click.self="clearSelection">
      <div class="canvas-scaled" :style="scaledSize">
        <div class="paper" :style="paperStyle" @click="onPaperClick">
          <div class="margin-guide" :style="flowStyle" aria-hidden="true" />

          <div class="page-flow" :style="flowStyle" @click.self="clearSelection">
            <BlockListView
              :path="[]"
              :parent-type="null"
              :depth="1"
              :company-assets="companyAssets"
              :company-assets-loading="companyAssetsLoading"
              empty-hint="画布为空：从左侧区块面板选择或拖入内容"
            />
          </div>

          <LayerOverlay
            v-for="layer in context.layers.value"
            :key="layer.id"
            :layer="layer"
            :bounds="bounds"
            :selected="layer.id === selectedLayerId"
            :readonly="readonly"
            :zoom="scale"
            @select="emit('select-layer', $event)"
            @begin="onLayerBegin(layer.id)"
            @live="onLayerLive(layer.id, $event)"
            @commit="onLayerCommit(layer.id, $event)"
            @cancel="onLayerCancel"
          />
        </div>
      </div>
    </div>

    <div class="canvas-meta">
      <span>{{ bounds.width }} × {{ bounds.height }} mm</span>
      <span>{{ blockCount }} 区块 · {{ layerCount }} 图层</span>
      <span class="canvas-scale">{{ zoomPercent }}</span>
    </div>

    <div v-if="showZoomControls" class="canvas-zoom">
      <button
        v-for="option in ZOOM_OPTIONS"
        :key="option"
        type="button"
        class="zoom-button"
        :class="{ 'is-active': zoom === option }"
        @click="emit('update:zoom', option)"
      >
        {{ Math.round(option * 100) }}%
      </button>
      <button
        type="button"
        class="zoom-button"
        :class="{ 'is-active': zoom === 'fit' }"
        @click="emit('update:zoom', 'fit')"
      >
        适应
      </button>
    </div>
  </div>
</template>

<style scoped>
.canvas-shell {
  position: relative;
  display: flex;
  height: 100%;
  min-height: 0;
  flex-direction: column;
  background:
    radial-gradient(circle at 20% 0%, rgba(43, 90, 156, 0.05), transparent 45%),
    var(--paper-deep);
}

.canvas-viewport {
  display: flex;
  min-height: 0;
  flex: 1;
  align-items: flex-start;
  justify-content: center;
  padding: 28px 24px 44px;
  overflow: auto;
}

.canvas-scaled {
  position: relative;
  flex: 0 0 auto;
}

.paper {
  position: absolute;
  top: 0;
  left: 0;
  border: 1px solid var(--line-strong);
  border-radius: 2px;
  background: #ffffff;
  box-shadow:
    0 1px 2px rgba(15, 23, 42, 0.08),
    0 18px 38px rgba(15, 23, 42, 0.12);
  transform-origin: top left;
  overflow: hidden;
}

.margin-guide {
  position: absolute;
  border: 1px dashed rgba(43, 90, 156, 0.24);
  border-radius: 2px;
  pointer-events: none;
}

.page-flow {
  position: absolute;
  overflow: hidden;
}

.canvas-meta {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 5px 14px;
  border-top: 1px solid var(--line);
  background: var(--surface-raised);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.55rem;
  letter-spacing: 0.05em;
}

.canvas-scale {
  margin-left: auto;
  color: var(--ink-muted);
}

.canvas-zoom {
  position: absolute;
  right: 18px;
  bottom: 34px;
  display: flex;
  gap: 3px;
  padding: 3px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--surface-raised);
  box-shadow: var(--shadow-sm);
}

.zoom-button {
  padding: 3px 7px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--ink-muted);
  cursor: pointer;
  font-family: var(--font-mono);
  font-size: 0.55rem;
}

.zoom-button:hover {
  background: var(--surface-muted);
}

.zoom-button.is-active {
  background: var(--forge-orange);
  color: var(--ink-inverse);
}
</style>
