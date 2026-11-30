<script setup lang="ts">
/**
 * Modal for the saved-version PDF preview. It always asks the server for the
 * stored template version, so local unsaved edits are intentionally ignored.
 */

import { defineAsyncComponent, ref, watch } from 'vue';
import { errorMessage } from '@/api/client';
import { previewPrintTemplate } from '@/api/printing';
import { base64ToBytes } from '../printingModel';
import type { PrintTemplate } from '@/api/types';

/** pdf.js is only fetched when a preview is actually requested. */
const PdfPreview = defineAsyncComponent(() => import('../PdfPreview.vue'));

const props = defineProps<{
  open: boolean;
  template: PrintTemplate | null;
}>();

const emit = defineEmits<{
  close: [];
}>();

const loading = ref(false);
const error = ref<string | null>(null);
const bytes = ref<Uint8Array | null>(null);
let generation = 0;

watch(
  () => [props.open, props.template?.id] as const,
  () => {
    if (props.open) {
      void load();
    }
  },
  { immediate: true },
);

async function load(): Promise<void> {
  const current = ++generation;
  error.value = null;
  bytes.value = null;
  const template = props.template;
  if (!template?.id) {
    loading.value = false;
    return;
  }
  loading.value = true;
  try {
    const output = await previewPrintTemplate(template.id, { format: 'pdf' });
    if (current !== generation) {
      return;
    }
    if (!output.pdf_base64) {
      error.value = '服务端未返回 PDF';
      return;
    }
    bytes.value = base64ToBytes(output.pdf_base64);
  } catch (cause: unknown) {
    if (current !== generation) {
      return;
    }
    error.value = errorMessage(cause);
  } finally {
    if (current === generation) {
      loading.value = false;
    }
  }
}
</script>

<template>
  <div v-if="open" class="preview-mask" @click.self="emit('close')">
    <div class="preview-dialog" role="dialog" aria-modal="true" aria-label="模板预览">
      <header class="preview-head">
        <div>
          <h3>已保存版本预览</h3>
          <p class="preview-sub">
            {{ template?.name || '未命名模板' }}
            <template v-if="template">
              · v{{ template.current_version }} · {{ template.code }}
            </template>
          </p>
        </div>
        <button type="button" class="preview-close" aria-label="关闭" @click="emit('close')">
          ×
        </button>
      </header>

      <div class="preview-body">
        <div v-if="!template?.id" class="preview-empty">
          模板尚未保存，无法生成服务端预览。请先保存模板。
        </div>
        <div v-else-if="loading" class="preview-empty">正在生成 PDF 预览…</div>
        <div v-else-if="error" class="preview-empty is-error" role="alert">{{ error }}</div>
        <PdfPreview v-else :bytes="bytes" />
      </div>

      <footer class="preview-foot">
        <span class="preview-hint">预览使用已保存版本与样例单据上下文；修改后请先保存再预览。</span>
        <button type="button" class="ghost-button" @click="emit('close')">关闭</button>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.preview-mask {
  position: fixed;
  inset: 0;
  z-index: 3000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(15, 23, 42, 0.45);
}

.preview-dialog {
  display: flex;
  width: min(880px, 94vw);
  max-height: 92vh;
  flex-direction: column;
  border-radius: 10px;
  background: var(--surface-raised);
  box-shadow: var(--shadow-lg);
  overflow: hidden;
}

.preview-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 16px 20px;
  border-bottom: 1px solid var(--line);
}

.preview-head h3 {
  margin: 0;
  color: var(--ink-strong);
  font-size: 0.95rem;
}

.preview-sub {
  margin: 3px 0 0;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
}

.preview-close {
  display: inline-flex;
  width: 28px;
  height: 28px;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--surface-raised);
  color: var(--ink-muted);
  cursor: pointer;
  font-size: 1rem;
  line-height: 1;
}

.preview-close:hover {
  border-color: var(--danger);
  color: var(--danger);
}

.preview-body {
  min-height: 320px;
  padding: 16px;
  overflow: auto;
  background: var(--paper);
}

.preview-empty {
  display: grid;
  min-height: 300px;
  padding: 24px;
  border: 1px dashed var(--line-strong);
  border-radius: 6px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-size: 0.75rem;
  place-items: center;
  text-align: center;
}

.preview-empty.is-error {
  border-color: var(--danger);
  background: var(--danger-wash);
  color: var(--danger);
}

.preview-foot {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 20px;
  border-top: 1px solid var(--line);
}

.preview-hint {
  margin-right: auto;
  color: var(--ink-faint);
  font-size: 0.6rem;
}
</style>
