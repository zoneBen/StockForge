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
  renderPrintBatch,
} from '@/api/printing';
import { isTauriRuntime } from '@/api/transport';
import {
  base64ToBytes,
  downloadBlob,
  formatBytes,
  pdfBlobFromBase64,
  printerDisplayName,
  sanitizeFileName,
} from './printingModel';
import type {
  PrintBatchResult,
  PrintJob,
  PrintTemplate,
  ServerPrinter,
} from '@/api/types';

const PdfPreview = defineAsyncComponent(() => import('./PdfPreview.vue'));

const props = defineProps<{
  open: boolean;
  docType: string;
  docIds: string[];
  label?: string;
}>();

const emit = defineEmits<{
  close: [];
}>();

const templates = ref<PrintTemplate[]>([]);
const selectedTemplateId = ref('');
const rendering = ref(false);
const error = ref<string | null>(null);
const result = ref<PrintBatchResult | null>(null);
const pdfBytes = ref<Uint8Array | null>(null);

const printers = ref<ServerPrinter[]>([]);
const printersLoading = ref(false);
const printersError = ref<string | null>(null);
const selectedPrinter = ref('');
const printing = ref(false);
const printNotice = ref<{
  tone: 'ok' | 'error' | 'warn';
  message: string;
} | null>(null);

const PRINT_POLL_INTERVAL_MS = 1_000;
const PRINT_POLL_ATTEMPTS = 30;

const activeTemplates = computed(() =>
  templates.value.filter(
    (template) =>
      template.status === 'ACTIVE' &&
      template.doc_type === props.docType,
  ),
);

watch(
  () => props.open,
  (open) => {
    if (!open) {
      return;
    }
    selectedTemplateId.value = '';
    result.value = null;
    pdfBytes.value = null;
    error.value = null;
    printers.value = [];
    printersError.value = null;
    printersLoading.value = false;
    selectedPrinter.value = '';
    printNotice.value = null;
    void loadTemplates();
    void loadPrinters();
    void render();
  },
  { immediate: true },
);

async function loadPrinters(): Promise<void> {
  printersLoading.value = true;
  printersError.value = null;
  try {
    const loaded = await listPrinters();
    printers.value = loaded;
    selectedPrinter.value =
      loaded.find((printer) => printer.is_default)?.name ?? '';
  } catch (error: unknown) {
    printers.value = [];
    printersError.value = errorMessage(error);
  } finally {
    printersLoading.value = false;
  }
}

async function loadTemplates(): Promise<void> {
  try {
    templates.value = await listPrintTemplates(props.docType);
  } catch {
    templates.value = [];
  }
}

async function render(): Promise<void> {
  if (!props.open || props.docIds.length === 0 || rendering.value) {
    return;
  }
  rendering.value = true;
  error.value = null;
  try {
    const output = await renderPrintBatch({
      docType: props.docType,
      docIds: props.docIds,
      templateId: selectedTemplateId.value || undefined,
    });
    result.value = output;
    pdfBytes.value = base64ToBytes(output.pdf_base64);
    printNotice.value = null;
  } catch (renderError: unknown) {
    result.value = null;
    pdfBytes.value = null;
    printNotice.value = null;
    error.value = errorMessage(renderError);
  } finally {
    rendering.value = false;
  }
}

function isTerminal(job: PrintJob): boolean {
  return ['SUCCESS', 'FAILED', 'CANCELED'].includes(job.status);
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

async function pollJob(job: PrintJob): Promise<PrintJob> {
  let current = job;
  for (let attempt = 0; attempt < PRINT_POLL_ATTEMPTS; attempt += 1) {
    if (isTerminal(current)) {
      return current;
    }
    await new Promise((resolve) => setTimeout(resolve, PRINT_POLL_INTERVAL_MS));
    try {
      current = await getPrintJob(job.id);
    } catch {
      return current;
    }
  }
  return current;
}

async function directPrint(): Promise<void> {
  if (!result.value || printing.value || props.docIds.length === 0) {
    return;
  }
  printing.value = true;
  printNotice.value = null;
  const printer = selectedPrinter.value.trim();
  try {
    // One server job per document, so each one is masked/logged independently.
    const jobs = await Promise.all(
      props.docIds.map((docId) =>
        createPrintJob({
          doc_type: props.docType,
          doc_id: docId,
          template_id: selectedTemplateId.value || undefined,
          copies: 1,
          printer_name: printer || undefined,
        }),
      ),
    );
    printNotice.value = {
      tone: 'warn',
      message: `已提交 ${jobs.length} 个打印任务，正在等待服务器…`,
    };
    const finals = await Promise.all(jobs.map((job) => pollJob(job)));
    const failed = finals.filter((job) => job.status === 'FAILED');
    const pending = finals.filter((job) => !isTerminal(job));
    const succeeded = finals.length - failed.length - pending.length;
    if (failed.length > 0) {
      const detail = failed
        .map(
          (job) =>
            `${job.doc_no || job.doc_id}：${
              job.error_message || jobStatusLabel(job.status)
            }`,
        )
        .join('；');
      printNotice.value = {
        tone: 'error',
        message: `成功 ${succeeded} 个，失败 ${failed.length} 个。${detail}`,
      };
    } else if (pending.length > 0) {
      printNotice.value = {
        tone: 'warn',
        message: `成功 ${succeeded} 个，${pending.length} 个仍在服务器处理中。`,
      };
    } else {
      printNotice.value = {
        tone: 'ok',
        message: printer
          ? `已发送 ${succeeded} 个任务到打印机「${printer}」。`
          : `已发送 ${succeeded} 个任务到服务器默认打印机。`,
      };
    }
  } catch (error: unknown) {
    printNotice.value = { tone: 'error', message: errorMessage(error) };
  } finally {
    printing.value = false;
  }
}

function batchFileName(): string {
  return result.value
    ? sanitizeFileName(result.value.file_name, 'production-batch.pdf')
    : 'production-batch.pdf';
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
    const path = await savePdf(result.value.pdf_base64, batchFileName());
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
    await openPdf(result.value.pdf_base64, batchFileName());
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
    batchFileName(),
  );
}

function openForPrint(): void {
  if (!result.value) {
    return;
  }
  const url = URL.createObjectURL(pdfBlobFromBase64(result.value.pdf_base64));
  const opened = window.open(url, '_blank');
  if (!opened) {
    URL.revokeObjectURL(url);
    error.value = '浏览器阻止了打印窗口，请允许弹窗或直接下载 PDF。';
    return;
  }
  opened.opener = null;
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
</script>

<template>
  <SideDrawer
    :open="open"
    title="批量打印"
    eyebrow="BATCH PRINT"
    width="min(860px, 96vw)"
    @close="emit('close')"
  >
    <div class="batch-head">
      <div>
        <p class="batch-title">{{ label || docType }}</p>
        <p class="batch-meta">
          已选择 {{ docIds.length }} 张单据，按列表顺序合并为一份 PDF；每张单据单独校验权限、脱敏与打印日志。预览、直接打印与下载均使用这份合并后的 PDF。
        </p>
      </div>
    </div>

    <div class="form-grid">
      <label class="form-field form-field--full">
        <span>模板</span>
        <select v-model="selectedTemplateId" :disabled="rendering" @change="render">
          <option value="">自动匹配（每张单据按绑定/默认模板）</option>
          <option
            v-for="template in activeTemplates"
            :key="template.id"
            :value="template.id"
          >
            {{ template.name }} · {{ template.code }} · v{{ template.current_version }}
          </option>
        </select>
      </label>
      <div class="form-field form-field--full batch-actions">
        <button type="button" class="primary-button" :disabled="rendering" @click="render">
          {{ rendering ? '合并中…' : result ? '重新生成' : '生成合并 PDF' }}
        </button>
      </div>
    </div>

    <p v-if="error" class="notice-banner notice-banner--error">
      <span>{{ error }}</span>
      <button type="button" @click="error = null">关闭</button>
    </p>

    <template v-if="result">
      <div class="batch-file">
        <div>
          <strong>{{ result.file_name }}</strong>
          <span>
            {{ result.doc_count }} 张 · {{ formatBytes(result.size_bytes) }}
          </span>
        </div>
        <div class="batch-file__actions">
          <button type="button" class="ghost-button small-button" @click="openPdfFile">
            打开 PDF
          </button>
          <button type="button" class="ghost-button small-button" @click="savePdfFile">
            下载 PDF
          </button>
        </div>
      </div>

      <div class="batch-direct">
        <label class="form-field batch-direct__printer">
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
          class="primary-button batch-direct__action"
          :disabled="printing"
          @click="directPrint"
        >
          {{ printing ? '正在打印…' : `直接打印 ${docIds.length} 个任务` }}
        </button>
      </div>

      <p v-if="printersLoading" class="form-hint batch-direct__hint">
        正在读取打印机列表…
      </p>
      <p v-else-if="printersError" class="form-hint batch-direct__hint">
        {{ printersError }}
      </p>

      <p
        v-if="printNotice"
        class="batch-direct__notice"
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
.batch-head {
  margin-bottom: 16px;
}

.batch-title {
  margin: 0;
  color: var(--ink-strong);
  font-size: 0.95rem;
  font-weight: 700;
}

.batch-meta {
  margin: 5px 0 0;
  color: var(--ink-muted);
  font-size: 0.7rem;
  line-height: 1.55;
}

.batch-actions {
  align-items: flex-start;
}

.batch-file {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin: 16px 0 12px;
  padding: 12px 14px;
  border: 1px solid rgba(47, 125, 90, 0.24);
  border-radius: var(--radius-md);
  background: var(--success-wash);
}

.batch-file strong {
  display: block;
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 0.74rem;
}

.batch-file span {
  color: var(--ink-muted);
  font-size: 0.64rem;
}

.batch-file__actions {
  display: flex;
  flex: 0 0 auto;
  gap: 8px;
}

.batch-direct {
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

.batch-direct__printer {
  flex: 1 1 220px;
  margin: 0;
}

.batch-direct__action {
  flex: 0 0 auto;
}

.batch-direct__hint {
  margin: 0 0 10px;
}

.batch-direct__notice {
  margin: 0 0 12px;
  padding: 8px 12px;
  border-radius: var(--radius-md);
  font-size: 0.72rem;
  line-height: 1.5;
}

.batch-direct__notice.is-ok {
  border: 1px solid rgba(47, 125, 90, 0.24);
  background: var(--success-wash);
  color: var(--ink-strong);
}

.batch-direct__notice.is-error {
  border: 1px solid rgba(190, 60, 60, 0.28);
  background: rgba(190, 60, 60, 0.08);
  color: var(--danger);
}

.batch-direct__notice.is-warn {
  border: 1px solid rgba(190, 140, 60, 0.3);
  background: rgba(190, 140, 60, 0.1);
  color: var(--ink-strong);
}
</style>
