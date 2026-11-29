<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { errorMessage } from '@/api/client';
import { adjustAccount } from '@/api/financeLedger';
import {
  adjustmentDirectionLabel,
  adjustmentReasonError,
  previewBalanceAfter,
  signedAdjustmentAmount,
} from './financeLedgerModel';
import { parsePositiveMinor } from './financeModel';
import { formatMoney } from '@/utils/money';
import type { AccountAdjustment } from '@/api/financeLedger';
import type { FinanceAccount } from '@/api/types';

interface Props {
  open: boolean;
  account: FinanceAccount | null;
}

const props = defineProps<Props>();

const emit = defineEmits<{
  close: [];
  saved: [adjustment: AccountAdjustment];
}>();

const direction = ref<'IN' | 'OUT'>('IN');
const amount = ref('');
const reason = ref('');
const saving = ref(false);
const formError = ref<string | null>(null);
const success = ref<AccountAdjustment | null>(null);

const balanceMasked = computed(
  () => props.account?.balance === null || props.account?.balance === undefined,
);
const previewAfter = computed(() =>
  previewBalanceAfter(props.account?.balance ?? null, direction.value, amount.value),
);

watch(
  () => [props.open, props.account?.id] as const,
  ([open]) => {
    if (!open) {
      return;
    }
    direction.value = 'IN';
    amount.value = '';
    reason.value = '';
    formError.value = null;
    success.value = null;
  },
  { immediate: true },
);

async function submit(): Promise<void> {
  if (saving.value || !props.account) {
    return;
  }
  formError.value = null;

  if (parsePositiveMinor(amount.value) === null) {
    formError.value = '修正金额必须是大于 0 的金额（最多 4 位小数）';
    return;
  }
  const reasonError = adjustmentReasonError(reason.value);
  if (reasonError) {
    formError.value = reasonError;
    return;
  }

  saving.value = true;
  try {
    const adjustment = await adjustAccount(props.account.id, {
      amount: signedAdjustmentAmount(direction.value, amount.value),
      reason: reason.value.trim(),
    });
    success.value = adjustment;
    emit('saved', adjustment);
  } catch (error: unknown) {
    formError.value = errorMessage(error);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div v-if="open && account" class="modal-mask" @click.self="emit('close')">
    <div class="modal-card" role="dialog" aria-modal="true" aria-label="余额修正">
      <h3>余额修正 · {{ account.name }}</h3>

      <template v-if="success">
        <div class="adjustment-result">
          <span class="status-pill status-pill--ok">修正已生效</span>
          <p>
            单号 <strong>{{ success.doc_no }}</strong> ·
            {{ adjustmentDirectionLabel(success.direction) }}
            {{ formatMoney(success.amount) }}
          </p>
          <div class="result-balance">
            <div>
              <span>修正前</span>
              <strong>{{ formatMoney(success.balance_before) }}</strong>
            </div>
            <div>
              <span>修正后</span>
              <strong>{{ formatMoney(success.balance_after) }}</strong>
            </div>
          </div>
          <p class="result-reason">原因：{{ success.reason }}</p>
        </div>
        <div class="modal-actions">
          <button type="button" class="primary-button" @click="emit('close')">完成</button>
        </div>
      </template>

      <template v-else>
        <div v-if="formError" class="notice-banner notice-banner--error" role="alert">
          <span>{{ formError }}</span>
        </div>

        <div class="form-grid">
          <label class="form-field">
            <span>修正方向 <em>*</em></span>
            <select v-model="direction">
              <option value="IN">增加余额（盘盈 / 补记）</option>
              <option value="OUT">减少余额（盘亏 / 冲减）</option>
            </select>
          </label>
          <label class="form-field">
            <span>修正金额 <em>*</em></span>
            <input
              v-model="amount"
              type="text"
              inputmode="decimal"
              autocomplete="off"
              placeholder="例如 100.00"
            />
          </label>
        </div>

        <label class="form-field form-field--full reason-field">
          <span>修正原因 <em>*</em></span>
          <textarea
            v-model="reason"
            maxlength="500"
            placeholder="例如：银行手续费漏记、盘点差异、历史数据纠正"
          />
          <span class="form-hint">至少 2 个字符，将写入资金流水与审计日志。</span>
        </label>

        <div class="adjustment-preview">
          <span class="adjustment-preview__label">余额预览</span>
          <div v-if="balanceMasked" class="adjustment-preview__masked">
            当前余额按字段策略屏蔽，提交后以服务端结果为准。
          </div>
          <div v-else class="result-balance">
            <div>
              <span>修正前</span>
              <strong>{{ formatMoney(account.balance) }}</strong>
            </div>
            <div>
              <span>修正后</span>
              <strong>{{ formatMoney(previewAfter) }}</strong>
            </div>
          </div>
        </div>

        <p class="adjustment-hint">
          余额修正会生成独立修正单并立即生效，不会改写历史收付款；如有错误可另行冲正。
        </p>

        <div class="modal-actions">
          <button type="button" class="ghost-button" :disabled="saving" @click="emit('close')">
            取消
          </button>
          <button type="button" class="primary-button" :disabled="saving" @click="submit">
            {{ saving ? '提交中…' : '确认修正' }}
          </button>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.reason-field {
  margin-top: 16px;
}

.adjustment-preview {
  margin-top: 16px;
  padding: 14px 16px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.adjustment-preview__label {
  display: block;
  margin-bottom: 8px;
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.adjustment-preview__masked {
  color: var(--ink-muted);
  font-size: 0.72rem;
}

.result-balance {
  display: flex;
  gap: 32px;
}

.result-balance > div {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.result-balance span {
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.result-balance strong {
  color: var(--ink-strong);
  font-family: var(--font-money);
  font-size: 0.96rem;
}

.adjustment-hint {
  margin: 14px 0 0;
  color: var(--ink-faint);
  font-size: 0.66rem;
  line-height: 1.6;
}

.adjustment-result {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.adjustment-result > p {
  margin: 0;
  color: var(--ink-muted);
  font-size: 0.76rem;
}

.adjustment-result .status-pill {
  align-self: flex-start;
}

.result-reason {
  color: var(--ink-faint) !important;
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
  width: min(560px, 96vw);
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
