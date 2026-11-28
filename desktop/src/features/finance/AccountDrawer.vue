<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { createFinanceAccount, updateFinanceAccount } from '@/api/finance';
import { describeError, fieldMessage } from '@/utils/errors';
import {
  ACCOUNT_TYPE_OPTIONS,
  parseNonNegativeMinor,
} from './financeModel';
import type { FieldError, FinanceAccount, FinanceAccountInput } from '@/api/types';

interface Props {
  open: boolean;
  account: FinanceAccount | null;
}

const props = defineProps<Props>();

const emit = defineEmits<{
  close: [];
  saved: [account: FinanceAccount];
}>();

interface AccountForm {
  name: string;
  account_type: string;
  initial_amount: string;
  enabled: boolean;
}

const form = reactive<AccountForm>(blankForm());
const saving = ref(false);
const formError = ref<string | null>(null);
const fields = ref<FieldError[]>([]);

watch(
  () => [props.open, props.account] as const,
  ([open, account]) => {
    if (!open) {
      return;
    }
    Object.assign(form, blankForm());
    if (account) {
      form.name = account.name;
      form.account_type = account.account_type;
      form.initial_amount = account.initial_amount ?? '0';
      form.enabled = account.enabled;
    }
    formError.value = null;
    fields.value = [];
  },
  { immediate: true },
);

function blankForm(): AccountForm {
  return {
    name: '',
    account_type: 'CASH',
    initial_amount: '0',
    enabled: true,
  };
}

function toInput(): FinanceAccountInput {
  const input: FinanceAccountInput = {
    name: form.name.trim(),
    account_type: form.account_type,
    enabled: form.enabled,
  };
  if (!props.account) {
    input.initial_amount = form.initial_amount.trim() || '0';
  }
  return input;
}

async function submit(): Promise<void> {
  if (saving.value) {
    return;
  }
  formError.value = null;
  fields.value = [];

  if (!form.name.trim()) {
    formError.value = '账户名称必填';
    return;
  }
  if (!form.account_type) {
    formError.value = '请选择账户类型';
    return;
  }
  if (!props.account && parseNonNegativeMinor(form.initial_amount) === null) {
    formError.value = '期初金额必须是不小于 0 的金额（最多 4 位小数）';
    return;
  }

  saving.value = true;
  try {
    const input = toInput();
    const saved = props.account
      ? await updateFinanceAccount(props.account.id, input)
      : await createFinanceAccount(input);
    emit('saved', saved);
    emit('close');
  } catch (error: unknown) {
    const described = describeError(error);
    formError.value = described.message;
    fields.value = described.fields;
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
    :title="account ? `编辑资金账户 · ${account.name}` : '新建资金账户'"
    eyebrow="FINANCE / ACCOUNT"
    @close="emit('close')"
  >
    <div v-if="formError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ formError }}</span>
    </div>

    <p class="form-section-title">账户信息</p>
    <div class="form-grid">
      <label class="form-field form-field--full">
        <span>账户名称 <em>*</em></span>
        <input v-model="form.name" type="text" autocomplete="off" maxlength="64" />
        <span v-if="errorFor('name')" class="form-error">{{ errorFor('name') }}</span>
      </label>
      <label class="form-field">
        <span>账户类型 <em>*</em></span>
        <select v-model="form.account_type">
          <option
            v-for="option in ACCOUNT_TYPE_OPTIONS"
            :key="option.value"
            :value="option.value"
          >
            {{ option.label }}
          </option>
        </select>
        <span v-if="errorFor('account_type')" class="form-error">
          {{ errorFor('account_type') }}
        </span>
      </label>
      <label class="form-field">
        <span>期初金额{{ account ? '（不可修改）' : '' }}</span>
        <input
          v-model="form.initial_amount"
          type="text"
          inputmode="decimal"
          autocomplete="off"
          :disabled="Boolean(account)"
        />
        <span v-if="errorFor('initial_amount')" class="form-error">
          {{ errorFor('initial_amount') }}
        </span>
        <span class="form-hint">
          {{
            account
              ? '期初金额在账户创建后冻结，余额只随已审核收付款 / 转账变化。'
              : '期初金额会计入账户余额，创建后不可修改。'
          }}
        </span>
      </label>
      <label class="form-check form-field--full">
        <input v-model="form.enabled" type="checkbox" />
        <span>启用该账户</span>
      </label>
    </div>

    <template #footer>
      <button class="ghost-button" type="button" :disabled="saving" @click="emit('close')">
        取消
      </button>
      <button class="primary-button" type="button" :disabled="saving" @click="submit">
        {{ saving ? '保存中…' : account ? '保存修改' : '创建账户' }}
      </button>
    </template>
  </SideDrawer>
</template>
