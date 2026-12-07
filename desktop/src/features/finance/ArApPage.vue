<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { RouterLink } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import { errorMessage, listPartners } from '@/api/client';
import { getArApAging, listArAp } from '@/api/finance';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate, todayIso } from '@/utils/date';
import { AGING_BUCKETS, AR_AP_TABS } from './financeModel';
import {
  documentStatusLabel,
  documentStatusTone,
  documentTypeLabel,
} from '@/features/documents/documentModel';
import type {
  AgingResult,
  ArApBill,
  ArApTotals,
  Partner,
} from '@/api/types';

type ArApFamily = 'AR' | 'AP';

const PAGE_SIZE = 20;

const capabilities = useCapabilitiesStore();
const canView = computed(() => capabilities.can('finance.ar_ap.view'));
const amountMasked = computed(
  () =>
    capabilities.fieldPolicy('finance.ar_ap', 'open_debt') !== 'VISIBLE' ||
    capabilities.fieldPolicy('finance.ar_ap', 'total_amount') !== 'VISIBLE',
);

const route = useRoute();
const family = ref<ArApFamily>(route.query.type === 'AP' ? 'AP' : 'AR');
const partnerId = ref('');
const fromDate = ref('');
const toDate = ref('');
const asOf = ref(todayIso());
const page = ref(1);

const bills = ref<ArApBill[]>([]);
const totals = ref<ArApTotals>({
  total_amount: '0',
  paid_amount: '0',
  open_debt: '0',
});
const total = ref(0);
const loading = ref(false);
const billsError = ref<string | null>(null);

const partnerOptions = ref<Partner[]>([]);
const optionsError = ref<string | null>(null);

const aging = ref<AgingResult | null>(null);
const agingLoading = ref(false);
const agingError = ref<string | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
const agingPartners = computed(() => aging.value?.partners ?? []);
const agingTotals = computed(() => aging.value?.totals ?? null);
const openDebtNegative = computed(() => Number(totals.value.open_debt) < 0);

onMounted(async () => {
  await loadPartners();
  if (canView.value) {
    await Promise.all([loadBills(), loadAging()]);
  }
});

watch(
  () => capabilities.loaded,
  (loaded) => {
    if (loaded && canView.value && bills.value.length === 0 && !loading.value) {
      void loadBills();
      void loadAging();
    }
  },
);

async function loadPartners(): Promise<void> {
  try {
    const result = await listPartners({ page: 1, pageSize: 200 });
    partnerOptions.value = result.items;
  } catch (error: unknown) {
    optionsError.value = errorMessage(error);
  }
}

async function loadBills(): Promise<void> {
  if (!canView.value) {
    return;
  }
  loading.value = true;
  billsError.value = null;
  try {
    const result = await listArAp({
      type: family.value,
      partnerId: partnerId.value || undefined,
      from: fromDate.value || undefined,
      to: toDate.value || undefined,
      page: page.value,
      pageSize: PAGE_SIZE,
    });
    bills.value = result.rows;
    totals.value = result.totals;
    total.value = result.total;
  } catch (error: unknown) {
    billsError.value = errorMessage(error);
    bills.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

async function loadAging(): Promise<void> {
  if (!canView.value) {
    return;
  }
  agingLoading.value = true;
  agingError.value = null;
  try {
    aging.value = await getArApAging({
      type: family.value,
      partnerId: partnerId.value || undefined,
      asOf: asOf.value || undefined,
    });
  } catch (error: unknown) {
    agingError.value = errorMessage(error);
    aging.value = null;
  } finally {
    agingLoading.value = false;
  }
}

async function switchTab(next: ArApFamily): Promise<void> {
  if (family.value === next) {
    return;
  }
  family.value = next;
  page.value = 1;
  partnerId.value = '';
  await Promise.all([loadBills(), loadAging()]);
}

async function applyFilters(): Promise<void> {
  page.value = 1;
  await Promise.all([loadBills(), loadAging()]);
}

async function resetFilters(): Promise<void> {
  partnerId.value = '';
  fromDate.value = '';
  toDate.value = '';
  asOf.value = todayIso();
  page.value = 1;
  await Promise.all([loadBills(), loadAging()]);
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await loadBills();
}

async function applyAgingDate(): Promise<void> {
  await loadAging();
}

function documentRoute(bill: ArApBill): {
  name: string;
  params: Record<string, string>;
} {
  // Synthetic bills (courier fees) have no editor of their own; open the
  // source delivery instead.
  if (bill.source_doc?.id && bill.source_doc.doc_type) {
    return {
      name: 'document-edit',
      params: {
        docType: bill.source_doc.doc_type,
        documentId: bill.source_doc.id,
      },
    };
  }
  return {
    name: 'document-edit',
    params: { docType: bill.doc_type, documentId: bill.id },
  };
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="FINANCE / AR & AP"
      title="应收应付"
      description="按业务单据汇总客户应收与供应商应付，含已收付、未结、到期日与账龄分桶。金额按字段策略显示。"
    >
      <template #actions>
        <template v-if="canView">
          <span v-if="amountMasked" class="status-pill status-pill--warn">金额已屏蔽</span>
          <span v-else class="status-pill status-pill--info">{{ family }} 视图</span>
        </template>
      </template>
    </PageHeader>

    <div v-if="!canView" class="state-block state-block--error">
      <strong>没有应收应付查看权限</strong>
      <p>当前账号缺少 finance.ar_ap.view，无法查看应收应付与账龄。</p>
    </div>

    <template v-else>
      <nav class="workspace-tabs" aria-label="应收应付">
        <button
          v-for="tab in AR_AP_TABS"
          :key="tab.value"
          type="button"
          class="workspace-tab"
          :class="{ 'is-active': tab.value === family }"
          @click="switchTab(tab.value)"
        >
          {{ tab.label }}
        </button>
      </nav>

      <div v-if="optionsError" class="inline-warning">
        <span>往来单位选项未加载：{{ optionsError }}</span>
        <button type="button" @click="loadPartners">重试</button>
      </div>

      <form class="filter-bar" @submit.prevent="applyFilters">
        <label class="filter-field filter-field--wide">
          <span>{{ family === 'AR' ? '客户' : '供应商' }}</span>
          <select v-model="partnerId">
            <option value="">全部往来单位</option>
            <option v-for="partner in partnerOptions" :key="partner.id" :value="partner.id">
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
        <div class="filter-actions">
          <button type="submit" class="primary-button">查询</button>
          <button type="button" class="ghost-button" @click="resetFilters">清除</button>
        </div>
      </form>

      <div class="summary-cards">
        <article class="summary-card">
          <span class="summary-card__label">单据金额合计</span>
          <MoneyText
            :value="totals.total_amount"
            resource="finance.ar_ap"
            field="total_amount"
            strong
          />
        </article>
        <article class="summary-card">
          <span class="summary-card__label">已收 / 已付合计</span>
          <MoneyText
            :value="totals.paid_amount"
            resource="finance.ar_ap"
            field="paid_amount"
            strong
          />
        </article>
        <article class="summary-card summary-card--accent">
          <span class="summary-card__label">未结{{ family === 'AR' ? '应收' : '应付' }}</span>
          <MoneyText
            :value="totals.open_debt"
            resource="finance.ar_ap"
            field="open_debt"
            strong
          />
        </article>
      </div>

      <p v-if="openDebtNegative" class="arap-negative-hint">
        {{ family === 'AR'
          ? '负数表示客户预收/应退（退货或多收形成），不是客户欠款。'
          : '负数表示供应商预收/应退（退货或多付形成），不是应付欠款。' }}
      </p>

      <div v-if="billsError" class="notice-banner notice-banner--error">
        <div>
          <strong>应收应付加载失败</strong>
          <span>{{ billsError }}</span>
        </div>
        <button type="button" @click="loadBills">重新加载</button>
      </div>

      <section v-else class="data-panel">
        <div class="data-head">
          <div>
            <p class="eyebrow">{{ family }} BILLS</p>
            <h2>{{ family === 'AR' ? '应收单据' : '应付单据' }}</h2>
          </div>
          <span class="data-count">{{ total }} bills</span>
        </div>

        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>单据号</th>
                <th>业务日期</th>
                <th>{{ family === 'AR' ? '客户' : '供应商' }}</th>
                <th class="align-right">单据金额</th>
                <th class="align-right">已收 / 已付</th>
                <th class="align-right">未结</th>
                <th>流水号</th>
                <th>凭据</th>
                <th>到期日</th>
                <th>状态</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="10" class="table-empty">
                  <span class="table-loading"><span class="spinner" />正在读取应收应付…</span>
                </td>
              </tr>
              <template v-else>
                <tr v-for="bill in bills" :key="bill.id">
                  <td>
                    <RouterLink :to="documentRoute(bill)" class="doc-link">
                      {{ bill.doc_no }}
                    </RouterLink>
                    <span class="sub-line">
                      {{ documentTypeLabel(bill.doc_type) }}
                      <template v-if="bill.source_doc">
                        · 来源 {{ bill.source_doc.doc_no }}
                      </template>
                    </span>
                  </td>
                  <td class="mono-cell">{{ formatDate(bill.doc_date) }}</td>
                  <td>{{ bill.partner?.name || '—' }}</td>
                  <td class="align-right">
                    <MoneyText
                      :value="bill.total_amount"
                      resource="finance.ar_ap"
                      field="total_amount"
                    />
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="bill.paid_amount"
                      resource="finance.ar_ap"
                      field="paid_amount"
                    />
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="bill.open_debt"
                      resource="finance.ar_ap"
                      field="open_debt"
                      strong
                    />
                  </td>
                  <td class="mono-cell">{{ bill.serial_no || '—' }}</td>
                  <td class="mono-cell">
                    {{ bill.voucher_count ? `${bill.voucher_count} 个` : '—' }}
                  </td>
                  <td class="mono-cell">{{ formatDate(bill.due_date) }}</td>
                  <td>
                    <span class="status-pill" :class="documentStatusTone(bill.status)">
                      {{ documentStatusLabel(bill.status) }}
                    </span>
                  </td>
                </tr>
              </template>
              <tr v-if="!loading && bills.length === 0">
                <td colspan="10" class="table-empty">
                  <div class="empty-copy">
                    <span class="empty-copy__mark">∅</span>
                    <strong>没有{{ family === 'AR' ? '应收' : '应付' }}单据</strong>
                    <p>审核销售出库 / 采购入库后，应收应付会在这里出现。</p>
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

      <section class="aging-panel">
        <div class="aging-head">
          <div>
            <p class="eyebrow">AGING ANALYSIS</p>
            <h2>账龄分析</h2>
          </div>
          <form class="aging-asof" @submit.prevent="applyAgingDate">
            <label class="filter-field">
              <span>截止日期</span>
              <input v-model="asOf" type="date" />
            </label>
            <button type="submit" class="ghost-button small-button" :disabled="agingLoading">
              刷新
            </button>
          </form>
        </div>

        <div v-if="agingError" class="notice-banner notice-banner--error">
          <span>账龄加载失败：{{ agingError }}</span>
          <button type="button" @click="loadAging">重试</button>
        </div>

        <div v-else class="table-scroll">
          <table class="data-table aging-table">
            <thead>
              <tr>
                <th>{{ family === 'AR' ? '客户' : '供应商' }}</th>
                <th v-for="bucket in AGING_BUCKETS" :key="bucket.key" class="align-right">
                  {{ bucket.label }}
                </th>
                <th class="align-right">合计</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="agingLoading">
                <td colspan="6" class="table-empty">
                  <span class="table-loading"><span class="spinner" />正在计算账龄…</span>
                </td>
              </tr>
              <template v-else>
                <tr v-for="row in agingPartners" :key="row.partner?.id ?? 'unknown'">
                  <td><strong>{{ row.partner?.name || '—' }}</strong></td>
                  <td v-for="bucket in AGING_BUCKETS" :key="bucket.key" class="align-right">
                    <MoneyText
                      :value="row.buckets[bucket.key]"
                      resource="finance.ar_ap"
                      :field="bucket.key"
                    />
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="row.buckets.total"
                      resource="finance.ar_ap"
                      field="total"
                      strong
                    />
                  </td>
                </tr>
                <tr v-if="agingTotals" class="aging-total-row">
                  <td><strong>总体合计</strong></td>
                  <td v-for="bucket in AGING_BUCKETS" :key="bucket.key" class="align-right">
                    <MoneyText
                      :value="agingTotals[bucket.key]"
                      resource="finance.ar_ap"
                      :field="bucket.key"
                      strong
                    />
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="agingTotals.total"
                      resource="finance.ar_ap"
                      field="total"
                      strong
                    />
                  </td>
                </tr>
              </template>
              <tr v-if="!agingLoading && agingPartners.length === 0">
                <td colspan="6" class="table-empty">
                  <div class="empty-copy">
                    <span class="empty-copy__mark">∅</span>
                    <strong>没有未结账龄</strong>
                    <p>账龄只统计正的未结金额；退货 / 贷方单不计入分桶。</p>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
  </section>
</template>

<style scoped>
.summary-cards {
  display: grid;
  gap: 12px;
  margin-bottom: 16px;
  grid-template-columns: repeat(3, minmax(0, 1fr));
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
  text-transform: uppercase;
}

.summary-card--accent {
  border-color: rgba(43, 90, 156, 0.28);
  background: linear-gradient(140deg, rgba(43, 90, 156, 0.08), var(--surface) 60%);
}

.doc-link {
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.73rem;
  font-weight: 620;
}

.doc-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.sub-line {
  display: block;
  margin-top: 2px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
}

.aging-panel {
  margin-top: 20px;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface);
  box-shadow: var(--shadow-sm);
}

.aging-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 22px 14px;
}

.aging-head h2 {
  margin: 5px 0 0;
  color: var(--ink-strong);
  font-size: 1.02rem;
  font-weight: 680;
}

.aging-asof {
  display: flex;
  align-items: flex-end;
  gap: 10px;
}

.aging-table {
  min-width: 760px;
}

.aging-total-row td {
  border-top: 1px solid var(--line-strong);
  background: var(--surface-muted);
}

.arap-negative-hint {
  margin: -4px 0 16px;
  padding: 10px 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
  color: var(--ink-muted);
  font-size: 0.74rem;
  line-height: 1.6;
}

@media (max-width: 720px) {
  .summary-cards {
    grid-template-columns: 1fr;
  }

  .aging-head {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
