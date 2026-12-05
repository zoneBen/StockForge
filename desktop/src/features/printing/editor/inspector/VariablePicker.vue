<script setup lang="ts">
import { computed, ref } from 'vue';
import type { CompanyAsset } from '@/api/companyAssets';
import {
  FILTER_OPTIONS,
  isImageVariable,
  variableGroups,
  type FilterOption,
} from '../templateCatalog';
import { buildExpressionToken } from './fieldValidation';

const props = withDefaults(
  defineProps<{
    /** `text` inserts `{{path}}`; `image` inserts a bare image source path. */
    mode?: 'text' | 'image';
    companyAssets?: CompanyAsset[];
    readonly?: boolean;
  }>(),
  {
    mode: 'text',
    companyAssets: () => [],
    readonly: false,
  },
);

const emit = defineEmits<{
  select: [token: string];
}>();

const search = ref('');
const filterName = ref('');
const filterArg = ref('');

const selectedFilter = computed<FilterOption | undefined>(() =>
  FILTER_OPTIONS.find((filter) => filter.name === filterName.value),
);

const filterNeedsArg = computed(
  () => Boolean(selectedFilter.value?.requiresArgument) && !filterArg.value.trim(),
);

const searchText = computed(() => search.value.trim().toLowerCase());

const visibleGroups = computed(() =>
  variableGroups()
    .map((group) => ({
      key: group.key,
      label: group.label,
      variables: group.variables.filter((variable) => {
        if (props.mode === 'image' && !isImageVariable(variable.path)) {
          return false;
        }
        if (!searchText.value) {
          return true;
        }
        return (
          variable.label.toLowerCase().includes(searchText.value) ||
          variable.path.toLowerCase().includes(searchText.value)
        );
      }),
    }))
    .filter((group) => group.variables.length > 0),
);

const filteredAssets = computed(() => {
  if (props.mode !== 'image') {
    return [];
  }
  if (!searchText.value) {
    return props.companyAssets;
  }
  return props.companyAssets.filter(
    (asset) =>
      asset.name.toLowerCase().includes(searchText.value) ||
      asset.code.toLowerCase().includes(searchText.value),
  );
});

const hasResults = computed(
  () => filteredAssets.value.length > 0 || visibleGroups.value.length > 0,
);

function pickVariable(path: string): void {
  if (props.readonly || filterNeedsArg.value) {
    return;
  }
  if (props.mode === 'image') {
    emit('select', path);
    return;
  }
  const filter = selectedFilter.value;
  emit(
    'select',
    buildExpressionToken(path, filter ? { name: filter.name, arg: filterArg.value } : null),
  );
}

function pickAsset(asset: CompanyAsset): void {
  if (props.readonly) {
    return;
  }
  emit('select', `company.asset.${asset.code}`);
}
</script>

<template>
  <div class="variable-picker" role="dialog" aria-label="插入变量">
    <input
      v-model="search"
      class="vp-search"
      type="search"
      placeholder="搜索变量或图片"
      aria-label="搜索变量"
      spellcheck="false"
    />

    <div v-if="mode === 'text'" class="vp-filters">
      <label class="vp-filter">
        <span>过滤器</span>
        <select v-model="filterName" aria-label="选择过滤器">
          <option value="">不添加过滤器</option>
          <option v-for="filter in FILTER_OPTIONS" :key="filter.name" :value="filter.name">
            {{ filter.label }}
          </option>
        </select>
      </label>
      <label v-if="selectedFilter?.acceptsArgument" class="vp-filter">
        <span>参数</span>
        <input
          v-model="filterArg"
          type="text"
          maxlength="64"
          :placeholder="selectedFilter.argumentHint ?? '参数值'"
          aria-label="过滤器参数"
        />
      </label>
      <p v-if="selectedFilter?.argumentHint" class="vp-hint vp-hint--info">
        {{ selectedFilter.label }}：{{ selectedFilter.argumentHint }}
      </p>
    </div>

    <p v-if="filterNeedsArg" class="vp-hint" role="alert">
      请填写过滤器参数后再选择变量。
    </p>

    <div class="vp-list">
      <section v-if="filteredAssets.length > 0" class="vp-group">
        <h4>公司打印图片</h4>
        <div class="vp-items">
          <button
            v-for="asset in filteredAssets"
            :key="asset.id"
            type="button"
            class="vp-item"
            :disabled="readonly"
            @click="pickAsset(asset)"
          >
            <span class="vp-item-label">{{ asset.name }}</span>
            <code class="vp-item-path">company.asset.{{ asset.code }}</code>
          </button>
        </div>
      </section>

      <section v-for="group in visibleGroups" :key="group.key" class="vp-group">
        <h4>{{ group.label }}</h4>
        <div class="vp-items">
          <button
            v-for="variable in group.variables"
            :key="variable.path"
            type="button"
            class="vp-item"
            :disabled="readonly || filterNeedsArg"
            :title="`插入 ${variable.path}`"
            @click="pickVariable(variable.path)"
          >
            <span class="vp-item-label">
              {{ variable.label }}
              <span v-if="variable.sensitive" class="vp-sensitive">敏感</span>
            </span>
            <code class="vp-item-path">{{ variable.path }}</code>
          </button>
        </div>
      </section>

      <p v-if="!hasResults" class="vp-empty">未找到匹配项</p>
    </div>
  </div>
</template>

<style scoped>
.variable-picker {
  display: flex;
  width: 320px;
  max-width: min(92vw, 320px);
  max-height: 340px;
  flex-direction: column;
  gap: 8px;
  padding: 10px;
  border: 1px solid var(--line-strong);
  border-radius: var(--radius-lg);
  background: var(--surface-raised);
  box-shadow: var(--shadow-md);
}

.vp-search {
  height: 30px;
  padding: 0 9px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  background: var(--surface);
  color: var(--ink);
  font-size: 0.72rem;
}

.vp-search:focus {
  border-color: var(--forge-orange);
  outline: none;
  box-shadow: 0 0 0 3px rgba(43, 90, 156, 0.12);
}

.vp-filters {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.vp-filter {
  display: flex;
  min-width: 0;
  flex: 1 1 130px;
  flex-direction: column;
  gap: 3px;
}

.vp-filter span {
  color: var(--ink-faint);
  font-size: 0.6rem;
  font-weight: 650;
}

.vp-filter select,
.vp-filter input {
  height: 28px;
  min-width: 0;
  padding: 0 7px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  background: var(--surface);
  color: var(--ink);
  font-size: 0.7rem;
}

.vp-hint {
  margin: 0;
  color: var(--warning);
  font-size: 0.63rem;
}

.vp-list {
  overflow-y: auto;
}

.vp-group + .vp-group {
  margin-top: 8px;
}

.vp-group h4 {
  margin: 0 0 5px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  font-weight: 700;
  letter-spacing: 0.09em;
  text-transform: uppercase;
}

.vp-items {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.vp-item {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  width: 100%;
  padding: 5px 7px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--ink);
  font-size: 0.71rem;
  text-align: left;
  cursor: pointer;
}

.vp-item:hover:not(:disabled) {
  background: var(--forge-orange-wash);
  color: var(--ink-strong);
}

.vp-item:disabled {
  opacity: 0.5;
  cursor: default;
}

.vp-item-label {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
}

.vp-item-path {
  overflow: hidden;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.vp-sensitive {
  padding: 0 4px;
  border-radius: 3px;
  background: var(--warning-wash);
  color: var(--warning);
  font-size: 0.52rem;
}

.vp-empty {
  margin: 8px 0;
  color: var(--ink-faint);
  font-size: 0.68rem;
  text-align: center;
}
</style>
