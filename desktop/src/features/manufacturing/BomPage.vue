<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import ProductThumb from '@/components/ProductThumb.vue';
import BomDrawer from './BomDrawer.vue';
import BomCostDrawer from './BomCostDrawer.vue';
import { errorMessage, listProductImages, listProducts } from '@/api/client';
import {
  activateBom,
  deactivateBom,
  listBoms,
} from '@/api/manufacturing';
import { useCapabilitiesStore } from '@/stores/capabilities';
import {
  BOM_STATUS_OPTIONS,
  bomStatusLabel,
  bomStatusTone,
} from './manufacturingModel';
import type { BomSummary, Product } from '@/api/types';
import { formatDate } from '@/utils/date';

const capabilities = useCapabilitiesStore();

const canView = computed(() => capabilities.can('manufacturing.bom.view'));
const canCreate = computed(() => capabilities.can('manufacturing.bom.create'));
const canEdit = computed(() => capabilities.can('manufacturing.bom.edit'));
const canActivate = computed(() => capabilities.can('manufacturing.bom.activate'));
const canCost = computed(() => capabilities.can('manufacturing.bom.view_cost'));

const status = ref('');
const keyword = ref('');
const items = ref<BomSummary[]>([]);
const total = ref(0);
const loading = ref(false);
const listError = ref<string | null>(null);
const actionError = ref<string | null>(null);
const actionBusy = ref<string | null>(null);
const bomImages = ref<Record<string, string>>({});

const products = ref<Product[]>([]);
const optionsError = ref<string | null>(null);

const drawerOpen = ref(false);
const editingId = ref<string | null>(null);
const drawerReadonly = ref(false);
const costOpen = ref(false);
const costBom = ref<BomSummary | null>(null);

onMounted(async () => {
  await loadProducts();
  if (canView.value) {
    await loadBoms();
  }
});

watch(
  () => capabilities.loaded,
  (loaded) => {
    if (loaded && canView.value && items.value.length === 0 && !loading.value) {
      void loadBoms();
    }
  },
);

async function loadProducts(): Promise<void> {
  try {
    const result = await listProducts({ page: 1, pageSize: 200 });
    products.value = result.items;
  } catch (error: unknown) {
    optionsError.value = errorMessage(error);
  }
}

async function loadBoms(): Promise<void> {
  if (!canView.value) {
    return;
  }
  loading.value = true;
  listError.value = null;
  try {
    items.value = await listBoms({
      status: status.value || undefined,
      q: keyword.value.trim() || undefined,
    });
    total.value = items.value.length;
    void loadBomImages(items.value);
  } catch (error: unknown) {
    listError.value = errorMessage(error);
    items.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

/** Thumbnails are best-effort; missing images fall back to the placeholder. */
async function loadBomImages(rows: BomSummary[]): Promise<void> {
  const productIds = rows.map((row) => row.product_id).filter(Boolean);
  if (productIds.length === 0) {
    return;
  }
  try {
    const images = await listProductImages(productIds);
    if (images.length === 0) {
      return;
    }
    const next = { ...bomImages.value };
    for (const image of images) {
      next[image.product_id] = image.url;
    }
    bomImages.value = next;
  } catch {
    // Keep placeholders; the BOM list must stay usable.
  }
}

function openCreate(): void {
  editingId.value = null;
  drawerReadonly.value = false;
  drawerOpen.value = true;
}

function openBom(bom: BomSummary): void {
  editingId.value = bom.id;
  drawerReadonly.value = !canEdit.value || bom.status !== 'DRAFT';
  drawerOpen.value = true;
}

function openCost(bom: BomSummary): void {
  costBom.value = bom;
  costOpen.value = true;
}

async function onSaved(): Promise<void> {
  drawerOpen.value = false;
  await loadBoms();
}

async function toggleActive(bom: BomSummary): Promise<void> {
  if (actionBusy.value) {
    return;
  }
  actionBusy.value = bom.id;
  actionError.value = null;
  try {
    if (bom.status === 'ACTIVE') {
      await deactivateBom(bom.id, bom.version_no);
    } else {
      await activateBom(bom.id, bom.version_no);
    }
    await loadBoms();
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
    await loadBoms();
  } finally {
    actionBusy.value = null;
  }
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="MANUFACTURING / BOM"
      title="BOM 与配方"
      description="一个成品可有多个版本，但同一时间只有一个生效版本。组件需求按产出基数与损耗展开，成本模拟只读。"
    >
      <template #actions>
        <template v-if="canView">
          <span v-if="canCost" class="status-pill status-pill--info">可见成本</span>
          <button v-if="canCreate" type="button" class="primary-button" @click="openCreate">
            + 新建 BOM
          </button>
        </template>
      </template>
    </PageHeader>

    <div v-if="!canView" class="state-block state-block--error">
      <strong>没有 BOM 查看权限</strong>
      <p>当前账号缺少 manufacturing.bom.view。</p>
    </div>

    <template v-else>
      <div v-if="optionsError" class="inline-warning">
        <span>商品选项加载失败：{{ optionsError }}</span>
        <button type="button" @click="loadProducts">重试</button>
      </div>

      <form class="filter-bar" @submit.prevent="loadBoms">
        <label class="filter-field">
          <span>状态</span>
          <select v-model="status" @change="loadBoms">
            <option value="">全部状态</option>
            <option v-for="option in BOM_STATUS_OPTIONS" :key="option.value" :value="option.value">
              {{ option.label }}
            </option>
          </select>
        </label>
        <label class="filter-field filter-field--wide">
          <span>搜索</span>
          <input v-model="keyword" type="search" placeholder="成品编码 / 名称 / BOM 名称 / 版本" />
        </label>
        <div class="filter-actions">
          <button type="submit" class="primary-button">查询</button>
          <button type="button" class="ghost-button" @click="keyword = ''; status = ''; loadBoms()">
            清除
          </button>
        </div>
      </form>

      <div v-if="actionError" class="notice-banner notice-banner--error">
        <span>{{ actionError }}</span>
        <button type="button" @click="actionError = null">关闭</button>
      </div>

      <div v-if="listError" class="notice-banner notice-banner--error">
        <span>{{ listError }}</span>
        <button type="button" @click="loadBoms">重新加载</button>
      </div>

      <section v-else class="data-panel">
        <div class="data-head">
          <div>
            <p class="eyebrow">BOM</p>
            <h2>物料清单</h2>
          </div>
          <span class="data-count">{{ total }} records</span>
        </div>
        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>成品</th>
                <th>名称</th>
                <th>版本</th>
                <th class="align-right">产出</th>
                <th class="align-right">组件</th>
                <th class="align-right">工序</th>
                <th>状态</th>
                <th>更新时间</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="9" class="table-empty">
                  <span class="table-loading"><span class="spinner" />正在读取 BOM…</span>
                </td>
              </tr>
              <tr v-else-if="items.length === 0">
                <td colspan="9" class="table-empty">
                  <div class="empty-copy">
                    <span class="empty-copy__mark">⌘</span>
                    <strong>还没有 BOM</strong>
                    <p>先为半成品或成品建立组件与工序，再启用版本。</p>
                  </div>
                </td>
              </tr>
              <template v-else>
                <tr v-for="bom in items" :key="bom.id">
                  <td>
                    <div class="product-cell">
                      <ProductThumb
                        :url="bomImages[bom.product_id]"
                        :size="34"
                        :alt="bom.product_name"
                      />
                      <RouterLink
                        :to="`/products/${bom.product_id}`"
                        class="product-link"
                      >
                        <span class="mono-cell">{{ bom.product_code }}</span>
                        <span class="muted-cell"> · {{ bom.product_name }}</span>
                      </RouterLink>
                    </div>
                  </td>
                  <td>{{ bom.name }}</td>
                  <td class="mono-cell">{{ bom.version }}</td>
                  <td class="align-right mono-cell">{{ bom.base_qty }}</td>
                  <td class="align-right mono-cell">{{ bom.line_count }}</td>
                  <td class="align-right mono-cell">{{ bom.operation_count }}</td>
                  <td>
                    <span class="status-pill" :class="`status-pill--${bomStatusTone(bom.status)}`">
                      {{ bomStatusLabel(bom.status) }}
                    </span>
                  </td>
                  <td class="mono-cell">{{ formatDate(bom.updated_at) }}</td>
                  <td>
                    <div class="row-actions">
                      <button type="button" class="row-link" @click="openBom(bom)">
                        {{ canEdit && bom.status === 'DRAFT' ? '编辑' : '查看' }}
                      </button>
                      <button
                        v-if="canActivate"
                        type="button"
                        class="row-link"
                        :disabled="actionBusy === bom.id"
                        @click="toggleActive(bom)"
                      >
                        {{ bom.status === 'ACTIVE' ? '停用' : '启用' }}
                      </button>
                      <button v-if="canCost" type="button" class="row-link" @click="openCost(bom)">
                        成本
                      </button>
                    </div>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
      </section>

      <BomDrawer
        :open="drawerOpen"
        :bom-id="editingId"
        :products="products"
        :readonly="drawerReadonly"
        @close="drawerOpen = false"
        @saved="onSaved"
      />

      <BomCostDrawer
        :open="costOpen"
        :bom-id="costBom?.id ?? null"
        :bom-name="costBom ? `${costBom.product_code} · ${costBom.product_name} ${costBom.version}` : ''"
        @close="costOpen = false"
      />
    </template>
  </section>
</template>

<style scoped>
.row-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.row-link {
  border: 0;
  background: transparent;
  color: var(--flow-blue);
  font-size: 0.72rem;
  font-weight: 620;
  cursor: pointer;
}

.row-link:hover:not(:disabled) {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.row-link:disabled {
  opacity: 0.5;
  cursor: default;
}

.product-cell {
  display: flex;
  align-items: center;
  gap: 9px;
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
