<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { Button, Input, message } from 'ant-design-vue';
import PageHeader from '@/components/PageHeader.vue';
import {
  createRole,
  errorMessage,
  getAccessCatalog,
  getRole,
  listPartners,
  listRoles,
  listWarehouses,
} from '@/api/client';
import { listFinanceAccounts } from '@/api/finance';
import { useCapabilitiesStore } from '@/stores/capabilities';
import type {
  AccessCatalog,
  FinanceAccount,
  Partner,
  RoleDetail,
  RoleSummary,
  Warehouse,
} from '@/api/types';
import { slugifyCode } from './roleAdminModel';
import RoleEditor from './RoleEditor.vue';
import UserAdminPanel from './UserAdminPanel.vue';

const capabilities = useCapabilitiesStore();

const tab = ref<'roles' | 'users'>('roles');
const roles = ref<RoleSummary[]>([]);
const roleQuery = ref('');
const selectedId = ref('');
const selected = ref<RoleDetail | null>(null);
const catalog = ref<AccessCatalog | null>(null);
const warehouses = ref<Warehouse[]>([]);
const partners = ref<Partner[]>([]);
const accounts = ref<FinanceAccount[]>([]);
const loading = ref(true);
const loadError = ref<string | null>(null);
const createOpen = ref(false);
const createCode = ref('');
const createName = ref('');
const createDescription = ref('');
const creating = ref(false);

const canManageRoles = computed(() => capabilities.can('system.role.manage'));
const canViewUsers = computed(() => capabilities.can('system.user.view'));
const canManageUsers = computed(() => capabilities.can('system.user.manage'));
const systemCount = computed(() => roles.value.filter((role) => role.is_system).length);

async function loadRoles(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    roles.value = await listRoles(roleQuery.value);
    if (roles.value.length === 0) {
      selected.value = null;
      selectedId.value = '';
      return;
    }
    const stillThere = roles.value.some((role) => role.id === selectedId.value);
    if (!stillThere) {
      selectedId.value = roles.value[0].id;
    }
    await selectRole(selectedId.value);
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
  } finally {
    loading.value = false;
  }
}

async function selectRole(id: string): Promise<void> {
  selectedId.value = id;
  try {
    selected.value = await getRole(id);
  } catch (error: unknown) {
    message.error(errorMessage(error));
  }
}

async function loadReferences(): Promise<void> {
  const [warehouseResult, partnerResult, accountResult] = await Promise.allSettled([
    listWarehouses({ pageSize: 200 }),
    listPartners({ pageSize: 200 }),
    listFinanceAccounts({ pageSize: 200 }),
  ]);
  if (warehouseResult.status === 'fulfilled') {
    warehouses.value = warehouseResult.value.items;
  }
  if (partnerResult.status === 'fulfilled') {
    partners.value = partnerResult.value.items;
  }
  if (accountResult.status === 'fulfilled') {
    accounts.value = accountResult.value.items;
  }
}

function onSaved(role: RoleDetail): void {
  selected.value = role;
  roles.value = roles.value.map((item) =>
    item.id === role.id
      ? {
          ...item,
          name: role.name,
          description: role.description,
          permission_count: role.permission_count,
          data_scope_count: role.data_scope_count,
          field_policy_count: role.field_policy_count,
          user_count: role.user_count,
        }
      : item,
  );
}

async function onCloned(role: RoleDetail): Promise<void> {
  await loadRoles();
  await selectRole(role.id);
}

async function onDeleted(): Promise<void> {
  selected.value = null;
  selectedId.value = '';
  await loadRoles();
}

function openCreate(): void {
  createCode.value = '';
  createName.value = '';
  createDescription.value = '';
  createOpen.value = true;
}

function syncCodeFromName(): void {
  if (!createCode.value) {
    createCode.value = slugifyCode(createName.value);
  }
}

async function submitCreate(): Promise<void> {
  if (!createCode.value.trim() || !createName.value.trim()) {
    message.warning('请填写角色编码与名称');
    return;
  }
  creating.value = true;
  try {
    const role = await createRole({
      code: createCode.value.trim(),
      name: createName.value.trim(),
      description: createDescription.value.trim(),
    });
    createOpen.value = false;
    message.success('角色已创建');
    await loadRoles();
    await selectRole(role.id);
  } catch (error: unknown) {
    message.error(errorMessage(error));
  } finally {
    creating.value = false;
  }
}

onMounted(async () => {
  const [catalogResult] = await Promise.allSettled([getAccessCatalog()]);
  if (catalogResult.status === 'fulfilled') {
    catalog.value = catalogResult.value;
  } else {
    loadError.value = errorMessage(catalogResult.reason);
  }
  await Promise.all([loadRoles(), loadReferences()]);
});
</script>

<template>
  <section class="role-admin">
    <PageHeader
      eyebrow="SYSTEM / ACCESS CONTROL"
      title="角色与用户"
      description="内置角色覆盖管理、销售、采购、财务、生产、仓库与零售；新建角色可细调权限、数据范围与字段策略。"
    >
      <template #actions>
        <Button v-if="tab === 'roles' && canManageRoles" type="primary" @click="openCreate">
          新建角色
        </Button>
      </template>
    </PageHeader>

    <nav class="admin-tabs" role="tablist">
      <button
        type="button"
        :class="{ 'is-active': tab === 'roles' }"
        @click="tab = 'roles'"
      >
        角色 <span>{{ roles.length }}</span>
      </button>
      <button
        v-if="canViewUsers"
        type="button"
        :class="{ 'is-active': tab === 'users' }"
        @click="tab = 'users'"
      >
        用户
      </button>
    </nav>

    <p v-if="loadError" class="load-error">
      {{ loadError }}
      <button type="button" @click="loadRoles">重试</button>
    </p>

    <div v-if="tab === 'roles'" class="role-layout">
      <aside class="role-list">
        <div class="role-list__toolbar">
          <Input
            v-model:value="roleQuery"
            allow-clear
            placeholder="搜索编码/名称"
            @press-enter="loadRoles"
            @change="() => { if (!roleQuery) loadRoles(); }"
          />
          <Button size="small" :loading="loading" @click="loadRoles">刷新</Button>
        </div>
        <p class="role-list__summary">
          {{ roles.length }} 个角色 · {{ systemCount }} 个内置只读
        </p>
        <button
          v-for="role in roles"
          :key="role.id"
          type="button"
          class="role-item"
          :class="{ 'is-active': role.id === selectedId }"
          @click="selectRole(role.id)"
        >
          <span class="role-item__head">
            <strong>{{ role.name }}</strong>
            <em v-if="role.is_system">内置</em>
          </span>
          <code>{{ role.code }}</code>
          <span class="role-item__counts">
            {{ role.permission_count }} 权限 · {{ role.data_scope_count }} 范围 ·
            {{ role.user_count }} 用户
          </span>
        </button>
        <p v-if="!loading && roles.length === 0" class="empty-note">没有匹配的角色。</p>
      </aside>

      <main class="role-main">
        <RoleEditor
          v-if="selected && catalog"
          :key="selected.id"
          :role="selected"
          :catalog="catalog"
          :warehouses="warehouses"
          :partners="partners"
          :accounts="accounts"
          :can-manage="canManageRoles"
          @saved="onSaved"
          @deleted="onDeleted"
          @cloned="onCloned"
        />
        <p v-else-if="loading" class="empty-note">正在读取角色…</p>
        <p v-else class="empty-note">选择左侧角色查看权限与数据范围。</p>
      </main>
    </div>

    <UserAdminPanel
      v-else
      :roles="roles"
      :can-manage="canManageUsers"
    />

    <div v-if="createOpen" class="modal-mask" @click.self="createOpen = false">
      <div class="modal-card">
        <h3>新建角色</h3>
        <p>创建后从空白权限开始，可复制内置角色再调整。</p>
        <label>
          <span>角色编码</span>
          <Input v-model:value="createCode" placeholder="例如 sales_manager" @blur="syncCodeFromName" />
        </label>
        <label>
          <span>角色名称</span>
          <Input v-model:value="createName" placeholder="例如 销售主管" @input="syncCodeFromName" />
        </label>
        <label>
          <span>描述</span>
          <Input v-model:value="createDescription" placeholder="可选" />
        </label>
        <div class="modal-actions">
          <Button @click="createOpen = false">取消</Button>
          <Button type="primary" :loading="creating" @click="submitCreate">创建</Button>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped src="./roleAdmin.css"></style>
