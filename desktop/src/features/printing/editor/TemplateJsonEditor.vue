<script setup lang="ts">
/**
 * Raw TemplateModel JSON editor. The text is bound directly to the draft; the
 * parent owns parsing/error text and the visual conversion.
 */

import { computed } from 'vue';

const props = defineProps<{
  modelValue: string;
  error?: string | null;
  readonly?: boolean;
}>();

const emit = defineEmits<{
  'update:modelValue': [value: string];
  format: [];
}>();

const lineCount = computed(() => props.modelValue.split('\n').length);

function onInput(event: Event): void {
  emit('update:modelValue', (event.target as HTMLTextAreaElement).value);
}
</script>

<template>
  <div class="json-editor">
    <div class="json-toolbar">
      <span class="json-title">TEMPLATE MODEL · schema_version 1</span>
      <span class="json-meta">{{ lineCount }} 行 · {{ modelValue.length }} 字符</span>
      <button
        type="button"
        class="ghost-button small-button"
        :disabled="readonly"
        @click="emit('format')"
      >
        格式化
      </button>
    </div>
    <div v-if="error" class="json-error" role="alert">
      <span class="json-error-dot" />
      <span>{{ error }}</span>
    </div>
    <textarea
      class="json-textarea"
      spellcheck="false"
      :readonly="readonly"
      :value="modelValue"
      placeholder="粘贴 TemplateModel JSON"
      @input="onInput"
    />
    <p class="json-hint">
      模型由服务端做完整校验（区块、变量、过滤器、纸张与颜色）。保存后生成新版本快照；
      切回可视化会自动解析并按图层规则迁移旧字段。
    </p>
  </div>
</template>

<style scoped>
.json-editor {
  display: flex;
  height: 100%;
  min-height: 0;
  flex-direction: column;
  gap: 8px;
  padding: 14px;
}

.json-toolbar {
  display: flex;
  align-items: center;
  gap: 10px;
}

.json-title {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  letter-spacing: 0.1em;
}

.json-meta {
  margin-right: auto;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.55rem;
}

.json-error {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 6px 9px;
  border: 1px solid rgba(194, 75, 75, 0.28);
  border-radius: 5px;
  background: var(--danger-wash);
  color: var(--danger);
  font-size: 0.66rem;
}

.json-error-dot {
  width: 6px;
  height: 6px;
  flex: 0 0 6px;
  border-radius: 50%;
  background: var(--danger);
}

.json-textarea {
  width: 100%;
  min-height: 0;
  flex: 1;
  padding: 12px 14px;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background:
    linear-gradient(180deg, rgba(43, 90, 156, 0.035), transparent 42px),
    var(--surface-raised);
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 0.7rem;
  line-height: 1.6;
  resize: none;
  tab-size: 2;
  white-space: pre;
}

.json-textarea:focus {
  border-color: var(--forge-orange);
  outline: none;
  box-shadow: 0 0 0 3px rgba(43, 90, 156, 0.12);
}

.json-textarea[readonly] {
  background: var(--surface-muted);
  color: var(--ink-muted);
}

.json-hint {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.58rem;
  line-height: 1.55;
}
</style>
