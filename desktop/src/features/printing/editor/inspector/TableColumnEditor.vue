<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { ALIGN_OPTIONS, FORMAT_OPTIONS, lineFieldsForSource } from '../templateCatalog';
import { cssLengthError } from './fieldValidation';
import {
  defaultTableColumns,
  isKnownTableField,
  moveColumn,
  newTableColumn,
  remapTableColumns,
  tableFieldLabel,
  type RemovedTableColumn,
} from './tableColumns';

const props = withDefaults(
  defineProps<{
    modelValue: readonly Record<string, unknown>[];
    source: string;
    readonly?: boolean;
  }>(),
  { readonly: false },
);

const emit = defineEmits<{
  'update:modelValue': [columns: Record<string, unknown>[], coalesceKey?: string];
}>();

const fields = computed(() => lineFieldsForSource(props.source));
const canAdd = computed(() => !props.readonly && fields.value.length > 0);

const removed = ref<RemovedTableColumn[]>([]);
const previousColumns = ref<Record<string, unknown>[] | null>(null);

/**
 * Switching the source keeps compatible columns. Incompatible ones are never
 * dropped silently: they are reported here with an undo/reset affordance.
 */
watch(
  () => props.source,
  (next) => {
    const source = next.trim();
    if (!source) {
      return;
    }
    const before = props.modelValue.map((column) => ({ ...column }));
    const result = remapTableColumns(before, source);
    if (result.removed.length === 0) {
      removed.value = [];
      previousColumns.value = null;
      return;
    }
    previousColumns.value = before;
    removed.value = result.removed;
    emit('update:modelValue', result.kept);
  },
);

function stringOf(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function eventValue(event: Event): string {
  return (event.target as HTMLInputElement | HTMLSelectElement).value;
}

function isCompatible(field: unknown): boolean {
  return isKnownTableField(props.source, field);
}

function emitColumns(columns: Record<string, unknown>[], coalesceKey?: string): void {
  if (props.readonly) {
    return;
  }
  emit('update:modelValue', columns, coalesceKey);
}

function updateColumn(
  index: number,
  patch: Record<string, unknown>,
  coalesceKey?: string,
): void {
  emitColumns(
    props.modelValue.map((column, columnIndex) =>
      columnIndex === index ? { ...column, ...patch } : column,
    ),
    coalesceKey,
  );
}

function onFieldChange(index: number, event: Event): void {
  const field = eventValue(event);
  const column = props.modelValue[index] ?? {};
  const oldField = stringOf(column.field);
  const oldLabel = tableFieldLabel(props.source, oldField) ?? '';
  const title = stringOf(column.title);
  const nextTitle =
    !title || title === oldLabel
      ? (tableFieldLabel(props.source, field) ?? title)
      : title;
  updateColumn(index, { field, title: nextTitle }, `table-column-${index}-field`);
}

function addColumn(): void {
  const column = newTableColumn(props.source);
  if (!column) {
    return;
  }
  emitColumns([...props.modelValue, column]);
}

function removeColumn(index: number): void {
  if (props.modelValue.length <= 1) {
    return;
  }
  emitColumns(props.modelValue.filter((_column, columnIndex) => columnIndex !== index));
}

function move(index: number, delta: -1 | 1): void {
  const next = moveColumn(props.modelValue, index, index + delta);
  if (next !== props.modelValue) {
    emitColumns([...next]);
  }
}

function clearNotice(): void {
  removed.value = [];
  previousColumns.value = null;
}

function undoRemoval(): void {
  if (previousColumns.value) {
    emitColumns(previousColumns.value.map((column) => ({ ...column })));
  }
  clearNotice();
}

function resetColumns(): void {
  emitColumns(defaultTableColumns(props.source));
  clearNotice();
}
</script>

<template>
  <div class="table-column-editor">
    <div class="col-head">
      <span class="col-head-title">明细列 · {{ modelValue.length }} 列</span>
      <div class="col-head-actions">
        <button
          type="button"
          class="ghost-button small-button"
          :disabled="readonly || fields.length === 0"
          @click="resetColumns"
        >
          重置列
        </button>
        <button
          type="button"
          class="ghost-button small-button"
          :disabled="!canAdd"
          @click="addColumn"
        >
          添加列
        </button>
      </div>
    </div>

    <p v-if="fields.length === 0" class="form-hint">
      请先选择明细来源，再配置表格列。
    </p>

    <div v-if="removed.length > 0" class="col-warning" role="alert">
      <div>
        <strong>切换来源后移除了 {{ removed.length }} 个不兼容列</strong>
        <p>{{ removed.map((column) => column.title).join('、') }}</p>
      </div>
      <div class="col-warning-actions">
        <button type="button" class="ghost-button small-button" @click="undoRemoval">
          恢复原列
        </button>
        <button type="button" class="ghost-button small-button" @click="resetColumns">
          重置为默认列
        </button>
      </div>
    </div>

    <div
      v-for="(column, index) in modelValue"
      :key="index"
      class="column-card"
      :class="{ 'is-incompatible': !isCompatible(column.field) }"
    >
      <div class="column-card-head">
        <span>列 {{ index + 1 }}</span>
        <div class="column-card-actions">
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

      <div class="form-grid column-grid">
        <label class="form-field">
          <span>字段</span>
          <select
            :value="stringOf(column.field)"
            :disabled="readonly"
            @change="onFieldChange(index, $event)"
          >
            <option value="" disabled>请选择字段</option>
            <option v-if="!isCompatible(column.field)" :value="stringOf(column.field)">
              {{ stringOf(column.field) || '（空）' }}（不兼容）
            </option>
            <option v-for="field in fields" :key="field.field" :value="field.field">
              {{ field.label }}
            </option>
          </select>
          <small v-if="!isCompatible(column.field)" class="form-error" role="alert">
            当前来源不包含该字段，请更换字段或删除此列。
          </small>
        </label>

        <label class="form-field">
          <span>表头</span>
          <input
            type="text"
            maxlength="64"
            :value="stringOf(column.title)"
            :disabled="readonly"
            placeholder="列标题"
            @input="updateColumn(index, { title: eventValue($event) }, `table-column-${index}-title`)"
          />
        </label>

        <label class="form-field">
          <span>列宽</span>
          <input
            type="text"
            maxlength="20"
            :value="stringOf(column.width)"
            :disabled="readonly"
            placeholder="如 20%"
            :aria-invalid="cssLengthError(column.width, '列宽') ? 'true' : undefined"
            @input="updateColumn(index, { width: eventValue($event) }, `table-column-${index}-width`)"
          />
          <small v-if="cssLengthError(column.width, '列宽')" class="form-error" role="alert">
            {{ cssLengthError(column.width, '列宽') }}
          </small>
        </label>

        <label class="form-field">
          <span>对齐</span>
          <select
            :value="stringOf(column.align)"
            :disabled="readonly"
            @change="updateColumn(index, { align: eventValue($event) }, `table-column-${index}-align`)"
          >
            <option value="">默认</option>
            <option v-for="option in ALIGN_OPTIONS" :key="option.value" :value="option.value">
              {{ option.label }}
            </option>
          </select>
        </label>

        <label class="form-field">
          <span>格式</span>
          <select
            :value="stringOf(column.format)"
            :disabled="readonly"
            @change="updateColumn(index, { format: eventValue($event) }, `table-column-${index}-format`)"
          >
            <option v-for="option in FORMAT_OPTIONS" :key="option.value" :value="option.value">
              {{ option.label }}
            </option>
          </select>
        </label>
      </div>
    </div>
  </div>
</template>

<style scoped>
.table-column-editor {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.col-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.col-head-title {
  color: var(--ink-muted);
  font-size: 0.7rem;
  font-weight: 650;
}

.col-head-actions {
  display: flex;
  gap: 6px;
}

.col-warning {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 9px 11px;
  border: 1px solid rgba(168, 106, 23, 0.28);
  border-radius: var(--radius-md);
  background: var(--warning-wash);
  color: var(--warning);
  font-size: 0.67rem;
}

.col-warning strong {
  display: block;
  font-size: 0.69rem;
}

.col-warning p {
  margin: 3px 0 0;
  color: var(--ink-muted);
}

.col-warning-actions {
  display: flex;
  gap: 6px;
}

.column-card {
  padding: 9px 10px 11px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.column-card.is-incompatible {
  border-color: rgba(179, 50, 50, 0.35);
  background: var(--danger-wash);
}

.column-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 7px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  letter-spacing: 0.07em;
  text-transform: uppercase;
}

.column-card-actions {
  display: flex;
  gap: 4px;
}

.column-grid {
  gap: 8px 10px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.column-grid .form-field > span {
  font-size: 0.63rem;
}

.column-grid .form-field input,
.column-grid .form-field select {
  height: 30px;
  font-size: 0.72rem;
}
</style>
