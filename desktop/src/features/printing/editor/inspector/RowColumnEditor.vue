<script setup lang="ts">
import { createBlock } from '../templateBlocks';
import { cssLengthError, equalWidths } from './fieldValidation';

const props = withDefaults(
  defineProps<{
    modelValue: readonly Record<string, unknown>[];
    readonly?: boolean;
  }>(),
  { readonly: false },
);

const emit = defineEmits<{
  'update:modelValue': [columns: Record<string, unknown>[]];
  'select-column-list': [index: number];
}>();

function stringOf(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function eventValue(event: Event): string {
  return (event.target as HTMLInputElement).value;
}

function childCount(column: Record<string, unknown>): number {
  return Array.isArray(column.blocks) ? column.blocks.length : 0;
}

function emitColumns(columns: Record<string, unknown>[]): void {
  if (props.readonly) {
    return;
  }
  emit('update:modelValue', columns);
}

function updateColumn(index: number, patch: Record<string, unknown>): void {
  emitColumns(
    props.modelValue.map((column, columnIndex) =>
      columnIndex === index ? { ...column, ...patch } : column,
    ),
  );
}

function addColumn(): void {
  emitColumns([...props.modelValue, { width: '', blocks: [createBlock('text')] }]);
}

function removeColumn(index: number): void {
  if (props.modelValue.length <= 1) {
    return;
  }
  emitColumns(props.modelValue.filter((_column, columnIndex) => columnIndex !== index));
}

function move(index: number, delta: -1 | 1): void {
  const target = index + delta;
  if (target < 0 || target >= props.modelValue.length) {
    return;
  }
  const next = [...props.modelValue];
  const [column] = next.splice(index, 1);
  next.splice(target, 0, column);
  emitColumns(next);
}

function equalize(): void {
  const widths = equalWidths(props.modelValue.length);
  if (widths.length === 0) {
    return;
  }
  emitColumns(
    props.modelValue.map((column, index) => ({ ...column, width: widths[index] })),
  );
}

function selectColumnList(index: number): void {
  emit('select-column-list', index);
}
</script>

<template>
  <div class="row-column-editor">
    <div class="row-col-head">
      <span class="row-col-title">分栏 · {{ modelValue.length }} 列</span>
      <div class="row-col-actions">
        <button
          type="button"
          class="ghost-button small-button"
          :disabled="readonly"
          @click="equalize"
        >
          均分列宽
        </button>
        <button
          type="button"
          class="ghost-button small-button"
          :disabled="readonly"
          @click="addColumn"
        >
          添加列
        </button>
      </div>
    </div>

    <div v-for="(column, index) in modelValue" :key="index" class="row-col-card">
      <div class="row-col-card-head">
        <span>列 {{ index + 1 }} · {{ childCount(column) }} 个区块</span>
        <div class="row-col-card-actions">
          <button
            type="button"
            class="ghost-button small-button"
            :disabled="readonly || index === 0"
            :aria-label="`上移第 ${index + 1} 列`"
            @click="move(index, -1)"
          >
            ↑
          </button>
          <button
            type="button"
            class="ghost-button small-button"
            :disabled="readonly || index === modelValue.length - 1"
            :aria-label="`下移第 ${index + 1} 列`"
            @click="move(index, 1)"
          >
            ↓
          </button>
          <button
            type="button"
            class="danger-button small-button"
            :disabled="readonly || modelValue.length <= 1"
            :aria-label="`删除第 ${index + 1} 列`"
            @click="removeColumn(index)"
          >
            删除
          </button>
        </div>
      </div>

      <div class="row-col-fields">
        <label class="form-field">
          <span>列宽</span>
          <input
            type="text"
            maxlength="20"
            :value="stringOf(column.width)"
            :disabled="readonly"
            placeholder="如 50%"
            :aria-invalid="cssLengthError(column.width, '列宽') ? 'true' : undefined"
            @input="updateColumn(index, { width: eventValue($event) })"
          />
          <small v-if="cssLengthError(column.width, '列宽')" class="form-error" role="alert">
            {{ cssLengthError(column.width, '列宽') }}
          </small>
        </label>
        <button
          type="button"
          class="ghost-button small-button row-col-select"
          @click="selectColumnList(index)"
        >
          选择子区块列表
        </button>
      </div>
    </div>

    <p class="form-hint">
      拖放或使用左侧区块面板可向所选列插入内容；分栏行至少保留一列。
    </p>
  </div>
</template>

<style scoped>
.row-column-editor {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.row-col-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.row-col-title {
  color: var(--ink-muted);
  font-size: 0.7rem;
  font-weight: 650;
}

.row-col-actions {
  display: flex;
  gap: 6px;
}

.row-col-card {
  padding: 9px 10px 10px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.row-col-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 7px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.57rem;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.row-col-card-actions {
  display: flex;
  gap: 4px;
}

.row-col-fields {
  display: flex;
  align-items: flex-end;
  gap: 8px;
}

.row-col-fields .form-field {
  flex: 1;
}

.row-col-fields .form-field > span {
  font-size: 0.63rem;
}

.row-col-fields .form-field input {
  height: 30px;
  font-size: 0.72rem;
}

.row-col-select {
  flex: 0 0 auto;
  height: 30px;
}
</style>
