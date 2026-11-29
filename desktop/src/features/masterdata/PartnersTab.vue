<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import MoneyText from '@/components/MoneyText.vue';
import PartnerDrawer from './PartnerDrawer.vue';
import PartnerLedgerDrawer from './PartnerLedgerDrawer.vue';
import { errorMessage, listPartners } from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import {
  PARTNER_TYPE_OPTIONS,
  partnerTypeLabel,
} from '@/features/documents/documentModel';
import type { Partner } from '@/api/types';

const PAGE_SIZE = 20;

const capabilities = useCapabilitiesStore();
const canCreate = computed(() => capabilities.can('masterdata.partner.create'));
const canEdit = computed(() => capabilities.can('masterdata.partner.edit'));
const canViewLedger = computed(() => capabilities.can('finance.ar_ap.view'));

const keyword = ref('');
const partnerType = ref('');
const enabled = ref('');
const page = ref(1);
const items = ref<Partner[]>([]);
const total = ref(0);
const loading = ref(false);
const loadError = ref<string | null>(null);

const drawerOpen = ref(false);
const editing = ref<Partner | null>(null);
const ledgerOpen = ref(false);
const ledgerPartner = ref<Partner | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

onMounted(loadPartners);

async function loadPartners(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    const result = await listPartners({
      partnerType: partnerType.value || undefined,
      q: keyword.value.trim() || undefined,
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
  await loadPartners();
}

async function resetFilters(): Promise<void> {
  keyword.value = '';
  partnerType.value = '';
  enabled.value = '';
  page.value = 1;
  await loadPartners();
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await loadPartners();
}

function openCreate(): void {
  editing.value = null;
  drawerOpen.value = true;
}

function openEdit(partner: Partner): void {
  editing.value = partner;
  drawerOpen.value = true;
}

function openLedger(partner: Partner): void {
  ledgerPartner.value = partner;
  ledgerOpen.value = true;
}

async function onSaved(_saved: Partner): Promise<void> {
  await loadPartners();
}
</script>

<template>
  <section>
    <form class="filter-bar" @submit.prevent="applyFilters">
      <label class="filter-field filter-field--wide">
        <span>搜索</span>
        <input
          v-model="keyword"
          type="search"
          placeholder="编码 / 名称 / 联系人 / 电话"
          autocomplete="off"
        />
      </label>
      <label class="filter-field">
        <span>类型</span>
        <select v-model="partnerType">
          <option value="">全部类型</option>
          <option v-for="option in PARTNER_TYPE_OPTIONS" :key="option.value" :value="option.value">
            {{ option.label }}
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
        <button v-if="canCreate" type="button" class="primary-button" @click="openCreate">
          + 新建往来单位
        </button>
      </div>
    </form>

    <div v-if="loadError" class="notice-banner notice-banner--error">
      <div>
        <strong>往来单位加载失败</strong>
        <span>{{ loadError }}</span>
      </div>
      <button type="button" @click="loadPartners">重新加载</button>
    </div>

    <section v-else class="data-panel">
      <div class="data-head">
        <div>
          <p class="eyebrow">PARTNERS</p>
          <h2>客户与供应商</h2>
        </div>
        <span class="data-count">{{ total }} records</span>
      </div>

      <div class="table-scroll">
        <table class="data-table">
          <thead>
            <tr>
              <th>编码</th>
              <th>名称</th>
              <th>类型</th>
              <th>联系人</th>
              <th>电话</th>
              <th class="align-right">信用额度</th>
              <th class="align-right">账期</th>
              <th>状态</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="9" class="table-empty">
                <span class="table-loading"><span class="spinner" />正在读取往来单位…</span>
              </td>
            </tr>
            <template v-else>
              <tr v-for="partner in items" :key="partner.id">
                <td class="mono-cell">{{ partner.code }}</td>
                <td><strong>{{ partner.name }}</strong></td>
                <td class="muted-cell">{{ partnerTypeLabel(partner.partner_type) }}</td>
                <td class="muted-cell">{{ partner.contact || '—' }}</td>
                <td class="muted-cell">{{ partner.phone || '—' }}</td>
                <td class="align-right">
                  <MoneyText
                    :value="partner.credit_limit"
                    resource="masterdata.partner"
                    field="credit_limit"
                  />
                </td>
                <td class="align-right mono-cell">{{ partner.payment_days }} 天</td>
                <td>
                  <span
                    class="status-pill"
                    :class="partner.enabled ? 'status-pill--ok' : 'status-pill--danger'"
                  >
                    {{ partner.enabled ? '启用' : '停用' }}
                  </span>
                </td>
                <td>
                  <div class="row-actions">
                    <button
                      v-if="canViewLedger"
                      type="button"
                      class="ghost-button small-button"
                      @click="openLedger(partner)"
                    >
                      流水
                    </button>
                    <button
                      v-if="canEdit"
                      type="button"
                      class="ghost-button small-button"
                      @click="openEdit(partner)"
                    >
                      编辑
                    </button>
                    <span v-if="!canViewLedger && !canEdit" class="muted-cell">只读</span>
                  </div>
                </td>
              </tr>
            </template>
            <tr v-if="!loading && items.length === 0">
              <td colspan="9" class="table-empty">
                <div class="empty-copy">
                  <span class="empty-copy__mark">∅</span>
                  <strong>没有符合条件的往来单位</strong>
                  <p>调整筛选条件，或创建第一个客户 / 供应商。</p>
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

    <PartnerDrawer
      :open="drawerOpen"
      :partner="editing"
      @close="drawerOpen = false"
      @saved="onSaved"
    />
    <PartnerLedgerDrawer
      :open="ledgerOpen"
      :partner="ledgerPartner"
      @close="ledgerOpen = false"
    />
  </section>
</template>

<style scoped>
.row-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
