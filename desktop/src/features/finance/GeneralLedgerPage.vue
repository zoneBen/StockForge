<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import { errorMessage } from '@/api/client';
import {
  getFinanceChainLedger,
  type FinanceChainLedgerResult,
  type FinanceChainRow,
} from '@/api/financeChainLedger';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate, formatDateTime, todayIso } from '@/utils/date';
import { formatMoney } from '@/utils/money';
import { accountTypeLabel, accountTypeTone } from './financeModel';

const PAGE_SIZE = 20;

const capabilities = useCapabilitiesStore();

const canView = computed(() => capabilities.can('finance.account.view'));

function firstDayOfMonth(): string {
  const now = new Date();
  const month = String(now.getMonth() + 1).padStart(2, '0');
  return `${now.getFullYear()}-${month}-01`;
}

const fromDate = ref(firstDayOfMonth());
const toDate = ref(todayIso());
const selectedAccountId = ref('');
const page = ref(1);
const ledger = ref<FinanceChainLedgerResult | null>(null);
const loading = ref(false);
const loadError = ref<string | null>(null);

const accounts = computed(() => ledger.value?.accounts ?? []);
const rows = computed(() => ledger.value?.rows ?? []);
const selectedAccount = computed(() => ledger.value?.account ?? null);
const total = computed(() => ledger.value?.pagination.total ?? 0);
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

const currentBalance = computed(
  () => selectedAccount.value?.balance ?? ledger.value?.total_balance ?? null,
);
const scopeLabel = computed(() =>
  selectedAccount.value ? selectedAccount.value.name : '全部账户',
);
const netChange = computed<number | null>(() => {
  const opening = Number(ledger.value?.opening_balance);
  const closing = Number(ledger.value?.closing_balance);
  if (!Number.isFinite(opening) || !Number.isFinite(closing)) {
    return null;
  }
  return closing - opening;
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
    ledger.value = await getFinanceChainLedger({
      accountId: selectedAccountId.value || undefined,
      from: fromDate.value || undefined,
      to: toDate.value || undefined,
      page: page.value,
      pageSize: PAGE_SIZE,
    });
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
    ledger.value = null;
  } finally {
    loading.value = false;
  }
}

function applyRange(): void {
  page.value = 1;
  void loadLedger();
}

function resetRange(): void {
  fromDate.value = firstDayOfMonth();
  toDate.value = todayIso();
  page.value = 1;
  void loadLedger();
}

function selectAccount(id: string): void {
  if (selectedAccountId.value === id) {
    return;
  }
  selectedAccountId.value = id;
  page.value = 1;
  void loadLedger();
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await loadLedger();
}

function occurredLabel(value: string): string {
  if (!value) {
    return '—';
  }
  // Payment rows are stamped at the business date (00:00 UTC); show the date
  // without a misleading clock time. Adjustments keep their full timestamp.
  if (value.endsWith('T00:00:00Z')) {
    return formatDate(value.slice(0, 10));
  }
  return formatDateTime(value);
}

function signedMoney(value: string | number | null | undefined): string {
  if (value === null || value === undefined || value === '') {
    return '—';
  }
  const numeric = typeof value === 'number' ? value : Number(value);
  if (!Number.isFinite(numeric)) {
    return '—';
  }
  const formatted = formatMoney(Math.abs(numeric));
  return numeric < 0 ? `-${formatted}` : `+${formatted}`;
}

function amountTone(
  value: string | number | null | undefined,
): 'positive' | 'negative' | 'zero' {
  const numeric = typeof value === 'number' ? value : Number(value);
  if (!Number.isFinite(numeric) || numeric === 0) {
    return 'zero';
  }
  return numeric > 0 ? 'positive' : 'negative';
}

function accountPillClass(type: string | null | undefined): string {
  const tone = accountTypeTone(type);
  return tone ? `status-pill--${tone}` : '';
}

function rowKey(row: FinanceChainRow, index: number): string {
  return `${row.source_kind}-${row.id}-${row.account_id}-${row.payment_type}-${index}`;
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      title="总账"
      description="按发生时间串联所有资金账户的已审核收付款、转账与余额修正。选择账户可只看该账户的完整链路，期初、期末余额按所选区间连续计算。"
    >
      <template #actions>
        <span v-if="ledger" class="status-pill status-pill--info">
          截至 {{ formatDate(ledger.as_of) }}
        </span>
      </template>
    </PageHeader>

    <div v-if="!canView" class="state-block state-block--error">
      <strong>没有总账查看权限</strong>
      <p>当前账号缺少 finance.account.view，无法查看资金账户链路流水。</p>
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

      <section class="account-switcher" aria-label="账户筛选">
        <button
          type="button"
          class="account-chip"
          :class="{ 'account-chip--active': selectedAccountId === '' }"
          @click="selectAccount('')"
        >
          <span class="account-chip__name">总账</span>
          <span class="account-chip__meta">
            {{ accounts.length }} 个账户 · 合计
            <MoneyText :value="ledger?.total_balance" />
          </span>
        </button>
        <button
          v-for="account in accounts"
          :key="account.id"
          type="button"
          class="account-chip"
          :class="{ 'account-chip--active': selectedAccountId === account.id }"
          @click="selectAccount(account.id)"
        >
          <span class="account-chip__name">{{ account.name }}</span>
          <span class="account-chip__meta">
            {{ accountTypeLabel(account.account_type) }} ·
            <MoneyText :value="account.balance" />
          </span>
        </button>
        <span v-if="!loading && accounts.length === 0" class="account-switcher__empty">
          暂无可见的启用账户
        </span>
      </section>

      <div v-if="ledger" class="summary-strip">
        <div class="summary-item">
          <span class="summary-item__label">
            {{ selectedAccount ? '所选账户余额' : '总余额' }}
          </span>
          <MoneyText :value="currentBalance" strong />
          <span class="summary-item__hint">{{ scopeLabel }}</span>
        </div>
        <div class="summary-item">
          <span class="summary-item__label">期初余额</span>
          <MoneyText :value="ledger.opening_balance" strong />
          <span class="summary-item__hint">区间开始前累计</span>
        </div>
        <div class="summary-item">
          <span class="summary-item__label">期末余额</span>
          <MoneyText :value="ledger.closing_balance" strong />
          <span class="summary-item__hint">区间内逐笔结转</span>
        </div>
        <div class="summary-item">
          <span class="summary-item__label">本期净变动</span>
          <span class="signed-amount summary-item__amount" :class="`signed-amount--${amountTone(netChange)}`">
            {{ signedMoney(netChange) }}
          </span>
          <span class="summary-item__hint">
            期末 − 期初 · {{ total }} 笔流水
          </span>
        </div>
      </div>

      <div v-if="loadError" class="notice-banner notice-banner--error">
        <div>
          <strong>总账加载失败</strong>
          <span>{{ loadError }}</span>
        </div>
        <button type="button" @click="loadLedger">重新加载</button>
      </div>

      <template v-else>
        <section class="data-panel chain-panel">
          <div class="data-head">
            <div>
              <p class="eyebrow">CHRONOLOGICAL LEDGER</p>
              <h2>链路流水</h2>
            </div>
            <span class="data-count">{{ scopeLabel }} · {{ total }} 笔</span>
          </div>

          <div class="table-scroll">
            <table class="data-table chain-table">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>往来单位</th>
                  <th>摘要 / 原因</th>
                  <th>支付渠道（账户）</th>
                  <th class="align-right">发生金额</th>
                  <th class="align-right">上次余额</th>
                  <th class="align-right">本次余额</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="loading">
                  <td colspan="7" class="table-empty">
                    <span class="table-loading"><span class="spinner" />正在读取链路流水…</span>
                  </td>
                </tr>
                <template v-else>
                  <tr v-for="(row, index) in rows" :key="rowKey(row, index)">
                    <td class="mono-cell">{{ occurredLabel(row.occurred_at) }}</td>
                    <td>{{ row.partner_name || '—' }}</td>
                    <td>
                      <span class="reason-text">{{ row.reason || '—' }}</span>
                      <span class="reason-doc mono-cell">{{ row.doc_no }}</span>
                    </td>
                    <td>
                      <div class="channel-cell">
                        <span class="status-pill" :class="accountPillClass(row.account_type)">
                          {{ accountTypeLabel(row.account_type) }}
                        </span>
                        <span class="channel-name">{{ row.account_name || '—' }}</span>
                      </div>
                    </td>
                    <td class="align-right">
                      <span
                        class="signed-amount"
                        :class="`signed-amount--${amountTone(row.amount)}`"
                      >
                        {{ signedMoney(row.amount) }}
                      </span>
                    </td>
                    <td class="align-right">
                      <MoneyText :value="row.balance_before" />
                    </td>
                    <td class="align-right">
                      <MoneyText :value="row.balance_after" strong />
                    </td>
                  </tr>
                </template>
                <tr v-if="!loading && rows.length === 0">
                  <td colspan="7" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">∅</span>
                      <strong>该区间没有已审核流水</strong>
                      <p>审核收款、付款、转账或余额修正后，资金变动会按发生时间串联在这里。</p>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <footer class="data-foot">
            <span>第 {{ page }} / {{ totalPages }} 页 · 共 {{ total }} 笔</span>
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
      </template>
    </template>
  </section>
</template>

<style scoped>
.account-switcher {
  display: flex;
  flex-wrap: wrap;
  align-items: stretch;
  gap: 8px;
  padding: 10px;
  margin-bottom: 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface);
}

.account-chip {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 132px;
  padding: 9px 13px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
  color: var(--ink);
  text-align: left;
  cursor: pointer;
  transition:
    border-color var(--duration-fast) var(--ease-out),
    background var(--duration-fast) var(--ease-out),
    box-shadow var(--duration-fast) var(--ease-out);
}

.account-chip:hover {
  border-color: var(--line-strong);
  background: var(--surface-muted);
}

.account-chip--active {
  border-color: var(--forge-orange);
  background: linear-gradient(150deg, var(--forge-orange-wash), var(--surface) 70%);
  box-shadow: inset 0 0 0 1px var(--forge-orange);
}

.account-chip__name {
  color: var(--ink-strong);
  font-size: 0.78rem;
  font-weight: 680;
  letter-spacing: -0.01em;
}

.account-chip__meta {
  display: flex;
  align-items: baseline;
  gap: 4px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  letter-spacing: 0.02em;
  white-space: nowrap;
}

.account-switcher__empty {
  align-self: center;
  padding: 0 6px;
  color: var(--ink-faint);
  font-size: 0.72rem;
}

.summary-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  margin-bottom: 18px;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface);
  box-shadow: var(--shadow-sm);
}

.summary-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 14px 18px;
  border-right: 1px solid var(--line);
}

.summary-item:last-child {
  border-right: 0;
}

.summary-item__label {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  letter-spacing: 0.08em;
}

.summary-item__hint {
  color: var(--ink-faint);
  font-size: 0.66rem;
}

.summary-item__amount {
  font-size: 1.05rem;
}

.chain-panel {
  margin-top: 0;
}

.chain-table {
  min-width: 1040px;
}

.reason-text {
  display: block;
  color: var(--ink);
  font-weight: 560;
}

.reason-doc {
  display: block;
  margin-top: 2px;
  color: var(--ink-faint);
  font-size: 0.62rem;
  letter-spacing: 0.02em;
}

.channel-cell {
  display: flex;
  align-items: center;
  gap: 8px;
}

.channel-name {
  color: var(--ink);
  font-size: 0.72rem;
  white-space: nowrap;
}

.signed-amount {
  font-family: var(--font-money);
  font-variant-numeric: tabular-nums;
  font-weight: 680;
  white-space: nowrap;
}

.signed-amount--positive {
  color: var(--success);
}

.signed-amount--negative {
  color: var(--danger);
}

.signed-amount--zero {
  color: var(--ink-faint);
}

@media (max-width: 960px) {
  .summary-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .summary-item:nth-child(2) {
    border-right: 0;
  }

  .summary-item:nth-child(-n + 2) {
    border-bottom: 1px solid var(--line);
  }
}

@media (max-width: 720px) {
  .summary-strip {
    grid-template-columns: 1fr;
  }

  .summary-item {
    border-right: 0;
    border-bottom: 1px solid var(--line);
  }

  .summary-item:last-child {
    border-bottom: 0;
  }
}
</style>
