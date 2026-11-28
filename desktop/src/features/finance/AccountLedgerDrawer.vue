<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import MoneyText from '@/components/MoneyText.vue';
import { errorMessage } from '@/api/client';
import { listAccountLedger } from '@/api/finance';
import { formatDate } from '@/utils/date';
import {
  accountTypeLabel,
  accountTypeTone,
  directionLabel,
  directionTone,
  paymentTypeLabel,
} from './financeModel';
import type { AccountLedgerRow, FinanceAccount } from '@/api/types';

interface Props {
  open: boolean;
  account: FinanceAccount | null;
}

const props = defineProps<Props>();

const emit = defineEmits<{
  close: [];
}>();

const PAGE_SIZE = 20;

const from = ref('');
const to = ref('');
const page = ref(1);
const items = ref<AccountLedgerRow[]>([]);
const total = ref(0);
const loading = ref(false);
const loadError = ref<string | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

watch(
  () => [props.open, props.account?.id] as const,
  ([open]) => {
    if (!open) {
      return;
    }
    from.value = '';
    to.value = '';
    page.value = 1;
    items.value = [];
    total.value = 0;
    void load();
  },
  { immediate: true },
);

async function load(): Promise<void> {
  const account = props.account;
  if (!account) {
    return;
  }
  loading.value = true;
  loadError.value = null;
  try {
    const result = await listAccountLedger(account.id, {
      from: from.value || undefined,
      to: to.value || undefined,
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
  await load();
}

async function resetFilters(): Promise<void> {
  from.value = '';
  to.value = '';
  page.value = 1;
  await load();
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await load();
}
</script>

<template>
  <SideDrawer
    :open="open"
    :title="account ? `账户流水 · ${account.name}` : '账户流水'"
    eyebrow="FINANCE / ACCOUNT LEDGER"
    width="min(760px, 94vw)"
    @close="emit('close')"
  >
    <div class="ledger-summary">
      <div>
        <span class="ledger-summary__label">账户类型</span>
        <span class="status-pill" :class="`status-pill--${accountTypeTone(account?.account_type)}`">
          {{ accountTypeLabel(account?.account_type) }}
        </span>
      </div>
      <div>
        <span class="ledger-summary__label">当前余额</span>
        <MoneyText
          :value="account?.balance"
          resource="finance.account"
          field="balance"
          strong
        />
      </div>
    </div>

    <form class="filter-bar ledger-filters" @submit.prevent="applyFilters">
      <label class="filter-field">
        <span>起始日期</span>
        <input v-model="from" type="date" />
      </label>
      <label class="filter-field">
        <span>结束日期</span>
        <input v-model="to" type="date" />
      </label>
      <div class="filter-actions">
        <button type="submit" class="primary-button small-button">查询</button>
        <button type="button" class="ghost-button small-button" @click="resetFilters">
          清除
        </button>
      </div>
    </form>

    <div v-if="loadError" class="notice-banner notice-banner--error">
      <span>{{ loadError }}</span>
      <button type="button" @click="load">重试</button>
    </div>

    <section v-else class="data-panel">
      <div class="table-scroll">
        <table class="data-table ledger-table">
          <thead>
            <tr>
              <th>单据号</th>
              <th>类型</th>
              <th>业务日期</th>
              <th>往来单位</th>
              <th>方向</th>
              <th class="align-right">金额</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="6" class="table-empty">
                <span class="table-loading"><span class="spinner" />正在读取流水…</span>
              </td>
            </tr>
            <template v-else>
              <tr v-for="row in items" :key="row.id">
                <td class="mono-cell">{{ row.doc_no }}</td>
                <td class="muted-cell">{{ paymentTypeLabel(row.payment_type) }}</td>
                <td class="mono-cell">{{ formatDate(row.doc_date) }}</td>
                <td>{{ row.partner?.name || '—' }}</td>
                <td>
                  <span class="status-pill" :class="`status-pill--${directionTone(row.direction)}`">
                    {{ directionLabel(row.direction) }}
                  </span>
                </td>
                <td class="align-right">
                  <MoneyText
                    :value="row.amount"
                    resource="finance.account"
                    field="amount"
                    :strong="row.direction === 'IN'"
                  />
                </td>
              </tr>
            </template>
            <tr v-if="!loading && items.length === 0">
              <td colspan="6" class="table-empty">
                <div class="empty-copy">
                  <span class="empty-copy__mark">∅</span>
                  <strong>没有流水记录</strong>
                  <p>审核收款、付款或转账后，资金流水会出现在这里。</p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <footer class="data-foot">
        <span>第 {{ page }} / {{ totalPages }} 页 · 共 {{ total }} 条</span>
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
  </SideDrawer>
</template>

<style scoped>
.ledger-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 28px;
  margin-bottom: 16px;
  padding: 14px 16px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.ledger-summary > div {
  display: flex;
  align-items: center;
  gap: 10px;
}

.ledger-summary__label {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.ledger-filters {
  padding: 12px;
}

.ledger-table {
  min-width: 640px;
}
</style>
