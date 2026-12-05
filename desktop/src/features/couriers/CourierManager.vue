<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage } from '@/api/client';
import {
  createCourier,
  deleteCourier,
  listCouriers,
  updateCourier,
} from '@/api/couriers';
import type { Courier, CourierInput } from '@/api/types';

const emit = defineEmits<{
  close: [];
}>();

interface CourierForm {
  id: string;
  code: string;
  name: string;
  phone: string;
  enabled: boolean;
}

const items = ref<Courier[]>([]);
const loading = ref(false);
const loadError = ref<string | null>(null);
const saving = ref(false);
const formError = ref<string | null>(null);
const editing = ref<CourierForm | null>(null);
const deletingId = ref<string | null>(null);

const isEditing = computed(() => Boolean(editing.value?.id));

onMounted(load);

async function load(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    items.value = await listCouriers(false);
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
    items.value = [];
  } finally {
    loading.value = false;
  }
}

function startCreate(): void {
  formError.value = null;
  editing.value = { id: '', code: '', name: '', phone: '', enabled: true };
}

function startEdit(courier: Courier): void {
  formError.value = null;
  editing.value = {
    id: courier.id,
    code: courier.code,
    name: courier.name,
    phone: courier.phone,
    enabled: courier.enabled,
  };
}

function cancelEdit(): void {
  editing.value = null;
  formError.value = null;
}

async function save(): Promise<void> {
  if (!editing.value || saving.value) {
    return;
  }
  const form = editing.value;
  if (!form.code.trim()) {
    formError.value = '请填写快递编码（如 SF）';
    return;
  }
  if (!form.name.trim()) {
    formError.value = '请填写快递公司名称';
    return;
  }
  const input: CourierInput = {
    code: form.code.trim(),
    name: form.name.trim(),
    phone: form.phone.trim(),
    enabled: form.enabled,
  };
  saving.value = true;
  formError.value = null;
  try {
    if (form.id) {
      await updateCourier(form.id, input);
    } else {
      await createCourier(input);
    }
    editing.value = null;
    await load();
  } catch (error: unknown) {
    formError.value = errorMessage(error);
  } finally {
    saving.value = false;
  }
}

async function remove(courier: Courier): Promise<void> {
  if (deletingId.value) {
    return;
  }
  if (!window.confirm(`确认删除快递公司「${courier.name}」？`)) {
    return;
  }
  deletingId.value = courier.id;
  loadError.value = null;
  try {
    await deleteCourier(courier.id);
    if (editing.value?.id === courier.id) {
      editing.value = null;
    }
    await load();
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
  } finally {
    deletingId.value = null;
  }
}
</script>

<template>
  <SideDrawer
    open
    title="快递公司维护"
    eyebrow="MASTER DATA"
    width="min(560px, 94vw)"
    @close="emit('close')"
  >
    <div class="courier-toolbar">
      <p class="muted-cell">
        维护常用的物流 / 快递公司，销售出库时可直接选择。
      </p>
      <button type="button" class="primary-button" @click="startCreate">
        + 新建快递
      </button>
    </div>

    <div v-if="loadError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ loadError }}</span>
      <button type="button" @click="load">重试</button>
    </div>

    <div v-if="editing" class="courier-form">
      <h3>{{ isEditing ? '编辑快递公司' : '新建快递公司' }}</h3>
      <div class="form-grid">
        <label class="form-field">
          <span>编码 <em>*</em></span>
          <input v-model="editing.code" maxlength="32" placeholder="如 SF" />
        </label>
        <label class="form-field">
          <span>名称 <em>*</em></span>
          <input v-model="editing.name" maxlength="64" placeholder="如 顺丰速运" />
        </label>
        <label class="form-field">
          <span>联系电话</span>
          <input v-model="editing.phone" maxlength="32" placeholder="客服 / 网点电话" />
        </label>
        <label class="form-field courier-enabled">
          <span>启用</span>
          <input v-model="editing.enabled" type="checkbox" />
        </label>
      </div>
      <span v-if="formError" class="form-error">{{ formError }}</span>
      <div class="courier-form__actions">
        <button type="button" class="ghost-button" :disabled="saving" @click="cancelEdit">
          取消
        </button>
        <button type="button" class="primary-button" :disabled="saving" @click="save">
          {{ saving ? '保存中…' : '保存' }}
        </button>
      </div>
    </div>

    <div v-if="loading" class="courier-state">
      <div class="spinner" />
      <span>正在加载快递公司…</span>
    </div>

    <table v-else-if="items.length" class="courier-table">
      <thead>
        <tr>
          <th>编码</th>
          <th>名称</th>
          <th>电话</th>
          <th>状态</th>
          <th />
        </tr>
      </thead>
      <tbody>
        <tr v-for="courier in items" :key="courier.id">
          <td class="mono">{{ courier.code || '—' }}</td>
          <td>{{ courier.name }}</td>
          <td>{{ courier.phone || '—' }}</td>
          <td>
            <span class="tag">{{ courier.enabled ? '启用' : '停用' }}</span>
          </td>
          <td class="courier-row-actions">
            <button type="button" class="text-link" @click="startEdit(courier)">
              编辑
            </button>
            <button
              type="button"
              class="text-link text-link--danger"
              :disabled="deletingId === courier.id"
              @click="remove(courier)"
            >
              删除
            </button>
          </td>
        </tr>
      </tbody>
    </table>

    <p v-else-if="!editing" class="courier-state">
      还没有维护快递公司，点击「新建快递」添加。
    </p>
  </SideDrawer>
</template>

<style scoped>
.courier-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 16px;
}

.courier-toolbar p {
  margin: 0;
  font-size: 0.82rem;
}

.courier-form {
  margin-bottom: 18px;
  padding: 16px;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--surface-muted, #f8fafc);
}

.courier-form h3 {
  margin: 0 0 12px;
  font-size: 0.95rem;
}

.courier-form__actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 12px;
}

.courier-enabled {
  align-items: flex-start;
}

.courier-state {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 24px 0;
  color: var(--ink-muted);
  font-size: 0.85rem;
}

.courier-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.84rem;
}

.courier-table th {
  padding: 8px 10px;
  border-bottom: 1px solid var(--line);
  color: var(--ink-faint);
  font-size: 0.72rem;
  font-weight: 620;
  letter-spacing: 0.04em;
  text-align: left;
  text-transform: uppercase;
}

.courier-table td {
  padding: 10px;
  border-bottom: 1px solid var(--line-soft, var(--line));
}

.courier-row-actions {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
}

.text-link--danger {
  color: var(--danger, #b42318);
}
</style>
