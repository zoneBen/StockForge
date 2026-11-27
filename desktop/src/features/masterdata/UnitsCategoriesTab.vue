<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import {
  createCategory,
  createUnit,
  errorMessage,
  listCategories,
  listUnits,
} from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { describeError } from '@/utils/errors';
import type { Category, Unit } from '@/api/types';

const capabilities = useCapabilitiesStore();
const canCreate = computed(() => capabilities.can('masterdata.product.create'));

const units = ref<Unit[]>([]);
const categories = ref<Category[]>([]);
const loading = ref(false);
const loadError = ref<string | null>(null);

const unitForm = reactive({ name: '', decimals: '0' });
const unitSaving = ref(false);
const unitError = ref<string | null>(null);

const categoryForm = reactive({ name: '', parent_id: '', sort_no: '0' });
const categorySaving = ref(false);
const categoryError = ref<string | null>(null);

onMounted(loadOptions);

async function loadOptions(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    const [unitPage, categoryPage] = await Promise.all([
      listUnits({ page: 1, pageSize: 200 }),
      listCategories({ page: 1, pageSize: 200 }),
    ]);
    units.value = unitPage.items;
    categories.value = categoryPage.items;
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
  } finally {
    loading.value = false;
  }
}

async function submitUnit(): Promise<void> {
  if (unitSaving.value) {
    return;
  }
  unitError.value = null;
  if (!unitForm.name.trim()) {
    unitError.value = '请填写单位名称';
    return;
  }
  const decimals = Number(unitForm.decimals || 0);
  unitSaving.value = true;
  try {
    await createUnit({ name: unitForm.name.trim(), decimals });
    unitForm.name = '';
    unitForm.decimals = '0';
    await loadOptions();
  } catch (error: unknown) {
    unitError.value = describeError(error).message;
  } finally {
    unitSaving.value = false;
  }
}

async function submitCategory(): Promise<void> {
  if (categorySaving.value) {
    return;
  }
  categoryError.value = null;
  if (!categoryForm.name.trim()) {
    categoryError.value = '请填写分类名称';
    return;
  }
  const sortNo = Number(categoryForm.sort_no || 0);
  categorySaving.value = true;
  try {
    await createCategory({
      name: categoryForm.name.trim(),
      parent_id: categoryForm.parent_id || undefined,
      sort_no: Number.isFinite(sortNo) ? sortNo : 0,
    });
    categoryForm.name = '';
    categoryForm.parent_id = '';
    categoryForm.sort_no = '0';
    await loadOptions();
  } catch (error: unknown) {
    categoryError.value = describeError(error).message;
  } finally {
    categorySaving.value = false;
  }
}

function parentName(category: Category): string {
  if (!category.parent_id) {
    return '—';
  }
  return (
    categories.value.find((item) => item.id === category.parent_id)?.name ??
    category.parent_id
  );
}
</script>

<template>
  <section>
    <div v-if="loadError" class="notice-banner notice-banner--error">
      <div>
        <strong>单位 / 分类加载失败</strong>
        <span>{{ loadError }}</span>
      </div>
      <button type="button" @click="loadOptions">重新加载</button>
    </div>

    <div class="foundation-grid">
      <section class="data-panel">
        <div class="data-head">
          <div>
            <p class="eyebrow">UNITS OF MEASURE</p>
            <h2>计量单位</h2>
          </div>
          <span class="data-count">{{ units.length }} units</span>
        </div>

        <form v-if="canCreate" class="inline-form" @submit.prevent="submitUnit">
          <label class="form-field">
            <span>单位名称</span>
            <input v-model="unitForm.name" type="text" placeholder="个 / 箱" autocomplete="off" />
          </label>
          <label class="form-field inline-form__narrow">
            <span>小数位</span>
            <input v-model="unitForm.decimals" type="number" min="0" max="6" step="1" />
          </label>
          <button type="submit" class="primary-button" :disabled="unitSaving">
            {{ unitSaving ? '创建中…' : '新增单位' }}
          </button>
        </form>
        <p v-if="unitError" class="form-error inline-form__error">{{ unitError }}</p>

        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>名称</th>
                <th class="align-right">小数位</th>
                <th>ID</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="3" class="table-empty">
                  <span class="table-loading"><span class="spinner" />读取中…</span>
                </td>
              </tr>
              <template v-else>
                <tr v-for="unit in units" :key="unit.id">
                  <td><strong>{{ unit.name }}</strong></td>
                  <td class="align-right mono-cell">{{ unit.decimals }}</td>
                  <td class="muted-cell mono-cell">{{ unit.id }}</td>
                </tr>
              </template>
              <tr v-if="!loading && units.length === 0">
                <td colspan="3" class="table-empty">
                  <div class="empty-copy"><strong>还没有单位</strong></div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section class="data-panel">
        <div class="data-head">
          <div>
            <p class="eyebrow">CATEGORIES</p>
            <h2>商品分类</h2>
          </div>
          <span class="data-count">{{ categories.length }} categories</span>
        </div>

        <form v-if="canCreate" class="inline-form" @submit.prevent="submitCategory">
          <label class="form-field">
            <span>分类名称</span>
            <input v-model="categoryForm.name" type="text" autocomplete="off" />
          </label>
          <label class="form-field">
            <span>上级分类</span>
            <select v-model="categoryForm.parent_id">
              <option value="">顶层分类</option>
              <option v-for="category in categories" :key="category.id" :value="category.id">
                {{ category.name }}
              </option>
            </select>
          </label>
          <label class="form-field inline-form__narrow">
            <span>排序</span>
            <input v-model="categoryForm.sort_no" type="number" step="1" />
          </label>
          <button type="submit" class="primary-button" :disabled="categorySaving">
            {{ categorySaving ? '创建中…' : '新增分类' }}
          </button>
        </form>
        <p v-if="categoryError" class="form-error inline-form__error">{{ categoryError }}</p>

        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>名称</th>
                <th>上级</th>
                <th class="align-right">排序</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="3" class="table-empty">
                  <span class="table-loading"><span class="spinner" />读取中…</span>
                </td>
              </tr>
              <template v-else>
                <tr v-for="category in categories" :key="category.id">
                  <td><strong>{{ category.name }}</strong></td>
                  <td class="muted-cell">{{ parentName(category) }}</td>
                  <td class="align-right mono-cell">{{ category.sort_no }}</td>
                </tr>
              </template>
              <tr v-if="!loading && categories.length === 0">
                <td colspan="3" class="table-empty">
                  <div class="empty-copy"><strong>还没有分类</strong></div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>
  </section>
</template>

<style scoped>
.foundation-grid {
  display: grid;
  align-items: start;
  gap: 16px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.inline-form {
  display: flex;
  align-items: flex-end;
  flex-wrap: wrap;
  gap: 10px;
  padding: 14px 18px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
}

.inline-form .form-field {
  flex: 1;
  min-width: 130px;
}

.inline-form__narrow {
  flex: 0 0 90px;
  min-width: 90px;
}

.inline-form__error {
  padding: 0 18px 10px;
}

@media (max-width: 900px) {
  .foundation-grid {
    grid-template-columns: 1fr;
  }
}
</style>
