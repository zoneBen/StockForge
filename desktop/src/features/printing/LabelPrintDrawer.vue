<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage } from '@/api/client';
import {
  createPrintJob,
  getPrintJob,
  listPrintPapers,
  listPrinters,
  listPrintTemplates,
  renderPrintDocument,
} from '@/api/printing';
import { base64ToBytes, downloadBlob } from './printingModel';
import type {
  LabelScene,
  PrintJob,
  PrintRenderResult,
  PrintTemplate,
  ServerPaperForm,
  ServerPrinter,
} from '@/api/types';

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

const LABEL_DOC_TYPES: Record<LabelScene, string> = {
  SALES_ORDER: 'LABEL_SALES_ORDER',
  SALES_DELIVERY: 'LABEL_SALES_DELIVERY',
  PURCHASE_RECEIPT: 'LABEL_PURCHASE_RECEIPT',
  PRODUCT: 'LABEL_PRODUCT',
};

const PRINT_POLL_INTERVAL_MS = 1_000;
const PRINT_POLL_ATTEMPTS = 30;

const selected = ref<Set<string>>(new Set());
const copies = ref(1);

const templates = ref<PrintTemplate[]>([]);
const templatesLoading = ref(false);
const templatesError = ref<string | null>(null);
const selectedTemplateId = ref('');

const printers = ref<ServerPrinter[]>([]);
const printersError = ref<string | null>(null);
const selectedPrinter = ref('');

const papers = ref<ServerPaperForm[]>([]);
const papersError = ref<string | null>(null);
const selectedPaper = ref('');

const result = ref<PrintRenderResult | null>(null);
const pdfBytes = ref<Uint8Array | null>(null);
const rendering = ref(false);
const renderError = ref<string | null>(null);

const printing = ref(false);
const printJob = ref<PrintJob | null>(null);
const printNotice = ref<{
  tone: 'ok' | 'error' | 'warn';
  message: string;
} | null>(null);

const labelDocType = computed(() => LABEL_DOC_TYPES[props.scene]);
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

const activeTemplates = computed(() =>
  templates.value.filter((template) => template.status === 'ACTIVE'),
);
const selectedTemplate = computed(
  () =>
    templates.value.find((template) => template.id === selectedTemplateId.value) ??
    null,
);

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/** Default Windows printer form stored on the selected template. */
const templateDefaultPaper = computed<string>(() => {
  const model = selectedTemplate.value?.model;
  if (!isRecord(model)) {
    return '';
  }
  const page = model.page;
  if (!isRecord(page)) {
    return '';
  }
  return typeof page.paper_name === 'string' ? page.paper_name.trim() : '';
});

const paperNames = computed(
  () => new Set(papers.value.map((paper) => paper.name.trim().toLowerCase())),
);

const paperNotice = computed<string>(() => {
  const paper = templateDefaultPaper.value;
  if (!paper || papers.value.length === 0) {
    return '';
  }
  return paperNames.value.has(paper.toLowerCase())
    ? ''
    : `模板默认纸张「${paper}」当前电脑不存在，请重新选择纸张。`;
});

const templateDefaultPrinter = computed(
  () => selectedTemplate.value?.default_printer?.trim() ?? '',
);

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
    Boolean(selectedIds.value.length) &&
    Boolean(selectedTemplateId.value) &&
    !rendering.value &&
    copies.value >= 1 &&
    copies.value <= 99,
);

const totalLabels = computed(() => selectedIds.value.length * copies.value);

watch(
  () => [props.open, props.scene, props.documentId, props.productId, props.lines],
  () => {
    if (props.open) {
      resetForOpen();
      void initialise();
    }
  },
);

onMounted(() => {
  if (props.open) {
    resetForOpen();
    void initialise();
  }
});

function resetForOpen(): void {
  const next = new Set<string>();
  for (const option of options.value) {
    next.add(option.product_id);
  }
  selected.value = next;
  copies.value = 1;
  result.value = null;
  pdfBytes.value = null;
  renderError.value = null;
  printJob.value = null;
  printNotice.value = null;
  selectedTemplateId.value = '';
  selectedPrinter.value = '';
  selectedPaper.value = '';
}

async function initialise(): Promise<void> {
  await Promise.all([loadTemplates(), loadPrinters()]);
  applyTemplateDefaults();
  await loadPapers();
}

async function loadTemplates(): Promise<void> {
  templatesLoading.value = true;
  templatesError.value = null;
  try {
    templates.value = await listPrintTemplates(labelDocType.value);
  } catch (error: unknown) {
    templates.value = [];
    templatesError.value = errorMessage(error);
  } finally {
    templatesLoading.value = false;
  }
}

async function loadPrinters(): Promise<void> {
  printersError.value = null;
  try {
    printers.value = await listPrinters();
  } catch (error: unknown) {
    printers.value = [];
    printersError.value = errorMessage(error);
  }
}

const effectivePrinter = computed(
  () => selectedPrinter.value.trim() || templateDefaultPrinter.value,
);

async function loadPapers(): Promise<void> {
  papersError.value = null;
  try {
    papers.value = await listPrintPapers(effectivePrinter.value || undefined);
    const current = selectedPaper.value.trim();
    if (
      current &&
      papers.value.length > 0 &&
      !papers.value.some(
        (paper) => paper.name.trim().toLowerCase() === current.toLowerCase(),
      )
    ) {
      selectedPaper.value = '';
    }
  } catch (error: unknown) {
    papers.value = [];
    papersError.value = errorMessage(error);
  }
}

watch(selectedPrinter, () => {
  if (props.open && !printing.value) {
    void loadPapers();
  }
});

function applyTemplateDefaults(): void {
  const preferred =
    activeTemplates.value.find((template) => template.is_default) ??
    activeTemplates.value[0] ??
    null;
  if (!preferred) {
    return;
  }
  selectedTemplateId.value = preferred.id;
  selectedPrinter.value = '';
  selectedPaper.value = templateDefaultPaper.value;
}

function onTemplateChange(): void {
  selectedPaper.value = templateDefaultPaper.value;
  result.value = null;
  pdfBytes.value = null;
  printNotice.value = null;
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
    result.value = await renderPrintDocument({
      doc_type: labelDocType.value,
      doc_id: isProductScene.value ? props.productId : props.documentId,
      template_id: selectedTemplateId.value || undefined,
      copies: 1,
      product_ids: selectedIds.value,
      trigger_source: 'DESKTOP',
    });
    pdfBytes.value = base64ToBytes(result.value.pdf_base64);
  } catch (error: unknown) {
    result.value = null;
    pdfBytes.value = null;
    renderError.value = errorMessage(error);
  } finally {
    rendering.value = false;
  }
}

function jobStatusLabel(status: string): string {
  switch (status) {
    case 'PENDING':
      return '排队中';
    case 'PRINTING':
      return '打印中';
    case 'SUCCESS':
      return '已发送';
    case 'FAILED':
      return '失败';
    case 'CANCELED':
      return '已取消';
    default:
      return status;
  }
}

function jobNotice(job: PrintJob): {
  tone: 'ok' | 'error' | 'warn';
  message: string;
} {
  switch (job.status) {
    case 'SUCCESS':
      return {
        tone: 'ok',
        message: `打印任务 ${job.id} 已发送${job.printer_name ? ` 到「${job.printer_name}」` : ''}${job.paper_name ? `，纸张「${job.paper_name}」` : ''}。`,
      };
    case 'FAILED':
      return {
        tone: 'error',
        message: `打印任务失败：${job.error_message || '未知错误'}`,
      };
    case 'CANCELED':
      return { tone: 'warn', message: `打印任务 ${job.id} 已取消。` };
    default:
      return {
        tone: 'warn',
        message: `打印任务 ${job.id} ${jobStatusLabel(job.status)}…`,
      };
  }
}

async function pollPrintJob(id: string): Promise<PrintJob | null> {
  let current = printJob.value;
  for (let attempt = 0; attempt < PRINT_POLL_ATTEMPTS; attempt += 1) {
    if (current && ['SUCCESS', 'FAILED', 'CANCELED'].includes(current.status)) {
      return current;
    }
    await new Promise((resolve) => setTimeout(resolve, PRINT_POLL_INTERVAL_MS));
    try {
      current = await getPrintJob(id);
    } catch (error: unknown) {
      printNotice.value = { tone: 'error', message: errorMessage(error) };
      return current;
    }
    printJob.value = current;
    printNotice.value = jobNotice(current);
  }
  return current;
}

async function print(): Promise<void> {
  if (!result.value || printing.value) {
    return;
  }
  printing.value = true;
  printNotice.value = null;
  printJob.value = null;
  try {
    // The server renders one copy; the dispatcher prints job.Copies times.
    const job = await createPrintJob({
      doc_type: labelDocType.value,
      doc_id: isProductScene.value ? props.productId : props.documentId,
      template_id: selectedTemplateId.value || undefined,
      copies: copies.value,
      printer_name: selectedPrinter.value.trim() || undefined,
      paper_name: selectedPaper.value.trim(),
      product_ids: selectedIds.value,
    });
    printJob.value = job;
    printNotice.value = jobNotice(job);
    const final = await pollPrintJob(job.id);
    if (final && !['SUCCESS', 'FAILED', 'CANCELED'].includes(final.status)) {
      printNotice.value = {
        tone: 'warn',
        message: `打印任务 ${final.id} 仍在服务器处理中（${jobStatusLabel(
          final.status,
        )}），可稍后在打印日志中查看。`,
      };
    }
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

function sceneTitle(scene: LabelScene): string {
  switch (scene) {
    case 'SALES_ORDER':
      return '销售订单标签';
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
    eyebrow="PRODUCT LABEL"
    width="min(860px, 96vw)"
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
          <span class="muted-cell">使用商品标签模板；每个商品一张。</span>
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

        <div class="label-form-row">
          <label class="form-field">
            <span>标签模板 <em>*</em></span>
            <select
              v-model="selectedTemplateId"
              :disabled="templatesLoading || !activeTemplates.length"
              @change="onTemplateChange"
            >
              <option value="">请选择模板</option>
              <option
                v-for="template in activeTemplates"
                :key="template.id"
                :value="template.id"
              >
                {{ template.name }}
                {{ template.is_default ? '（默认）' : '' }}
              </option>
            </select>
            <span v-if="templatesError" class="form-error">{{ templatesError }}</span>
            <span v-else-if="!templatesLoading && !activeTemplates.length" class="form-hint">
              该场景还没有启用的标签模板，请先到
              <RouterLink to="/printing" class="text-link">打印模板</RouterLink>
              新建并启用。
            </span>
            <span v-else-if="selectedTemplate" class="form-hint">
              页面 {{ selectedTemplate.page_size }}
              {{ selectedTemplate.orientation === 'LANDSCAPE' ? '横向' : '纵向' }}
            </span>
          </label>

          <label class="form-field">
            <span>打印份数</span>
            <input v-model.number="copies" type="number" min="1" max="99" />
            <span class="form-hint">合计 {{ totalLabels }} 张标签</span>
          </label>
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
            {{ result.page_count ?? totalLabels }} 页 · {{ selectedTemplate?.page_size ?? '模板纸张' }}
          </span>
        </div>

        <PdfPreview v-if="pdfBytes" :bytes="pdfBytes" />

        <p v-else class="label-preview__empty">
          选择模板与商品后生成预览；每个商品一页，份数决定打印次数。
        </p>

        <div v-if="result" class="label-print-controls">
          <div class="label-form-row">
            <label class="form-field">
              <span>打印机</span>
              <select v-model="selectedPrinter">
                <option value="">
                  {{ templateDefaultPrinter ? `模板默认：${templateDefaultPrinter}` : '系统默认打印机' }}
                </option>
                <option v-for="printer in printers" :key="printer.name" :value="printer.name">
                  {{ printer.name }}{{ printer.is_default ? '（默认）' : '' }}
                </option>
              </select>
              <span v-if="printersError" class="form-hint">{{ printersError }}</span>
            </label>

            <label class="form-field">
              <span>纸张</span>
              <select v-model="selectedPaper">
                <option value="">自动匹配（按模板页面尺寸）</option>
                <option v-for="paper in papers" :key="paper.name" :value="paper.name">
                  {{ paper.name }}（{{ paper.width_mm }} × {{ paper.height_mm }} mm）
                </option>
              </select>
              <span v-if="papersError" class="form-hint">{{ papersError }}</span>
              <span v-else-if="paperNotice" class="form-error">{{ paperNotice }}</span>
            </label>
          </div>

          <div class="label-print-actions">
            <button type="button" class="ghost-button" @click="download">下载 PDF</button>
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
  grid-template-columns: minmax(280px, 340px) minmax(0, 1fr);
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
  max-height: 300px;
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

.label-form-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  margin-top: 12px;
}

.label-copies input {
  width: 58px;
}

.label-render-button {
  width: 100%;
  margin-top: 14px;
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
  min-height: 240px;
  margin: 0;
  border: 1px dashed var(--line);
  border-radius: 12px;
  color: var(--ink-muted);
  font-size: 0.82rem;
  text-align: center;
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

@media (max-width: 780px) {
  .label-layout,
  .label-form-row {
    grid-template-columns: 1fr;
  }
}
</style>
