<script setup lang="ts">
import { computed } from 'vue';
import MoneyText from '@/components/MoneyText.vue';
import type { DocumentField, DocumentFieldValue } from '@/api/types';

interface Props {
  field: DocumentField;
  modelValue: DocumentFieldValue;
  resource?: string;
  disabled?: boolean;
  compact?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  resource: '',
  disabled: false,
  compact: false,
});

const emit = defineEmits<{
  'update:model-value': [value: DocumentFieldValue];
}>();

const isComputed = computed(() => Boolean(props.field.readonly || props.field.computed));
const isMoney = computed(
  () => props.field.type === 'decimal' && Boolean(props.field.computed),
);
const isBoolean = computed(() => props.field.type === 'boolean');
const isSelect = computed(
  () => props.field.type === 'select' && (props.field.options?.length ?? 0) > 0,
);
const isTextarea = computed(() => props.field.type === 'textarea');
const isPicker = computed(() =>
  ['product', 'sku', 'partner', 'warehouse', 'unit', 'batch'].includes(props.field.type),
);
const inputMode = computed(() =>
  ['decimal', 'integer'].includes(props.field.type) ? 'decimal' : 'text',
);
const placeholder = computed(() => {
  if (isPicker.value) {
    return `${props.field.label}（M0 文本占位）`;
  }
  return props.field.label;
});
const textValue = computed(() =>
  props.modelValue === null || props.modelValue === undefined
    ? ''
    : String(props.modelValue),
);
const displayValue = computed(() =>
  textValue.value === '' ? '—' : textValue.value,
);

function onTextInput(event: Event): void {
  const target = event.target as HTMLInputElement | HTMLTextAreaElement;
  emit('update:model-value', target.value);
}

function onSelect(event: Event): void {
  const target = event.target as HTMLSelectElement;
  emit('update:model-value', target.value);
}

function onBoolean(event: Event): void {
  const target = event.target as HTMLInputElement;
  emit('update:model-value', target.checked);
}
</script>

<template>
  <label class="metadata-field" :class="{ 'metadata-field--compact': compact }">
    <span v-if="!compact" class="metadata-field__label">
      {{ field.label }}
      <em v-if="field.required" aria-label="必填">*</em>
      <span v-if="field.field_policy" class="metadata-field__policy">
        {{ field.field_policy }}
      </span>
    </span>

    <span v-if="isComputed" class="metadata-field__computed" :title="field.computed">
      <MoneyText
        v-if="isMoney"
        :value="modelValue === null ? null : String(modelValue)"
        :resource="resource"
        :field="field.key"
      />
      <template v-else>{{ displayValue }}</template>
    </span>

    <span v-else-if="isBoolean" class="metadata-field__checkbox">
      <input
        type="checkbox"
        :checked="Boolean(modelValue)"
        :disabled="disabled"
        :aria-label="field.label"
        @change="onBoolean"
      />
      <span>{{ modelValue ? '是' : '否' }}</span>
    </span>

    <select
      v-else-if="isSelect"
      class="metadata-field__input"
      :value="textValue"
      :disabled="disabled"
      :aria-label="field.label"
      @change="onSelect"
    >
      <option value="">请选择{{ field.label }}</option>
      <option
        v-for="option in field.options"
        :key="option.value"
        :value="option.value"
      >
        {{ option.label }}
      </option>
    </select>

    <textarea
      v-else-if="isTextarea"
      class="metadata-field__input metadata-field__textarea"
      :value="textValue"
      :placeholder="placeholder"
      :maxlength="field.max_length"
      :disabled="disabled"
      :aria-label="field.label"
      rows="2"
      @input="onTextInput"
    />

    <input
      v-else
      class="metadata-field__input"
      :class="{ 'metadata-field__input--picker': isPicker }"
      :value="textValue"
      :type="field.type === 'date' ? 'date' : 'text'"
      :inputmode="inputMode"
      :placeholder="placeholder"
      :maxlength="field.max_length"
      :disabled="disabled"
      :aria-label="field.label"
      autocomplete="off"
      @input="onTextInput"
    />

    <span
      v-if="!compact && (field.computed || field.visible_when || isPicker)"
      class="metadata-field__hint"
    >
      <template v-if="field.computed">计算：{{ field.computed }}</template>
      <template v-else-if="field.visible_when">显示条件：{{ field.visible_when }}</template>
      <template v-else>拾取器将在 M1 接入</template>
    </span>
  </label>
</template>

<style scoped>
.metadata-field {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 5px;
}

.metadata-field__label {
  display: flex;
  align-items: center;
  gap: 5px;
  color: var(--ink-muted);
  font-size: 0.72rem;
  font-weight: 620;
}

.metadata-field__label em {
  color: var(--forge-orange);
  font-style: normal;
}

.metadata-field__policy {
  margin-left: auto;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.54rem;
  font-weight: 500;
  text-transform: uppercase;
}

.metadata-field__input,
.metadata-field__computed {
  width: 100%;
  min-width: 0;
  height: 36px;
  padding: 0 10px;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background: var(--surface-raised);
  color: var(--ink);
  font-size: 0.8rem;
  transition:
    border-color var(--duration-fast),
    box-shadow var(--duration-fast);
}

.metadata-field__computed {
  display: flex;
  align-items: center;
  border-style: dashed;
  background: var(--surface-muted);
  color: var(--ink-muted);
}

.metadata-field__input:hover {
  border-color: var(--ink-faint);
}

.metadata-field__input:focus {
  border-color: var(--forge-orange);
  outline: none;
  box-shadow: 0 0 0 3px rgba(228, 87, 46, 0.1);
}

.metadata-field__input:disabled {
  background: var(--surface-muted);
  color: var(--ink-faint);
}

.metadata-field__input--picker {
  border-left: 3px solid var(--flow-blue);
}

.metadata-field__textarea {
  height: auto;
  min-height: 62px;
  padding: 8px 10px;
  resize: vertical;
}

.metadata-field__checkbox {
  display: flex;
  height: 36px;
  align-items: center;
  gap: 7px;
  color: var(--ink-muted);
  font-size: 0.78rem;
}

.metadata-field__checkbox input {
  width: 15px;
  height: 15px;
  accent-color: var(--forge-orange);
}

.metadata-field__hint {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  line-height: 1.4;
}

.metadata-field--compact {
  gap: 0;
}

.metadata-field--compact .metadata-field__input,
.metadata-field--compact .metadata-field__computed {
  height: 32px;
  border-color: transparent;
  background: transparent;
}

.metadata-field--compact .metadata-field__input:hover {
  border-color: var(--line);
  background: var(--surface-raised);
}

.metadata-field--compact .metadata-field__input:focus {
  border-color: var(--forge-orange);
  background: var(--surface-raised);
}
</style>
