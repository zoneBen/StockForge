<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage } from '@/api/client';
import { listPrintTemplates, renderPrintBatch } from '@/api/printing';
import {
  base64ToBytes,
  downloadBlob,
  formatBytes,
  pdfBlobFromBase64,
  sanitizeFileName,
} from './printingModel';
import type { PrintBatchResult, PrintTemplate } from '@/api/types';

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
    void loadTemplates();
    void render();
  },
  { immediate: true },
);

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
  } catch (renderError: unknown) {
    result.value = null;
    pdfBytes.value = null;
    error.value = errorMessage(renderError);
  } finally {
    rendering.value = false;
  }
}

function download(): void {
  if (!result.value) {
    return;
  }
  downloadBlob(
    pdfBlobFromBase64(result.value.pdf_base64),
    sanitizeFileName(result.value.file_name, 'production-batch.pdf'),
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
          已选择 {{ docIds.length }} 张单据，按列表顺序合并为一份 PDF；每张单据单独校验权限、脱敏与打印日志。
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
          <button type="button" class="ghost-button small-button" @click="openForPrint">
            系统打印
          </button>
          <button type="button" class="ghost-button small-button" @click="download">
            下载 PDF
          </button>
        </div>
      </div>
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
</style>
