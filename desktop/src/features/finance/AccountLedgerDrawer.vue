<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import MoneyText from '@/components/MoneyText.vue';
import { errorMessage } from '@/api/client';
import {
  listAccountAdjustments,
  listAccountLedgerDetail,
  reverseAccountAdjustment,
} from '@/api/financeLedger';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate, formatDateTime } from '@/utils/date';
import {
  accountTypeLabel,
  accountTypeTone,
  directionLabel,
  directionTone,
  paymentTypeLabel,
} from './financeModel';
import {
  adjustmentDirectionLabel,
  adjustmentReasonError,
  adjustmentStatusLabel,
  adjustmentStatusTone,
  ledgerSourceLabel,
  ledgerSourceTone,
} from './financeLedgerModel';
import type {
  AccountAdjustment,
  AccountLedgerRowDetail,
} from '@/api/financeLedger';
import type { FinanceAccount } from '@/api/types';

interface Props {
  open: boolean;
  account: FinanceAccount | null;
}

const props = defineProps<Props>();

const emit = defineEmits<{
  close: [];
}>();

type TabKey = 'ledger' | 'adjustments';

const PAGE_SIZE = 20;

const capabilities = useCapabilitiesStore();
const canAdjust = computed(() => capabilities.can('finance.account.adjust'));

const activeTab = ref<TabKey>('ledger');

const from = ref('');
const to = ref('');
const page = ref(1);
const items = ref<AccountLedgerRowDetail[]>([]);
const total = ref(0);
const loading = ref(false);
const loadError = ref<string | null>(null);

const correctionsPage = ref(1);
const corrections = ref<AccountAdjustment[]>([]);
const correctionsTotal = ref(0);
const correctionsLoading = ref(false);
const correctionsError = ref<string | null>(null);
const correctionsLoaded = ref(false);

const reversing = ref<AccountAdjustment | null>(null);
const reverseReason = ref('');
const reverseSaving = ref(false);
const reverseError = ref<string | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
const correctionsTotalPages = computed(() =>
  Math.max(1, Math.ceil(correctionsTotal.value / PAGE_SIZE)),
);

watch(
  () => [props.open, props.account?.id] as const,
  ([open]) => {
    if (!open) {
      return;
    }
    activeTab.value = 'ledger';
    from.value = '';
    to.value = '';
    page.value = 1;
    items.value = [];
    total.value = 0;
    correctionsPage.value = 1;
    corrections.value = [];
    correctionsTotal.value = 0;
    correctionsLoaded.value = false;
    closeReverse();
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
    const result = await listAccountLedgerDetail(account.id, {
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

async function loadCorrections(): Promise<void> {
  const account = props.account;
  if (!account) {
    return;
  }
  correctionsLoading.value = true;
  correctionsError.value = null;
  try {
    const result = await listAccountAdjustments(account.id, {
      page: correctionsPage.value,
      pageSize: PAGE_SIZE,
    });
    corrections.value = result.items;
    correctionsTotal.value = result.total;
    correctionsLoaded.value = true;
  } catch (error: unknown) {
    correctionsError.value = errorMessage(error);
    corrections.value = [];
    correctionsTotal.value = 0;
  } finally {
    correctionsLoading.value = false;
  }
}

function switchTab(tab: TabKey): void {
  if (tab === activeTab.value) {
    return;
  }
  activeTab.value = tab;
  if (tab === 'adjustments' && !correctionsLoaded.value) {
    void loadCorrections();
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

async function goToCorrectionsPage(next: number): Promise<void> {
  if (
    next < 1 ||
    next > correctionsTotalPages.value ||
    next === correctionsPage.value
  ) {
    return;
  }
  correctionsPage.value = next;
  await loadCorrections();
}

function openReverse(adjustment: AccountAdjustment): void {
  reversing.value = adjustment;
  reverseReason.value = '';
  reverseError.value = null;
}

function closeReverse(): void {
  reversing.value = null;
  reverseReason.value = '';
  reverseError.value = null;
}

async function submitReverse(): Promise<void> {
  if (!reversing.value || reverseSaving.value) {
    return;
  }
  const reasonError = adjustmentReasonError(reverseReason.value);
  if (reasonError) {
    reverseError.value = reasonError;
    return;
  }
  reverseSaving.value = true;
  reverseError.value = null;
  try {
    await reverseAccountAdjustment(
      reversing.value.id,
      reverseReason.value.trim(),
    );
    closeReverse();
    correctionsPage.value = 1;
    await loadCorrections();
    page.value = 1;
    await load();
  } catch (error: unknown) {
    reverseError.value = errorMessage(error);
  } finally {
    reverseSaving.value = false;
  }
}

function ledgerTypeLabel(row: AccountLedgerRowDetail): string {
  if (row.source_kind === 'ADJUSTMENT') {
    return row.direction === 'OUT' ? '余额修正 · 减少' : '余额修正 · 增加';
  }
  return paymentTypeLabel(row.payment_type);
}

function rowDirectionLabel(row: AccountLedgerRowDetail): string {
  return row.source_kind === 'ADJUSTMENT'
    ? adjustmentDirectionLabel(row.direction)
    : directionLabel(row.direction);
}

function rowDirectionTone(row: AccountLedgerRowDetail): string {
  return directionTone(row.direction);
}
</script>

<template>
  <SideDrawer
    :open="open"
    :title="account ? `账户流水 · ${account.name}` : '账户流水'"
    width="min(1120px, 97vw)"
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

    <nav class="workspace-tabs drawer-tabs" aria-label="账户明细分组">
      <button
        type="button"
        class="workspace-tab"
        :class="{ 'is-active': activeTab === 'ledger' }"
        @click="switchTab('ledger')"
      >
        资金流水
      </button>
      <button
        type="button"
        class="workspace-tab"
        :class="{ 'is-active': activeTab === 'adjustments' }"
        @click="switchTab('adjustments')"
      >
        修正记录
      </button>
    </nav>

    <template v-if="activeTab === 'ledger'">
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
                <th>来源</th>
                <th>类型</th>
                <th>往来单位</th>
                <th>说明</th>
                <th>方向</th>
                <th class="align-right">金额</th>
                <th class="align-right">发生前</th>
                <th class="align-right">发生后</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="10" class="table-empty">
                  <span class="table-loading"><span class="spinner" />正在读取流水…</span>
                </td>
              </tr>
              <template v-else>
                <tr
                  v-for="row in items"
                  :key="`${row.source_kind}-${row.id}`"
                  :class="{ 'is-adjustment': row.source_kind === 'ADJUSTMENT' }"
                >
                  <td class="mono-cell">{{ formatDate(row.doc_date) }}</td>
                  <td class="mono-cell">{{ row.doc_no }}</td>
                  <td>
                    <span
                      class="status-pill"
                      :class="`status-pill--${ledgerSourceTone(row.source_kind)}`"
                    >
                      {{ ledgerSourceLabel(row.source_kind) }}
                    </span>
                  </td>
                  <td class="muted-cell">{{ ledgerTypeLabel(row) }}</td>
                  <td>{{ row.partner?.name || '—' }}</td>
                  <td class="reason-cell">{{ row.remark || '—' }}</td>
                  <td>
                    <span
                      class="status-pill"
                      :class="`status-pill--${rowDirectionTone(row)}`"
                    >
                      {{ rowDirectionLabel(row) }}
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
                  <td class="align-right">
                    <MoneyText
                      :value="row.balance_before"
                      resource="finance.account"
                      field="balance"
                    />
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="row.balance_after"
                      resource="finance.account"
                      field="balance"
                    />
                  </td>
                </tr>
              </template>
              <tr v-if="!loading && items.length === 0">
                <td colspan="10" class="table-empty">
                  <div class="empty-copy">
                    <span class="empty-copy__mark">∅</span>
                    <strong>没有流水记录</strong>
                    <p>审核收款、付款、转账或余额修正后，资金流水会出现在这里。</p>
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
    </template>

    <template v-else>
      <div v-if="correctionsError" class="notice-banner notice-banner--error">
        <span>{{ correctionsError }}</span>
        <button type="button" @click="loadCorrections">重试</button>
      </div>

      <section v-else class="data-panel">
        <div class="table-scroll">
          <table class="data-table ledger-table">
            <thead>
              <tr>
                <th>单号</th>
                <th>方向</th>
                <th class="align-right">金额</th>
                <th class="align-right">发生前</th>
                <th class="align-right">发生后</th>
                <th>原因</th>
                <th>状态</th>
                <th>时间</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="correctionsLoading">
                <td colspan="9" class="table-empty">
                  <span class="table-loading"><span class="spinner" />正在读取修正记录…</span>
                </td>
              </tr>
              <template v-else>
                <tr v-for="adjustment in corrections" :key="adjustment.id">
                  <td class="mono-cell">{{ adjustment.doc_no }}</td>
                  <td>
                    <span
                      class="status-pill"
                      :class="`status-pill--${directionTone(adjustment.direction)}`"
                    >
                      {{ adjustmentDirectionLabel(adjustment.direction) }}
                    </span>
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="adjustment.amount"
                      resource="finance.account"
                      field="amount"
                    />
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="adjustment.balance_before"
                      resource="finance.account"
                      field="balance"
                    />
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="adjustment.balance_after"
                      resource="finance.account"
                      field="balance"
                    />
                  </td>
                  <td class="reason-cell">{{ adjustment.reason || '—' }}</td>
                  <td>
                    <span
                      class="status-pill"
                      :class="`status-pill--${adjustmentStatusTone(adjustment.status)}`"
                    >
                      {{ adjustmentStatusLabel(adjustment.status) }}
                    </span>
                  </td>
                  <td class="mono-cell">{{ formatDateTime(adjustment.created_at) }}</td>
                  <td>
                    <button
                      v-if="canAdjust && adjustment.status === 'APPROVED'"
                      type="button"
                      class="ghost-button small-button"
                      @click="openReverse(adjustment)"
                    >
                      冲正
                    </button>
                    <span v-else class="muted-cell">—</span>
                  </td>
                </tr>
              </template>
              <tr v-if="!correctionsLoading && corrections.length === 0">
                <td colspan="9" class="table-empty">
                  <div class="empty-copy">
                    <span class="empty-copy__mark">∅</span>
                    <strong>没有余额修正记录</strong>
                    <p>手工修正余额后，修正单与冲正记录会保留在这里。</p>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <footer class="data-foot">
          <span>
            第 {{ correctionsPage }} / {{ correctionsTotalPages }} 页 · 共
            {{ correctionsTotal }} 条
          </span>
          <div class="pager">
            <button
              type="button"
              :disabled="correctionsPage <= 1 || correctionsLoading"
              @click="goToCorrectionsPage(correctionsPage - 1)"
            >
              上一页
            </button>
            <button
              type="button"
              :disabled="correctionsPage >= correctionsTotalPages || correctionsLoading"
              @click="goToCorrectionsPage(correctionsPage + 1)"
            >
              下一页
            </button>
          </div>
        </footer>
      </section>
    </template>

    <div v-if="reversing" class="modal-mask" @click.self="closeReverse">
      <div class="modal-card" role="dialog" aria-modal="true" aria-label="冲正余额修正">
        <h3>冲正修正单 · {{ reversing.doc_no }}</h3>
        <p class="reverse-meta">
          {{ adjustmentDirectionLabel(reversing.direction) }}
          {{ reversing.amount }} · 原因：{{ reversing.reason }}
        </p>
        <div v-if="reverseError" class="notice-banner notice-banner--error" role="alert">
          <span>{{ reverseError }}</span>
        </div>
        <label class="form-field form-field--full">
          <span>冲正原因 <em>*</em></span>
          <textarea
            v-model="reverseReason"
            maxlength="500"
            placeholder="例如：修正金额录错、重复修正"
          />
          <span class="form-hint">至少 2 个字符；冲正会追加一笔反向修正，原单标记为已冲正。</span>
        </label>
        <div class="modal-actions">
          <button
            type="button"
            class="ghost-button"
            :disabled="reverseSaving"
            @click="closeReverse"
          >
            取消
          </button>
          <button
            type="button"
            class="primary-button"
            :disabled="reverseSaving"
            @click="submitReverse"
          >
            {{ reverseSaving ? '冲正中…' : '确认冲正' }}
          </button>
        </div>
      </div>
    </div>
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

.drawer-tabs {
  margin-bottom: 14px;
}

.ledger-filters {
  padding: 12px;
}

.ledger-table {
  min-width: 980px;
}

.reason-cell {
  max-width: 220px;
  overflow: hidden;
  color: var(--ink-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.is-adjustment td {
  background: rgba(168, 106, 23, 0.045);
}

.reverse-meta {
  margin: -6px 0 14px;
  color: var(--ink-muted);
  font-size: 0.74rem;
}

.modal-mask {
  position: fixed;
  inset: 0;
  z-index: 1200;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(15, 23, 42, 0.38);
}

.modal-card {
  width: min(520px, 96vw);
  max-height: 90vh;
  padding: 24px;
  overflow-y: auto;
  border-radius: 10px;
  background: var(--surface-raised);
  box-shadow: var(--shadow-md);
}

.modal-card h3 {
  margin: 0 0 18px;
  color: var(--ink-strong);
  font-size: 1rem;
}

.modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 20px;
}
</style>
