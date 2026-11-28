<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage, listPartners } from '@/api/client';
import {
  createPrintBinding,
  deletePrintBinding,
  updatePrintBinding,
} from '@/api/printing';
import { PRINT_DOC_TYPE_OPTIONS, printDocTypeLabel } from './printingModel';
import type { Partner, PrintBinding, PrintTemplate } from '@/api/types';

const props = defineProps<{
  open: boolean;
  binding: PrintBinding | null;
  templates: PrintTemplate[];
  defaultDocType?: string;
}>();

const emit = defineEmits<{
  close: [];
  saved: [binding: PrintBinding];
  deleted: [id: string];
}>();

const isEdit = computed(() => Boolean(props.binding?.id));

const templateId = ref('');
const docType = ref('');
const partnerType = ref('');
const partnerId = ref('');
const priority = ref(0);
const isDefault = ref(false);

const partners = ref<Partner[]>([]);
const partnersError = ref<string | null>(null);
const saving = ref(false);
const deleting = ref(false);
const confirmDelete = ref(false);
const formError = ref<string | null>(null);

const templateOptions = computed(() =>
  props.templates.filter(
    (template) =>
      template.status === 'ACTIVE' &&
      (docType.value === '' || template.doc_type === docType.value),
  ),
);

const partnerOptions = computed(() =>
  partners.value.filter((partner) => {
    if (!partnerType.value) {
      return true;
    }
    return (
      partner.partner_type === partnerType.value ||
      partner.partner_type === 'BOTH'
    );
  }),
);

watch(
  () => props.open,
  (open) => {
    if (!open) {
      return;
    }
    templateId.value = props.binding?.template_id ?? '';
    docType.value = props.binding?.doc_type ?? props.defaultDocType ?? '';
    partnerType.value = props.binding?.partner_type ?? '';
    partnerId.value = props.binding?.partner_id ?? '';
    priority.value = props.binding?.priority ?? 0;
    isDefault.value = props.binding?.is_default ?? false;
    formError.value = null;
    confirmDelete.value = false;
    void loadPartners();
  },
  { immediate: true },
);

watch(partnerType, () => {
  if (!partnerId.value) {
    return;
  }
  const stillValid = partnerOptions.value.some(
    (partner) => partner.id === partnerId.value,
  );
  if (!stillValid) {
    partnerId.value = '';
  }
});

async function loadPartners(): Promise<void> {
  if (partners.value.length > 0) {
    return;
  }
  partnersError.value = null;
  try {
    const result = await listPartners({ page: 1, pageSize: 200 });
    partners.value = result.items;
  } catch (error: unknown) {
    partnersError.value = errorMessage(error);
  }
}

async function save(): Promise<void> {
  if (saving.value) {
    return;
  }
  formError.value = null;
  if (!templateId.value) {
    formError.value = '请选择模板';
    return;
  }
  if (!docType.value) {
    formError.value = '请选择单据类型';
    return;
  }

  const payload = {
    template_id: templateId.value,
    doc_type: docType.value,
    partner_id: partnerId.value || undefined,
    partner_type: partnerType.value || undefined,
    priority: priority.value,
    is_default: isDefault.value,
  };

  saving.value = true;
  try {
    const saved = props.binding?.id
      ? await updatePrintBinding(props.binding.id, payload)
      : await createPrintBinding(payload);
    emit('saved', saved);
  } catch (error: unknown) {
    formError.value = errorMessage(error);
  } finally {
    saving.value = false;
  }
}

async function remove(): Promise<void> {
  if (!props.binding?.id || deleting.value) {
    return;
  }
  if (!confirmDelete.value) {
    confirmDelete.value = true;
    return;
  }
  deleting.value = true;
  formError.value = null;
  try {
    await deletePrintBinding(props.binding.id);
    emit('deleted', props.binding.id);
  } catch (error: unknown) {
    formError.value = errorMessage(error);
  } finally {
    deleting.value = false;
  }
}
</script>

<template>
  <SideDrawer
    :open="open"
    :title="isEdit ? '编辑模板绑定' : '新建模板绑定'"
    eyebrow="BINDING"
    @close="emit('close')"
  >
    <p v-if="formError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ formError }}</span>
      <button type="button" @click="formError = null">关闭</button>
    </p>

    <div class="form-grid">
      <label class="form-field">
        <span>单据类型 <em>*</em></span>
        <select v-model="docType" :disabled="isEdit">
          <option value="">请选择</option>
          <option
            v-for="option in PRINT_DOC_TYPE_OPTIONS"
            :key="option.value"
            :value="option.value"
          >
            {{ option.label }}
          </option>
        </select>
        <small class="form-hint">
          {{ docType ? printDocTypeLabel(docType) : '绑定只对所选单据类型生效' }}
        </small>
      </label>

      <label class="form-field">
        <span>模板 <em>*</em></span>
        <select v-model="templateId">
          <option value="">请选择启用模板</option>
          <option
            v-for="template in templateOptions"
            :key="template.id"
            :value="template.id"
          >
            {{ template.name }} · v{{ template.current_version }}
          </option>
        </select>
        <small v-if="templateOptions.length === 0" class="form-hint">
          该单据类型暂无启用模板，请先创建并启用模板。
        </small>
      </label>

      <label class="form-field">
        <span>往来类型</span>
        <select v-model="partnerType">
          <option value="">不限</option>
          <option value="CUSTOMER">客户</option>
          <option value="SUPPLIER">供应商</option>
        </select>
      </label>

      <label class="form-field">
        <span>指定往来单位</span>
        <select v-model="partnerId" :disabled="partnerOptions.length === 0">
          <option value="">不限（按类型或默认）</option>
          <option
            v-for="partner in partnerOptions"
            :key="partner.id"
            :value="partner.id"
          >
            {{ partner.name }} · {{ partner.code }}
          </option>
        </select>
        <small v-if="partnersError" class="form-error">
          往来单位加载失败：{{ partnersError }}
        </small>
      </label>

      <label class="form-field">
        <span>优先级</span>
        <input v-model.number="priority" type="number" step="1" />
        <small class="form-hint">数值越大越优先；相同条件按服务端排序。</small>
      </label>

      <label class="form-check">
        <input v-model="isDefault" type="checkbox" />
        作为该单据类型的默认绑定
      </label>
    </div>

    <template #footer>
      <button
        v-if="isEdit"
        type="button"
        class="danger-button"
        :disabled="deleting || saving"
        @click="remove"
      >
        {{ deleting ? '删除中…' : confirmDelete ? '确认删除绑定' : '删除绑定' }}
      </button>
      <span class="drawer-foot-spacer" />
      <button type="button" class="ghost-button" :disabled="saving" @click="emit('close')">
        取消
      </button>
      <button type="button" class="primary-button" :disabled="saving" @click="save">
        {{ saving ? '保存中…' : '保存绑定' }}
      </button>
    </template>
  </SideDrawer>
</template>

<style scoped>
.drawer-foot-spacer {
  flex: 1;
}
</style>
