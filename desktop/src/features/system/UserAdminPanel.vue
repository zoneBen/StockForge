<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { Button, Checkbox, Input, message } from 'ant-design-vue';
import {
  createUser,
  errorMessage,
  listUsers,
  resetUserPassword,
  setUserRoles,
  updateUser,
} from '@/api/client';
import { formatDateTime } from '@/utils/date';
import type { RoleSummary, UserAdmin } from '@/api/types';

const props = defineProps<{
  roles: RoleSummary[];
  canManage: boolean;
}>();

const PAGE_SIZE = 20;
const users = ref<UserAdmin[]>([]);
const total = ref(0);
const page = ref(1);
const query = ref('');
const loading = ref(false);
const error = ref<string | null>(null);
const saving = ref(false);

const createOpen = ref(false);
const createLogin = ref('');
const createName = ref('');
const createPassword = ref('');
const createRoles = ref<string[]>([]);

const rolesUser = ref<UserAdmin | null>(null);
const roleSelection = ref<string[]>([]);
const passwordUser = ref<UserAdmin | null>(null);
const newPassword = ref('');

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

async function load(): Promise<void> {
  loading.value = true;
  error.value = null;
  try {
    const result = await listUsers({ q: query.value, page: page.value, pageSize: PAGE_SIZE });
    users.value = result.items;
    total.value = result.total;
  } catch (loadError: unknown) {
    error.value = errorMessage(loadError);
  } finally {
    loading.value = false;
  }
}

function openCreate(): void {
  createLogin.value = '';
  createName.value = '';
  createPassword.value = '';
  createRoles.value = [];
  createOpen.value = true;
}

async function submitCreate(): Promise<void> {
  if (!createLogin.value.trim() || !createName.value.trim() || createPassword.value.length < 8) {
    message.warning('请填写登录名、显示名，密码至少 8 位');
    return;
  }
  saving.value = true;
  try {
    await createUser({
      login_name: createLogin.value.trim(),
      display_name: createName.value.trim(),
      password: createPassword.value,
      role_ids: createRoles.value,
    });
    createOpen.value = false;
    message.success('用户已创建；首次登录需修改密码');
    await load();
  } catch (createError: unknown) {
    message.error(errorMessage(createError));
  } finally {
    saving.value = false;
  }
}

function openRoles(user: UserAdmin): void {
  rolesUser.value = user;
  roleSelection.value = user.roles.map((role) => role.id);
}

async function saveRoles(): Promise<void> {
  if (!rolesUser.value) {
    return;
  }
  saving.value = true;
  try {
    await setUserRoles(rolesUser.value.id, roleSelection.value);
    rolesUser.value = null;
    message.success('角色已更新，下一次请求生效');
    await load();
  } catch (saveError: unknown) {
    message.error(errorMessage(saveError));
  } finally {
    saving.value = false;
  }
}

function openPassword(user: UserAdmin): void {
  passwordUser.value = user;
  newPassword.value = '';
}

async function submitPassword(): Promise<void> {
  if (!passwordUser.value || newPassword.value.length < 8) {
    message.warning('密码至少 8 位');
    return;
  }
  saving.value = true;
  try {
    await resetUserPassword(passwordUser.value.id, newPassword.value);
    passwordUser.value = null;
    message.success('密码已重置，用户下次登录需改密');
    await load();
  } catch (resetError: unknown) {
    message.error(errorMessage(resetError));
  } finally {
    saving.value = false;
  }
}

async function toggleStatus(user: UserAdmin): Promise<void> {
  saving.value = true;
  try {
    await updateUser(user.id, {
      display_name: user.display_name,
      status: user.status === 1 ? 2 : 1,
    });
    message.success(user.status === 1 ? '账号已停用' : '账号已启用');
    await load();
  } catch (statusError: unknown) {
    message.error(errorMessage(statusError));
  } finally {
    saving.value = false;
  }
}

function roleNames(user: UserAdmin): string {
  return user.roles.length ? user.roles.map((role) => role.name).join('、') : '未分配';
}

function onSearch(): void {
  page.value = 1;
  void load();
}

function changePage(next: number): void {
  page.value = Math.min(totalPages.value, Math.max(1, next));
  void load();
}

onMounted(load);
</script>

<template>
  <section class="user-panel">
    <div class="user-toolbar">
      <Input
        v-model:value="query"
        allow-clear
        placeholder="搜索登录名或显示名"
        style="max-width: 280px"
        @press-enter="onSearch"
      />
      <Button size="small" :loading="loading" @click="onSearch">搜索</Button>
      <span class="user-toolbar__spacer" />
      <Button v-if="canManage" type="primary" size="small" @click="openCreate">新建用户</Button>
    </div>

    <p v-if="error" class="load-error">
      {{ error }}
      <button type="button" @click="load">重试</button>
    </p>

    <div class="user-table">
      <div class="user-row user-row--head">
        <span>登录名</span>
        <span>显示名</span>
        <span>角色</span>
        <span>状态</span>
        <span>最后登录</span>
        <span>操作</span>
      </div>
      <div v-for="user in users" :key="user.id" class="user-row">
        <span class="mono">{{ user.login_name }}</span>
        <span>{{ user.display_name }}</span>
        <span class="user-roles">{{ roleNames(user) }}</span>
        <span>
          <em class="status-pill" :class="user.status === 1 ? 'status-pill--ok' : 'status-pill--warn'">
            {{ user.status === 1 ? '正常' : '停用' }}
          </em>
          <em v-if="user.must_change_password" class="status-pill status-pill--info">待改密</em>
        </span>
        <span class="mono user-last">{{ user.last_login_at ? formatDateTime(user.last_login_at) : '—' }}</span>
        <span class="user-actions">
          <button v-if="canManage" type="button" @click="openRoles(user)">角色</button>
          <button v-if="canManage" type="button" @click="openPassword(user)">重置密码</button>
          <button
            v-if="canManage"
            type="button"
            :class="{ 'is-danger': user.status === 1 }"
            @click="toggleStatus(user)"
          >
            {{ user.status === 1 ? '停用' : '启用' }}
          </button>
        </span>
      </div>
      <p v-if="!loading && users.length === 0" class="empty-note">没有匹配的用户。</p>
    </div>

    <div class="user-pager">
      <span>共 {{ total }} 个用户</span>
      <Button size="small" :disabled="page <= 1" @click="changePage(page - 1)">上一页</Button>
      <span>{{ page }} / {{ totalPages }}</span>
      <Button size="small" :disabled="page >= totalPages" @click="changePage(page + 1)">下一页</Button>
    </div>

    <div v-if="createOpen" class="modal-mask" @click.self="createOpen = false">
      <div class="modal-card">
        <h3>新建用户</h3>
        <label>
          <span>登录名</span>
          <Input v-model:value="createLogin" placeholder="3-64 位字母/数字/._-" />
        </label>
        <label>
          <span>显示名</span>
          <Input v-model:value="createName" />
        </label>
        <label>
          <span>初始密码</span>
          <Input v-model:value="createPassword" type="password" placeholder="至少 8 位" />
        </label>
        <div class="role-checks">
          <span>角色</span>
          <label v-for="role in props.roles" :key="role.id" class="role-check">
            <Checkbox
              :checked="createRoles.includes(role.id)"
              @change="(event) => {
                const next = new Set(createRoles);
                if (event.target.checked) next.add(role.id); else next.delete(role.id);
                createRoles = Array.from(next);
              }"
            />
            {{ role.name }}
          </label>
        </div>
        <div class="modal-actions">
          <Button @click="createOpen = false">取消</Button>
          <Button type="primary" :loading="saving" @click="submitCreate">创建</Button>
        </div>
      </div>
    </div>

    <div v-if="rolesUser" class="modal-mask" @click.self="rolesUser = null">
      <div class="modal-card">
        <h3>调整角色 · {{ rolesUser.display_name }}</h3>
        <div class="role-checks">
          <label v-for="role in props.roles" :key="role.id" class="role-check">
            <Checkbox
              :checked="roleSelection.includes(role.id)"
              @change="(event) => {
                const next = new Set(roleSelection);
                if (event.target.checked) next.add(role.id); else next.delete(role.id);
                roleSelection = Array.from(next);
              }"
            />
            {{ role.name }} <code>{{ role.code }}</code>
          </label>
        </div>
        <div class="modal-actions">
          <Button @click="rolesUser = null">取消</Button>
          <Button type="primary" :loading="saving" @click="saveRoles">保存</Button>
        </div>
      </div>
    </div>

    <div v-if="passwordUser" class="modal-mask" @click.self="passwordUser = null">
      <div class="modal-card">
        <h3>重置密码 · {{ passwordUser.login_name }}</h3>
        <label>
          <span>新密码</span>
          <Input v-model:value="newPassword" type="password" placeholder="至少 8 位" />
        </label>
        <p class="modal-note">重置后该用户所有会话失效，下次登录必须修改密码。</p>
        <div class="modal-actions">
          <Button @click="passwordUser = null">取消</Button>
          <Button type="primary" :loading="saving" @click="submitPassword">重置</Button>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped src="./roleAdmin.css"></style>
