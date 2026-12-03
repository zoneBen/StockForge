<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage } from '@/api/client';
import { openPdf, savePdf } from '@/api/printLocal';
import {
  createPrintJob,
  getPrintJob,
  listPrinters,
  listPrintTemplates,
  renderPrintDocument,
} from '@/api/printing';
import { isTauriRuntime } from '@/api/transport';
import {
  base64ToBytes,
  downloadBlob,
  formatBytes,
  pdfBlobFromBase64,
  printerDisplayName,
  renderFileName,
  templateStatusLabel,
} from './printingModel';
import type {
  PrintJob,
  PrintRenderResult,
  PrintTemplate,
  ServerPrinter,
} from '@/api/types';

/** pdf.js is only fetched once a preview is actually requested. */
const PdfPreview = defineAsyncComponent(() => import('./PdfPreview.vue'));

const props = withDefaults(
  defineProps<{
    open: boolean;
    docType: string;
    docId: string;
    docNo?: string;
    templateDocType?: string;
    /** Preselect the active template with this code when the drawer opens. */
    initialTemplateCode?: string;
  }>(),
  {
    docNo: '',
    templateDocType: '',
    initialTemplateCode: '',
  },
);

const emit = defineEmits<{
  close: [];
}>();

const templates = ref<PrintTemplate[]>([]);
const templatesLoading = ref(false);
const templatesError = ref<string | null>(null);
const selectedTemplateId = ref('');
const templateNotice = ref<string | null>(null);
const copies = ref(1);

const result = ref<PrintRenderResult | null>(null);
const pdfBytes = ref<Uint8Array | null>(null);
const rendering = ref(false);
const renderError = ref<string | null>(null);

const printers = ref<ServerPrinter[]>([]);
const printersLoading = ref(false);
const printersError = ref<string | null>(null);
const selectedPrinter = ref('');
const printing = ref(false);
const printJob = ref<PrintJob | null>(null);
const printNotice = ref<{
  tone: 'ok' | 'error' | 'warn';
  message: string;
} | null>(null);

/** Poll a queued job every second for up to 30 seconds. */
const PRINT_POLL_INTERVAL_MS = 1_000;
const PRINT_POLL_ATTEMPTS = 30;

const serverDefaultPrinter = computed(
  () => printers.value.find((printer) => printer.is_default)?.name ?? '',
);

const effectiveDocType = computed(() => props.templateDocType || props.docType);

const activeTemplates = computed(() =>
  templates.value.filter((template) => template.status === 'ACTIVE'),
);

const selectedTemplate = computed(
  () =>
    templates.value.find((template) => template.id === selectedTemplateId.value) ??
    null,
);

const canRender = computed(
  () => Boolean(props.docId) && !rendering.value && copies.value >= 1 && copies.value <= 99,
);

watch(
  () => props.open,
  (open) => {
    if (open) {
      void initialise();
    }
  },
  { immediate: true },
);

watch(
  () => [props.docType, props.templateDocType],
  async () => {
    if (props.open) {
      await loadTemplates();
      applyInitialTemplate();
    }
  },
);

watch(
  () => props.initialTemplateCode,
  () => {
    if (props.open) {
      applyInitialTemplate();
    }
  },
);

async function initialise(): Promise<void> {
  result.value = null;
  pdfBytes.value = null;
  renderError.value = null;
  copies.value = 1;
  selectedTemplateId.value = '';
  templateNotice.value = null;
  printers.value = [];
  printersError.value = null;
  printersLoading.value = false;
  selectedPrinter.value = '';
  printJob.value = null;
  printNotice.value = null;
  await Promise.all([loadTemplates(), loadPrinters()]);
  applyInitialTemplate();
  applyPrinterDefault();
}

/** Select the requested active template, falling back to auto matching. */
function applyInitialTemplate(): void {
  const requested = props.initialTemplateCode.trim();
  templateNotice.value = null;
  if (!requested) {
    return;
  }
  const match = activeTemplates.value.find(
    (template) => template.code === requested,
  );
  if (match) {
    selectedTemplateId.value = match.id;
    return;
  }
  selectedTemplateId.value = '';
  templateNotice.value = '未找到销售合同模板，已回退默认模板';
}

async function loadPrinters(): Promise<void> {
  printersLoading.value = true;
  printersError.value = null;
  try {
    printers.value = await listPrinters();
  } catch (error: unknown) {
    printers.value = [];
    printersError.value = errorMessage(error);
  } finally {
    printersLoading.value = false;
  }
}

/** Template default first, then the server default, then the OS default. */
function defaultPrinterFor(template: PrintTemplate | null): string {
  const own = template?.default_printer?.trim() ?? '';
  return own || serverDefaultPrinter.value;
}

function applyPrinterDefault(): void {
  selectedPrinter.value = defaultPrinterFor(selectedTemplate.value);
}

watch(selectedTemplateId, (id) => {
  if (id) {
    templateNotice.value = null;
  }
  applyPrinterDefault();
  printNotice.value = null;
  printJob.value = null;
});

watch(printers, () => {
  // Only replace the selection while no job is in flight; a user override is
  // preserved otherwise.
  if (!printing.value) {
    applyPrinterDefault();
  }
});

async function loadTemplates(): Promise<void> {
  templatesLoading.value = true;
  templatesError.value = null;
  try {
    templates.value = await listPrintTemplates(effectiveDocType.value || undefined);
  } catch (error: unknown) {
    templates.value = [];
    templatesError.value = errorMessage(error);
  } finally {
    templatesLoading.value = false;
  }
}

async function render(force = false): Promise<void> {
  if (!canRender.value) {
    return;
  }
  rendering.value = true;
  renderError.value = null;
  try {
    const payload = {
      doc_type: props.docType,
      doc_id: props.docId,
      copies: copies.value,
      force,
      trigger_source: 'DESKTOP',
    } as {
      doc_type: string;
      doc_id: string;
      copies: number;
      force: boolean;
      trigger_source: string;
      template_id?: string;
    };
    if (selectedTemplateId.value) {
      payload.template_id = selectedTemplateId.value;
    }
    const output = await renderPrintDocument(payload);
    result.value = output;
    pdfBytes.value = base64ToBytes(output.pdf_base64);
    printNotice.value = null;
    printJob.value = null;
  } catch (error: unknown) {
    result.value = null;
    pdfBytes.value = null;
    printNotice.value = null;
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
      return '已完成';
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
  if (job.status === 'FAILED') {
    const detail = job.error_message ? `：${job.error_message}` : '';
    return { tone: 'error', message: `打印失败${detail}` };
  }
  if (job.status === 'CANCELED') {
    return { tone: 'error', message: '打印任务已取消。' };
  }
  if (job.status === 'SUCCESS') {
    const target = job.printer_name
      ? `打印机「${job.printer_name}」`
      : '服务器默认打印机';
    return {
      tone: 'ok',
      message: `已发送到${target}。`,
    };
  }
  return {
    tone: 'warn',
    message: `打印任务已提交（${jobStatusLabel(job.status)}），正在等待服务器…`,
  };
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

async function directPrint(): Promise<void> {
  if (!result.value || printing.value) {
    return;
  }
  printing.value = true;
  printNotice.value = null;
  printJob.value = null;
  try {
    // The server renders one copy and the dispatcher prints job.Copies times.
    const job = await createPrintJob({
      doc_type: props.docType,
      doc_id: props.docId,
      template_id: selectedTemplateId.value || undefined,
      copies: copies.value,
      printer_name: selectedPrinter.value.trim() || undefined,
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

async function savePdfFile(): Promise<void> {
  if (!result.value) {
    return;
  }
  if (!isTauriRuntime()) {
    download();
    return;
  }
  printNotice.value = null;
  try {
    const path = await savePdf(
      result.value.pdf_base64,
      renderFileName(result.value),
    );
    if (path) {
      printNotice.value = { tone: 'ok', message: `已保存到 ${path}` };
    }
  } catch (error: unknown) {
    printNotice.value = { tone: 'error', message: errorMessage(error) };
  }
}

async function openPdfFile(): Promise<void> {
  if (!result.value) {
    return;
  }
  if (!isTauriRuntime()) {
    openForPrint();
    return;
  }
  printNotice.value = null;
  try {
    await openPdf(result.value.pdf_base64, renderFileName(result.value));
    printNotice.value = {
      tone: 'ok',
      message: '已在系统查看器中打开 PDF。',
    };
  } catch (error: unknown) {
    printNotice.value = { tone: 'error', message: errorMessage(error) };
  }
}

function download(): void {
  if (!result.value) {
    return;
  }
  downloadBlob(
    pdfBlobFromBase64(result.value.pdf_base64),
    renderFileName(result.value),
  );
}

function openForPrint(): void {
  if (!result.value || typeof window === 'undefined') {
    return;
  }
  const blob = pdfBlobFromBase64(result.value.pdf_base64);
  const url = URL.createObjectURL(blob);
  // `noopener` makes window.open return null even on success, so open first
  // and then detach the opener to keep the popup detection meaningful.
  const opened = window.open(url, '_blank');
  if (!opened) {
    URL.revokeObjectURL(url);
    renderError.value = '浏览器阻止了打印窗口，请允许弹窗或直接下载 PDF。';
    return;
  }
  opened.opener = null;
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
</script>

<template>
  <SideDrawer
    :open="open"
    title="打印与预览"
    eyebrow="PRINT"
    width="min(820px, 96vw)"
    @close="emit('close')"
  >
    <div class="print-head">
      <div>
        <p class="print-doc">{{ docNo || docId }}</p>
        <p class="print-meta">
          预览、直接打印与下载均使用服务端最终 PDF，份数已包含在生成的文件中；仓库等受限角色看到的金额已按字段策略脱敏。
        </p>
      </div>
    </div>

    <div class="form-grid">
      <label class="form-field form-field--full">
        <span>模板</span>
        <select v-model="selectedTemplateId" :disabled="templatesLoading || rendering">
          <option value="">自动匹配（客户绑定 → 默认模板 → 内置）</option>
          <option
            v-for="template in activeTemplates"
            :key="template.id"
            :value="template.id"
          >
            {{ template.name }} · {{ template.code }} · v{{ template.current_version }}
            {{ template.is_default ? ' · 默认' : '' }}
          </option>
        </select>
      </label>
      <label class="form-field">
        <span>份数</span>
        <input
          v-model.number="copies"
          type="number"
          min="1"
          max="99"
          :disabled="rendering"
        />
      </label>
      <div class="form-field print-render-action">
        <span>&nbsp;</span>
        <button
          type="button"
          class="primary-button"
          :disabled="!canRender"
          @click="render(Boolean(result))"
        >
          {{ rendering ? '生成中…' : result ? '重新生成 PDF' : '生成 PDF' }}
        </button>
      </div>
    </div>

    <p v-if="templatesError" class="form-error">模板加载失败：{{ templatesError }}</p>
    <p v-else-if="!templatesLoading && activeTemplates.length === 0" class="form-hint">
      当前单据类型还没有启用模板，将按服务端自动匹配规则尝试生成。
    </p>
    <p v-if="templateNotice" class="form-hint template-notice">
      {{ templateNotice }}
    </p>

    <p v-if="selectedTemplate && selectedTemplate.status !== 'ACTIVE'" class="form-hint">
      所选模板状态为「{{ templateStatusLabel(selectedTemplate.status) }}」，可能无法打印。
    </p>

    <div v-if="renderError" class="notice-banner notice-banner--error" role="alert">
      <div>
        <strong>打印失败</strong>
        <p>{{ renderError }}</p>
      </div>
      <button type="button" @click="renderError = null">关闭</button>
    </div>

    <template v-if="result">
      <div class="print-file">
        <div>
          <strong>{{ result.file_name }}</strong>
          <span>
            {{ formatBytes(result.size_bytes) }} · 模板 v{{ result.template_version }}
            · {{ result.cached ? '缓存命中' : '新生成' }}
          </span>
        </div>
        <div class="print-file__actions">
          <button type="button" class="ghost-button small-button" @click="openPdfFile">
            打开 PDF
          </button>
          <button type="button" class="ghost-button small-button" @click="savePdfFile">
            下载 PDF
          </button>
        </div>
      </div>

      <div class="print-direct">
        <label class="form-field print-direct__printer">
          <span>打印机</span>
          <select v-model="selectedPrinter" :disabled="printersLoading || printing">
            <option value="">服务器默认打印机</option>
            <option
              v-for="printer in printers"
              :key="printer.name"
              :value="printer.name"
            >
              {{ printerDisplayName(printer.name) }}{{ printer.is_default ? ' · 默认' : '' }}
            </option>
          </select>
        </label>
        <button
          type="button"
          class="primary-button print-direct__action"
          :disabled="printing"
          @click="directPrint"
        >
          {{ printing ? '正在打印…' : '直接打印' }}
        </button>
      </div>

      <p v-if="printersLoading" class="form-hint print-direct__hint">
        正在读取打印机列表…
      </p>
      <p v-else-if="printersError" class="form-hint print-direct__hint">
        {{ printersError }}
      </p>

      <p
        v-if="printNotice"
        class="print-direct__notice"
        :class="{
          'is-ok': printNotice.tone === 'ok',
          'is-error': printNotice.tone === 'error',
          'is-warn': printNotice.tone === 'warn',
        }"
        :role="printNotice.tone === 'error' ? 'alert' : 'status'"
      >
        {{ printNotice.message }}
      </p>
    </template>

    <PdfPreview :bytes="pdfBytes" />
  </SideDrawer>
</template>

<style scoped>
.print-head {
  margin-bottom: 16px;
}

.print-doc {
  margin: 0;
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 0.95rem;
  font-weight: 700;
}

.print-meta {
  margin: 5px 0 0;
  color: var(--ink-muted);
  font-size: 0.7rem;
  line-height: 1.55;
}

.print-render-action {
  justify-content: flex-end;
}

.template-notice {
  margin: 2px 0 8px;
  color: var(--ink-muted);
}

.print-file {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin: 18px 0 12px;
  padding: 12px 14px;
  border: 1px solid rgba(47, 125, 90, 0.24);
  border-radius: var(--radius-md);
  background: var(--success-wash);
}

.print-file strong {
  display: block;
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 0.74rem;
}

.print-file span {
  color: var(--ink-muted);
  font-size: 0.64rem;
}

.print-file__actions {
  display: flex;
  flex: 0 0 auto;
  gap: 8px;
}

.print-direct {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 12px;
  margin: 0 0 10px;
  padding: 12px 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.print-direct__printer {
  flex: 1 1 220px;
  margin: 0;
}

.print-direct__action {
  flex: 0 0 auto;
}

.print-direct__hint {
  margin: 0 0 10px;
}

.print-direct__notice {
  margin: 0 0 12px;
  padding: 8px 12px;
  border-radius: var(--radius-md);
  font-size: 0.72rem;
  line-height: 1.5;
}

.print-direct__notice.is-ok {
  border: 1px solid rgba(47, 125, 90, 0.24);
  background: var(--success-wash);
  color: var(--ink-strong);
}

.print-direct__notice.is-error {
  border: 1px solid rgba(190, 60, 60, 0.28);
  background: rgba(190, 60, 60, 0.08);
  color: var(--danger);
}

.print-direct__notice.is-warn {
  border: 1px solid rgba(190, 140, 60, 0.3);
  background: rgba(190, 140, 60, 0.1);
  color: var(--ink-strong);
}

.notice-banner p {
  margin: 4px 0 0;
}
</style>
