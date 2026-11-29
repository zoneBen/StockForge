<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import {
  createCategory,
  createUnit,
  errorMessage,
  listCategories,
  listUnits,
  updateCategory,
  updateUnit,
} from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { describeError } from '@/utils/errors';
import type { Category, Unit } from '@/api/types';

const capabilities = useCapabilitiesStore();
const canCreate = computed(() => capabilities.can('masterdata.product.create'));
const canEdit = computed(() => capabilities.can('masterdata.product.edit'));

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

const unitEditOpen = ref(false);
const unitEditId = ref('');
const unitEditForm = reactive({ name: '', decimals: '0' });
const unitEditSaving = ref(false);
const unitEditError = ref<string | null>(null);

const categoryEditOpen = ref(false);
const categoryEditId = ref('');
const categoryEditForm = reactive({ name: '', parent_id: '', sort_no: '0' });
const categoryEditSaving = ref(false);
const categoryEditError = ref<string | null>(null);
const categoryParentOptions = computed(() =>
  categories.value.filter((category) => category.id !== categoryEditId.value),
);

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

function openUnitEdit(unit: Unit): void {
  unitEditId.value = unit.id;
  unitEditForm.name = unit.name;
  unitEditForm.decimals = String(unit.decimals);
  unitEditError.value = null;
  unitEditOpen.value = true;
}

function closeUnitEdit(): void {
  unitEditOpen.value = false;
  unitEditId.value = '';
  unitEditError.value = null;
}

async function saveUnitEdit(): Promise<void> {
  if (unitEditSaving.value || !unitEditId.value) {
    return;
  }
  unitEditError.value = null;
  if (!unitEditForm.name.trim()) {
    unitEditError.value = '请填写单位名称';
    return;
  }
  const decimals = Number(unitEditForm.decimals || 0);
  if (!Number.isInteger(decimals) || decimals < 0 || decimals > 6) {
    unitEditError.value = '小数位必须是 0 到 6 之间的整数';
    return;
  }
  unitEditSaving.value = true;
  try {
    await updateUnit(unitEditId.value, { name: unitEditForm.name.trim(), decimals });
    closeUnitEdit();
    await loadOptions();
  } catch (error: unknown) {
    unitEditError.value = describeError(error).message;
  } finally {
    unitEditSaving.value = false;
  }
}

function openCategoryEdit(category: Category): void {
  categoryEditId.value = category.id;
  categoryEditForm.name = category.name;
  categoryEditForm.parent_id = category.parent_id ?? '';
  categoryEditForm.sort_no = String(category.sort_no ?? 0);
  categoryEditError.value = null;
  categoryEditOpen.value = true;
}

function closeCategoryEdit(): void {
  categoryEditOpen.value = false;
  categoryEditId.value = '';
  categoryEditError.value = null;
}

async function saveCategoryEdit(): Promise<void> {
  if (categoryEditSaving.value || !categoryEditId.value) {
    return;
  }
  categoryEditError.value = null;
  if (!categoryEditForm.name.trim()) {
    categoryEditError.value = '请填写分类名称';
    return;
  }
  if (categoryEditForm.parent_id === categoryEditId.value) {
    categoryEditError.value = '上级分类不能是当前分类本身';
    return;
  }
  const sortNo = Number(categoryEditForm.sort_no || 0);
  categoryEditSaving.value = true;
  try {
    await updateCategory(categoryEditId.value, {
      name: categoryEditForm.name.trim(),
      parent_id: categoryEditForm.parent_id || undefined,
      sort_no: Number.isFinite(sortNo) ? sortNo : 0,
    });
    closeCategoryEdit();
    await loadOptions();
  } catch (error: unknown) {
    categoryEditError.value = describeError(error).message;
  } finally {
    categoryEditSaving.value = false;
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
                <th v-if="canEdit">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td :colspan="canEdit ? 4 : 3" class="table-empty">
                  <span class="table-loading"><span class="spinner" />读取中…</span>
                </td>
              </tr>
              <template v-else>
                <tr v-for="unit in units" :key="unit.id">
                  <td><strong>{{ unit.name }}</strong></td>
                  <td class="align-right mono-cell">{{ unit.decimals }}</td>
                  <td class="muted-cell mono-cell">{{ unit.id }}</td>
                  <td v-if="canEdit">
                    <button
                      type="button"
                      class="ghost-button small-button"
                      @click="openUnitEdit(unit)"
                    >
                      编辑
                    </button>
                  </td>
                </tr>
              </template>
              <tr v-if="!loading && units.length === 0">
                <td :colspan="canEdit ? 4 : 3" class="table-empty">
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
                <th v-if="canEdit">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td :colspan="canEdit ? 4 : 3" class="table-empty">
                  <span class="table-loading"><span class="spinner" />读取中…</span>
                </td>
              </tr>
              <template v-else>
                <tr v-for="category in categories" :key="category.id">
                  <td><strong>{{ category.name }}</strong></td>
                  <td class="muted-cell">{{ parentName(category) }}</td>
                  <td class="align-right mono-cell">{{ category.sort_no }}</td>
                  <td v-if="canEdit">
                    <button
                      type="button"
                      class="ghost-button small-button"
                      @click="openCategoryEdit(category)"
                    >
                      编辑
                    </button>
                  </td>
                </tr>
              </template>
              <tr v-if="!loading && categories.length === 0">
                <td :colspan="canEdit ? 4 : 3" class="table-empty">
                  <div class="empty-copy"><strong>还没有分类</strong></div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>

    <div v-if="unitEditOpen" class="modal-mask" @click.self="closeUnitEdit">
      <div class="modal-card" role="dialog" aria-modal="true" aria-label="编辑计量单位">
        <h3>编辑计量单位</h3>
        <div v-if="unitEditError" class="notice-banner notice-banner--error" role="alert">
          <span>{{ unitEditError }}</span>
        </div>
        <div class="form-grid">
          <label class="form-field">
            <span>名称</span>
            <input
              v-model="unitEditForm.name"
              type="text"
              maxlength="32"
              autocomplete="off"
            />
          </label>
          <label class="form-field">
            <span>小数位</span>
            <input v-model="unitEditForm.decimals" type="number" min="0" max="6" step="1" />
          </label>
        </div>
        <div class="modal-actions">
          <button type="button" class="ghost-button" :disabled="unitEditSaving" @click="closeUnitEdit">
            取消
          </button>
          <button
            type="button"
            class="primary-button"
            :disabled="unitEditSaving"
            @click="saveUnitEdit"
          >
            {{ unitEditSaving ? '保存中…' : '保存单位' }}
          </button>
        </div>
      </div>
    </div>

    <div v-if="categoryEditOpen" class="modal-mask" @click.self="closeCategoryEdit">
      <div class="modal-card" role="dialog" aria-modal="true" aria-label="编辑商品分类">
        <h3>编辑商品分类</h3>
        <div v-if="categoryEditError" class="notice-banner notice-banner--error" role="alert">
          <span>{{ categoryEditError }}</span>
        </div>
        <div class="form-grid">
          <label class="form-field">
            <span>名称</span>
            <input
              v-model="categoryEditForm.name"
              type="text"
              maxlength="64"
              autocomplete="off"
            />
          </label>
          <label class="form-field">
            <span>上级分类</span>
            <select v-model="categoryEditForm.parent_id">
              <option value="">顶层分类</option>
              <option
                v-for="category in categoryParentOptions"
                :key="category.id"
                :value="category.id"
              >
                {{ category.name }}
              </option>
            </select>
          </label>
          <label class="form-field">
            <span>排序</span>
            <input v-model="categoryEditForm.sort_no" type="number" step="1" />
          </label>
        </div>
        <div class="modal-actions">
          <button
            type="button"
            class="ghost-button"
            :disabled="categoryEditSaving"
            @click="closeCategoryEdit"
          >
            取消
          </button>
          <button
            type="button"
            class="primary-button"
            :disabled="categoryEditSaving"
            @click="saveCategoryEdit"
          >
            {{ categoryEditSaving ? '保存中…' : '保存分类' }}
          </button>
        </div>
      </div>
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

.modal-mask {
  position: fixed;
  inset: 0;
  z-index: 1200;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(15, 23, 42, 0.38);
}

.modal-card {
  width: min(520px, 96vw);
  max-height: 90vh;
  padding: 24px;
  overflow-y: auto;
  border-radius: 10px;
  background: var(--surface-raised);
  box-shadow: var(--shadow-md);
}

.modal-card h3 {
  margin: 0 0 18px;
  color: var(--ink-strong);
  font-size: 1rem;
}

.modal-card .notice-banner {
  margin-bottom: 14px;
}

.modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 20px;
}

@media (max-width: 900px) {
  .foundation-grid {
    grid-template-columns: 1fr;
  }
}
</style>
