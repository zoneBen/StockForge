<script setup lang="ts">
import { onMounted, ref } from 'vue';
import CourierManager from '@/features/couriers/CourierManager.vue';
import { errorMessage } from '@/api/client';
import { listCouriers } from '@/api/couriers';
import type { Courier } from '@/api/types';

const items = ref<Courier[]>([]);
const loading = ref(false);
const loadError = ref<string | null>(null);
const managerOpen = ref(false);

onMounted(load);

async function load(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    items.value = await listCouriers(false);
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
    items.value = [];
  } finally {
    loading.value = false;
  }
}

async function closeManager(): Promise<void> {
  managerOpen.value = false;
  await load();
}
</script>

<template>
  <section>
    <div class="filter-bar">
      <div class="filter-field filter-field--wide">
        <span>快递公司</span>
        <p class="muted-cell">
          维护销售出库可选的物流 / 快递公司；停用后不再出现在出库单下拉框中。
        </p>
      </div>
      <div class="filter-actions">
        <button type="button" class="ghost-button" :disabled="loading" @click="load">
          刷新
        </button>
        <button type="button" class="primary-button" @click="managerOpen = true">
          + 维护快递
        </button>
      </div>
    </div>

    <div v-if="loadError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ loadError }}</span>
      <button type="button" @click="load">重试</button>
    </div>

    <div class="data-panel">
      <div class="data-head">
        <div>
          <p class="eyebrow">COURIERS</p>
          <h2>快递公司</h2>
        </div>
        <span class="data-count">{{ items.length }} 家</span>
      </div>

      <div v-if="loading" class="table-loading">
        <span class="spinner" />正在加载快递公司…
      </div>

      <table v-else-if="items.length" class="data-table">
        <thead>
          <tr>
            <th>编码</th>
            <th>名称</th>
            <th>联系电话</th>
            <th>状态</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="courier in items" :key="courier.id">
            <td class="mono-cell">{{ courier.code || '—' }}</td>
            <td>{{ courier.name }}</td>
            <td>{{ courier.phone || '—' }}</td>
            <td>
              <span class="status-pill" :class="courier.enabled ? 'status-pill--ok' : ''">
                {{ courier.enabled ? '启用' : '停用' }}
              </span>
            </td>
          </tr>
        </tbody>
      </table>

      <p v-else class="muted-cell table-empty">
        还没有维护快递公司，点击「维护快递」添加。
      </p>
    </div>

    <CourierManager v-if="managerOpen" @close="closeManager" />
  </section>
</template>

<style scoped>
.table-empty {
  padding: 24px 18px;
}
</style>
