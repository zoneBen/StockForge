<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import PrintPreviewDrawer from '@/features/printing/PrintPreviewDrawer.vue';
import { errorMessage, listPartners } from '@/api/client';
import {
  approvePartnerStatement,
  ensurePartnerStatements,
  getPartnerStatement,
  listPartnerStatements,
} from '@/api/financeLedger';
import { documentTypeLabel } from '@/features/documents/documentModel';
import { paymentTypeLabel } from './financeModel';
import {
  statementStatusLabel,
  statementStatusTone,
} from './financeLedgerModel';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDateTime } from '@/utils/date';
import type {
  PartnerStatementDetail,
  PartnerStatementSummary,
} from '@/api/financeLedger';
import type { Partner } from '@/api/types';

const PAGE_SIZE = 20;
const STATUS_OPTIONS = [
  { value: 'PENDING', label: '待审核' },
  { value: 'APPROVED', label: '已审核' },
];
const PAYMENT_TYPE_CODES = new Set(['RECEIPT', 'PAYMENT', 'TRANSFER_FUND']);

const capabilities = useCapabilitiesStore();
const canView = computed(() => capabilities.can('finance.ar_ap.view'));
const canApprove = computed(() =>
  capabilities.can('finance.partner_statement.approve'),
);
const canPrint = computed(() => capabilities.can('printing.print.execute'));

const partners = ref<Partner[]>([]);
const partnerError = ref<string | null>(null);
const partnerId = ref('');
const period = ref('');
const status = ref('');
const page = ref(1);
const items = ref<PartnerStatementSummary[]>([]);
const total = ref(0);
const loading = ref(false);
const loadError = ref<string | null>(null);

const ensuring = ref(false);
const ensureNotice = ref<string | null>(null);
const ensureError = ref<string | null>(null);

const detailOpen = ref(false);
const detail = ref<PartnerStatementDetail | null>(null);
const detailLoading = ref(false);
const detailError = ref<string | null>(null);
const approving = ref(false);

const printOpen = ref(false);
const printDocId = ref('');
const printDocNo = ref('');

let bootstrapped = false;

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

onMounted(() => {
  if (canView.value) {
    void bootstrap();
  }
});

watch(
  () => capabilities.loaded,
  (loaded) => {
    if (loaded && canView.value) {
      void bootstrap();
    }
  },
);

async function bootstrap(): Promise<void> {
  if (bootstrapped || !canView.value) {
    return;
  }
  bootstrapped = true;
  await Promise.all([loadPartners(), runEnsure()]);
  await loadStatements();
}

async function loadPartners(): Promise<void> {
  partnerError.value = null;
  try {
    const result = await listPartners({ pageSize: 200, enabled: true });
    partners.value = result.items;
  } catch (error: unknown) {
    partnerError.value = errorMessage(error);
  }
}

async function runEnsure(): Promise<boolean> {
  if (!canView.value) {
    return false;
  }
  ensuring.value = true;
  ensureError.value = null;
  ensureNotice.value = null;
  try {
    const result = await ensurePartnerStatements();
    ensureNotice.value =
      result.generated_count > 0
        ? `已生成 ${result.generated_count} 份对账单，覆盖 ${result.partner_count} 个往来单位，生成至 ${result.through_period}。`
        : `本月之前的对账单已是最新，截至 ${result.through_period}。`;
    return true;
  } catch (error: unknown) {
    ensureError.value = errorMessage(error);
    return false;
  } finally {
    ensuring.value = false;
  }
}

async function manualEnsure(): Promise<void> {
  const ok = await runEnsure();
  if (ok) {
    page.value = 1;
    await loadStatements();
  }
}

async function loadStatements(): Promise<void> {
  if (!canView.value) {
    return;
  }
  loading.value = true;
  loadError.value = null;
  try {
    const result = await listPartnerStatements({
      partnerId: partnerId.value || undefined,
      period: period.value || undefined,
      status: status.value || undefined,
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
  await loadStatements();
}

async function resetFilters(): Promise<void> {
  partnerId.value = '';
  period.value = '';
  status.value = '';
  page.value = 1;
  await loadStatements();
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await loadStatements();
}

async function openDetail(item: PartnerStatementSummary): Promise<void> {
  detailOpen.value = true;
  detail.value = null;
  detailError.value = null;
  detailLoading.value = true;
  try {
    detail.value = await getPartnerStatement(item.id);
  } catch (error: unknown) {
    detailError.value = errorMessage(error);
  } finally {
    detailLoading.value = false;
  }
}

function closeDetail(): void {
  detailOpen.value = false;
  detail.value = null;
  detailError.value = null;
}

async function approve(): Promise<void> {
  if (!detail.value || !canApprove.value || approving.value) {
    return;
  }
  approving.value = true;
  detailError.value = null;
  try {
    detail.value = await approvePartnerStatement(detail.value.id);
    await loadStatements();
  } catch (error: unknown) {
    detailError.value = errorMessage(error);
  } finally {
    approving.value = false;
  }
}

function lineTypeLabel(type: string): string {
  return PAYMENT_TYPE_CODES.has(type)
    ? paymentTypeLabel(type)
    : documentTypeLabel(type);
}

function statementDocNo(statement: PartnerStatementSummary): string {
  const code = statement.partner?.code?.trim() ?? '';
  return code ? `${code}-${statement.period}` : statement.period;
}

function openPrint(statement: PartnerStatementSummary): void {
  printDocId.value = statement.id;
  printDocNo.value = statementDocNo(statement);
  printOpen.value = true;
}

</script>

<template>
  <section class="workspace-page">
    <PageHeader
      title="月度对账单"
      description="按客户 / 供应商锁定每月余额快照。对账单生成后不再改写，审核只改变状态；期末余额与明细行是生成时的不可变快照。"
    >
      <template #actions>
        <button
          v-if="canView"
          type="button"
          class="primary-button"
          :disabled="ensuring"
          @click="manualEnsure"
        >
          {{ ensuring ? '正在生成…' : '生成本月之前对账单' }}
        </button>
      </template>
    </PageHeader>

    <div v-if="!canView" class="state-block state-block--error">
      <strong>没有对账单查看权限</strong>
      <p>当前账号缺少 finance.ar_ap.view，无法查看往来对账单。</p>
    </div>

    <template v-else>
      <div v-if="ensureNotice" class="notice-banner notice-banner--success">
        <div>
          <strong>对账单已同步</strong>
          <span>{{ ensureNotice }}</span>
        </div>
      </div>
      <div v-if="ensureError" class="notice-banner notice-banner--error">
        <div>
          <strong>对账单生成失败</strong>
          <span>{{ ensureError }}</span>
        </div>
        <button type="button" @click="manualEnsure">重试</button>
      </div>

      <form class="filter-bar" @submit.prevent="applyFilters">
        <label class="filter-field filter-field--wide">
          <span>往来单位</span>
          <select v-model="partnerId">
            <option value="">全部往来单位</option>
            <option v-for="partner in partners" :key="partner.id" :value="partner.id">
              {{ partner.code }} · {{ partner.name }}
            </option>
          </select>
          <span v-if="partnerError" class="form-error">往来单位加载失败：{{ partnerError }}</span>
        </label>
        <label class="filter-field">
          <span>期间</span>
          <input v-model="period" type="month" />
        </label>
        <label class="filter-field">
          <span>状态</span>
          <select v-model="status">
            <option value="">全部状态</option>
            <option v-for="option in STATUS_OPTIONS" :key="option.value" :value="option.value">
              {{ option.label }}
            </option>
          </select>
        </label>
        <div class="filter-actions">
          <button type="submit" class="primary-button">查询</button>
          <button type="button" class="ghost-button" @click="resetFilters">清除</button>
        </div>
      </form>

      <div v-if="loadError" class="notice-banner notice-banner--error">
        <div>
          <strong>对账单加载失败</strong>
          <span>{{ loadError }}</span>
        </div>
        <button type="button" @click="loadStatements">重新加载</button>
      </div>

      <section v-else class="data-panel">
        <div class="data-head">
          <div>
            <h2>对账单列表</h2>
          </div>
          <span class="data-count">共 {{ total }} 份</span>
        </div>

        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>往来单位</th>
                <th>期间</th>
                <th class="align-right">期初</th>
                <th class="align-right">增加</th>
                <th class="align-right">减少</th>
                <th class="align-right">期末</th>
                <th class="align-right">行数</th>
                <th>状态</th>
                <th>生成时间</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="10" class="table-empty">
                  <span class="table-loading"><span class="spinner" />正在读取对账单…</span>
                </td>
              </tr>
              <template v-else>
                <tr v-for="item in items" :key="item.id">
                  <td>
                    <strong>{{ item.partner.name }}</strong>
                    <span class="sub-line">{{ item.partner.code }}</span>
                  </td>
                  <td class="mono-cell">{{ item.period }}</td>
                  <td class="align-right"><MoneyText :value="item.opening_balance" /></td>
                  <td class="align-right"><MoneyText :value="item.increase_total" /></td>
                  <td class="align-right"><MoneyText :value="item.decrease_total" /></td>
                  <td class="align-right">
                    <MoneyText :value="item.closing_balance" strong />
                  </td>
                  <td class="align-right mono-cell">{{ item.line_count }}</td>
                  <td>
                    <span
                      class="status-pill"
                      :class="`status-pill--${statementStatusTone(item.status)}`"
                    >
                      {{ statementStatusLabel(item.status) }}
                    </span>
                  </td>
                  <td class="mono-cell">{{ formatDateTime(item.generated_at) }}</td>
                  <td>
                    <div class="row-actions">
                      <button
                        type="button"
                        class="ghost-button small-button"
                        @click="openDetail(item)"
                      >
                        查看
                      </button>
                      <button
                        v-if="canPrint"
                        type="button"
                        class="ghost-button small-button"
                        @click="openPrint(item)"
                      >
                        打印 / PDF
                      </button>
                    </div>
                  </td>
                </tr>
              </template>
              <tr v-if="!loading && items.length === 0">
                <td colspan="10" class="table-empty">
                  <div class="empty-copy">
                    <span class="empty-copy__mark">∅</span>
                    <strong>没有符合条件的对账单</strong>
                    <p>打开本页会自动补生成此前月份；也可调整筛选条件后重试。</p>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <footer class="data-foot">
          <span>第 {{ page }} / {{ totalPages }} 页 · 每页 {{ PAGE_SIZE }} 份</span>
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

    <div v-if="detailOpen" class="modal-mask" @click.self="closeDetail">
      <div
        class="modal-card statement-modal"
        role="dialog"
        aria-modal="true"
        aria-label="月度对账单详情"
      >
        <h3>月度对账单</h3>

        <div v-if="detailLoading" class="table-loading">
          <span class="spinner" />正在读取对账单快照…
        </div>
        <div v-else-if="detailError" class="notice-banner notice-banner--error">
          <span>{{ detailError }}</span>
          <button type="button" @click="closeDetail">关闭</button>
        </div>
        <template v-else-if="detail">
          <div class="statement-head">
            <div>
              <span>往来单位</span>
              <strong>{{ detail.partner.name }}</strong>
              <em>{{ detail.partner.code }}</em>
            </div>
            <div>
              <span>期间</span>
              <strong>{{ detail.period }}</strong>
            </div>
            <div>
              <span>状态</span>
              <span
                class="status-pill"
                :class="`status-pill--${statementStatusTone(detail.status)}`"
              >
                {{ statementStatusLabel(detail.status) }}
              </span>
            </div>
          </div>

          <div class="statement-summary">
            <div>
              <span>期初余额</span>
              <MoneyText :value="detail.opening_balance" />
            </div>
            <div>
              <span>本期增加</span>
              <MoneyText :value="detail.increase_total" />
            </div>
            <div>
              <span>本期减少</span>
              <MoneyText :value="detail.decrease_total" />
            </div>
            <div>
              <span>期末余额</span>
              <MoneyText :value="detail.closing_balance" strong />
            </div>
          </div>

          <p class="statement-meta">
            生成时间 {{ formatDateTime(detail.generated_at) }} · 共 {{ detail.line_count }} 行
            <template v-if="detail.approved_at">
              · 审核时间 {{ formatDateTime(detail.approved_at) }}
            </template>
            <template v-if="detail.approved_by"> · 审核人 {{ detail.approved_by }}</template>
          </p>

          <div class="table-scroll statement-lines">
            <table class="data-table">
              <thead>
                <tr>
                  <th>日期</th>
                  <th>单据号</th>
                  <th>类型</th>
                  <th>摘要</th>
                  <th class="align-right">增加</th>
                  <th class="align-right">减少</th>
                  <th class="align-right">余额</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(line, index) in detail.lines" :key="`${line.doc_no}-${index}`">
                  <td class="mono-cell">{{ line.date }}</td>
                  <td class="mono-cell">{{ line.doc_no }}</td>
                  <td class="muted-cell">{{ lineTypeLabel(line.type) }}</td>
                  <td>{{ line.summary || '—' }}</td>
                  <td class="align-right"><MoneyText :value="line.increase" /></td>
                  <td class="align-right"><MoneyText :value="line.decrease" /></td>
                  <td class="align-right"><MoneyText :value="line.balance" strong /></td>
                </tr>
                <tr v-if="detail.lines.length === 0">
                  <td colspan="7" class="table-empty">该月没有发生额。</td>
                </tr>
              </tbody>
            </table>
          </div>

          <div class="modal-actions">
            <button type="button" class="ghost-button" @click="closeDetail">关闭</button>
            <button
              v-if="canPrint"
              type="button"
              class="ghost-button"
              @click="openPrint(detail)"
            >
              打印 / PDF
            </button>
            <button
              v-if="canApprove && detail.status === 'PENDING'"
              type="button"
              class="primary-button"
              :disabled="approving"
              @click="approve"
            >
              {{ approving ? '审核中…' : '审核通过' }}
            </button>
          </div>
        </template>
      </div>
    </div>

    <PrintPreviewDrawer
      :open="printOpen"
      doc-type="PARTNER_STATEMENT"
      :doc-id="printDocId"
      :doc-no="printDocNo"
      @close="printOpen = false"
    />
  </section>
</template>

<style scoped>
.sub-line {
  display: block;
  margin-top: 2px;
  color: var(--ink-faint);
  font-size: 0.62rem;
}

.row-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.statement-head {
  display: flex;
  flex-wrap: wrap;
  gap: 28px;
  margin-bottom: 14px;
}

.statement-head > div {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.statement-head span,
.statement-summary span {
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.statement-head strong {
  color: var(--ink-strong);
  font-size: 0.84rem;
}

.statement-head em {
  color: var(--ink-faint);
  font-size: 0.64rem;
  font-style: normal;
}

.statement-summary {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  margin-bottom: 12px;
  padding: 14px 16px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.statement-summary > div {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.statement-meta {
  margin: 0 0 12px;
  color: var(--ink-faint);
  font-size: 0.66rem;
}

.statement-lines {
  max-height: 46vh;
  overflow-y: auto;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
}

/* Kept below the shared SideDrawer (z-index 70/71) so the print drawer can
   open on top of the still-usable statement detail modal. */
.modal-mask {
  position: fixed;
  inset: 0;
  z-index: 60;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(15, 23, 42, 0.38);
}

.modal-card {
  width: min(880px, 96vw);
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
