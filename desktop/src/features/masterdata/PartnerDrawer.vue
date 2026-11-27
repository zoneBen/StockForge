<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { createPartner, updatePartner } from '@/api/client';
import { describeError, fieldMessage } from '@/utils/errors';
import { PARTNER_TYPE_OPTIONS } from '@/features/documents/documentModel';
import type { FieldError, Partner, PartnerInput } from '@/api/types';

interface Props {
  open: boolean;
  partner: Partner | null;
}

const props = defineProps<Props>();

const emit = defineEmits<{
  close: [];
  saved: [partner: Partner];
}>();

interface PartnerForm {
  code: string;
  name: string;
  partner_type: string;
  contact: string;
  phone: string;
  address: string;
  tax_no: string;
  bank_name: string;
  bank_account: string;
  credit_limit: string;
  payment_days: string;
  enabled: boolean;
}

const form = reactive<PartnerForm>(blankForm());
const saving = ref(false);
const formError = ref<string | null>(null);
const fields = ref<FieldError[]>([]);

watch(
  () => [props.open, props.partner] as const,
  ([open, partner]) => {
    if (!open) {
      return;
    }
    Object.assign(form, partner ? fromPartner(partner) : blankForm());
    formError.value = null;
    fields.value = [];
  },
  { immediate: true },
);

function blankForm(): PartnerForm {
  return {
    code: '',
    name: '',
    partner_type: 'SUPPLIER',
    contact: '',
    phone: '',
    address: '',
    tax_no: '',
    bank_name: '',
    bank_account: '',
    credit_limit: '0',
    payment_days: '0',
    enabled: true,
  };
}

function fromPartner(partner: Partner): PartnerForm {
  return {
    code: partner.code,
    name: partner.name,
    partner_type: partner.partner_type,
    contact: partner.contact ?? '',
    phone: partner.phone ?? '',
    address: partner.address ?? '',
    tax_no: partner.tax_no ?? '',
    bank_name: partner.bank_name ?? '',
    bank_account: partner.bank_account ?? '',
    credit_limit: partner.credit_limit || '0',
    payment_days: String(partner.payment_days ?? 0),
    enabled: partner.enabled,
  };
}

function toInput(): PartnerInput {
  const paymentDays = Number(form.payment_days || 0);
  return {
    code: form.code.trim(),
    name: form.name.trim(),
    partner_type: form.partner_type,
    enabled: form.enabled,
    contact: form.contact.trim() || undefined,
    phone: form.phone.trim() || undefined,
    address: form.address.trim() || undefined,
    tax_no: form.tax_no.trim() || undefined,
    bank_name: form.bank_name.trim() || undefined,
    bank_account: form.bank_account.trim() || undefined,
    credit_limit: form.credit_limit.trim() || '0',
    payment_days: Number.isFinite(paymentDays) ? paymentDays : 0,
  };
}

async function submit(): Promise<void> {
  if (saving.value) {
    return;
  }
  formError.value = null;
  fields.value = [];
  if (!form.code.trim() || !form.name.trim()) {
    formError.value = '往来单位编码与名称必填';
    return;
  }
  saving.value = true;
  try {
    const input = toInput();
    const saved = props.partner
      ? await updatePartner(props.partner.id, input)
      : await createPartner(input);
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
    :title="partner ? `编辑往来单位 · ${partner.code}` : '新建往来单位'"
    eyebrow="MASTERDATA / PARTNER"
    @close="emit('close')"
  >
    <div v-if="formError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ formError }}</span>
    </div>

    <p class="form-section-title">基础信息</p>
    <div class="form-grid">
      <label class="form-field">
        <span>编码 <em>*</em></span>
        <input v-model="form.code" type="text" autocomplete="off" />
        <span v-if="errorFor('code')" class="form-error">{{ errorFor('code') }}</span>
      </label>
      <label class="form-field">
        <span>名称 <em>*</em></span>
        <input v-model="form.name" type="text" autocomplete="off" />
        <span v-if="errorFor('name')" class="form-error">{{ errorFor('name') }}</span>
      </label>
      <label class="form-field">
        <span>类型 <em>*</em></span>
        <select v-model="form.partner_type">
          <option v-for="option in PARTNER_TYPE_OPTIONS" :key="option.value" :value="option.value">
            {{ option.label }}
          </option>
        </select>
        <span v-if="errorFor('partner_type')" class="form-error">
          {{ errorFor('partner_type') }}
        </span>
      </label>
      <label class="form-field">
        <span>联系人</span>
        <input v-model="form.contact" type="text" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>电话</span>
        <input v-model="form.phone" type="text" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>税号</span>
        <input v-model="form.tax_no" type="text" autocomplete="off" />
      </label>
      <label class="form-field form-field--full">
        <span>地址</span>
        <input v-model="form.address" type="text" autocomplete="off" />
      </label>
    </div>

    <p class="form-section-title">结算与银行</p>
    <div class="form-grid">
      <label class="form-field">
        <span>开户银行</span>
        <input v-model="form.bank_name" type="text" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>银行账号</span>
        <input v-model="form.bank_account" type="text" autocomplete="off" />
      </label>
      <label class="form-field">
        <span>信用额度</span>
        <input v-model="form.credit_limit" type="text" inputmode="decimal" autocomplete="off" />
        <span v-if="errorFor('credit_limit')" class="form-error">
          {{ errorFor('credit_limit') }}
        </span>
      </label>
      <label class="form-field">
        <span>账期（天）</span>
        <input v-model="form.payment_days" type="number" min="0" step="1" autocomplete="off" />
        <span v-if="errorFor('payment_days')" class="form-error">
          {{ errorFor('payment_days') }}
        </span>
      </label>
      <label class="form-check">
        <input v-model="form.enabled" type="checkbox" />
        <span>启用该往来单位</span>
      </label>
    </div>

    <template #footer>
      <button class="ghost-button" type="button" :disabled="saving" @click="emit('close')">
        取消
      </button>
      <button class="primary-button" type="button" :disabled="saving" @click="submit">
        {{ saving ? '保存中…' : partner ? '保存修改' : '创建往来单位' }}
      </button>
    </template>
  </SideDrawer>
</template>
