<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import MoneyText from '@/components/MoneyText.vue';
import { errorMessage } from '@/api/client';
import { createPayment, listArAp, updatePayment } from '@/api/finance';
import { describeError, fieldMessage } from '@/utils/errors';
import { formatDate, todayIso } from '@/utils/date';
import {
  allocationFamily,
  parsePositiveMinor,
  paymentPartnerKind,
  paymentStatusLabel,
  paymentStatusTone,
  paymentTypeLabel,
  validateAllocations,
  type AllocationDraftLine,
} from './financeModel';
import { partnerMatchesKind } from '@/features/documents/documentModel';
import type {
  ArApBill,
  FieldError,
  FinanceAccount,
  PaymentAllocation,
  PaymentDetail,
  PaymentInput,
  Partner,
} from '@/api/types';

interface Props {
  open: boolean;
  paymentType: string;
  payment: PaymentDetail | null;
  readonly?: boolean;
  accounts: FinanceAccount[];
  partners: Partner[];
}

const props = withDefaults(defineProps<Props>(), {
  readonly: false,
});

const emit = defineEmits<{
  close: [];
  saved: [payment: PaymentDetail];
  conflict: [];
}>();

const PAGE_SIZE = 100;

interface PaymentForm {
  partner_id: string;
  account_id: string;
  target_account_id: string;
  amount: string;
  doc_date: string;
  remark: string;
}

interface AllocationRowState {
  selected: boolean;
  amount: string;
}

const form = reactive<PaymentForm>(blankForm());
const saving = ref(false);
const formError = ref<string | null>(null);
const fields = ref<FieldError[]>([]);

const openBills = ref<ArApBill[]>([]);
const allocationState = ref<Record<string, AllocationRowState>>({});
const billsLoading = ref(false);
const billsError = ref<string | null>(null);
const billsLoaded = ref(false);

const isTransfer = computed(() => props.paymentType === 'TRANSFER_FUND');
const hasPartner = computed(() => !isTransfer.value);
const partnerKind = computed(() => paymentPartnerKind(props.paymentType));
const family = computed(() => allocationFamily(props.paymentType));
const isReadonly = computed(() => props.readonly);
const editing = computed(() => props.payment !== null);

const partnerOptions = computed(() => {
  const kind = partnerKind.value;
  if (!kind) {
    return [];
  }
  return props.partners.filter(
    (partner) => partner.enabled && partnerMatchesKind(partner.partner_type, kind),
  );
});

const accountOptions = computed(() => {
  const current = props.payment?.account?.id;
  return props.accounts.filter(
    (account) => account.enabled || account.id === current,
  );
});

const targetAccountOptions = computed(() => {
  const current = props.payment?.target_account?.id;
  return props.accounts.filter(
    (account) =>
      account.id !== form.account_id && (account.enabled || account.id === current),
  );
});

const title = computed(() =>
  props.payment
    ? `${paymentTypeLabel(props.paymentType)}单 · ${props.payment.doc_no}`
    : `新建${paymentTypeLabel(props.paymentType)}单`,
);

const selectedLines = computed<AllocationDraftLine[]>(() =>
  openBills.value
    .filter((bill) => allocationState.value[bill.id]?.selected)
    .map((bill) => ({
      billId: bill.id,
      amount: allocationState.value[bill.id]?.amount ?? '',
      openDebt: bill.open_debt,
    })),
);

const allocationValidation = computed(() =>
  validateAllocations(form.amount, selectedLines.value),
);

const allocatedLabel = computed(() => {
  const minor = allocationValidation.value.allocatedMinor;
  return (minor / 10_000).toFixed(2);
});

watch(
  () => [props.open, props.payment, props.paymentType] as const,
  ([open]) => {
    if (!open) {
      return;
    }
    Object.assign(form, blankForm());
    if (props.payment) {
      form.partner_id = props.payment.partner?.id ?? '';
      form.account_id = props.payment.account?.id ?? '';
      form.target_account_id = props.payment.target_account?.id ?? '';
      form.amount = props.payment.amount ?? '';
      form.doc_date = props.payment.doc_date || todayIso();
      form.remark = props.payment.remark ?? '';
    }
    formError.value = null;
    fields.value = [];
    openBills.value = [];
    allocationState.value = {};
    billsError.value = null;
    billsLoaded.value = false;
    if (!props.readonly && hasPartner.value && form.partner_id) {
      void loadOpenBills(true);
    }
  },
  { immediate: true },
);

function blankForm(): PaymentForm {
  return {
    partner_id: '',
    account_id: '',
    target_account_id: '',
    amount: '',
    doc_date: todayIso(),
    remark: '',
  };
}

async function loadOpenBills(seedExisting: boolean): Promise<void> {
  const type = family.value;
  if (!type || !form.partner_id) {
    openBills.value = [];
    allocationState.value = {};
    billsLoaded.value = false;
    return;
  }
  billsLoading.value = true;
  billsError.value = null;
  try {
    const result = await listArAp({
      type,
      partnerId: form.partner_id,
      page: 1,
      pageSize: PAGE_SIZE,
    });
    const bills = result.rows.filter((bill) => {
      const open = Number(bill.open_debt ?? '0');
      return Number.isFinite(open) && open > 0;
    });

    if (seedExisting && props.payment?.allocations?.length) {
      for (const allocation of props.payment.allocations) {
        if (!bills.some((bill) => bill.id === allocation.bill_id)) {
          bills.push(syntheticBill(allocation));
        }
      }
    }
    openBills.value = bills;

    const next: Record<string, AllocationRowState> = {};
    for (const bill of bills) {
      const existing = seedExisting
        ? props.payment?.allocations?.find((item) => item.bill_id === bill.id)
        : undefined;
      next[bill.id] = existing
        ? { selected: true, amount: existing.amount ?? '' }
        : { selected: false, amount: '' };
    }
    allocationState.value = next;
    billsLoaded.value = true;
  } catch (error: unknown) {
    billsError.value = errorMessage(error);
    openBills.value = [];
    allocationState.value = {};
  } finally {
    billsLoading.value = false;
  }
}

function syntheticBill(allocation: PaymentAllocation): ArApBill {
  return {
    id: allocation.bill_id,
    doc_no: allocation.bill_doc_no,
    doc_type: allocation.bill_doc_type,
    doc_date: allocation.bill_date,
    partner: props.payment?.partner ?? null,
    total_amount: allocation.bill_total,
    paid_amount: allocation.bill_paid,
    open_debt: allocation.bill_open_debt,
    due_date: '',
    status: 'APPROVED',
  };
}

function onPartnerChange(): void {
  allocationState.value = {};
  openBills.value = [];
  billsLoaded.value = false;
  if (form.partner_id) {
    void loadOpenBills(false);
  }
}

function canSelectAllocation(bill: ArApBill): boolean {
  const open = Number(bill.open_debt ?? '0');
  return Number.isFinite(open) && open > 0;
}

function toggleAllocation(bill: ArApBill): void {
  if (isReadonly.value || !canSelectAllocation(bill)) {
    return;
  }
  const current = allocationState.value[bill.id] ?? { selected: false, amount: '' };
  const selected = !current.selected;
  allocationState.value = {
    ...allocationState.value,
    [bill.id]: {
      selected,
      amount: selected && !current.amount ? bill.open_debt ?? '' : current.amount,
    },
  };
}

function updateAllocationAmount(billId: string, value: string): void {
  allocationState.value = {
    ...allocationState.value,
    [billId]: {
      selected: allocationState.value[billId]?.selected ?? true,
      amount: value,
    },
  };
}

function onAmountInput(billId: string, event: Event): void {
  const target = event.target as HTMLInputElement | null;
  updateAllocationAmount(billId, target?.value ?? '');
}

function validateForm(): string | null {
  if (hasPartner.value && !form.partner_id) {
    return isTransfer.value ? null : '请选择往来单位';
  }
  if (!form.account_id) {
    return isTransfer.value ? '请选择转出账户' : '请选择收款 / 付款账户';
  }
  if (isTransfer.value) {
    if (!form.target_account_id) {
      return '请选择转入账户';
    }
    if (form.target_account_id === form.account_id) {
      return '转出账户与转入账户不能相同';
    }
  }
  if (parsePositiveMinor(form.amount) === null) {
    return '金额必须是大于 0 的金额（最多 4 位小数）';
  }
  if (!form.doc_date) {
    return '请选择业务日期';
  }
  if (!isTransfer.value && !allocationValidation.value.ok) {
    return allocationValidation.value.errors[0] ?? '核销信息不合法';
  }
  return null;
}

function toInput(): PaymentInput {
  const input: PaymentInput = {
    payment_type: props.paymentType,
    account_id: form.account_id,
    amount: form.amount.trim(),
    doc_date: form.doc_date,
    remark: form.remark.trim() || undefined,
  };
  if (hasPartner.value) {
    input.partner_id = form.partner_id;
  }
  if (isTransfer.value) {
    input.target_account_id = form.target_account_id;
  } else {
    input.allocations = selectedLines.value
      .filter((line) => line.amount.trim() !== '')
      .map((line) => ({ bill_id: line.billId, amount: line.amount.trim() }));
  }
  if (props.payment) {
    input.version = props.payment.version;
  }
  return input;
}

async function submit(): Promise<void> {
  if (saving.value || isReadonly.value) {
    return;
  }
  formError.value = null;
  fields.value = [];
  const validationError = validateForm();
  if (validationError) {
    formError.value = validationError;
    return;
  }

  saving.value = true;
  try {
    const input = toInput();
    const saved = props.payment
      ? await updatePayment(props.payment.id, input)
      : await createPayment(input);
    emit('saved', saved);
    emit('close');
  } catch (error: unknown) {
    const described = describeError(error);
    formError.value =
      described.status === 409
        ? `${described.message}。单据状态或版本已变化，请关闭抽屉并刷新列表后重试。`
        : described.message;
    fields.value = described.fields;
    if (described.status === 409) {
      emit('conflict');
    }
  } finally {
    saving.value = false;
  }
}

function errorFor(field: string): string | undefined {
  return fieldMessage(fields.value, field);
}
</script>

<template>
  <SideDrawer
    :open="open"
    :title="title"
    eyebrow="FINANCE / PAYMENT"
    width="min(760px, 94vw)"
    @close="emit('close')"
  >
    <div v-if="formError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ formError }}</span>
    </div>

    <div v-if="payment" class="payment-status">
      <span class="status-pill" :class="`status-pill--${paymentStatusTone(payment.status)}`">
        {{ paymentStatusLabel(payment.status) }}
      </span>
      <span v-if="payment.approved_at" class="muted-hint">
        审核于 {{ formatDate(payment.approved_at) }}
      </span>
      <span v-else class="muted-hint">v{{ payment.version }} · 草稿</span>
    </div>

    <p class="form-section-title">基本信息</p>
    <div class="form-grid">
      <label v-if="hasPartner" class="form-field form-field--full">
        <span>{{ partnerKind === 'CUSTOMER' ? '客户' : '供应商' }} <em>*</em></span>
        <select
          v-model="form.partner_id"
          :disabled="isReadonly"
          @change="onPartnerChange"
        >
          <option value="">请选择{{ partnerKind === 'CUSTOMER' ? '客户' : '供应商' }}</option>
          <option
            v-for="partner in partnerOptions"
            :key="partner.id"
            :value="partner.id"
          >
            {{ partner.code }} · {{ partner.name }}
          </option>
        </select>
        <span v-if="errorFor('partner_id')" class="form-error">
          {{ errorFor('partner_id') }}
        </span>
        <span v-if="partners.length === 0" class="form-hint">
          往来单位选项未加载；请刷新页面，或联系管理员为当前角色开放主数据查看权限。
        </span>
      </label>

      <label class="form-field">
        <span>{{ isTransfer ? '转出账户' : '资金账户' }} <em>*</em></span>
        <select v-model="form.account_id" :disabled="isReadonly">
          <option value="">请选择账户</option>
          <option v-for="account in accountOptions" :key="account.id" :value="account.id">
            {{ account.name }}
          </option>
        </select>
        <span v-if="errorFor('account_id')" class="form-error">
          {{ errorFor('account_id') }}
        </span>
      </label>

      <label v-if="isTransfer" class="form-field">
        <span>转入账户 <em>*</em></span>
        <select v-model="form.target_account_id" :disabled="isReadonly">
          <option value="">请选择账户</option>
          <option
            v-for="account in targetAccountOptions"
            :key="account.id"
            :value="account.id"
          >
            {{ account.name }}
          </option>
        </select>
        <span v-if="errorFor('target_account_id')" class="form-error">
          {{ errorFor('target_account_id') }}
        </span>
      </label>

      <label class="form-field">
        <span>金额 <em>*</em></span>
        <input
          v-model="form.amount"
          type="text"
          inputmode="decimal"
          autocomplete="off"
          :disabled="isReadonly"
        />
        <span v-if="errorFor('amount')" class="form-error">{{ errorFor('amount') }}</span>
        <span v-else class="form-hint">最多 4 位小数，必须大于 0。</span>
      </label>

      <label class="form-field">
        <span>业务日期 <em>*</em></span>
        <input v-model="form.doc_date" type="date" :disabled="isReadonly" />
        <span v-if="errorFor('doc_date')" class="form-error">{{ errorFor('doc_date') }}</span>
      </label>

      <label class="form-field form-field--full">
        <span>备注</span>
        <textarea v-model="form.remark" :disabled="isReadonly" maxlength="500" />
      </label>
    </div>

    <template v-if="!isTransfer && !isReadonly">
      <p class="form-section-title">
        <span>核销账单 · {{ family }}</span>
        <span class="allocation-meter">
          已分配 ¥{{ allocatedLabel }}
        </span>
      </p>

      <div v-if="!form.partner_id" class="inline-warning">
        <span>选择往来单位后加载该伙伴的未结 {{ family }} 账单。</span>
      </div>
      <div v-else-if="billsError" class="notice-banner notice-banner--error">
        <span>未结账单加载失败：{{ billsError }}</span>
        <button type="button" @click="loadOpenBills(Boolean(payment))">重试</button>
      </div>
      <div v-else-if="billsLoading" class="table-loading allocation-loading">
        <span class="spinner" />正在加载未结账单…
      </div>
      <div v-else-if="billsLoaded && openBills.length === 0" class="inline-warning">
        <span>该伙伴没有可核销的正向未结账单；未分配金额可作为预收 / 预付款。</span>
      </div>

      <section v-if="openBills.length > 0" class="allocation-panel">
        <div class="table-scroll">
          <table class="data-table allocation-table">
            <thead>
              <tr>
                <th class="check-cell" />
                <th>账单号</th>
                <th>业务日期</th>
                <th class="align-right">未结金额</th>
                <th class="align-right">本次核销</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="bill in openBills" :key="bill.id">
                <td class="check-cell">
                  <input
                    type="checkbox"
                    :checked="allocationState[bill.id]?.selected ?? false"
                    :disabled="isReadonly || !canSelectAllocation(bill)"
                    :aria-label="`核销 ${bill.doc_no}`"
                    @change="toggleAllocation(bill)"
                  />
                </td>
                <td>
                  <strong class="mono-cell">{{ bill.doc_no }}</strong>
                  <span class="sub-line">{{ bill.doc_type }}</span>
                </td>
                <td class="mono-cell">{{ formatDate(bill.doc_date) }}</td>
                <td class="align-right">
                  <MoneyText
                    :value="bill.open_debt"
                    resource="finance.payment"
                    field="bill_open_debt"
                  />
                </td>
                <td class="align-right">
                  <input
                    class="allocation-input"
                    type="text"
                    inputmode="decimal"
                    :value="allocationState[bill.id]?.amount ?? ''"
                    :disabled="isReadonly || !(allocationState[bill.id]?.selected ?? false)"
                    :aria-label="`${bill.doc_no} 核销金额`"
                    @input="onAmountInput(bill.id, $event)"
                  />
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="allocation-summary">
          <span>核销合计 {{ selectedLines.length }} 张账单</span>
          <span>
            剩余未分配
            <MoneyText
              :value="(allocationValidation.remainingMinor / 10_000).toFixed(4)"
              currency="CNY"
            />
          </span>
        </div>
      </section>

      <div
        v-if="allocationValidation.errors.length"
        class="notice-banner notice-banner--error"
      >
        <ul>
          <li v-for="message in allocationValidation.errors" :key="message">
            {{ message }}
          </li>
        </ul>
      </div>
      <div
        v-else-if="allocationValidation.warnings.length"
        class="inline-warning"
      >
        <span>{{ allocationValidation.warnings.join('；') }}</span>
      </div>
    </template>

    <template v-if="isReadonly && payment?.allocations?.length">
      <p class="form-section-title">核销明细</p>
      <div class="table-scroll">
        <table class="data-table allocation-table">
          <thead>
            <tr>
              <th>账单号</th>
              <th>业务日期</th>
              <th class="align-right">账单金额</th>
              <th class="align-right">已核销</th>
              <th class="align-right">本次核销</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="allocation in payment.allocations" :key="allocation.id">
              <td class="mono-cell">{{ allocation.bill_doc_no }}</td>
              <td class="mono-cell">{{ formatDate(allocation.bill_date) }}</td>
              <td class="align-right">
                <MoneyText
                  :value="allocation.bill_total"
                  resource="finance.payment"
                  field="bill_total"
                />
              </td>
              <td class="align-right">
                <MoneyText
                  :value="allocation.bill_paid"
                  resource="finance.payment"
                  field="bill_paid"
                />
              </td>
              <td class="align-right">
                <MoneyText
                  :value="allocation.amount"
                  resource="finance.payment"
                  field="amount"
                  strong
                />
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>

    <template #footer>
      <button class="ghost-button" type="button" :disabled="saving" @click="emit('close')">
        {{ isReadonly ? '关闭' : '取消' }}
      </button>
      <button
        v-if="!isReadonly"
        class="primary-button"
        type="button"
        :disabled="saving"
        @click="submit"
      >
        {{ saving ? '保存中…' : editing ? '保存修改' : `创建${paymentTypeLabel(paymentType)}单` }}
      </button>
    </template>
  </SideDrawer>
</template>

<style scoped>
.payment-status {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 16px;
}

.muted-hint {
  color: var(--ink-faint);
  font-size: 0.68rem;
}

.allocation-meter {
  color: var(--ink-muted);
  font-family: var(--font-money);
  font-size: 0.66rem;
  letter-spacing: 0;
  text-transform: none;
}

.allocation-loading {
  padding: 22px 0;
}

.allocation-panel {
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
}

.allocation-table {
  min-width: 560px;
}

.allocation-table .check-cell {
  width: 34px;
  text-align: center;
}

.allocation-table input[type='checkbox'] {
  width: 15px;
  height: 15px;
  accent-color: var(--forge-orange);
}

.allocation-input {
  width: 120px;
  height: 30px;
  padding: 0 8px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  background: var(--surface-raised);
  color: var(--ink);
  font-family: var(--font-money);
  font-size: 0.74rem;
  text-align: right;
}

.allocation-input:disabled {
  background: var(--surface-muted);
  color: var(--ink-faint);
}

.sub-line {
  display: block;
  margin-top: 2px;
  color: var(--ink-faint);
  font-size: 0.6rem;
  font-family: var(--font-mono);
}

.allocation-summary {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  padding: 9px 14px;
  border-top: 1px solid var(--line);
  background: var(--surface-muted);
  color: var(--ink-muted);
  font-size: 0.68rem;
}
</style>
