<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import { errorMessage } from '@/api/client';
import { getGeneralLedger } from '@/api/finance';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate, formatDateTime, todayIso } from '@/utils/date';
import {
  accountTypeLabel,
  accountTypeTone,
  paymentTypeLabel,
  paymentTypeTone,
} from './financeModel';
import type { GeneralLedgerEntry, GeneralLedgerResult } from '@/api/types';

const capabilities = useCapabilitiesStore();

const canView = computed(
  () =>
    capabilities.can('finance.account.view') ||
    capabilities.can('finance.ar_ap.view'),
);

function firstDayOfMonth(): string {
  const now = new Date();
  const month = String(now.getMonth() + 1).padStart(2, '0');
  return `${now.getFullYear()}-${month}-01`;
}

const fromDate = ref(firstDayOfMonth());
const toDate = ref(todayIso());
const ledger = ref<GeneralLedgerResult | null>(null);
const loading = ref(false);
const loadError = ref<string | null>(null);

const accounts = computed(() => ledger.value?.accounts ?? []);
const entries = computed(() => ledger.value?.entries ?? []);
const periodLabel = computed(() => {
  if (!ledger.value) {
    return '';
  }
  return `${formatDate(ledger.value.period.from)} 至 ${formatDate(ledger.value.period.to)}`;
});

onMounted(() => {
  if (canView.value) {
    void loadLedger();
  }
});

watch(
  () => capabilities.loaded,
  (loaded) => {
    if (loaded && canView.value && !ledger.value && !loading.value) {
      void loadLedger();
    }
  },
);

async function loadLedger(): Promise<void> {
  if (!canView.value) {
    return;
  }
  loading.value = true;
  loadError.value = null;
  try {
    ledger.value = await getGeneralLedger({
      from: fromDate.value || undefined,
      to: toDate.value || undefined,
    });
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
    ledger.value = null;
  } finally {
    loading.value = false;
  }
}

function applyRange(): void {
  void loadLedger();
}

function resetRange(): void {
  fromDate.value = firstDayOfMonth();
  toDate.value = todayIso();
  void loadLedger();
}

function directionLabel(entry: GeneralLedgerEntry): string {
  if (entry.payment_type === 'TRANSFER_FUND') {
    return entry.direction > 0 ? '转入' : '转出';
  }
  return entry.direction > 0 ? '收入' : '支出';
}

function directionTone(entry: GeneralLedgerEntry): string {
  return entry.direction > 0 ? 'ok' : 'warn';
}

function entryKey(entry: GeneralLedgerEntry, index: number): string {
  return `${entry.id}-${entry.account_id}-${entry.direction}-${index}`;
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      title="总账"
      description="汇总各资金账户余额与未结应收应付，并按日期列示已审核的收付款和转账流水。"
    >
      <template #actions>
        <span v-if="ledger" class="status-pill status-pill--info">
          统计区间 {{ periodLabel }}
        </span>
      </template>
    </PageHeader>

    <div v-if="!canView" class="state-block state-block--error">
      <strong>没有总账查看权限</strong>
      <p>当前账号缺少 finance.account.view 或 finance.ar_ap.view，无法查看总账。</p>
    </div>

    <template v-else>
      <form class="filter-bar" @submit.prevent="applyRange">
        <label class="filter-field">
          <span>起始日期</span>
          <input v-model="fromDate" type="date" />
        </label>
        <label class="filter-field">
          <span>结束日期</span>
          <input v-model="toDate" type="date" />
        </label>
        <div class="filter-actions">
          <button type="submit" class="primary-button" :disabled="loading">查询</button>
          <button type="button" class="ghost-button" :disabled="loading" @click="resetRange">
            本月
          </button>
        </div>
      </form>

      <div class="summary-cards">
        <article class="summary-card">
          <span class="summary-card__label">总余额</span>
          <MoneyText :value="ledger?.total_balance" strong />
          <span class="summary-card__hint">启用账户余额合计</span>
        </article>
        <article class="summary-card">
          <span class="summary-card__label">应收</span>
          <MoneyText :value="ledger?.receivable" strong />
          <span class="summary-card__hint">未结应收</span>
        </article>
        <article class="summary-card">
          <span class="summary-card__label">应付</span>
          <MoneyText :value="ledger?.payable" strong />
          <span class="summary-card__hint">未结应付</span>
        </article>
        <article class="summary-card summary-card--accent">
          <span class="summary-card__label">净额</span>
          <MoneyText :value="ledger?.net_balance" strong />
          <span class="summary-card__hint">总余额 + 应收 − 应付</span>
        </article>
      </div>

      <div v-if="loadError" class="notice-banner notice-banner--error">
        <div>
          <strong>总账加载失败</strong>
          <span>{{ loadError }}</span>
        </div>
        <button type="button" @click="loadLedger">重新加载</button>
      </div>

      <template v-else>
        <section class="data-panel">
          <div class="data-head">
            <div>
              <h2>账户余额</h2>
            </div>
            <span class="data-count">{{ accounts.length }} 个账户</span>
          </div>

          <div class="table-scroll">
            <table class="data-table">
              <thead>
                <tr>
                  <th>账户名称</th>
                  <th>账户类型</th>
                  <th class="align-right">当前余额</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="loading">
                  <td colspan="3" class="table-empty">
                    <span class="table-loading"><span class="spinner" />正在读取总账…</span>
                  </td>
                </tr>
                <template v-else>
                  <tr v-for="account in accounts" :key="account.id">
                    <td><strong>{{ account.name }}</strong></td>
                    <td>
                      <span
                        class="status-pill"
                        :class="`status-pill--${accountTypeTone(account.type)}`"
                      >
                        {{ accountTypeLabel(account.type) }}
                      </span>
                    </td>
                    <td class="align-right">
                      <MoneyText :value="account.balance" strong />
                    </td>
                  </tr>
                </template>
                <tr v-if="!loading && accounts.length === 0">
                  <td colspan="3" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">∅</span>
                      <strong>没有启用的资金账户</strong>
                      <p>在资金账户中新增并启用账户后，账户余额会在这里汇总。</p>
                    </div>
                  </td>
                </tr>
              </tbody>
              <tfoot v-if="ledger && accounts.length > 0">
                <tr class="summary-total-row">
                  <td colspan="2"><strong>余额合计</strong></td>
                  <td class="align-right">
                    <MoneyText :value="ledger.total_balance" strong />
                  </td>
                </tr>
              </tfoot>
            </table>
          </div>
        </section>

        <section class="data-panel ledger-panel">
          <div class="data-head">
            <div>
              <h2>收支流水</h2>
            </div>
            <span class="data-count">{{ entries.length }} 笔</span>
          </div>

          <div class="table-scroll">
            <table class="data-table ledger-table">
              <thead>
                <tr>
                  <th>单据号</th>
                  <th>业务日期</th>
                  <th>类型</th>
                  <th>资金账户</th>
                  <th>往来单位</th>
                  <th>方向</th>
                  <th class="align-right">金额</th>
                  <th>备注</th>
                  <th>创建时间</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="loading">
                  <td colspan="9" class="table-empty">
                    <span class="table-loading"><span class="spinner" />正在读取流水…</span>
                  </td>
                </tr>
                <template v-else>
                  <tr v-for="(entry, index) in entries" :key="entryKey(entry, index)">
                    <td class="mono-cell">{{ entry.doc_no }}</td>
                    <td class="mono-cell">{{ formatDate(entry.doc_date) }}</td>
                    <td>
                      <span
                        class="status-pill"
                        :class="`status-pill--${paymentTypeTone(entry.payment_type)}`"
                      >
                        {{ paymentTypeLabel(entry.payment_type) }}
                      </span>
                    </td>
                    <td>{{ entry.account_name || '—' }}</td>
                    <td>{{ entry.partner_name || '—' }}</td>
                    <td>
                      <span class="status-pill" :class="`status-pill--${directionTone(entry)}`">
                        {{ directionLabel(entry) }}
                      </span>
                    </td>
                    <td class="align-right">
                      <MoneyText :value="entry.amount" strong />
                    </td>
                    <td>{{ entry.remark || '—' }}</td>
                    <td class="mono-cell">{{ formatDateTime(entry.created_at) }}</td>
                  </tr>
                </template>
                <tr v-if="!loading && entries.length === 0">
                  <td colspan="9" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">∅</span>
                      <strong>该区间没有已审核流水</strong>
                      <p>审核收款、付款或转账后，资金变动会按业务日期列示在这里。</p>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
      </template>
    </template>
  </section>
</template>

<style scoped>
.summary-cards {
  display: grid;
  gap: 12px;
  margin-bottom: 16px;
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.summary-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 16px 18px;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface);
  box-shadow: var(--shadow-sm);
}

.summary-card__label {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  letter-spacing: 0.08em;
}

.summary-card__hint {
  color: var(--ink-faint);
  font-size: 0.68rem;
}

.summary-card--accent {
  border-color: rgba(43, 90, 156, 0.28);
  background: linear-gradient(140deg, rgba(43, 90, 156, 0.08), var(--surface) 60%);
}

.ledger-panel {
  margin-top: 20px;
}

.ledger-table {
  min-width: 1080px;
}

.summary-total-row td {
  border-top: 1px solid var(--line-strong);
  background: var(--surface-muted);
}

@media (max-width: 960px) {
  .summary-cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .summary-cards {
    grid-template-columns: 1fr;
  }
}
</style>
