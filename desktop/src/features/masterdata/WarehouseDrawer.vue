<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { createWarehouse, updateWarehouse } from '@/api/client';
import { describeError, fieldMessage } from '@/utils/errors';
import type { FieldError, Warehouse, WarehouseInput } from '@/api/types';

interface Props {
  open: boolean;
  warehouse: Warehouse | null;
}

const props = defineProps<Props>();

const emit = defineEmits<{
  close: [];
  saved: [warehouse: Warehouse];
}>();

interface WarehouseForm {
  code: string;
  name: string;
  address: string;
  is_default: boolean;
  enabled: boolean;
}

const form = reactive<WarehouseForm>(blankForm());
const saving = ref(false);
const formError = ref<string | null>(null);
const fields = ref<FieldError[]>([]);

watch(
  () => [props.open, props.warehouse] as const,
  ([open, warehouse]) => {
    if (!open) {
      return;
    }
    Object.assign(form, warehouse ? fromWarehouse(warehouse) : blankForm());
    formError.value = null;
    fields.value = [];
  },
  { immediate: true },
);

function blankForm(): WarehouseForm {
  return {
    code: '',
    name: '',
    address: '',
    is_default: false,
    enabled: true,
  };
}

function fromWarehouse(warehouse: Warehouse): WarehouseForm {
  return {
    code: warehouse.code,
    name: warehouse.name,
    address: warehouse.address ?? '',
    is_default: warehouse.is_default,
    enabled: warehouse.enabled,
  };
}

function toInput(): WarehouseInput {
  return {
    code: form.code.trim(),
    name: form.name.trim(),
    address: form.address.trim() || undefined,
    is_default: form.is_default,
    enabled: form.enabled,
  };
}

async function submit(): Promise<void> {
  if (saving.value) {
    return;
  }
  formError.value = null;
  fields.value = [];
  if (!form.code.trim() || !form.name.trim()) {
    formError.value = '仓库编码与名称必填';
    return;
  }
  saving.value = true;
  try {
    const input = toInput();
    const saved = props.warehouse
      ? await updateWarehouse(props.warehouse.id, input)
      : await createWarehouse(input);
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
    :title="warehouse ? `编辑仓库 · ${warehouse.code}` : '新建仓库'"
    eyebrow="MASTERDATA / WAREHOUSE"
    @close="emit('close')"
  >
    <div v-if="formError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ formError }}</span>
    </div>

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
      <label class="form-field form-field--full">
        <span>地址</span>
        <input v-model="form.address" type="text" autocomplete="off" />
      </label>
      <label class="form-check">
        <input v-model="form.is_default" type="checkbox" />
        <span>设为默认仓库</span>
      </label>
      <label class="form-check">
        <input v-model="form.enabled" type="checkbox" />
        <span>启用该仓库</span>
      </label>
    </div>

    <template #footer>
      <button class="ghost-button" type="button" :disabled="saving" @click="emit('close')">
        取消
      </button>
      <button class="primary-button" type="button" :disabled="saving" @click="submit">
        {{ saving ? '保存中…' : warehouse ? '保存修改' : '创建仓库' }}
      </button>
    </template>
  </SideDrawer>
</template>
