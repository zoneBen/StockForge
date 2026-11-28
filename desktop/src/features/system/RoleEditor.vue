<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { Button, Checkbox, Input, Popconfirm, Select, message } from 'ant-design-vue';
import {
  createRole,
  deleteRole,
  errorMessage,
  getRole,
  setRoleDataScopes,
  setRoleFieldPolicies,
  setRolePermissions,
  updateRole,
} from '@/api/client';
import type {
  AccessCatalog,
  FinanceAccount,
  Partner,
  RoleDataScope,
  RoleDetail,
  RoleFieldPolicy,
  Warehouse,
} from '@/api/types';
import {
  emptyPolicy,
  emptyScope,
  groupPermissions,
  normalizeScopes,
  permissionGroupLabel,
  permissionsForGroup,
  policyKey,
  resourceKind,
  slugifyCode,
  toggleGroup,
} from './roleAdminModel';

const props = defineProps<{
  role: RoleDetail;
  catalog: AccessCatalog;
  warehouses: Warehouse[];
  partners: Partner[];
  accounts: FinanceAccount[];
  canManage: boolean;
}>();

const emit = defineEmits<{
  saved: [role: RoleDetail];
  deleted: [];
  cloned: [role: RoleDetail];
}>();

const activeSection = ref<'permissions' | 'scopes' | 'fields'>('permissions');
const permissionSearch = ref('');
const permissions = ref<string[]>([]);
const scopes = ref<RoleDataScope[]>([]);
const policies = ref<RoleFieldPolicy[]>([]);
const name = ref('');
const description = ref('');
const saving = ref(false);
const cloneOpen = ref(false);
const cloneName = ref('');
const cloneCode = ref('');

const readOnly = computed(() => props.role.is_system || !props.canManage);
const groups = computed(() => groupPermissions(props.catalog.permissions));
const filteredGroups = computed(() => {
  const query = permissionSearch.value.trim().toLowerCase();
  if (!query) {
    return groups.value;
  }
  return groups.value
    .map((group) => ({
      ...group,
      items: group.items.filter(
        (item) =>
          item.code.toLowerCase().includes(query) || item.name.toLowerCase().includes(query),
      ),
    }))
    .filter((group) => group.items.length > 0);
});
const selectedSet = computed(() => new Set(permissions.value));
const scopeResources = computed(
  () => new Set(scopes.value.map((scope) => scope.resource)),
);
const availableScopeResources = computed(() =>
  props.catalog.resources.filter((resource) => !scopeResources.value.has(resource.resource)),
);
const warehouseOptions = computed(() =>
  props.warehouses.map((item) => ({ value: item.id, label: `${item.code} ${item.name}` })),
);
const partnerOptions = computed(() =>
  props.partners.map((item) => ({ value: item.id, label: `${item.code} ${item.name}` })),
);
const accountOptions = computed(() =>
  props.accounts.map((item) => ({ value: item.id, label: item.name })),
);
const scopeResourceOptions = computed(() =>
  availableScopeResources.value.map((item) => ({
    value: item.resource,
    label: `${item.label} · ${item.resource}`,
  })),
);
const newScopeResource = ref('');
const newPolicyResource = ref('');
const newPolicyField = ref('');

watch(
  () => props.role,
  (role) => {
    permissions.value = [...role.permissions];
    scopes.value = role.data_scopes.map((scope) => ({
      ...scope,
      warehouse_ids: [...scope.warehouse_ids],
      partner_ids: [...scope.partner_ids],
      account_ids: [...scope.account_ids],
    }));
    policies.value = role.field_policies.map((policy) => ({ ...policy }));
    name.value = role.name;
    description.value = role.description;
  },
  { immediate: true },
);

function groupChecked(groupPrefix: string): boolean {
  const group = groups.value.find((item) => item.prefix === groupPrefix);
  return group ? permissionsForGroup(group, permissions.value).length === group.items.length : false;
}

function groupIndeterminate(groupPrefix: string): boolean {
  const group = groups.value.find((item) => item.prefix === groupPrefix);
  if (!group) {
    return false;
  }
  const count = permissionsForGroup(group, permissions.value).length;
  return count > 0 && count < group.items.length;
}

function onGroupToggle(groupPrefix: string, checked: boolean): void {
  const group = groups.value.find((item) => item.prefix === groupPrefix);
  if (group) {
    permissions.value = toggleGroup(permissions.value, group, checked);
  }
}

function onPermissionToggle(code: string, checked: boolean): void {
  const set = new Set(permissions.value);
  if (checked) {
    set.add(code);
  } else {
    set.delete(code);
  }
  permissions.value = Array.from(set);
}

function addScope(): void {
  const resource = newScopeResource.value;
  if (!resource || scopeResources.value.has(resource)) {
    return;
  }
  scopes.value = [...scopes.value, emptyScope(resource)];
  newScopeResource.value = '';
}

function removeScope(resource: string): void {
  scopes.value = scopes.value.filter((scope) => scope.resource !== resource);
}

function scopeKind(resource: string): 'warehouse' | 'partner' | 'account' {
  return resourceKind(resource);
}

function resourceLabel(resource: string): string {
  return props.catalog.resources.find((item) => item.resource === resource)?.label ?? resource;
}

function fieldOptions(resource: string): { value: string; label: string }[] {
  const fields = props.catalog.resources.find((item) => item.resource === resource)?.fields ?? [];
  return fields.map((field) => ({ value: field.key, label: `${field.label} · ${field.key}` }));
}

function addPolicy(): void {
  if (!newPolicyResource.value) {
    return;
  }
  const field = newPolicyField.value || fieldOptions(newPolicyResource.value)[0]?.value || '';
  if (!field) {
    return;
  }
  const next = emptyPolicy(newPolicyResource.value, field);
  if (policies.value.some((policy) => policyKey(policy) === policyKey(next))) {
    return;
  }
  policies.value = [...policies.value, next];
  newPolicyResource.value = '';
  newPolicyField.value = '';
}

function removePolicy(index: number): void {
  policies.value = policies.value.filter((_, i) => i !== index);
}

async function saveIdentity(): Promise<void> {
  if (readOnly.value) {
    return;
  }
  saving.value = true;
  try {
    const updated = await updateRole(props.role.id, {
      name: name.value.trim(),
      description: description.value.trim(),
    });
    emit('saved', updated);
    message.success('角色信息已保存');
  } catch (error: unknown) {
    message.error(errorMessage(error));
  } finally {
    saving.value = false;
  }
}

async function savePermissions(): Promise<void> {
  saving.value = true;
  try {
    const updated = await setRolePermissions(props.role.id, permissions.value);
    emit('saved', updated);
    message.success(`已保存 ${permissions.value.length} 项权限`);
  } catch (error: unknown) {
    message.error(errorMessage(error));
  } finally {
    saving.value = false;
  }
}

async function saveScopes(): Promise<void> {
  saving.value = true;
  try {
    const updated = await setRoleDataScopes(props.role.id, normalizeScopes(scopes.value));
    emit('saved', updated);
    message.success('数据范围已保存');
  } catch (error: unknown) {
    message.error(errorMessage(error));
  } finally {
    saving.value = false;
  }
}

async function savePolicies(): Promise<void> {
  saving.value = true;
  try {
    const updated = await setRoleFieldPolicies(props.role.id, policies.value);
    emit('saved', updated);
    message.success('字段策略已保存');
  } catch (error: unknown) {
    message.error(errorMessage(error));
  } finally {
    saving.value = false;
  }
}

function openClone(): void {
  cloneName.value = `${props.role.name} 副本`;
  cloneCode.value = slugifyCode(`${props.role.code}_copy`);
  cloneOpen.value = true;
}

async function cloneRole(): Promise<void> {
  saving.value = true;
  try {
    const created = await createRole({
      code: cloneCode.value.trim(),
      name: cloneName.value.trim(),
      description: props.role.description,
    });
    if (props.role.permissions.length > 0) {
      await setRolePermissions(created.id, props.role.permissions);
    }
    if (props.role.data_scopes.length > 0) {
      await setRoleDataScopes(created.id, props.role.data_scopes);
    }
    if (props.role.field_policies.length > 0) {
      await setRoleFieldPolicies(created.id, props.role.field_policies);
    }
    const detail = await getRole(created.id);
    cloneOpen.value = false;
    emit('cloned', detail);
    message.success('角色副本已创建');
  } catch (error: unknown) {
    message.error(errorMessage(error));
  } finally {
    saving.value = false;
  }
}

async function removeRole(): Promise<void> {
  saving.value = true;
  try {
    await deleteRole(props.role.id);
    message.success('角色已删除');
    emit('deleted');
  } catch (error: unknown) {
    message.error(errorMessage(error));
  } finally {
    saving.value = false;
  }
}

function roleTag(role: RoleDetail): string {
  return role.is_system ? '内置只读' : '可编辑';
}
</script>

<template>
  <div class="role-editor">
    <header class="role-editor__head">
      <div>
        <p class="eyebrow">ROLE / {{ role.code }}</p>
        <h2>{{ role.name }}</h2>
        <p class="role-editor__desc">{{ role.description || '暂无描述' }}</p>
      </div>
      <div class="role-editor__meta">
        <span class="tag">{{ roleTag(role) }}</span>
        <span class="tag">{{ role.user_count }} 名用户</span>
        <Button size="small" @click="openClone">复制</Button>
        <Popconfirm
          v-if="!role.is_system && canManage"
          title="删除该角色？仅未分配用户时可删除。"
          ok-text="删除"
          cancel-text="取消"
          @confirm="removeRole"
        >
          <Button size="small" danger :loading="saving">删除</Button>
        </Popconfirm>
      </div>
    </header>

    <div v-if="role.is_system" class="role-editor__notice">
      内置角色只读。点击“复制”创建一个可细调的角色副本。
    </div>

    <section class="identity-card">
      <div class="identity-grid">
        <label>
          <span>名称</span>
          <Input v-model:value="name" :disabled="readOnly" :maxlength="64" />
        </label>
        <label>
          <span>描述</span>
          <Input v-model:value="description" :disabled="readOnly" :maxlength="255" />
        </label>
      </div>
      <Button v-if="!readOnly" size="small" :loading="saving" @click="saveIdentity">保存名称</Button>
    </section>

    <nav class="section-switch" role="tablist">
      <button
        v-for="section in [
          { key: 'permissions', label: `权限 · ${permissions.length}` },
          { key: 'scopes', label: `数据范围 · ${scopes.length}` },
          { key: 'fields', label: `字段策略 · ${policies.length}` },
        ]"
        :key="section.key"
        type="button"
        :class="{ 'is-active': activeSection === section.key }"
        @click="activeSection = section.key as 'permissions' | 'scopes' | 'fields'"
      >
        {{ section.label }}
      </button>
    </nav>

    <section v-if="activeSection === 'permissions'" class="section-card">
      <div class="section-toolbar">
        <Input
          v-model:value="permissionSearch"
          allow-clear
          placeholder="搜索权限码或名称"
          style="max-width: 280px"
        />
        <Button
          v-if="!readOnly"
          type="primary"
          size="small"
          :loading="saving"
          @click="savePermissions"
        >
          保存权限
        </Button>
      </div>

      <div class="permission-groups">
        <div v-for="group in filteredGroups" :key="group.prefix" class="permission-group">
          <div class="permission-group__head">
            <Checkbox
              :checked="groupChecked(group.prefix)"
              :indeterminate="groupIndeterminate(group.prefix)"
              :disabled="readOnly"
              @change="(event) => onGroupToggle(group.prefix, Boolean(event.target.checked))"
            >
              {{ permissionGroupLabel(group.prefix) }}
            </Checkbox>
            <small>{{ permissionGroupLabel(group.prefix) }} · {{ group.items.length }}</small>
          </div>
          <div class="permission-items">
            <label
              v-for="item in group.items"
              :key="item.code"
              class="permission-item"
              :class="{ 'is-child': item.parent_code }"
            >
              <Checkbox
                :checked="selectedSet.has(item.code)"
                :disabled="readOnly"
                @change="(event) => onPermissionToggle(item.code, Boolean(event.target.checked))"
              />
              <span class="permission-item__name">{{ item.name }}</span>
              <code>{{ item.code }}</code>
              <em>{{ item.type }}</em>
            </label>
          </div>
        </div>
      </div>
    </section>

    <section v-else-if="activeSection === 'scopes'" class="section-card">
      <div class="section-toolbar">
        <div class="scope-add">
          <Select
            v-model:value="newScopeResource"
            :options="scopeResourceOptions"
            show-search
            option-filter-prop="label"
            placeholder="添加数据范围资源"
            style="min-width: 260px"
          />
          <Button size="small" :disabled="!newScopeResource" @click="addScope">添加</Button>
        </div>
        <Button
          v-if="!readOnly"
          type="primary"
          size="small"
          :loading="saving"
          @click="saveScopes"
        >
          保存数据范围
        </Button>
      </div>

      <div v-if="scopes.length" class="scope-list">
        <div v-for="scope in scopes" :key="scope.resource" class="scope-row">
          <div class="scope-row__resource">
            <strong>{{ resourceLabel(scope.resource) }}</strong>
            <code>{{ scope.resource }}</code>
          </div>
          <Select
            v-model:value="scope.scope_type"
            :disabled="readOnly"
            :options="[
              { value: 'ALL', label: '全部' },
              { value: 'CUSTOM', label: '自定义' },
            ]"
            style="width: 100px"
          />
          <div v-if="scope.scope_type === 'CUSTOM'" class="scope-row__ids">
            <Select
              v-if="scopeKind(scope.resource) === 'warehouse'"
              v-model:value="scope.warehouse_ids"
              mode="multiple"
              :options="warehouseOptions"
              :disabled="readOnly"
              placeholder="选择仓库"
              option-filter-prop="label"
              style="min-width: 240px"
            />
            <Select
              v-else-if="scopeKind(scope.resource) === 'partner'"
              v-model:value="scope.partner_ids"
              mode="multiple"
              :options="partnerOptions"
              :disabled="readOnly"
              placeholder="选择客户/供应商"
              option-filter-prop="label"
              style="min-width: 240px"
            />
            <Select
              v-else
              v-model:value="scope.account_ids"
              mode="multiple"
              :options="accountOptions"
              :disabled="readOnly"
              placeholder="选择资金账户"
              option-filter-prop="label"
              style="min-width: 240px"
            />
          </div>
          <Button
            v-if="!readOnly"
            type="text"
            danger
            size="small"
            @click="removeScope(scope.resource)"
          >
            移除
          </Button>
        </div>
      </div>
      <p v-else class="empty-note">尚未配置数据范围；未配置等于不限制。</p>
    </section>

    <section v-else class="section-card">
      <div class="section-toolbar">
        <div class="scope-add">
          <Select
            v-model:value="newPolicyResource"
            :options="catalog.resources.map((item) => ({ value: item.resource, label: `${item.label} · ${item.resource}` }))"
            show-search
            option-filter-prop="label"
            placeholder="资源"
            style="min-width: 220px"
          />
          <Select
            v-model:value="newPolicyField"
            :options="fieldOptions(newPolicyResource)"
            show-search
            option-filter-prop="label"
            placeholder="字段"
            style="min-width: 180px"
          />
          <Button size="small" :disabled="!newPolicyResource" @click="addPolicy">添加</Button>
        </div>
        <Button
          v-if="!readOnly"
          type="primary"
          size="small"
          :loading="saving"
          @click="savePolicies"
        >
          保存字段策略
        </Button>
      </div>

      <div v-if="policies.length" class="policy-list">
        <div v-for="(policy, index) in policies" :key="policyKey(policy)" class="policy-row">
          <code>{{ policy.resource }}</code>
          <span>{{ policy.field_key }}</span>
          <Select
            v-model:value="policy.access"
            :disabled="readOnly"
            :options="[
              { value: 'VISIBLE', label: '可见' },
              { value: 'MASKED', label: '脱敏' },
              { value: 'HIDDEN', label: '隐藏' },
            ]"
            style="width: 96px"
          />
          <Button v-if="!readOnly" type="text" danger size="small" @click="removePolicy(index)">
            移除
          </Button>
        </div>
      </div>
      <p v-else class="empty-note">尚未配置字段策略；未配置等于可见。</p>
    </section>

    <div v-if="cloneOpen" class="clone-mask" @click.self="cloneOpen = false">
      <div class="clone-card">
        <h3>复制角色</h3>
        <label>
          <span>角色编码</span>
          <Input v-model:value="cloneCode" />
        </label>
        <label>
          <span>角色名称</span>
          <Input v-model:value="cloneName" />
        </label>
        <div class="clone-actions">
          <Button @click="cloneOpen = false">取消</Button>
          <Button type="primary" :loading="saving" @click="cloneRole">创建副本</Button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped src="./roleAdmin.css"></style>
