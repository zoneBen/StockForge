<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import WarehouseDrawer from './WarehouseDrawer.vue';
import { errorMessage, listWarehouses } from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import type { Warehouse } from '@/api/types';

const PAGE_SIZE = 20;

const capabilities = useCapabilitiesStore();
const canCreate = computed(() => capabilities.can('masterdata.warehouse.create'));
const canEdit = computed(() => capabilities.can('masterdata.warehouse.edit'));

const page = ref(1);
const items = ref<Warehouse[]>([]);
const total = ref(0);
const loading = ref(false);
const loadError = ref<string | null>(null);

const drawerOpen = ref(false);
const editing = ref<Warehouse | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

onMounted(loadWarehouses);

async function loadWarehouses(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    const result = await listWarehouses({ page: page.value, pageSize: PAGE_SIZE });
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

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await loadWarehouses();
}

function openCreate(): void {
  editing.value = null;
  drawerOpen.value = true;
}

function openEdit(warehouse: Warehouse): void {
  editing.value = warehouse;
  drawerOpen.value = true;
}

async function onSaved(_saved: Warehouse): Promise<void> {
  await loadWarehouses();
}
</script>

<template>
  <section>
    <div class="filter-bar">
      <div class="filter-field filter-field--wide">
        <span>仓库范围</span>
        <p class="muted-cell">仓库列表受当前账号数据范围约束。</p>
      </div>
      <div class="filter-actions">
        <button type="button" class="ghost-button" :disabled="loading" @click="loadWarehouses">
          刷新
        </button>
        <button v-if="canCreate" type="button" class="primary-button" @click="openCreate">
          + 新建仓库
        </button>
      </div>
    </div>

    <div v-if="loadError" class="notice-banner notice-banner--error">
      <div>
        <strong>仓库加载失败</strong>
        <span>{{ loadError }}</span>
      </div>
      <button type="button" @click="loadWarehouses">重新加载</button>
    </div>

    <section v-else class="data-panel">
      <div class="data-head">
        <div>
          <p class="eyebrow">WAREHOUSES</p>
          <h2>仓库</h2>
        </div>
        <span class="data-count">{{ total }} records</span>
      </div>

      <div class="table-scroll">
        <table class="data-table">
          <thead>
            <tr>
              <th>编码</th>
              <th>名称</th>
              <th>地址</th>
              <th>默认</th>
              <th>状态</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="6" class="table-empty">
                <span class="table-loading"><span class="spinner" />正在读取仓库…</span>
              </td>
            </tr>
            <template v-else>
              <tr v-for="warehouse in items" :key="warehouse.id">
                <td class="mono-cell">{{ warehouse.code }}</td>
                <td><strong>{{ warehouse.name }}</strong></td>
                <td class="muted-cell">{{ warehouse.address || '—' }}</td>
                <td>
                  <span v-if="warehouse.is_default" class="status-pill status-pill--info">
                    默认
                  </span>
                  <span v-else class="muted-cell">—</span>
                </td>
                <td>
                  <span
                    class="status-pill"
                    :class="warehouse.enabled ? 'status-pill--ok' : 'status-pill--danger'"
                  >
                    {{ warehouse.enabled ? '启用' : '停用' }}
                  </span>
                </td>
                <td>
                  <button
                    v-if="canEdit"
                    type="button"
                    class="ghost-button small-button"
                    @click="openEdit(warehouse)"
                  >
                    编辑
                  </button>
                  <span v-else class="muted-cell">只读</span>
                </td>
              </tr>
            </template>
            <tr v-if="!loading && items.length === 0">
              <td colspan="6" class="table-empty">
                <div class="empty-copy">
                  <span class="empty-copy__mark">∅</span>
                  <strong>没有可见仓库</strong>
                  <p>请确认数据范围配置，或创建一个仓库。</p>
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

    <WarehouseDrawer
      :open="drawerOpen"
      :warehouse="editing"
      @close="drawerOpen = false"
      @saved="onSaved"
    />
  </section>
</template>
