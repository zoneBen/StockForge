<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import PaymentDrawer from './PaymentDrawer.vue';
import PrintPreviewDrawer from '@/features/printing/PrintPreviewDrawer.vue';
import { errorMessage, listPartners } from '@/api/client';
import {
  getPayment,
  listFinanceAccounts,
  listPayments,
  transitionPayment,
} from '@/api/finance';
import { describeError } from '@/utils/errors';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate } from '@/utils/date';
import {
  PAYMENT_STATUS_OPTIONS,
  PAYMENT_TYPE_OPTIONS,
  paymentStatusLabel,
  paymentStatusTone,
  paymentTypeLabel,
  paymentTypeTone,
  permissionForPaymentType,
  type PaymentAction,
} from './financeModel';
import type {
  FinanceAccount,
  FinancePaymentType,
  PaymentDetail,
  PaymentSummary,
  Partner,
} from '@/api/types';

const PAGE_SIZE = 20;

const capabilities = useCapabilitiesStore();

const canView = computed(() => capabilities.can('finance.payment.view'));
const amountMasked = computed(
  () => capabilities.fieldPolicy('finance.payment', 'amount') !== 'VISIBLE',
);

const activeType = ref<FinancePaymentType>('RECEIPT');
const status = ref('');
const partnerId = ref('');
const fromDate = ref('');
const toDate = ref('');
const searchText = ref('');
const page = ref(1);

const items = ref<PaymentSummary[]>([]);
const total = ref(0);
const loading = ref(false);
const listError = ref<string | null>(null);
const actionError = ref<string | null>(null);
const actionBusy = ref<string | null>(null);

const accounts = ref<FinanceAccount[]>([]);
const partners = ref<Partner[]>([]);
const optionsError = ref<string | null>(null);

const drawerOpen = ref(false);
const drawerPayment = ref<PaymentDetail | null>(null);
const drawerReadonly = ref(false);
const detailLoading = ref(false);

const printOpen = ref(false);
const printPayment = ref<PaymentSummary | null>(null);

function openPrint(payment: PaymentSummary): void {
  printPayment.value = payment;
  printOpen.value = true;
}

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

onMounted(async () => {
  await Promise.all([loadOptions(), loadPartners()]);
  if (canView.value) {
    await loadPayments();
  }
});

watch(
  () => capabilities.loaded,
  (loaded) => {
    if (loaded && canView.value && items.value.length === 0 && !loading.value) {
      void loadPayments();
    }
  },
);

async function loadOptions(): Promise<void> {
  if (!capabilities.can('finance.account.view')) {
    return;
  }
  try {
    const result = await listFinanceAccounts({ page: 1, pageSize: 200 });
    accounts.value = result.items;
  } catch (error: unknown) {
    optionsError.value = `资金账户：${errorMessage(error)}`;
  }
}

async function loadPartners(): Promise<void> {
  try {
    const result = await listPartners({ page: 1, pageSize: 200 });
    partners.value = result.items;
  } catch (error: unknown) {
    optionsError.value = `${optionsError.value ? `${optionsError.value}；` : ''}往来单位：${errorMessage(error)}`;
  }
}

async function loadPayments(): Promise<void> {
  if (!canView.value) {
    return;
  }
  loading.value = true;
  listError.value = null;
  try {
    const result = await listPayments({
      paymentType: activeType.value,
      status: status.value || undefined,
      partnerId: partnerId.value || undefined,
      from: fromDate.value || undefined,
      to: toDate.value || undefined,
      q: searchText.value.trim() || undefined,
      page: page.value,
      pageSize: PAGE_SIZE,
    });
    items.value = result.items;
    total.value = result.total;
  } catch (error: unknown) {
    listError.value = errorMessage(error);
    items.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

async function switchTab(type: FinancePaymentType): Promise<void> {
  if (activeType.value === type) {
    return;
  }
  activeType.value = type;
  page.value = 1;
  partnerId.value = '';
  await loadPayments();
}

async function applyFilters(): Promise<void> {
  page.value = 1;
  await loadPayments();
}

async function resetFilters(): Promise<void> {
  status.value = '';
  partnerId.value = '';
  fromDate.value = '';
  toDate.value = '';
  searchText.value = '';
  page.value = 1;
  await loadPayments();
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await loadPayments();
}

function canDo(type: FinancePaymentType, action: PaymentAction): boolean {
  return capabilities.can(permissionForPaymentType(type, action));
}

const canCreate = computed(() => canDo(activeType.value, 'create'));

async function openCreate(): Promise<void> {
  drawerPayment.value = null;
  drawerReadonly.value = false;
  drawerOpen.value = true;
}

async function openDetail(payment: PaymentSummary, readonly: boolean): Promise<void> {
  if (detailLoading.value) {
    return;
  }
  actionError.value = null;
  detailLoading.value = true;
  try {
    const detail = await getPayment(payment.id);
    drawerPayment.value = detail;
    drawerReadonly.value = readonly || detail.status !== 'DRAFT';
    drawerOpen.value = true;
  } catch (error: unknown) {
    const described = describeError(error);
    actionError.value = `单据详情加载失败：${described.message}`;
  } finally {
    detailLoading.value = false;
  }
}

async function runAction(
  payment: PaymentSummary,
  action: 'approve' | 'unapprove' | 'void',
): Promise<void> {
  if (actionBusy.value) {
    return;
  }
  actionBusy.value = payment.id;
  actionError.value = null;
  try {
    await transitionPayment(payment.id, action);
    await loadPayments();
  } catch (error: unknown) {
    const described = describeError(error);
    actionError.value =
      described.status === 409
        ? `${described.message}。单据状态已变化，已刷新列表。`
        : described.message;
    if (described.status === 409) {
      await loadPayments();
    }
  } finally {
    actionBusy.value = null;
  }
}

async function onSaved(_payment: PaymentDetail): Promise<void> {
  await loadPayments();
}

function accountLabel(payment: PaymentSummary): string {
  if (payment.payment_type === 'TRANSFER_FUND') {
    const from = payment.account?.name ?? '—';
    const to = payment.target_account?.name ?? '—';
    return `${from} → ${to}`;
  }
  return payment.account?.name ?? '—';
}

function canEditRow(payment: PaymentSummary): boolean {
  return payment.status === 'DRAFT' && canDo(payment.payment_type, 'edit');
}

function canApproveRow(payment: PaymentSummary): boolean {
  return (
    (payment.status === 'DRAFT' || payment.status === 'APPROVED') &&
    canDo(payment.payment_type, 'approve')
  );
}

function canVoidRow(payment: PaymentSummary): boolean {
  return payment.status !== 'VOID' && canDo(payment.payment_type, 'void');
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="FINANCE / PAYMENTS"
      title="收付款"
      description="收款、付款与资金转账共用一套单据流。草稿可编辑，审核后移动账户余额并核销应收应付；金额按字段策略显示。"
    >
      <template #actions>
        <template v-if="canView">
          <span v-if="amountMasked" class="status-pill status-pill--warn">金额已屏蔽</span>
          <button
            v-if="canCreate"
            type="button"
            class="primary-button"
            @click="openCreate"
          >
            + 新建{{ paymentTypeLabel(activeType) }}
          </button>
          <span v-else class="create-hint">当前账号无新建{{ paymentTypeLabel(activeType) }}权限</span>
        </template>
      </template>
    </PageHeader>

    <div v-if="!canView" class="state-block state-block--error">
      <strong>没有收付款查看权限</strong>
      <p>当前账号缺少 finance.payment.view，无法查看收款、付款与转账单据。</p>
    </div>

    <template v-else>
      <nav class="workspace-tabs" aria-label="收付款类型">
        <button
          v-for="option in PAYMENT_TYPE_OPTIONS"
          :key="option.value"
          type="button"
          class="workspace-tab"
          :class="{ 'is-active': option.value === activeType }"
          @click="switchTab(option.value)"
        >
          {{ option.label }}
        </button>
      </nav>

      <div v-if="optionsError" class="inline-warning">
        <span>{{ optionsError }}</span>
        <button type="button" @click="loadOptions(); loadPartners()">重试</button>
      </div>

      <form class="filter-bar" @submit.prevent="applyFilters">
        <label class="filter-field">
          <span>状态</span>
          <select v-model="status">
            <option value="">全部状态</option>
            <option
              v-for="option in PAYMENT_STATUS_OPTIONS"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </option>
          </select>
        </label>
        <label class="filter-field filter-field--wide">
          <span>{{ activeType === 'RECEIPT' ? '客户' : activeType === 'PAYMENT' ? '供应商' : '往来单位' }}</span>
          <select v-model="partnerId" :disabled="activeType === 'TRANSFER_FUND'">
            <option value="">全部往来单位</option>
            <option v-for="partner in partners" :key="partner.id" :value="partner.id">
              {{ partner.code }} · {{ partner.name }}
            </option>
          </select>
        </label>
        <label class="filter-field">
          <span>起始日期</span>
          <input v-model="fromDate" type="date" />
        </label>
        <label class="filter-field">
          <span>结束日期</span>
          <input v-model="toDate" type="date" />
        </label>
        <label class="filter-field filter-field--wide">
          <span>搜索</span>
          <input
            v-model="searchText"
            type="search"
            placeholder="单据号 / 备注"
            autocomplete="off"
          />
        </label>
        <div class="filter-actions">
          <button type="submit" class="primary-button">查询</button>
          <button type="button" class="ghost-button" @click="resetFilters">清除</button>
        </div>
      </form>

      <div v-if="actionError" class="notice-banner notice-banner--error">
        <span>{{ actionError }}</span>
        <button type="button" @click="actionError = null">关闭</button>
      </div>

      <div v-if="listError" class="notice-banner notice-banner--error">
        <div>
          <strong>收付款列表加载失败</strong>
          <span>{{ listError }}</span>
        </div>
        <button type="button" @click="loadPayments">重新加载</button>
      </div>

      <section v-else class="data-panel">
        <div class="data-head">
          <div>
            <p class="eyebrow">{{ activeType }}</p>
            <h2>{{ paymentTypeLabel(activeType) }}单</h2>
          </div>
          <span class="data-count">{{ total }} records</span>
        </div>

        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>单据号</th>
                <th>类型</th>
                <th>往来单位</th>
                <th>账户</th>
                <th class="align-right">金额</th>
                <th>业务日期</th>
                <th>状态</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="8" class="table-empty">
                  <span class="table-loading"><span class="spinner" />正在读取单据…</span>
                </td>
              </tr>
              <template v-else>
                <tr v-for="payment in items" :key="payment.id">
                  <td>
                    <button
                      type="button"
                      class="doc-link"
                      :disabled="detailLoading"
                      @click="openDetail(payment, true)"
                    >
                      {{ payment.doc_no }}
                    </button>
                  </td>
                  <td>
                    <span class="status-pill" :class="`status-pill--${paymentTypeTone(payment.payment_type)}`">
                      {{ paymentTypeLabel(payment.payment_type) }}
                    </span>
                  </td>
                  <td>{{ payment.partner?.name || '—' }}</td>
                  <td class="muted-cell">{{ accountLabel(payment) }}</td>
                  <td class="align-right">
                    <MoneyText
                      :value="payment.amount"
                      resource="finance.payment"
                      field="amount"
                    />
                  </td>
                  <td class="mono-cell">{{ formatDate(payment.doc_date) }}</td>
                  <td>
                    <span class="status-pill" :class="`status-pill--${paymentStatusTone(payment.status)}`">
                      {{ paymentStatusLabel(payment.status) }}
                    </span>
                  </td>
                  <td>
                    <div class="row-actions">
                      <button
                        v-if="canEditRow(payment)"
                        type="button"
                        class="row-link row-link--accent"
                        :disabled="detailLoading"
                        @click="openDetail(payment, false)"
                      >
                        编辑
                      </button>
                      <button
                        v-if="canApproveRow(payment) && payment.status === 'DRAFT'"
                        type="button"
                        class="row-link"
                        :disabled="actionBusy === payment.id"
                        @click="runAction(payment, 'approve')"
                      >
                        审核
                      </button>
                      <button
                        v-if="canApproveRow(payment) && payment.status === 'APPROVED'"
                        type="button"
                        class="row-link"
                        :disabled="actionBusy === payment.id"
                        @click="runAction(payment, 'unapprove')"
                      >
                        反审核
                      </button>
                      <button
                        v-if="payment.status === 'APPROVED' && payment.payment_type !== 'TRANSFER_FUND'"
                        type="button"
                        class="row-link"
                        @click="openPrint(payment)"
                      >
                        打印
                      </button>
                      <button
                        v-if="canVoidRow(payment)"
                        type="button"
                        class="row-link row-link--danger"
                        :disabled="actionBusy === payment.id"
                        @click="runAction(payment, 'void')"
                      >
                        作废
                      </button>
                    </div>
                  </td>
                </tr>
              </template>
              <tr v-if="!loading && items.length === 0">
                <td colspan="8" class="table-empty">
                  <div class="empty-copy">
                    <span class="empty-copy__mark">∅</span>
                    <strong>没有{{ paymentTypeLabel(activeType) }}单据</strong>
                    <p>
                      {{
                        canCreate
                          ? `点击右上角“新建${paymentTypeLabel(activeType)}”开始第一张单据。`
                          : `当前账号没有新建${paymentTypeLabel(activeType)}的权限。`
                      }}
                    </p>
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
    </template>

    <PaymentDrawer
      :open="drawerOpen"
      :payment-type="activeType"
      :payment="drawerPayment"
      :readonly="drawerReadonly"
      :accounts="accounts"
      :partners="partners"
      @close="drawerOpen = false"
      @saved="onSaved"
      @conflict="loadPayments"
    />

    <PrintPreviewDrawer
      v-if="printPayment"
      :open="printOpen"
      :doc-type="printPayment.payment_type"
      :doc-id="printPayment.id"
      :doc-no="printPayment.doc_no"
      @close="printOpen = false"
    />
  </section>
</template>

<style scoped>
.create-hint {
  color: var(--ink-faint);
  font-size: 0.72rem;
}

.doc-link {
  border: 0;
  background: transparent;
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.73rem;
  font-weight: 620;
  cursor: pointer;
}

.doc-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.row-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.row-link {
  border: 0;
  background: transparent;
  color: var(--ink-muted);
  font-size: 0.71rem;
  font-weight: 620;
  cursor: pointer;
}

.row-link:hover {
  color: var(--ink-strong);
}

.row-link--accent {
  color: var(--forge-orange);
}

.row-link--danger {
  color: var(--danger);
}
</style>
