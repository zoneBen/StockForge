<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage } from '@/api/client';
import {
  listPrinters,
  openPdf,
  printPdf,
  savePdf,
} from '@/api/printLocal';
import { listPrintTemplates, renderPrintDocument } from '@/api/printing';
import { isTauriRuntime } from '@/api/transport';
import {
  base64ToBytes,
  downloadBlob,
  formatBytes,
  pdfBlobFromBase64,
  renderFileName,
  templateStatusLabel,
} from './printingModel';
import type { PrintRenderResult, PrintTemplate } from '@/api/types';

/** pdf.js is only fetched once a preview is actually requested. */
const PdfPreview = defineAsyncComponent(() => import('./PdfPreview.vue'));

const props = withDefaults(
  defineProps<{
    open: boolean;
    docType: string;
    docId: string;
    docNo?: string;
    templateDocType?: string;
  }>(),
  {
    docNo: '',
    templateDocType: '',
  },
);

const emit = defineEmits<{
  close: [];
}>();

const templates = ref<PrintTemplate[]>([]);
const templatesLoading = ref(false);
const templatesError = ref<string | null>(null);
const selectedTemplateId = ref('');
const copies = ref(1);

const result = ref<PrintRenderResult | null>(null);
const pdfBytes = ref<Uint8Array | null>(null);
const rendering = ref(false);
const renderError = ref<string | null>(null);

const printers = ref<string[]>([]);
const printersLoading = ref(false);
const printersError = ref<string | null>(null);
const selectedPrinter = ref('');
const printing = ref(false);
const printNotice = ref<{ tone: 'ok' | 'error'; message: string } | null>(null);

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
  () => {
    if (props.open) {
      void loadTemplates();
    }
  },
);

async function initialise(): Promise<void> {
  result.value = null;
  pdfBytes.value = null;
  renderError.value = null;
  copies.value = 1;
  selectedTemplateId.value = '';
  printers.value = [];
  printersError.value = null;
  printersLoading.value = false;
  selectedPrinter.value = '';
  printNotice.value = null;
  await loadTemplates();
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
    selectedPrinter.value = '';
    // Copies are already baked into the rendered PDF by the server.
    void loadPrinters();
  } catch (error: unknown) {
    result.value = null;
    pdfBytes.value = null;
    printNotice.value = null;
    renderError.value = errorMessage(error);
  } finally {
    rendering.value = false;
  }
}

async function directPrint(): Promise<void> {
  if (!result.value || printing.value) {
    return;
  }
  printing.value = true;
  printNotice.value = null;
  const printer = selectedPrinter.value;
  try {
    await printPdf(
      result.value.pdf_base64,
      renderFileName(result.value),
      printer || undefined,
    );
    printNotice.value = {
      tone: 'ok',
      message: printer
        ? `已发送到打印机「${printer}」。`
        : '已发送到系统默认打印机。',
    };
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
            <option value="">系统默认打印机</option>
            <option v-for="printer in printers" :key="printer" :value="printer">
              {{ printer }}
            </option>
          </select>
        </label>
        <button
          type="button"
          class="primary-button print-direct__action"
          :disabled="printing"
          @click="directPrint"
        >
          {{ printing ? '正在发送…' : '直接打印' }}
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
        :class="printNotice.tone === 'ok' ? 'is-ok' : 'is-error'"
        :role="printNotice.tone === 'ok' ? 'status' : 'alert'"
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

.notice-banner p {
  margin: 4px 0 0;
}
</style>
