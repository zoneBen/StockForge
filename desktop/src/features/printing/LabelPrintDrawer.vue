<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage } from '@/api/client';
import { renderPrintLabels } from '@/api/printing';
import { downloadBlob, base64ToBytes } from './printingModel';
import {
  isTauriRuntime,
} from '@/api/transport';
import { listPrinters, printPdf, savePdf } from '@/api/printLocal';
import type { LabelScene, PrintLabelResult } from '@/api/types';

const PdfPreview = defineAsyncComponent(() => import('./PdfPreview.vue'));

export interface LabelLineOption {
  product_id: string;
  product_code: string;
  product_name: string;
  spec?: string | null;
  unit_name: string;
  quantity?: string;
}

interface Props {
  open: boolean;
  scene: LabelScene;
  documentId?: string;
  lines?: LabelLineOption[];
  productId?: string;
  productLabel?: string;
}

const props = withDefaults(defineProps<Props>(), {
  documentId: '',
  lines: () => [],
  productId: '',
  productLabel: '',
});

const emit = defineEmits<{
  close: [];
}>();

const selected = ref<Set<string>>(new Set());
const copies = ref(1);
const result = ref<PrintLabelResult | null>(null);
const pdfBytes = ref<Uint8Array | null>(null);
const rendering = ref(false);
const renderError = ref<string | null>(null);
const printing = ref(false);
const printNotice = ref<{ tone: 'ok' | 'error'; message: string } | null>(null);
const printers = ref<string[]>([]);
const selectedPrinter = ref('');
const printersError = ref<string | null>(null);

const isProductScene = computed(() => props.scene === 'PRODUCT');
const options = computed<LabelLineOption[]>(() => {
  if (isProductScene.value) {
    return props.productId
      ? [
          {
            product_id: props.productId,
            product_code: '',
            product_name: props.productLabel || '当前商品',
            unit_name: '',
          },
        ]
      : [];
  }
  return props.lines;
});

const selectedIds = computed(() => {
  if (isProductScene.value) {
    return props.productId ? [props.productId] : [];
  }
  return options.value
    .filter((option) => selected.value.has(option.product_id))
    .map((option) => option.product_id);
});

const canRender = computed(
  () =>
    !rendering.value &&
    selectedIds.value.length > 0 &&
    copies.value >= 1 &&
    copies.value <= 20,
);

const totalLabels = computed(() => selectedIds.value.length * copies.value);

watch(
  () => [props.open, props.scene, props.documentId, props.productId, props.lines],
  () => {
    if (!props.open) {
      return;
    }
    resetSelection();
    void initialise();
  },
  { deep: false },
);

onMounted(() => {
  if (props.open) {
    resetSelection();
    void initialise();
  }
});

function resetSelection(): void {
  const next = new Set<string>();
  for (const option of options.value) {
    next.add(option.product_id);
  }
  selected.value = next;
  copies.value = 1;
  result.value = null;
  pdfBytes.value = null;
  renderError.value = null;
  printNotice.value = null;
}

async function initialise(): Promise<void> {
  printersError.value = null;
  try {
    printers.value = await listPrinters();
    selectedPrinter.value = '';
  } catch (error: unknown) {
    printers.value = [];
    printersError.value = errorMessage(error);
  }
}

function toggle(productId: string): void {
  const next = new Set(selected.value);
  if (next.has(productId)) {
    next.delete(productId);
  } else {
    next.add(productId);
  }
  selected.value = next;
}

function selectAll(): void {
  selected.value = new Set(options.value.map((option) => option.product_id));
}

function clearSelection(): void {
  selected.value = new Set();
}

async function render(): Promise<void> {
  if (!canRender.value) {
    return;
  }
  rendering.value = true;
  renderError.value = null;
  printNotice.value = null;
  try {
    const output = await renderPrintLabels({
      scene: props.scene,
      document_id: props.documentId || undefined,
      product_ids: selectedIds.value,
      copies: copies.value,
    });
    result.value = output;
    pdfBytes.value = base64ToBytes(output.pdf_base64);
  } catch (error: unknown) {
    result.value = null;
    pdfBytes.value = null;
    renderError.value = errorMessage(error);
  } finally {
    rendering.value = false;
  }
}

async function print(): Promise<void> {
  if (!result.value || printing.value) {
    return;
  }
  if (!isTauriRuntime()) {
    download();
    return;
  }
  printing.value = true;
  printNotice.value = null;
  try {
    await printPdf(
      result.value.pdf_base64,
      result.value.file_name,
      selectedPrinter.value.trim() || undefined,
    );
    printNotice.value = { tone: 'ok', message: '标签已提交到打印机。' };
  } catch (error: unknown) {
    printNotice.value = { tone: 'error', message: errorMessage(error) };
  } finally {
    printing.value = false;
  }
}

function download(): void {
  if (!result.value) {
    return;
  }
  const bytes = base64ToBytes(result.value.pdf_base64);
  const buffer = bytes.slice().buffer as ArrayBuffer;
  downloadBlob(new Blob([buffer], { type: 'application/pdf' }), result.value.file_name);
}

async function save(): Promise<void> {
  if (!result.value) {
    return;
  }
  if (!isTauriRuntime()) {
    download();
    return;
  }
  try {
    const path = await savePdf(result.value.pdf_base64, result.value.file_name);
    if (path) {
      printNotice.value = { tone: 'ok', message: `已保存到 ${path}` };
    }
  } catch (error: unknown) {
    printNotice.value = { tone: 'error', message: errorMessage(error) };
  }
}

function sceneTitle(scene: LabelScene): string {
  switch (scene) {
    case 'SALES_DELIVERY':
      return '销售出库标签';
    case 'PURCHASE_RECEIPT':
      return '采购入库标签';
    default:
      return '商品标签';
  }
}
</script>

<template>
  <SideDrawer
    :open="open"
    :title="sceneTitle(scene)"
    eyebrow="LABEL 40×30MM"
    width="min(720px, 96vw)"
    @close="emit('close')"
  >
    <div class="label-layout">
      <section class="label-options">
        <div class="label-options__head">
          <h3>选择商品</h3>
          <div class="label-options__actions">
            <button type="button" class="text-link" @click="selectAll">全选</button>
            <button type="button" class="text-link" @click="clearSelection">清空</button>
          </div>
        </div>

        <div v-if="isProductScene" class="label-single">
          <strong>{{ productLabel || '当前商品' }}</strong>
          <span class="muted-cell">默认打印 1 张 40×30mm 标签</span>
        </div>

        <ul v-else class="label-lines">
          <li v-for="option in options" :key="option.product_id">
            <label>
              <input
                type="checkbox"
                :checked="selected.has(option.product_id)"
                @change="toggle(option.product_id)"
              />
              <span class="label-line__code">{{ option.product_code }}</span>
              <span class="label-line__name">{{ option.product_name }}</span>
              <span class="label-line__spec">{{ option.spec || '' }}</span>
              <span class="label-line__unit">{{ option.unit_name }}</span>
            </label>
          </li>
        </ul>

        <div class="label-copies">
          <label>
            <span>每个商品打印</span>
            <input v-model.number="copies" type="number" min="1" max="20" />
            <span>张</span>
          </label>
          <span class="muted-cell">合计 {{ totalLabels }} 张</span>
        </div>

        <button
          type="button"
          class="primary-button label-render-button"
          :disabled="!canRender"
          @click="render"
        >
          {{ rendering ? '正在生成…' : '生成标签预览' }}
        </button>

        <div v-if="renderError" class="notice-banner notice-banner--error" role="alert">
          <span>{{ renderError }}</span>
        </div>
      </section>

      <section class="label-preview">
        <div class="label-preview__head">
          <h3>预览</h3>
          <span v-if="result" class="muted-cell">
            {{ result.page_count ?? totalLabels }} 页 · 40×30mm
          </span>
        </div>

        <PdfPreview v-if="pdfBytes" :bytes="pdfBytes" />

        <p v-else class="label-preview__empty">
          选择商品并生成预览；每个商品默认一张标签。
        </p>

        <div v-if="result" class="label-print-controls">
          <label class="form-field">
            <span>打印机</span>
            <select v-model="selectedPrinter">
              <option value="">系统默认打印机</option>
              <option v-for="printer in printers" :key="printer" :value="printer">
                {{ printer }}
              </option>
            </select>
            <span v-if="printersError" class="form-hint">{{ printersError }}</span>
          </label>

          <div class="label-print-actions">
            <button type="button" class="ghost-button" @click="save">保存 PDF</button>
            <button type="button" class="ghost-button" @click="download">下载</button>
            <button type="button" class="primary-button" :disabled="printing" @click="print">
              {{ printing ? '打印中…' : '打印标签' }}
            </button>
          </div>

          <div
            v-if="printNotice"
            class="notice-banner"
            :class="{
              'notice-banner--success': printNotice.tone === 'ok',
              'notice-banner--error': printNotice.tone === 'error',
            }"
            role="status"
          >
            <span>{{ printNotice.message }}</span>
          </div>
        </div>
      </section>
    </div>
  </SideDrawer>
</template>

<style scoped>
.label-layout {
  display: grid;
  grid-template-columns: minmax(240px, 300px) minmax(0, 1fr);
  gap: 20px;
}

.label-options__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}

.label-options h3,
.label-preview h3 {
  margin: 0;
  font-size: 0.92rem;
}

.label-options__actions {
  display: flex;
  gap: 10px;
}

.label-lines {
  max-height: 320px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  border: 1px solid var(--line);
  border-radius: 10px;
  list-style: none;
}

.label-lines li + li {
  border-top: 1px solid var(--line);
}

.label-lines label {
  display: grid;
  grid-template-columns: 18px 72px minmax(0, 1fr) auto;
  gap: 6px;
  align-items: center;
  padding: 8px 10px;
  font-size: 0.78rem;
  cursor: pointer;
}

.label-line__code {
  color: var(--ink-faint);
  font-family: var(--font-mono, monospace);
  font-size: 0.72rem;
}

.label-line__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.label-line__spec,
.label-line__unit {
  color: var(--ink-faint);
  font-size: 0.7rem;
}

.label-single {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: 10px;
}

.label-copies {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin: 12px 0;
  font-size: 0.8rem;
}

.label-copies label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.label-copies input {
  width: 58px;
}

.label-render-button {
  width: 100%;
}

.label-preview {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 12px;
}

.label-preview__head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
}

.label-preview__empty {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 220px;
  margin: 0;
  border: 1px dashed var(--line);
  border-radius: 12px;
  color: var(--ink-muted);
  font-size: 0.82rem;
}

.label-print-controls {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.label-print-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}

@media (max-width: 720px) {
  .label-layout {
    grid-template-columns: 1fr;
  }
}
</style>
