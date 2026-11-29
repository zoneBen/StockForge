<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import SideDrawer from '@/components/SideDrawer.vue';
import MoneyText from '@/components/MoneyText.vue';
import { errorMessage } from '@/api/client';
import { getPartnerLedger } from '@/api/financeLedger';
import { documentTypeLabel } from '@/features/documents/documentModel';
import { paymentTypeLabel } from '@/features/finance/financeModel';
import { formatDate } from '@/utils/date';
import type { PartnerLedgerPage, PartnerLedgerRow } from '@/api/financeLedger';
import type { Partner } from '@/api/types';

interface Props {
  open: boolean;
  partner: Partner | null;
}

const props = defineProps<Props>();

const emit = defineEmits<{
  close: [];
}>();

const PAGE_SIZE = 20;

const from = ref('');
const to = ref('');
const page = ref(1);
const data = ref<PartnerLedgerPage | null>(null);
const loading = ref(false);
const loadError = ref<string | null>(null);

const rows = computed(() => data.value?.rows ?? []);
const totalPages = computed(() =>
  Math.max(1, Math.ceil((data.value?.total ?? 0) / PAGE_SIZE)),
);

watch(
  () => [props.open, props.partner?.id] as const,
  ([open]) => {
    if (!open) {
      return;
    }
    from.value = '';
    to.value = '';
    page.value = 1;
    data.value = null;
    void load();
  },
  { immediate: true },
);

async function load(): Promise<void> {
  const partner = props.partner;
  if (!partner) {
    return;
  }
  loading.value = true;
  loadError.value = null;
  try {
    data.value = await getPartnerLedger(partner.id, {
      from: from.value || undefined,
      to: to.value || undefined,
      page: page.value,
      pageSize: PAGE_SIZE,
    });
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
    data.value = null;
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

function rowTypeLabel(row: PartnerLedgerRow): string {
  if (row.source_kind === 'DOCUMENT') {
    return documentTypeLabel(row.doc_type || row.type);
  }
  return paymentTypeLabel(row.payment_type || row.type);
}
</script>

<template>
  <SideDrawer
    :open="open"
    :title="partner ? `往来流水 · ${partner.name}` : '往来流水'"
    width="min(1040px, 96vw)"
    @close="emit('close')"
  >
    <div class="ledger-summary">
      <div>
        <span class="ledger-summary__label">期初余额</span>
        <MoneyText :value="data?.opening_balance" />
      </div>
      <div>
        <span class="ledger-summary__label">本期增加</span>
        <MoneyText :value="data?.increase_total" />
      </div>
      <div>
        <span class="ledger-summary__label">本期减少</span>
        <MoneyText :value="data?.decrease_total" />
      </div>
      <div>
        <span class="ledger-summary__label">期末余额</span>
        <MoneyText :value="data?.closing_balance" strong />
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
              <th>业务日期</th>
              <th>单据号</th>
              <th>类型</th>
              <th>摘要</th>
              <th class="align-right">增加</th>
              <th class="align-right">减少</th>
              <th class="align-right">余额</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="7" class="table-empty">
                <span class="table-loading"><span class="spinner" />正在读取往来流水…</span>
              </td>
            </tr>
            <template v-else>
              <tr v-for="row in rows" :key="`${row.source_kind}-${row.source_id}-${row.doc_no}`">
                <td class="mono-cell">{{ formatDate(row.date) }}</td>
                <td class="mono-cell">
                  <RouterLink
                    v-if="row.source_kind === 'DOCUMENT' && row.doc_type && row.source_id"
                    :to="`/documents/${row.doc_type}/${row.source_id}`"
                    class="ledger-link"
                    @click="emit('close')"
                  >
                    {{ row.doc_no }}
                  </RouterLink>
                  <span v-else>{{ row.doc_no }}</span>
                </td>
                <td class="muted-cell">{{ rowTypeLabel(row) }}</td>
                <td>{{ row.summary || '—' }}</td>
                <td class="align-right">
                  <MoneyText :value="row.increase" />
                </td>
                <td class="align-right">
                  <MoneyText :value="row.decrease" />
                </td>
                <td class="align-right">
                  <MoneyText :value="row.balance" strong />
                </td>
              </tr>
            </template>
            <tr v-if="!loading && rows.length === 0">
              <td colspan="7" class="table-empty">
                <div class="empty-copy">
                  <span class="empty-copy__mark">∅</span>
                  <strong>所选期间没有往来流水</strong>
                  <p>仅已审核的业务单据与收付款会进入往来流水。</p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <footer class="data-foot">
        <span>第 {{ page }} / {{ totalPages }} 页 · 共 {{ data?.total ?? 0 }} 条</span>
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
  min-width: 860px;
}

.ledger-link {
  color: var(--forge-orange);
  font-weight: 650;
  text-decoration: none;
}

.ledger-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
</style>
