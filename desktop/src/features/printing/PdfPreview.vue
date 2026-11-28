<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue';
import * as pdfjsLib from 'pdfjs-dist';
import workerUrl from 'pdfjs-dist/build/pdf.worker.min.mjs?url';

pdfjsLib.GlobalWorkerOptions.workerSrc = workerUrl;

const props = defineProps<{
  bytes: Uint8Array | null;
}>();

const host = ref<HTMLDivElement | null>(null);
const loading = ref(false);
const error = ref<string | null>(null);
const pages = ref(0);

let documentTask: pdfjsLib.PDFDocumentLoadingTask | null = null;
let generation = 0;

watch(
  () => props.bytes,
  () => {
    void render();
  },
  { immediate: true },
);

onBeforeUnmount(() => {
  generation += 1;
  void documentTask?.destroy();
  documentTask = null;
});

async function render(): Promise<void> {
  const bytes = props.bytes;
  generation += 1;
  const current = generation;

  await documentTask?.destroy();
  documentTask = null;
  pages.value = 0;
  error.value = null;
  loading.value = false;
  if (host.value) {
    host.value.replaceChildren();
  }
  if (!bytes || bytes.length === 0 || !host.value) {
    return;
  }

  loading.value = true;
  try {
    // pdf.js transfers the buffer; hand it a copy so the caller can reuse it.
    const task = pdfjsLib.getDocument({ data: bytes.slice() });
    documentTask = task;
    const pdfDocument = await task.promise;
    if (current !== generation || !host.value) {
      await pdfDocument.destroy();
      return;
    }
    pages.value = pdfDocument.numPages;

    for (let pageNumber = 1; pageNumber <= pdfDocument.numPages; pageNumber += 1) {
      if (current !== generation || !host.value) {
        return;
      }
      const page = await pdfDocument.getPage(pageNumber);
      const baseViewport = page.getViewport({ scale: 1 });
      const available = Math.max(host.value.clientWidth - 2, 320);
      const scale = Math.min(available / baseViewport.width, 2);
      const viewport = page.getViewport({ scale });
      const ratio = Math.min(window.devicePixelRatio || 1, 2);

      const canvas = document.createElement('canvas');
      canvas.width = Math.floor(viewport.width * ratio);
      canvas.height = Math.floor(viewport.height * ratio);
      canvas.style.width = `${Math.floor(viewport.width)}px`;
      canvas.style.height = `${Math.floor(viewport.height)}px`;
      canvas.className = 'pdf-page';

      const context = canvas.getContext('2d');
      if (!context) {
        throw new Error('无法创建 PDF 画布');
      }
      host.value.appendChild(canvas);

      await page.render({
        canvasContext: context,
        viewport,
        transform: ratio === 1 ? undefined : [ratio, 0, 0, ratio, 0, 0],
      }).promise;
      page.cleanup();
    }
  } catch (renderError: unknown) {
    if (current === generation) {
      error.value =
        renderError instanceof Error ? renderError.message : 'PDF 渲染失败';
    }
  } finally {
    if (current === generation) {
      loading.value = false;
    }
  }
}
</script>

<template>
  <div class="pdf-preview">
    <div v-if="loading" class="pdf-status">PDF 渲染中…</div>
    <div v-else-if="error" class="pdf-status is-error">{{ error }}</div>
    <div v-else-if="!bytes" class="pdf-status">尚未生成 PDF</div>
    <div class="pdf-canvas-host" ref="host" />
    <p v-if="pages > 0 && !loading" class="pdf-pages">共 {{ pages }} 页</p>
  </div>
</template>

<style scoped>
.pdf-preview {
  display: flex;
  min-height: 240px;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  padding: 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.pdf-status {
  display: grid;
  min-height: 220px;
  color: var(--ink-faint);
  font-size: 0.78rem;
  place-items: center;
}

.pdf-status.is-error {
  color: var(--danger);
}

.pdf-canvas-host {
  display: flex;
  width: 100%;
  flex-direction: column;
  align-items: center;
  gap: 12px;
}

.pdf-canvas-host :deep(.pdf-page) {
  max-width: 100%;
  border: 1px solid var(--line);
  border-radius: 4px;
  background: #fff;
  box-shadow: var(--shadow-sm);
}

.pdf-pages {
  margin: 0;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  letter-spacing: 0.08em;
}
</style>
