<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue';
import {
  layerContentLabel,
  layerTypeLabel,
  type LayerRectMm,
  type PageBoundsMm,
  type PrintLayer,
} from '../../templateLayers';
import {
  RESIZE_CORNERS,
  moveLayerBy,
  pxPerMmFromSheet,
  rectToLayerPatch,
  resizeLayer,
  resolveOverlayBox,
  rotationDegrees,
  type ResizeCorner,
} from './layerGeometry';

const props = withDefaults(
  defineProps<{
    layer: PrintLayer;
    bounds: PageBoundsMm;
    selected?: boolean;
    readonly?: boolean;
    zoom?: number;
  }>(),
  {
    selected: false,
    readonly: false,
    zoom: 1,
  },
);

const emit = defineEmits<{
  select: [id: string];
  begin: [];
  live: [patch: Partial<PrintLayer>];
  commit: [patch: Partial<PrintLayer>];
  cancel: [];
}>();

const rootEl = ref<HTMLElement | null>(null);
const dragging = ref(false);

interface DragState {
  mode: 'move' | 'resize' | 'rotate';
  startX: number;
  startY: number;
  pxPerMm: number;
  startRect: LayerRectMm;
  corner: ResizeCorner | null;
  centerX: number;
  centerY: number;
  pending: Partial<PrintLayer> | null;
}

let drag: DragState | null = null;

const box = computed(() => resolveOverlayBox(props.layer));
const typeLabel = computed(() => layerTypeLabel(props.layer.type));
const contentLabel = computed(() => layerContentLabel(props.layer));
const pageBadge = computed(() => props.layer.page);

const wrapperStyle = computed(() => ({
  left: percent(props.layer.x, props.bounds.width),
  top: percent(props.layer.y, props.bounds.height),
  width: percent(box.value.width, props.bounds.width),
  height: percent(box.value.height, props.bounds.height),
  zIndex: props.selected ? 40 : 12,
  transform: `rotate(${props.layer.rotation}deg)`,
}));

const visualStyle = computed(() => ({
  opacity: String(props.layer.opacity),
}));

function percent(value: number, total: number): string {
  if (!Number.isFinite(value) || !Number.isFinite(total) || total <= 0) {
    return '0%';
  }
  return `${(value / total) * 100}%`;
}

/**
 * Pixels per millimetre of the rendered sheet. `offsetWidth`/`clientWidth`
 * exclude the border and `rect.width / offsetWidth` recovers any CSS zoom.
 */
function measureSheetScale(sheet: HTMLElement | null): number | null {
  if (!sheet || !(props.bounds.width > 0)) {
    return null;
  }
  const rect = sheet.getBoundingClientRect();
  const offsetWidth = sheet.offsetWidth;
  if (!(rect.width > 0) || !(offsetWidth > 0)) {
    return null;
  }
  const contentWidth = sheet.clientWidth * (rect.width / offsetWidth);
  return contentWidth > 0 ? contentWidth / props.bounds.width : null;
}

function select(): void {
  emit('select', props.layer.id);
}

function onBodyPointerDown(event: PointerEvent): void {
  if (event.button !== 0) {
    return;
  }
  event.stopPropagation();
  if (!props.selected) {
    select();
    return;
  }
  if (props.readonly) {
    return;
  }
  beginDrag(event, 'move');
}

function onHandlePointerDown(event: PointerEvent, corner: ResizeCorner): void {
  if (props.readonly || !props.selected) {
    return;
  }
  beginDrag(event, 'resize', corner);
}

function onRotatePointerDown(event: PointerEvent): void {
  if (props.readonly || !props.selected) {
    return;
  }
  beginDrag(event, 'rotate');
}

function beginDrag(
  event: PointerEvent,
  mode: DragState['mode'],
  corner: ResizeCorner | null = null,
): void {
  if (drag) {
    return;
  }
  event.preventDefault();
  event.stopPropagation();

  const root = rootEl.value;
  const sheet = root?.closest('.sf-paper-sheet, .paper') as HTMLElement | null;
  const rootRect = root?.getBoundingClientRect();

  drag = {
    mode,
    startX: event.clientX,
    startY: event.clientY,
    pxPerMm:
      measureSheetScale(sheet) ?? pxPerMmFromSheet(0, props.bounds, props.zoom),
    startRect: {
      x: props.layer.x,
      y: props.layer.y,
      width: box.value.width,
      height: box.value.height,
    },
    corner,
    centerX: rootRect ? rootRect.left + rootRect.width / 2 : event.clientX,
    centerY: rootRect ? rootRect.top + rootRect.height / 2 : event.clientY,
    pending: null,
  };
  dragging.value = true;
  emit('begin');

  if (typeof window === 'undefined') {
    return;
  }
  window.addEventListener('pointermove', onPointerMove);
  window.addEventListener('pointerup', onPointerUp);
  window.addEventListener('pointercancel', onPointerCancel);
  window.addEventListener('keydown', onKeydown);
}

function onPointerMove(event: PointerEvent): void {
  const current = drag;
  if (!current) {
    return;
  }
  event.preventDefault();
  const dx = event.clientX - current.startX;
  const dy = event.clientY - current.startY;

  if (current.mode === 'move') {
    const rect = moveLayerBy(
      current.startRect,
      dx,
      dy,
      current.pxPerMm,
      props.bounds,
      props.layer.type,
    );
    const rounded = rectToLayerPatch(rect);
    current.pending = { x: rounded.x, y: rounded.y };
  } else if (current.mode === 'resize' && current.corner) {
    const rect = resizeLayer(
      current.corner,
      current.startRect,
      dx,
      dy,
      current.pxPerMm,
      props.bounds,
      props.layer.type,
    );
    current.pending = rectToLayerPatch(rect);
  } else if (current.mode === 'rotate') {
    current.pending = {
      rotation: rotationDegrees(
        current.centerX,
        current.centerY,
        event.clientX,
        event.clientY,
        event.shiftKey,
      ),
    };
  }

  if (current.pending) {
    emit('live', current.pending);
  }
}

function onPointerUp(): void {
  const current = drag;
  if (!current) {
    return;
  }
  const patch = current.pending ?? {};
  cleanupDrag();
  emit('commit', patch);
}

function onPointerCancel(): void {
  cancelDrag();
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Escape' || !drag) {
    return;
  }
  event.preventDefault();
  cancelDrag();
}

function cancelDrag(): void {
  if (!drag) {
    return;
  }
  cleanupDrag();
  emit('cancel');
}

function cleanupDrag(): void {
  drag = null;
  dragging.value = false;
  if (typeof window === 'undefined') {
    return;
  }
  window.removeEventListener('pointermove', onPointerMove);
  window.removeEventListener('pointerup', onPointerUp);
  window.removeEventListener('pointercancel', onPointerCancel);
  window.removeEventListener('keydown', onKeydown);
}

onBeforeUnmount(cleanupDrag);
</script>

<template>
  <div
    ref="rootEl"
    class="layer-overlay"
    :class="{
      'is-selected': selected,
      'is-readonly': readonly,
      'is-dragging': dragging,
      [`layer-overlay--${layer.type}`]: true,
    }"
    :style="wrapperStyle"
    role="group"
    :aria-label="`${typeLabel}图层，${pageBadge}，${contentLabel}`"
    tabindex="0"
    @keydown.enter.prevent="select"
    @keydown.space.prevent="select"
  >
    <div class="layer-visual" :style="visualStyle" @pointerdown="onBodyPointerDown">
      <span class="layer-tag">{{ typeLabel }}</span>
      <span class="layer-page-badge">{{ pageBadge }}</span>
      <span class="layer-content">{{ contentLabel }}</span>
    </div>

    <template v-if="selected && !readonly">
      <button
        type="button"
        class="rotate-handle"
        title="拖动旋转，按住 Shift 以 15° 吸附"
        aria-label="旋转图层"
        @pointerdown="onRotatePointerDown"
      ></button>

      <button
        v-for="corner in RESIZE_CORNERS"
        :key="corner"
        type="button"
        class="resize-handle"
        :class="`resize-handle--${corner}`"
        :aria-label="`调整图层 ${corner}`"
        @pointerdown="onHandlePointerDown($event, corner)"
      ></button>
    </template>
  </div>
</template>

<style scoped>
.layer-overlay {
  position: absolute;
  transform-origin: center center;
  outline: none;
  touch-action: none;
}

.layer-overlay:focus-visible {
  outline: 2px solid var(--forge-orange);
  outline-offset: 2px;
}

.layer-visual {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 4px 6px;
  border: 1px dashed var(--line-strong);
  border-radius: 3px;
  background: repeating-linear-gradient(
    135deg,
    rgba(43, 90, 156, 0.06),
    rgba(43, 90, 156, 0.06) 6px,
    transparent 6px,
    transparent 12px
  );
  color: var(--ink-muted);
  font-size: 0.56rem;
  overflow: hidden;
  cursor: pointer;
  user-select: none;
}

.layer-overlay--barcode .layer-visual {
  border-color: rgba(43, 90, 156, 0.5);
}

.layer-overlay--qrcode .layer-visual {
  border-color: rgba(60, 140, 94, 0.5);
}

.layer-overlay--image .layer-visual {
  border-color: rgba(197, 138, 42, 0.55);
}

.layer-overlay--seal .layer-visual {
  border-color: rgba(194, 75, 75, 0.55);
}

.layer-overlay.is-selected .layer-visual {
  border-style: solid;
  border-color: var(--forge-orange);
  box-shadow: 0 0 0 2px rgba(43, 90, 156, 0.18);
  cursor: move;
}

.layer-overlay.is-readonly .layer-visual {
  cursor: pointer;
}

.layer-tag,
.layer-page-badge {
  align-self: flex-start;
  padding: 0 4px;
  border-radius: 3px;
  background: rgba(255, 255, 255, 0.82);
  font-family: var(--font-mono);
  font-size: 0.5rem;
  font-weight: 700;
  line-height: 1.5;
  white-space: nowrap;
}

.layer-page-badge {
  position: absolute;
  top: 3px;
  right: 3px;
  color: var(--forge-orange-deep);
}

.layer-content {
  overflow: hidden;
  font-family: var(--font-mono);
  font-size: 0.52rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.resize-handle {
  position: absolute;
  width: 10px;
  height: 10px;
  padding: 0;
  border: 1px solid var(--forge-orange);
  border-radius: 2px;
  background: var(--surface-raised);
  cursor: nwse-resize;
  touch-action: none;
}

.resize-handle--nw {
  top: -5px;
  left: -5px;
  cursor: nwse-resize;
}

.resize-handle--ne {
  top: -5px;
  right: -5px;
  cursor: nesw-resize;
}

.resize-handle--sw {
  bottom: -5px;
  left: -5px;
  cursor: nesw-resize;
}

.resize-handle--se {
  right: -5px;
  bottom: -5px;
  cursor: nwse-resize;
}

.rotate-handle {
  position: absolute;
  top: -22px;
  left: 50%;
  width: 10px;
  height: 10px;
  padding: 0;
  transform: translateX(-50%);
  border: 1px solid var(--forge-orange);
  border-radius: 50%;
  background: var(--surface-raised);
  cursor: grab;
  touch-action: none;
}

.rotate-handle::after {
  position: absolute;
  top: 9px;
  left: 50%;
  width: 1px;
  height: 12px;
  background: var(--forge-orange);
  content: '';
}

.rotate-handle:active {
  cursor: grabbing;
}

.layer-overlay.is-dragging {
  user-select: none;
}
</style>
