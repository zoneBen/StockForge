<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import WorkOrderDrawer from './WorkOrderDrawer.vue';
import { errorMessage, listProducts, listWarehouses } from '@/api/client';
import { listShortage, listWorkOrders } from '@/api/manufacturing';
import { useCapabilitiesStore } from '@/stores/capabilities';
import {
  WORK_ORDER_STATUS_OPTIONS,
  completionPercent,
  workOrderStatusLabel,
  workOrderStatusTone,
} from './manufacturingModel';
import { formatDate } from '@/utils/date';
import type { Product, ShortageRow, Warehouse, WorkOrderSummary } from '@/api/types';

type TabKey = 'work-orders' | 'shortage';

const capabilities = useCapabilitiesStore();
const route = useRoute();
const canView = computed(() => capabilities.can('manufacturing.work_order.view'));
const canCreate = computed(() => capabilities.can('manufacturing.work_order.create'));

const activeTab = ref<TabKey>('work-orders');
const status = ref('');
const keyword = ref('');
const items = ref<WorkOrderSummary[]>([]);
const loading = ref(false);
const listError = ref<string | null>(null);

const shortage = ref<ShortageRow[]>([]);
const shortageLoading = ref(false);
const shortageError = ref<string | null>(null);

const products = ref<Product[]>([]);
const warehouses = ref<Warehouse[]>([]);
const optionsError = ref<string | null>(null);

const drawerOpen = ref(false);
const editingId = ref<string | null>(null);

onMounted(async () => {
  const initialQuery = route.query.q;
  if (typeof initialQuery === 'string') {
    keyword.value = initialQuery;
  }
  await Promise.all([loadProducts(), loadWarehouses()]);
  if (canView.value) {
    await loadWorkOrders();
  }
});

watch(
  () => capabilities.loaded,
  (loaded) => {
    if (loaded && canView.value && items.value.length === 0 && !loading.value) {
      void loadWorkOrders();
    }
  },
);

watch(activeTab, (tab) => {
  if (tab === 'shortage' && shortage.value.length === 0 && !shortageLoading.value) {
    void loadShortage();
  }
});

async function loadProducts(): Promise<void> {
  try {
    const result = await listProducts({ page: 1, pageSize: 200 });
    products.value = result.items;
  } catch (error: unknown) {
    optionsError.value = errorMessage(error);
  }
}

async function loadWarehouses(): Promise<void> {
  try {
    const result = await listWarehouses({ page: 1, pageSize: 200 });
    warehouses.value = result.items;
  } catch (error: unknown) {
    optionsError.value = errorMessage(error);
  }
}

async function loadWorkOrders(): Promise<void> {
  if (!canView.value) {
    return;
  }
  loading.value = true;
  listError.value = null;
  try {
    items.value = await listWorkOrders({
      status: status.value || undefined,
      q: keyword.value.trim() || undefined,
    });
  } catch (error: unknown) {
    items.value = [];
    listError.value = errorMessage(error);
  } finally {
    loading.value = false;
  }
}

async function loadShortage(): Promise<void> {
  shortageLoading.value = true;
  shortageError.value = null;
  try {
    shortage.value = await listShortage();
  } catch (error: unknown) {
    shortage.value = [];
    shortageError.value = errorMessage(error);
  } finally {
    shortageLoading.value = false;
  }
}

function openCreate(): void {
  editingId.value = null;
  drawerOpen.value = true;
}

function openWorkOrder(order: WorkOrderSummary): void {
  editingId.value = order.id;
  drawerOpen.value = true;
}

async function onSaved(): Promise<void> {
  drawerOpen.value = false;
  await loadWorkOrders();
  shortage.value = [];
}

async function onChanged(): Promise<void> {
  await loadWorkOrders();
  shortage.value = [];
}

function percent(order: WorkOrderSummary): number {
  return completionPercent(order.completed_qty, order.planned_qty);
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="MANUFACTURING / WORK ORDERS"
      title="工作单"
      description="下达后组件需求冻结；领料、报工、完工入库都在同一事务内更新库存与成本。激光工序完工前需填写激光文字或 logo。"
    >
      <template #actions>
        <template v-if="canView">
          <button v-if="canCreate" type="button" class="primary-button" @click="openCreate">
            + 新建工作单
          </button>
        </template>
      </template>
    </PageHeader>

    <div v-if="!canView" class="state-block state-block--error">
      <strong>没有工作单查看权限</strong>
      <p>当前账号缺少 manufacturing.work_order.view。</p>
    </div>

    <template v-else>
      <nav class="workspace-tabs" aria-label="生产工作区">
        <button
          type="button"
          class="workspace-tab"
          :class="{ 'is-active': activeTab === 'work-orders' }"
          @click="activeTab = 'work-orders'"
        >
          工作单
        </button>
        <button
          type="button"
          class="workspace-tab"
          :class="{ 'is-active': activeTab === 'shortage' }"
          @click="activeTab = 'shortage'"
        >
          缺料分析
        </button>
      </nav>

      <div v-if="optionsError" class="inline-warning">
        <span>选项加载失败：{{ optionsError }}</span>
        <button type="button" @click="loadProducts(); loadWarehouses()">重试</button>
      </div>

      <template v-if="activeTab === 'work-orders'">
        <form class="filter-bar" @submit.prevent="loadWorkOrders">
          <label class="filter-field">
            <span>状态</span>
            <select v-model="status" @change="loadWorkOrders">
              <option value="">全部状态</option>
              <option
                v-for="option in WORK_ORDER_STATUS_OPTIONS"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
              </option>
            </select>
          </label>
          <label class="filter-field filter-field--wide">
            <span>搜索</span>
            <input v-model="keyword" type="search" placeholder="工作单号 / 成品编码 / 名称" />
          </label>
          <div class="filter-actions">
            <button type="submit" class="primary-button">查询</button>
            <button
              type="button"
              class="ghost-button"
              @click="keyword = ''; status = ''; loadWorkOrders()"
            >
              清除
            </button>
          </div>
        </form>

        <div v-if="listError" class="notice-banner notice-banner--error">
          <span>{{ listError }}</span>
          <button type="button" @click="loadWorkOrders">重新加载</button>
        </div>

        <section v-else class="data-panel">
          <div class="data-head">
            <div>
              <p class="eyebrow">WORK ORDERS</p>
              <h2>生产工作单</h2>
            </div>
            <span class="data-count">{{ items.length }} records</span>
          </div>
          <div class="table-scroll">
            <table class="data-table">
              <thead>
                <tr>
                  <th>工作单号</th>
                  <th>成品</th>
                  <th>BOM</th>
                  <th class="align-right">计划 / 完工</th>
                  <th>进度</th>
                  <th>状态</th>
                  <th>计划日期</th>
                  <th>来源</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="loading">
                  <td colspan="8" class="table-empty">
                    <span class="table-loading"><span class="spinner" />正在读取工作单…</span>
                  </td>
                </tr>
                <tr v-else-if="items.length === 0">
                  <td colspan="8" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">⚒</span>
                      <strong>还没有工作单</strong>
                      <p>从 BOM 或已审核销售订单创建，下达后可领料与报工。</p>
                    </div>
                  </td>
                </tr>
                <template v-else>
                  <tr v-for="order in items" :key="order.id" class="clickable" @click="openWorkOrder(order)">
                    <td class="mono-cell">{{ order.doc_no }}</td>
                    <td>
                      <span class="mono-cell">{{ order.product_code }}</span>
                      <span class="muted-cell"> · {{ order.product_name }}</span>
                    </td>
                    <td class="mono-cell">{{ order.bom_version || '—' }}</td>
                    <td class="align-right mono-cell">{{ order.completed_qty }} / {{ order.planned_qty }}</td>
                    <td>
                      <div class="mini-progress">
                        <div :style="{ width: `${percent(order)}%` }" />
                      </div>
                    </td>
                    <td>
                      <span class="status-pill" :class="`status-pill--${workOrderStatusTone(order.status)}`">
                        {{ workOrderStatusLabel(order.status) }}
                      </span>
                    </td>
                    <td class="mono-cell">
                      {{ order.planned_start ? formatDate(order.planned_start) : '—' }}
                      <span v-if="order.planned_end"> ~ {{ formatDate(order.planned_end) }}</span>
                    </td>
                    <td class="muted-cell">{{ order.source_doc_no || '—' }}</td>
                  </tr>
                </template>
              </tbody>
            </table>
          </div>
        </section>
      </template>

      <template v-else>
        <div class="filter-bar">
          <p class="shortage-note">
            需求 = 已下达 / 生产中工作单的剩余需求；缺口 = 剩余需求 − 当前仓库可用库存。
          </p>
          <div class="filter-actions">
            <button type="button" class="ghost-button" @click="loadShortage">刷新</button>
          </div>
        </div>

        <div v-if="shortageError" class="notice-banner notice-banner--error">
          <span>{{ shortageError }}</span>
          <button type="button" @click="loadShortage">重试</button>
        </div>

        <section v-else class="data-panel">
          <div class="data-head">
            <div>
              <p class="eyebrow">SHORTAGE</p>
              <h2>组件缺口</h2>
            </div>
            <span class="data-count">{{ shortage.length }} rows</span>
          </div>
          <div class="table-scroll">
            <table class="data-table">
              <thead>
                <tr>
                  <th>组件</th>
                  <th>仓库</th>
                  <th class="align-right">剩余需求</th>
                  <th class="align-right">可用库存</th>
                  <th class="align-right">缺口</th>
                  <th class="align-right">工作单</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="shortageLoading">
                  <td colspan="6" class="table-empty">
                    <span class="table-loading"><span class="spinner" />正在计算缺料…</span>
                  </td>
                </tr>
                <tr v-else-if="shortage.length === 0">
                  <td colspan="6" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">✓</span>
                      <strong>没有组件缺口</strong>
                      <p>已下达工作单的需求都能被当前库存覆盖。</p>
                    </div>
                  </td>
                </tr>
                <template v-else>
                  <tr v-for="row in shortage" :key="`${row.product_id}-${row.sku_id}-${row.warehouse_id}`">
                    <td>
                      <span class="mono-cell">{{ row.product_code }}</span>
                      <span class="muted-cell"> · {{ row.product_name }}</span>
                      <span v-if="row.spec" class="muted-cell"> · {{ row.spec }}</span>
                    </td>
                    <td>{{ row.warehouse_name || row.warehouse_id }}</td>
                    <td class="align-right mono-cell">{{ row.required_qty }}</td>
                    <td class="align-right mono-cell">{{ row.available_qty }}</td>
                    <td class="align-right">
                      <span class="status-pill" :class="row.shortage_qty === '0.000000' ? 'status-pill--ok' : 'status-pill--danger'">
                        {{ row.shortage_qty }}
                      </span>
                    </td>
                    <td class="align-right mono-cell">{{ row.work_order_count }}</td>
                  </tr>
                </template>
              </tbody>
            </table>
          </div>
        </section>
      </template>

      <WorkOrderDrawer
        :open="drawerOpen"
        :work-order-id="editingId"
        :products="products"
        :warehouses="warehouses"
        @close="drawerOpen = false"
        @saved="onSaved"
        @changed="onChanged"
      />
    </template>
  </section>
</template>

<style scoped>
.clickable {
  cursor: pointer;
}

.mini-progress {
  width: 90px;
  height: 5px;
  overflow: hidden;
  border-radius: var(--radius-pill);
  background: var(--surface-muted);
}

.mini-progress > div {
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, var(--forge-orange), var(--flow-blue));
}

.shortage-note {
  margin: 0;
  color: var(--ink-muted);
  font-size: 0.72rem;
  line-height: 1.5;
}
</style>
