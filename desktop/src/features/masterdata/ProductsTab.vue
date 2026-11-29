<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import MoneyText from '@/components/MoneyText.vue';
import { absoluteFileUrl } from '@/api/files';
import ProductAssetsDrawer from './ProductAssetsDrawer.vue';
import ProductDrawer from './ProductDrawer.vue';
import {
  errorMessage,
  listCategories,
  listProducts,
  listUnits,
} from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { productTypeLabel } from '@/features/documents/documentModel';
import type { Category, Product, Unit } from '@/api/types';

const PAGE_SIZE = 20;
const DEFAULT_PRODUCT_IMAGE = '/product-placeholder.svg';

const capabilities = useCapabilitiesStore();
const canCreate = computed(() => capabilities.can('masterdata.product.create'));
const canEdit = computed(() => capabilities.can('masterdata.product.edit'));
const canView = computed(() => capabilities.can('masterdata.product.view'));

const keyword = ref('');
const categoryId = ref('');
const enabled = ref('');
const page = ref(1);
const items = ref<Product[]>([]);
const total = ref(0);
const loading = ref(false);
const loadError = ref<string | null>(null);

const units = ref<Unit[]>([]);
const categories = ref<Category[]>([]);
const optionsError = ref<string | null>(null);

const drawerOpen = ref(false);
const editing = ref<Product | null>(null);
const assetsOpen = ref(false);
const assetsProduct = ref<Product | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

onMounted(async () => {
  await Promise.all([loadOptions(), loadProducts()]);
});

async function loadOptions(): Promise<void> {
  optionsError.value = null;
  try {
    const [unitPage, categoryPage] = await Promise.all([
      listUnits({ page: 1, pageSize: 200 }),
      listCategories({ page: 1, pageSize: 200 }),
    ]);
    units.value = unitPage.items;
    categories.value = categoryPage.items;
  } catch (error: unknown) {
    optionsError.value = errorMessage(error);
  }
}

async function loadProducts(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    const result = await listProducts({
      q: keyword.value.trim() || undefined,
      categoryId: categoryId.value || undefined,
      enabled: enabled.value === '' ? undefined : enabled.value === 'true',
      page: page.value,
      pageSize: PAGE_SIZE,
    });
    items.value = result.items;
    total.value = result.total;
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
    items.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

async function applyFilters(): Promise<void> {
  page.value = 1;
  await loadProducts();
}

async function resetFilters(): Promise<void> {
  keyword.value = '';
  categoryId.value = '';
  enabled.value = '';
  page.value = 1;
  await loadProducts();
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await loadProducts();
}

function openCreate(): void {
  editing.value = null;
  drawerOpen.value = true;
}

function openEdit(product: Product): void {
  editing.value = product;
  drawerOpen.value = true;
}

function openAssets(product: Product): void {
  assetsProduct.value = product;
  assetsOpen.value = true;
}

async function onSaved(_saved: Product): Promise<void> {
  await Promise.all([loadProducts(), loadOptions()]);
}

function categoryName(product: Product): string {
  return product.category_name ?? '—';
}

function productThumb(product: Product): string {
  return absoluteFileUrl(product.primary_image_url) || DEFAULT_PRODUCT_IMAGE;
}

function onThumbError(event: Event): void {
  const image = event.target as HTMLImageElement;
  if (image.dataset.fallback === '1') {
    return;
  }
  image.dataset.fallback = '1';
  image.src = DEFAULT_PRODUCT_IMAGE;
}
</script>

<template>
  <section>
    <div v-if="optionsError" class="inline-warning">
      <span>分类 / 单位选项未加载：{{ optionsError }}</span>
      <button type="button" @click="loadOptions">重试</button>
    </div>

    <form class="filter-bar" @submit.prevent="applyFilters">
      <label class="filter-field filter-field--wide">
        <span>搜索</span>
        <input
          v-model="keyword"
          type="search"
          placeholder="编码 / 名称 / 规格 / 条码"
          autocomplete="off"
        />
      </label>
      <label class="filter-field">
        <span>分类</span>
        <select v-model="categoryId">
          <option value="">全部分类</option>
          <option v-for="category in categories" :key="category.id" :value="category.id">
            {{ category.name }}
          </option>
        </select>
      </label>
      <label class="filter-field">
        <span>状态</span>
        <select v-model="enabled">
          <option value="">全部</option>
          <option value="true">启用</option>
          <option value="false">停用</option>
        </select>
      </label>
      <div class="filter-actions">
        <button type="submit" class="primary-button">查询</button>
        <button type="button" class="ghost-button" @click="resetFilters">清除</button>
        <button
          v-if="canCreate"
          type="button"
          class="primary-button"
          @click="openCreate"
        >
          + 新建商品
        </button>
      </div>
    </form>

    <div v-if="loadError" class="notice-banner notice-banner--error">
      <div>
        <strong>商品列表加载失败</strong>
        <span>{{ loadError }}</span>
      </div>
      <button type="button" @click="loadProducts">重新加载</button>
    </div>

    <section v-else class="data-panel">
      <div class="data-head">
        <div>
          <p class="eyebrow">PRODUCT CATALOG</p>
          <h2>商品与默认 SKU</h2>
        </div>
        <span class="data-count">{{ total }} records</span>
      </div>

      <div class="table-scroll">
        <table class="data-table">
          <thead>
            <tr>
              <th>图片</th>
              <th>编码</th>
              <th>名称</th>
              <th>分类</th>
              <th>类型</th>
              <th>单位</th>
              <th>规格</th>
              <th class="align-right">采购价</th>
              <th class="align-right">零售价</th>
              <th>状态</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="11" class="table-empty">
                <span class="table-loading"><span class="spinner" />正在读取商品…</span>
              </td>
            </tr>
            <template v-else>
              <tr v-for="product in items" :key="product.id">
                <td>
                  <img
                    class="product-thumb"
                    :src="productThumb(product)"
                    :alt="product.name"
                    width="48"
                    height="48"
                    loading="lazy"
                    @error="onThumbError"
                  />
                </td>
                <td class="mono-cell">
                  <RouterLink
                    class="product-link"
                    :to="{ name: 'product-detail', params: { id: product.id } }"
                  >
                    {{ product.code }}
                  </RouterLink>
                </td>
                <td>
                  <RouterLink
                    class="product-link"
                    :to="{ name: 'product-detail', params: { id: product.id } }"
                  >
                    <strong>{{ product.name }}</strong>
                  </RouterLink>
                </td>
                <td class="muted-cell">{{ categoryName(product) }}</td>
                <td class="muted-cell">{{ productTypeLabel(product.product_type) }}</td>
                <td class="muted-cell">{{ product.base_unit_name }}</td>
                <td class="muted-cell">{{ product.spec || '—' }}</td>
                <td class="align-right">
                  <MoneyText
                    :value="product.purchase_price"
                    resource="masterdata.product"
                    field="purchase_price"
                  />
                </td>
                <td class="align-right">
                  <MoneyText
                    :value="product.retail_price"
                    resource="masterdata.product"
                    field="retail_price"
                  />
                </td>
                <td>
                  <span
                    class="status-pill"
                    :class="product.enabled ? 'status-pill--ok' : 'status-pill--danger'"
                  >
                    {{ product.enabled ? '启用' : '停用' }}
                  </span>
                </td>
                <td>
                  <div class="row-actions">
                    <button
                      v-if="canView"
                      type="button"
                      class="ghost-button small-button"
                      @click="openAssets(product)"
                    >
                      资料
                    </button>
                    <button
                      v-if="canEdit"
                      type="button"
                      class="ghost-button small-button"
                      @click="openEdit(product)"
                    >
                      编辑
                    </button>
                    <span v-if="!canView && !canEdit" class="muted-cell">只读</span>
                  </div>
                </td>
              </tr>
            </template>
            <tr v-if="!loading && items.length === 0">
              <td colspan="11" class="table-empty">
                <div class="empty-copy">
                  <span class="empty-copy__mark">∅</span>
                  <strong>没有符合条件的商品</strong>
                  <p>调整筛选条件，或创建第一个商品。</p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <footer class="data-foot">
        <span>第 {{ page }} / {{ totalPages }} 页 · 每页 {{ PAGE_SIZE }} 条</span>
        <div class="pager">
          <button type="button" :disabled="page <= 1 || loading" @click="goToPage(page - 1)">
            上一页
          </button>
          <button
            type="button"
            :disabled="page >= totalPages || loading"
            @click="goToPage(page + 1)"
          >
            下一页
          </button>
        </div>
      </footer>
    </section>

    <ProductDrawer
      :open="drawerOpen"
      :product="editing"
      :units="units"
      :categories="categories"
      @close="drawerOpen = false"
      @saved="onSaved"
    />

    <ProductAssetsDrawer
      :open="assetsOpen"
      :product="assetsProduct"
      @close="assetsOpen = false"
    />
  </section>
</template>

<style scoped>
.row-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.product-thumb {
  display: block;
  width: 48px;
  height: 48px;
  border-radius: 8px;
  object-fit: cover;
  background: var(--surface-sunken, #eef1f5);
}

.product-link {
  color: inherit;
  text-decoration: none;
}

.product-link:hover {
  color: var(--flow-blue);
  text-decoration: underline;
  text-underline-offset: 3px;
}
</style>
