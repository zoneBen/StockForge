<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
import type { CompanyAsset } from '@/api/companyAssets';
import { splitTemplateText } from '../templateText';
import VariablePicker from './VariablePicker.vue';

const props = withDefaults(
  defineProps<{
    modelValue: string;
    label?: string;
    readonly?: boolean;
    multiline?: boolean;
    imageMode?: boolean;
    placeholder?: string;
    maxlength?: number;
    rows?: number;
    companyAssets?: CompanyAsset[];
  }>(),
  {
    label: '',
    readonly: false,
    multiline: false,
    imageMode: false,
    placeholder: '',
    rows: 3,
    companyAssets: () => [],
  },
);

const emit = defineEmits<{
  'update:modelValue': [value: string];
}>();

const rootEl = ref<HTMLElement | null>(null);
const inputEl = ref<HTMLInputElement | HTMLTextAreaElement | null>(null);
const pickerOpen = ref(false);

const uid =
  typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
    ? crypto.randomUUID()
    : Math.random().toString(36).slice(2);
const controlId = `vtf-${uid}`;

const error = computed(() =>
  props.imageMode ? null : splitTemplateText(props.modelValue).error,
);

const effectivePlaceholder = computed(() => {
  if (props.placeholder) {
    return props.placeholder;
  }
  return props.imageMode ? 'company.logo 或 data:image/...' : '';
});

function onInput(event: Event): void {
  const target = event.target as HTMLInputElement | HTMLTextAreaElement;
  emit('update:modelValue', target.value);
}

function togglePicker(): void {
  if (props.readonly) {
    return;
  }
  pickerOpen.value = !pickerOpen.value;
}

function insertToken(token: string): void {
  if (props.readonly) {
    return;
  }
  const current = props.modelValue ?? '';
  const element = inputEl.value;
  const start =
    element && typeof element.selectionStart === 'number'
      ? element.selectionStart
      : current.length;
  const end =
    element && typeof element.selectionEnd === 'number' ? element.selectionEnd : start;
  const next = `${current.slice(0, start)}${token}${current.slice(end)}`;
  emit('update:modelValue', next);
  pickerOpen.value = false;
  void nextTick(() => {
    const target = inputEl.value;
    if (!target) {
      return;
    }
    target.focus();
    const caret = start + token.length;
    target.setSelectionRange(caret, caret);
  });
}

function onDocumentPointerDown(event: Event): void {
  if (!pickerOpen.value) {
    return;
  }
  const root = rootEl.value;
  const target = event.target;
  if (root && target instanceof Node && root.contains(target)) {
    return;
  }
  pickerOpen.value = false;
}

function onDocumentKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && pickerOpen.value) {
    pickerOpen.value = false;
  }
}

onMounted(() => {
  if (typeof document === 'undefined') {
    return;
  }
  document.addEventListener('pointerdown', onDocumentPointerDown);
  document.addEventListener('keydown', onDocumentKeydown);
});

onBeforeUnmount(() => {
  if (typeof document === 'undefined') {
    return;
  }
  document.removeEventListener('pointerdown', onDocumentPointerDown);
  document.removeEventListener('keydown', onDocumentKeydown);
});
</script>

<template>
  <div ref="rootEl" class="form-field vtf-field">
    <label v-if="label" class="vtf-label" :for="controlId">{{ label }}</label>
    <div class="vtf-control">
      <textarea
        v-if="multiline"
        :id="controlId"
        ref="inputEl"
        class="vtf-input vtf-textarea"
        :value="modelValue"
        :rows="rows"
        :placeholder="effectivePlaceholder"
        :maxlength="maxlength"
        :readonly="readonly"
        :aria-invalid="error ? 'true' : undefined"
        spellcheck="false"
        @input="onInput"
      />
      <input
        v-else
        :id="controlId"
        ref="inputEl"
        class="vtf-input"
        type="text"
        :value="modelValue"
        :placeholder="effectivePlaceholder"
        :maxlength="maxlength"
        :readonly="readonly"
        :aria-invalid="error ? 'true' : undefined"
        spellcheck="false"
        @input="onInput"
      />
      <button
        type="button"
        class="ghost-button small-button vtf-insert"
        :disabled="readonly"
        :aria-expanded="pickerOpen"
        aria-haspopup="dialog"
        @click="togglePicker"
      >
        变量
      </button>
    </div>

    <div v-if="pickerOpen" class="vtf-picker">
      <VariablePicker
        :mode="imageMode ? 'image' : 'text'"
        :company-assets="companyAssets"
        :readonly="readonly"
        @select="insertToken"
      />
    </div>

    <small v-if="error" class="form-error" role="alert">{{ error }}</small>
    <small v-else-if="imageMode" class="form-hint">
      可插入图片变量或粘贴 data:image/... 数据。
    </small>
  </div>
</template>

<style scoped>
.vtf-field {
  position: relative;
}

.vtf-label {
  color: var(--ink-muted);
  font-size: 0.71rem;
  font-weight: 620;
}

.vtf-control {
  display: flex;
  align-items: flex-start;
  gap: 6px;
}

.vtf-input {
  flex: 1;
  min-width: 0;
  height: 34px;
  padding: 0 10px;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background: var(--surface-raised);
  color: var(--ink);
  font-size: 0.78rem;
}

.vtf-textarea {
  height: auto;
  min-height: 72px;
  padding: 8px 10px;
  line-height: 1.5;
  resize: vertical;
}

.vtf-input:focus {
  border-color: var(--forge-orange);
  outline: none;
  box-shadow: 0 0 0 3px rgba(43, 90, 156, 0.12);
}

.vtf-input[aria-invalid='true'] {
  border-color: var(--danger);
}

.vtf-input:read-only {
  background: var(--surface-muted);
}

.vtf-insert {
  flex: 0 0 auto;
  height: 34px;
}

.vtf-picker {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  z-index: 60;
}
</style>
