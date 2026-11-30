<script setup lang="ts">
/**
 * Renders one template block inside the editor canvas. Everything is plain
 * Vue interpolation/CSS (never `v-html`), so template content cannot inject
 * markup. Container and row blocks recurse through `BlockListView`.
 */

import { computed, ref, watch } from 'vue';
import { absoluteFileUrl, getFile } from '@/api/files';
import type { CompanyAsset } from '@/api/companyAssets';
import BlockListView from './BlockListView.vue';
import CanvasTable from './CanvasTable.vue';
import CanvasText from './CanvasText.vue';
import { useTemplateEditorContext } from '../useTemplateEditorContext';
import {
  blockTypeLabel,
  getBlockAt,
  type BlockListPath,
  type BlockLocation,
  type BlockRecord,
  type BlockType,
} from '../templateBlocks';
import { mmToPx } from '../../templateLayers';

const props = defineProps<{
  location: BlockLocation;
  depth: number;
  companyAssets?: CompanyAsset[];
  companyAssetsLoading?: boolean;
}>();

const context = useTemplateEditorContext();

function asRecord(value: unknown): Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function stringOr(value: unknown, fallback = ''): string {
  return typeof value === 'string' ? value : fallback;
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

const block = computed<BlockRecord>(
  () => getBlockAt(context.model.value, props.location) ?? {},
);

const blockType = computed<BlockType>(() => {
  const raw = block.value.type;
  return typeof raw === 'string' ? (raw as BlockType) : 'text';
});

const typeLabel = computed(() => blockTypeLabel(blockType.value));

const blocksPath = computed<BlockListPath>(() => [
  ...props.location.path,
  { blockIndex: props.location.index, via: 'blocks' },
]);

function columnPath(columnIndex: number): BlockListPath {
  return [
    ...props.location.path,
    { blockIndex: props.location.index, via: 'column', columnIndex },
  ];
}

const isContainer = computed(
  () =>
    blockType.value === 'header' ||
    blockType.value === 'body' ||
    blockType.value === 'footer',
);

/* Text ---------------------------------------------------------------- */

const alignLabels: Record<string, string> = {
  left: '左对齐',
  center: '居中',
  right: '右对齐',
  justify: '两端对齐',
};

const textContent = computed(() => stringOr(block.value.content));

const textStyle = computed<Record<string, string>>(() => {
  const style = asRecord(block.value.style);
  const result: Record<string, string> = {};
  const fontSize = numberOr(style.font_size, 0);
  if (fontSize > 0) {
    result.fontSize = `${Math.round((fontSize * 96) / 72 * 10) / 10}px`;
  }
  if (style.bold === true) {
    result.fontWeight = '700';
  }
  if (style.italic === true) {
    result.fontStyle = 'italic';
  }
  const align =
    typeof style.align === 'string'
      ? style.align
      : typeof block.value.align === 'string'
        ? block.value.align
        : '';
  if (align) {
    result.textAlign = align;
  }
  if (typeof style.color === 'string' && style.color.trim()) {
    result.color = style.color;
  }
  return result;
});

const textMeta = computed(() => {
  const style = asRecord(block.value.style);
  const parts: string[] = [];
  const fontSize = numberOr(style.font_size, 0);
  if (fontSize > 0) {
    parts.push(`${fontSize} pt`);
  }
  if (style.bold === true) {
    parts.push('粗体');
  }
  if (style.italic === true) {
    parts.push('斜体');
  }
  const align =
    typeof style.align === 'string'
      ? style.align
      : typeof block.value.align === 'string'
        ? block.value.align
        : '';
  if (align && alignLabels[align]) {
    parts.push(alignLabels[align]);
  }
  return parts.join(' · ');
});

/* Image --------------------------------------------------------------- */

const imageSource = computed(() => stringOr(block.value.source).trim());
const imageUrl = ref('');
const imageError = ref('');
const imageBroken = ref(false);
let imageGeneration = 0;

const imageStyle = computed<Record<string, string>>(() => {
  const result: Record<string, string> = {};
  const width = numberOr(block.value.width, 0);
  const height = numberOr(block.value.height, 0);
  if (width > 0) {
    result.width = `${width}px`;
  }
  if (height > 0) {
    result.height = `${height}px`;
  }
  const fit = stringOr(block.value.fit);
  if (fit) {
    result.objectFit = fit;
  }
  return result;
});

async function resolveImage(): Promise<void> {
  const current = ++imageGeneration;
  imageUrl.value = '';
  imageError.value = '';
  imageBroken.value = false;
  const source = imageSource.value;
  if (!source) {
    return;
  }
  if (/^(data:image\/|https?:\/\/|blob:)/i.test(source)) {
    imageUrl.value = source;
    return;
  }
  if (!source.startsWith('company.asset.')) {
    imageError.value = '未知图片来源';
    return;
  }
  const code = source.slice('company.asset.'.length);
  const asset = props.companyAssets?.find((entry) => entry.code === code);
  if (!asset) {
    imageError.value = '未找到公司打印图片';
    return;
  }
  try {
    const file = await getFile(asset.file_id);
    if (current !== imageGeneration) {
      return;
    }
    const url = absoluteFileUrl(file.url);
    if (!url) {
      imageError.value = '图片地址为空';
      return;
    }
    imageUrl.value = url;
  } catch {
    if (current !== imageGeneration) {
      return;
    }
    imageError.value = '图片读取失败';
  }
}

watch(
  [imageSource, () => props.companyAssets],
  () => {
    void resolveImage();
  },
  { immediate: true },
);

/* Row / column -------------------------------------------------------- */

interface RowColumn {
  width: string;
}

const rowColumns = computed<RowColumn[]>(() => {
  const raw = Array.isArray(block.value.columns) ? block.value.columns : [];
  return raw.map((entry) => {
    const column = asRecord(entry);
    return { width: stringOr(column.width) };
  });
});

const rowStyle = computed<Record<string, string>>(() => {
  const gap = numberOr(block.value.gap, 0);
  const align = stringOr(block.value.align);
  const justify =
    align === 'center'
      ? 'center'
      : align === 'right'
        ? 'flex-end'
        : align === 'justify'
          ? 'space-between'
          : 'flex-start';
  return {
    gap: gap > 0 ? `${mmToPx(gap)}px` : '0',
    justifyContent: justify,
  };
});

function columnStyle(width: string): Record<string, string> {
  return width
    ? { width, flex: '0 0 auto' }
    : { flex: '1 1 0', minWidth: '0' };
}

const columnWidth = computed(() => stringOr(block.value.width));

/* Divider / spacer ---------------------------------------------------- */

const dividerStyle = computed<Record<string, string>>(() => {
  const thickness = numberOr(block.value.thickness, 0.5);
  return {
    borderTopStyle: 'solid',
    borderTopWidth: `${Math.max(thickness, 0.2)}pt`,
    borderTopColor: stringOr(block.value.color, '#d0d7de'),
  };
});

const spacerHeightMm = computed(() => {
  const height = numberOr(block.value.height, 0);
  return height > 0 ? height : 2;
});

const spacerHeightPx = computed(() => Math.max(mmToPx(spacerHeightMm.value), 4));

/* Signature ----------------------------------------------------------- */

interface SignatureSlot {
  label: string;
  image: string;
}

function readSlot(value: unknown): SignatureSlot {
  const slot = asRecord(value);
  return {
    label: stringOr(slot.label, '签章'),
    image: stringOr(slot.image),
  };
}

const signatureSlots = computed<SignatureSlot[]>(() => [
  readSlot(block.value.left),
  readSlot(block.value.right),
]);

/* Page number / watermark --------------------------------------------- */

const pageNumberFormat = computed(() =>
  stringOr(block.value.format, '第 {{page.current}} / {{page.total}} 页'),
);

const watermarkText = computed(
  () => stringOr(block.value.text) || stringOr(block.value.content) || '{{company.name}}',
);

const watermarkOpacity = computed(() => {
  const opacity = numberOr(block.value.opacity, 0.08);
  return Math.min(1, Math.max(0.03, opacity <= 0 ? 0.08 : opacity));
});

const watermarkAngle = computed(() => {
  const angle = numberOr(block.value.angle, -30);
  return angle === 0 ? -30 : angle;
});

/* Barcode / QR -------------------------------------------------------- */

const isBarcode = computed(() => blockType.value === 'barcode');
const codeContent = computed(() => stringOr(block.value.content));
const codeTypeLabel = computed(() =>
  isBarcode.value ? stringOr(block.value.barcode_type, 'CODE128') : 'QR',
);

const codeWidthMm = computed(() =>
  numberOr(block.value.width, isBarcode.value ? 50 : 25),
);
const codeHeightMm = computed(() =>
  numberOr(block.value.height, isBarcode.value ? 15 : codeWidthMm.value),
);

const codeBoxStyle = computed<Record<string, string>>(() => {
  const maxWidth = isBarcode.value ? 320 : 160;
  const maxHeight = isBarcode.value ? 110 : 160;
  return {
    width: `${Math.min(mmToPx(codeWidthMm.value), maxWidth)}px`,
    height: `${Math.min(mmToPx(codeHeightMm.value), maxHeight)}px`,
  };
});

const codeSizeLabel = computed(
  () => `${codeWidthMm.value} × ${codeHeightMm.value} mm`,
);
</script>

<template>
  <section
    v-if="isContainer"
    class="canvas-section"
    :class="`canvas-section--${blockType}`"
    @click.stop="context.select(location)"
  >
    <span class="section-tag">{{ typeLabel }}</span>
    <BlockListView
      :path="blocksPath"
      :parent-type="blockType"
      :depth="depth + 1"
      :company-assets="companyAssets"
      :company-assets-loading="companyAssetsLoading"
    />
  </section>

  <div v-else-if="blockType === 'text'" class="canvas-text-block" @click.stop="context.select(location)">
    <span v-if="textMeta" class="style-badge">{{ textMeta }}</span>
    <p class="text-content" :style="textStyle">
      <CanvasText :content="textContent" />
    </p>
    <span v-if="!textContent" class="block-empty">空文本</span>
  </div>

  <figure v-else-if="blockType === 'image'" class="canvas-image" @click.stop="context.select(location)">
    <img
      v-if="imageUrl && !imageBroken"
      :src="imageUrl"
      :style="imageStyle"
      alt=""
      @error="imageBroken = true"
    />
    <div v-else class="image-placeholder" :style="imageStyle">
      <span class="placeholder-icon">IMG</span>
      <span>{{ imageError || (companyAssetsLoading ? '图片加载中…' : '图片占位') }}</span>
    </div>
    <figcaption>
      <span class="image-source">{{ imageSource || '未设置图片来源' }}</span>
    </figcaption>
  </figure>

  <div v-else-if="blockType === 'row'" class="canvas-row" :style="rowStyle" @click.stop="context.select(location)">
    <div
      v-for="(column, index) in rowColumns"
      :key="index"
      class="canvas-row__column"
      :style="columnStyle(column.width)"
    >
      <BlockListView
        :path="columnPath(index)"
        parent-type="row"
        :depth="depth + 1"
        :company-assets="companyAssets"
        :company-assets-loading="companyAssetsLoading"
      />
    </div>
    <p v-if="rowColumns.length === 0" class="block-empty">未配置分栏</p>
  </div>

  <div
    v-else-if="blockType === 'column'"
    class="canvas-column-block"
    :style="columnWidth ? { width: columnWidth, flex: '0 0 auto' } : undefined"
    @click.stop="context.select(location)"
  >
    <BlockListView
      :path="blocksPath"
      parent-type="column"
      :depth="depth + 1"
      :company-assets="companyAssets"
      :company-assets-loading="companyAssetsLoading"
    />
  </div>

  <div v-else-if="blockType === 'divider'" class="canvas-divider" @click.stop="context.select(location)">
    <span class="divider-line" :style="dividerStyle" />
  </div>

  <div
    v-else-if="blockType === 'spacer'"
    class="canvas-spacer"
    :style="{ height: `${spacerHeightPx}px` }"
    @click.stop="context.select(location)"
  >
    <span v-if="spacerHeightPx >= 18" class="spacer-label">间距 {{ spacerHeightMm }} mm</span>
  </div>

  <div v-else-if="blockType === 'table'" class="canvas-table-block" @click.stop="context.select(location)">
    <CanvasTable :block="block" />
  </div>

  <div v-else-if="blockType === 'signature'" class="canvas-signature" @click.stop="context.select(location)">
    <div v-for="(slot, index) in signatureSlots" :key="index" class="signature-slot">
      <span class="signature-line" />
      <span class="signature-label">
        <CanvasText :content="slot.label" />
      </span>
      <small v-if="slot.image" class="signature-image-hint">含签章图片</small>
    </div>
  </div>

  <div v-else-if="blockType === 'page_number'" class="canvas-page-number" @click.stop="context.select(location)">
    <span class="marker-tag">页码 · 页脚</span>
    <span class="page-number-text">
      <CanvasText :content="pageNumberFormat" />
    </span>
  </div>

  <div v-else-if="blockType === 'watermark'" class="canvas-watermark" @click.stop="context.select(location)">
    <div
      class="watermark-preview"
      :style="{ opacity: watermarkOpacity, transform: `rotate(${watermarkAngle}deg)` }"
    >
      <CanvasText :content="watermarkText" />
    </div>
    <span class="watermark-badge">水印 · 不参与排版</span>
  </div>

  <div v-else-if="blockType === 'page_break'" class="canvas-page-break" @click.stop="context.select(location)">
    <span class="break-line" />
    <span class="break-label">分页符</span>
    <span class="break-line" />
  </div>

  <div v-else-if="isBarcode || blockType === 'qrcode'" class="canvas-code" @click.stop="context.select(location)">
    <div
      class="code-box"
      :class="isBarcode ? 'code-box--barcode' : 'code-box--qrcode'"
      :style="codeBoxStyle"
    >
      <span class="code-kind">{{ isBarcode ? '条形码' : '二维码' }} · {{ codeTypeLabel }}</span>
      <span class="code-content">
        <CanvasText :content="codeContent" compact />
      </span>
      <span class="code-size">{{ codeSizeLabel }}</span>
    </div>
  </div>

  <div v-else class="canvas-unknown" @click.stop="context.select(location)">
    未知区块类型：{{ blockType }}
  </div>
</template>

<style scoped>
.canvas-section {
  position: relative;
  margin: 2px 0;
  padding: 14px 8px 6px;
  border: 1px solid transparent;
  border-radius: 4px;
}

.canvas-section--header {
  border-color: rgba(43, 90, 156, 0.22);
  background: rgba(43, 90, 156, 0.05);
}

.canvas-section--body {
  border-color: rgba(60, 140, 94, 0.18);
  background: rgba(60, 140, 94, 0.035);
}

.canvas-section--footer {
  border-color: rgba(153, 153, 153, 0.28);
  background: rgba(153, 153, 153, 0.05);
}

.section-tag {
  position: absolute;
  top: 0;
  left: 6px;
  padding: 0 5px;
  border-radius: 0 0 4px 4px;
  background: var(--surface-raised);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.5rem;
  letter-spacing: 0.08em;
  transform: translateY(-50%);
}

.canvas-text-block {
  position: relative;
  padding: 2px 4px;
}

.text-content {
  margin: 0;
  color: var(--ink-strong);
  line-height: 1.5;
}

.style-badge {
  display: inline-flex;
  margin-bottom: 2px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.5rem;
}

.block-empty {
  margin: 0;
  padding: 4px;
  color: var(--ink-faint);
  font-size: 0.6rem;
  font-style: italic;
}

.canvas-image {
  display: flex;
  flex-direction: column;
  gap: 3px;
  margin: 0;
  padding: 4px;
}

.canvas-image img {
  max-width: 100%;
  max-height: 220px;
  border-radius: 3px;
  object-fit: contain;
}

.image-placeholder {
  display: flex;
  min-width: 96px;
  min-height: 56px;
  max-width: 100%;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  padding: 8px;
  border: 1px dashed var(--line-strong);
  border-radius: 4px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-size: 0.6rem;
}

.placeholder-icon {
  color: var(--line-strong);
  font-family: var(--font-mono);
  font-size: 0.7rem;
  font-weight: 700;
}

.canvas-image figcaption {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.5rem;
}

.canvas-row {
  display: flex;
  align-items: stretch;
  width: 100%;
  padding: 2px 0;
}

.canvas-row__column {
  min-width: 0;
}

.canvas-column-block {
  min-width: 0;
}

.canvas-divider {
  padding: 4px 2px;
}

.divider-line {
  display: block;
  width: 100%;
}

.canvas-spacer {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 4px;
  border: 1px dashed transparent;
}

.spacer-label {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.5rem;
}

.canvas-table-block {
  padding: 2px;
}

.canvas-signature {
  display: flex;
  gap: 24px;
  padding: 8px 4px 4px;
}

.signature-slot {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: center;
  gap: 3px;
}

.signature-line {
  width: 80%;
  border-bottom: 1px solid var(--line-strong);
}

.signature-label {
  color: var(--ink-muted);
  font-size: 0.7rem;
}

.signature-image-hint {
  color: var(--ink-faint);
  font-size: 0.52rem;
}

.canvas-page-number {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 6px;
  border: 1px dashed var(--line-strong);
  border-radius: 4px;
  background: var(--surface-muted);
}

.marker-tag,
.watermark-badge {
  padding: 0 5px;
  border-radius: 999px;
  background: var(--surface-raised);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.5rem;
  letter-spacing: 0.05em;
}

.page-number-text {
  color: var(--ink-muted);
  font-size: 0.62rem;
}

.canvas-watermark {
  position: relative;
  display: grid;
  min-height: 84px;
  border: 1px dashed var(--line-strong);
  border-radius: 4px;
  background: repeating-linear-gradient(
    -45deg,
    transparent,
    transparent 9px,
    rgba(43, 90, 156, 0.03) 9px,
    rgba(43, 90, 156, 0.03) 18px
  );
  place-items: center;
}

.watermark-preview {
  max-width: 90%;
  color: var(--forge-orange);
  font-size: 1.4rem;
  font-weight: 700;
  letter-spacing: 0.08em;
  text-align: center;
}

.watermark-badge {
  position: absolute;
  right: 5px;
  bottom: 4px;
}

.canvas-page-break {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 2px;
}

.break-line {
  flex: 1;
  border-top: 1px dashed var(--ink-faint);
}

.break-label {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.55rem;
  letter-spacing: 0.1em;
}

.canvas-code {
  padding: 4px;
}

.code-box {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  padding: 6px;
  border: 1px dashed var(--forge-orange);
  border-radius: 4px;
  background: var(--surface-muted);
  color: var(--ink-muted);
  overflow: hidden;
}

.code-box--barcode {
  background-image: repeating-linear-gradient(
    90deg,
    rgba(31, 35, 40, 0.08),
    rgba(31, 35, 40, 0.08) 2px,
    transparent 2px,
    transparent 4px
  );
}

.code-box--qrcode {
  background-image:
    linear-gradient(45deg, rgba(31, 35, 40, 0.06) 25%, transparent 25%),
    linear-gradient(-45deg, rgba(31, 35, 40, 0.06) 25%, transparent 25%);
  background-position: 0 0, 4px 4px;
  background-size: 8px 8px;
}

.code-kind {
  font-family: var(--font-mono);
  font-size: 0.52rem;
  letter-spacing: 0.05em;
}

.code-content {
  max-width: 100%;
  font-family: var(--font-mono);
  font-size: 0.58rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.code-size {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.48rem;
}

.canvas-unknown {
  padding: 10px;
  border: 1px dashed var(--warning);
  border-radius: 4px;
  background: var(--warning-wash);
  color: var(--warning);
  font-size: 0.66rem;
}
</style>
