<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { invoke } from '@tauri-apps/api/core';
import PageHeader from '@/components/PageHeader.vue';
import {
  approveLicenseClient,
  blockLicenseClient,
  exportLicense,
  getLicenseMachine,
  getLicenseStatus,
  importLicense,
  listLicenseClients,
  refreshLicense,
  restoreLicenseClient,
} from '@/api/client';
import type {
  LicenseClient,
  LicenseMachineInfo,
  LicenseStatus,
} from '@/api/types';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { describeError } from '@/utils/errors';
import { isTauriRuntime } from '@/api/transport';

type ClientFilter = 'ALL' | 'PENDING' | 'APPROVED' | 'BLOCKED';

const capabilities = useCapabilitiesStore();
const canView = computed(() => capabilities.can('system.license.view'));
const canManage = computed(() => capabilities.can('system.license.manage'));

const status = ref<LicenseStatus | null>(null);
const machine = ref<LicenseMachineInfo | null>(null);
const clients = ref<LicenseClient[]>([]);
const filter = ref<ClientFilter>('ALL');
const loading = ref(false);
const busy = ref<string | null>(null);
const loadError = ref<string | null>(null);
const actionError = ref<string | null>(null);
const actionNote = ref<string | null>(null);
const fileInput = ref<HTMLInputElement | null>(null);

const filteredClients = computed(() => {
  if (filter.value === 'ALL') {
    return clients.value;
  }
  return clients.value.filter((client) => client.status === filter.value);
});

const statusTone = computed(() => {
  const state = status.value?.state;
  if (state === 'VALID') return 'ok';
  if (state === 'MISSING') return 'warn';
  return 'danger';
});

const stateLabel = computed(() => {
  const map: Record<string, string> = {
    VALID: '授权有效',
    MISSING: '未导入授权',
    EXPIRED: '授权已过期',
    NOT_YET_VALID: '授权尚未生效',
    MACHINE_MISMATCH: '机器码不匹配',
    INVALID: '授权文件无效',
    UNTRUSTED_KEY: '签发密钥不受信任',
    BAD_SIGNATURE: '签名校验失败',
    CORE_ERROR: '校验组件异常',
  };
  return map[status.value?.state ?? ''] ?? '未知状态';
});

const editionLabel = computed(() =>
  status.value?.edition === 'multi' ? '多机版' : '单机版',
);

const expiryLabel = computed(() => {
  const expires = status.value?.expires_at;
  if (!expires) return '永久有效';
  return new Date(expires * 1000).toLocaleDateString('zh-CN');
});

const machineShort = computed(() => {
  const code = status.value?.machine_code ?? '';
  if (code.length <= 24) return code;
  return `${code.slice(0, 16)}…${code.slice(-8)}`;
});

const moduleLabels = computed(() => {
  const modules = status.value?.modules ?? [];
  const out: string[] = [];
  if (modules.includes('multi_machine')) out.push('多机 / 局域网');
  if (modules.includes('mobile_app')) out.push('手机 APP');
  return out.length > 0 ? out : ['基础功能'];
});

const counts = computed(() => status.value?.counts ?? {
  desktop_approved: 0,
  mobile_approved: 0,
  desktop_pending: 0,
  mobile_pending: 0,
});

const limits = computed(() => status.value?.limits ?? {
  desktop_clients: 0,
  mobile_clients: 0,
});

const filterTabs: readonly { key: ClientFilter; label: string }[] = [
  { key: 'ALL', label: '全部' },
  { key: 'PENDING', label: '待授信' },
  { key: 'APPROVED', label: '已授信' },
  { key: 'BLOCKED', label: '已移除' },
];

onMounted(() => {
  if (canView.value) {
    void reload();
  }
});

async function reload(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    const [nextStatus, nextMachine, nextClients] = await Promise.all([
      getLicenseStatus(),
      getLicenseMachine(),
      listLicenseClients(),
    ]);
    status.value = nextStatus;
    machine.value = nextMachine;
    clients.value = nextClients.items;
  } catch (error: unknown) {
    loadError.value = describeError(error).message;
  } finally {
    loading.value = false;
  }
}

async function runAction(key: string, action: () => Promise<void>): Promise<void> {
  busy.value = key;
  actionError.value = null;
  actionNote.value = null;
  try {
    await action();
    await reload();
  } catch (error: unknown) {
    actionError.value = describeError(error).message;
  } finally {
    busy.value = null;
  }
}

function openFilePicker(): void {
  fileInput.value?.click();
}

async function onLicenseFile(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;
  await runAction('import', async () => {
    const data = new Uint8Array(await file.arrayBuffer());
    await importLicense(bytesToBase64(data));
    actionNote.value = `已导入授权文件 ${file.name}`;
  });
}

async function downloadLicense(): Promise<void> {
  await runAction('export', async () => {
    const result = await exportLicense();
    await saveArtifact(result.file_name, result.license_base64);
    actionNote.value = actionNote.value || '授权文件已导出';
  });
}

async function refreshFromDisk(): Promise<void> {
  await runAction('refresh', async () => {
    status.value = await refreshLicense();
    actionNote.value = '已重新读取授权文件';
  });
}

async function copyMachineCode(): Promise<void> {
  const code = status.value?.machine_code;
  if (!code) return;
  try {
    await navigator.clipboard.writeText(code);
    actionNote.value = '机器码已复制';
  } catch {
    actionError.value = '复制失败，请手动选择机器码';
  }
}

async function downloadMachineCode(): Promise<void> {
  const info = machine.value;
  if (!info) return;
  // Export the raw profile (machine_id / components), not the wrapper DTO:
  // the standalone issuer parses profile.machine_id directly.
  const profile = info.profile ?? info;
  const payload = JSON.stringify(profile, null, 2);
  await saveArtifact(
    'stockforge-machine.json',
    bytesToBase64(new TextEncoder().encode(payload)),
  );
  actionNote.value = actionNote.value || '机器码文件已导出，可发送给授权签发方';
}

async function saveArtifact(name: string, base64: string): Promise<void> {
  if (isTauriRuntime()) {
    const path = await invoke<string | null>('save_license_artifact', {
      suggestedName: name,
      contentBase64: base64,
    });
    if (path) {
      actionNote.value = `已保存到 ${path}`;
    }
    return;
  }
  downloadBytes(base64ToBytes(base64), name, 'application/octet-stream');
}

async function approveClient(client: LicenseClient): Promise<void> {
  await runAction(`approve-${client.id}`, async () => {
    await approveLicenseClient(client.id);
    actionNote.value = `已授信客户端 ${client.name || client.client_id}`;
  });
}

async function blockClient(client: LicenseClient): Promise<void> {
  if (!window.confirm('移除后该客户端将无法再次连接，确定继续？')) {
    return;
  }
  await runAction(`block-${client.id}`, async () => {
    await blockLicenseClient(client.id);
    actionNote.value = `已移除客户端 ${client.name || client.client_id}`;
  });
}

async function restoreClient(client: LicenseClient): Promise<void> {
  await runAction(`restore-${client.id}`, async () => {
    await restoreLicenseClient(client.id);
    actionNote.value = '已恢复到待授信列表，请重新授信';
  });
}

function statusLabel(value: string): string {
  const map: Record<string, string> = {
    PENDING: '待授信',
    APPROVED: '已授信',
    BLOCKED: '已移除',
  };
  return map[value] ?? value;
}

function typeLabel(value: string): string {
  return value === 'mobile' ? '手机 APP' : '桌面客户端';
}

function shortClientId(value: string): string {
  if (value.length <= 16) return value;
  return `${value.slice(0, 8)}…${value.slice(-6)}`;
}

function formatTime(value?: string): string {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '—';
  return date.toLocaleString('zh-CN');
}

function bytesToBase64(bytes: Uint8Array): string {
  let binary = '';
  const chunk = 0x8000;
  for (let index = 0; index < bytes.length; index += chunk) {
    binary += String.fromCharCode(...bytes.subarray(index, index + chunk));
  }
  return btoa(binary);
}

function base64ToBytes(value: string): Uint8Array {
  const binary = atob(value);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) {
    bytes[index] = binary.charCodeAt(index);
  }
  return bytes;
}

function downloadBytes(bytes: Uint8Array, name: string, type: string): void {
  const buffer = new ArrayBuffer(bytes.byteLength);
  new Uint8Array(buffer).set(bytes);
  const blob = new Blob([buffer], { type });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = name;
  anchor.click();
  URL.revokeObjectURL(url);
}
</script>

<template>
  <section class="workspace-page license-page">
    <PageHeader
      eyebrow="SYSTEM / LICENSE"
      title="授权管理"
      description="查看机器码、导入授权文件，并管理已连接的桌面客户端与手机 APP。授权内容由签发密钥签名，服务端只接受受信任的授权文件。"
    />

    <p v-if="!canView" class="license-banner license-banner--danger">
      当前账号没有查看授权管理的权限。
    </p>

    <template v-else>
      <p v-if="loadError" class="license-banner license-banner--danger">{{ loadError }}</p>
      <p v-if="actionError" class="license-banner license-banner--danger">{{ actionError }}</p>
      <p v-if="actionNote" class="license-banner license-banner--ok">{{ actionNote }}</p>

      <div class="license-grid">
        <section class="license-card license-card--status" :class="`is-${statusTone}`">
          <div class="license-card-head">
            <div>
              <span class="license-eyebrow">LICENSE STATE</span>
              <h2>{{ stateLabel }}</h2>
            </div>
            <span class="license-pill" :class="`is-${statusTone}`">{{ editionLabel }}</span>
          </div>

          <p v-if="status?.message && !status.valid" class="license-message">
            {{ status.message }}
          </p>

          <dl class="license-facts">
            <div>
              <dt>客户</dt>
              <dd>{{ status?.customer || '—' }}</dd>
            </div>
            <div>
              <dt>授权编号</dt>
              <dd class="mono">{{ status?.license_id || '—' }}</dd>
            </div>
            <div>
              <dt>有效期至</dt>
              <dd>{{ expiryLabel }}</dd>
            </div>
            <div>
              <dt>硬件绑定</dt>
              <dd>
                {{ status?.machine_mode === 'strict' ? '严格机器码' : status?.machine_mode === 'flexible' ? '弹性匹配' : '未绑定' }}
                <span v-if="status?.machine_mode !== 'none' && status?.valid" class="license-score">
                  {{ (status.machine_score_bp / 100).toFixed(0) }}%
                </span>
              </dd>
            </div>
            <div class="license-facts-wide">
              <dt>授权模块</dt>
              <dd>
                <span v-for="module in moduleLabels" :key="module" class="license-tag">{{ module }}</span>
              </dd>
            </div>
          </dl>

          <div class="license-counts">
            <div>
              <span>桌面已授信</span>
              <strong>{{ counts.desktop_approved }}<small>/ {{ limits.desktop_clients }}</small></strong>
            </div>
            <div>
              <span>手机已授信</span>
              <strong>{{ counts.mobile_approved }}<small>/ {{ limits.mobile_clients }}</small></strong>
            </div>
            <div>
              <span>待授信</span>
              <strong>{{ counts.desktop_pending + counts.mobile_pending }}</strong>
            </div>
          </div>
        </section>

        <section class="license-card">
          <div class="license-card-head">
            <div>
              <span class="license-eyebrow">MACHINE CODE</span>
              <h2>本机机器码</h2>
            </div>
            <span class="license-os">{{ status?.machine_os }} · {{ status?.machine_arch }}</span>
          </div>
          <p class="license-hint">
            将机器码文件发送给授权签发方，签发时会绑定到这台服务器。更换服务器或主板后需要重新签发。
          </p>
          <code class="license-machine" :title="status?.machine_code">{{ machineShort }}</code>
          <div class="license-actions">
            <button type="button" class="license-btn" @click="copyMachineCode">复制机器码</button>
            <button type="button" class="license-btn" @click="downloadMachineCode">导出机器码文件</button>
          </div>
        </section>
      </div>

      <section class="license-card license-card--actions">
        <div class="license-card-head">
          <div>
            <span class="license-eyebrow">LICENSE OPERATIONS</span>
            <h2>授权文件</h2>
          </div>
          <span v-if="status?.core_pinned" class="license-os">Sigil Core 已固定</span>
        </div>
        <p class="license-hint">
          当前授权文件保存在服务器 <code>data/license/license.sigil</code>。导入前会校验签名、有效期、机器码和产品标识，校验失败不会覆盖现有授权。
        </p>
        <div class="license-actions">
          <input
            ref="fileInput"
            type="file"
            accept=".sigil,application/octet-stream"
            class="license-file-input"
            @change="onLicenseFile"
          />
          <button
            type="button"
            class="license-btn license-btn--primary"
            :disabled="!canManage || busy === 'import'"
            @click="openFilePicker"
          >
            {{ busy === 'import' ? '导入中…' : '导入授权文件' }}
          </button>
          <button
            type="button"
            class="license-btn"
            :disabled="busy === 'export'"
            @click="downloadLicense"
          >
            导出当前授权
          </button>
          <button
            type="button"
            class="license-btn"
            :disabled="!canManage || busy === 'refresh'"
            @click="refreshFromDisk"
          >
            重新读取
          </button>
        </div>
        <p v-if="!canManage" class="license-hint license-hint--muted">
          当前账号只有查看权限，导入授权和授信客户端需要「导入授权与授信客户端」权限。
        </p>
      </section>

      <section class="license-card license-card--clients">
        <div class="license-card-head">
          <div>
            <span class="license-eyebrow">CONNECTED CLIENTS</span>
            <h2>已连接客户端</h2>
          </div>
          <button type="button" class="license-btn license-btn--ghost" :disabled="loading" @click="reload">
            {{ loading ? '刷新中…' : '刷新' }}
          </button>
        </div>

        <div class="license-tabs">
          <button
            v-for="tab in filterTabs"
            :key="tab.key"
            type="button"
            class="license-tab"
            :class="{ 'is-active': filter === tab.key }"
            @click="filter = tab.key"
          >
            {{ tab.label }}
          </button>
          <span class="license-tab-count">{{ filteredClients.length }} 个</span>
        </div>

        <div class="license-table-wrap">
          <table class="license-table">
            <thead>
              <tr>
                <th>客户端</th>
                <th>类型</th>
                <th>状态</th>
                <th>最近连接</th>
                <th>IP</th>
                <th>版本</th>
                <th class="align-right">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="filteredClients.length === 0">
                <td colspan="7" class="license-empty">暂无客户端记录</td>
              </tr>
              <tr v-for="client in filteredClients" :key="client.id">
                <td>
                  <strong class="license-client-name">{{ client.name || '未命名客户端' }}</strong>
                  <span class="license-client-id mono" :title="client.client_id">
                    {{ shortClientId(client.client_id) }}
                  </span>
                </td>
                <td>{{ typeLabel(client.type) }}</td>
                <td>
                  <span class="license-state" :class="`is-${client.status.toLowerCase()}`">
                    {{ statusLabel(client.status) }}
                  </span>
                </td>
                <td>{{ formatTime(client.last_seen_at) }}</td>
                <td class="mono">{{ client.last_ip || '—' }}</td>
                <td>{{ client.app_version || '—' }}<span v-if="client.os" class="license-os"> · {{ client.os }}</span></td>
                <td class="align-right">
                  <button
                    v-if="client.status === 'PENDING'"
                    type="button"
                    class="license-btn license-btn--small license-btn--primary"
                    :disabled="!canManage || busy === `approve-${client.id}`"
                    @click="approveClient(client)"
                  >
                    授信
                  </button>
                  <button
                    v-if="client.status !== 'BLOCKED'"
                    type="button"
                    class="license-btn license-btn--small license-btn--danger"
                    :disabled="!canManage || busy === `block-${client.id}`"
                    @click="blockClient(client)"
                  >
                    移除
                  </button>
                  <button
                    v-if="client.status === 'BLOCKED'"
                    type="button"
                    class="license-btn license-btn--small"
                    :disabled="!canManage || busy === `restore-${client.id}`"
                    @click="restoreClient(client)"
                  >
                    恢复
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <p class="license-hint license-hint--muted">
          客户端首次连接会自动登记为「待授信」，管理员授信后才能登录。服务器本机和全新安装的第一个客户端会自动授信，避免管理员被锁在外面。
        </p>
      </section>
    </template>
  </section>
</template>

<style scoped>
.license-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.license-banner {
  margin: 0;
  padding: 12px 16px;
  border-radius: var(--radius-md);
  font-size: 0.78rem;
  line-height: 1.6;
}

.license-banner--danger {
  border: 1px solid color-mix(in oklab, #d9534f 40%, var(--line));
  background: color-mix(in oklab, #d9534f 10%, var(--surface));
  color: #9f2f2c;
}

.license-banner--ok {
  border: 1px solid color-mix(in oklab, #2f9e6f 40%, var(--line));
  background: color-mix(in oklab, #2f9e6f 10%, var(--surface));
  color: #1d6b4b;
}

.license-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr);
  gap: 18px;
}

.license-card {
  padding: 20px 22px;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface);
  box-shadow: var(--shadow-sm);
}

.license-card--status.is-ok {
  border-left: 4px solid #2f9e6f;
}

.license-card--status.is-warn {
  border-left: 4px solid #d9a23b;
}

.license-card--status.is-danger {
  border-left: 4px solid #d9534f;
}

.license-card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.license-card-head h2 {
  margin: 4px 0 0;
  color: var(--ink-strong);
  font-size: 1.05rem;
  font-weight: 650;
}

.license-eyebrow {
  color: var(--ink-muted);
  font-size: 0.62rem;
  font-weight: 700;
  letter-spacing: 0.14em;
}

.license-pill,
.license-os {
  flex: 0 0 auto;
  padding: 4px 10px;
  border-radius: 999px;
  font-size: 0.68rem;
  font-weight: 640;
  background: var(--surface-muted, color-mix(in oklab, var(--ink-muted) 12%, transparent));
  color: var(--ink-muted);
}

.license-pill.is-ok {
  background: color-mix(in oklab, #2f9e6f 16%, transparent);
  color: #1d6b4b;
}

.license-pill.is-warn {
  background: color-mix(in oklab, #d9a23b 18%, transparent);
  color: #8a6114;
}

.license-pill.is-danger {
  background: color-mix(in oklab, #d9534f 16%, transparent);
  color: #9f2f2c;
}

.license-message {
  margin: 12px 0 0;
  color: #9f2f2c;
  font-size: 0.78rem;
  line-height: 1.6;
}

.license-facts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 22px;
  margin: 18px 0 0;
}

.license-facts div {
  min-width: 0;
}

.license-facts-wide {
  grid-column: 1 / -1;
}

.license-facts dt {
  color: var(--ink-muted);
  font-size: 0.66rem;
  letter-spacing: 0.04em;
}

.license-facts dd {
  margin: 4px 0 0;
  color: var(--ink-strong);
  font-size: 0.82rem;
  font-weight: 560;
  overflow-wrap: anywhere;
}

.license-score {
  margin-left: 6px;
  color: #2f9e6f;
  font-size: 0.7rem;
}

.license-tag {
  display: inline-block;
  margin: 0 6px 4px 0;
  padding: 3px 8px;
  border-radius: 6px;
  background: color-mix(in oklab, var(--ink-muted) 12%, transparent);
  color: var(--ink);
  font-size: 0.68rem;
}

.license-counts {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  margin-top: 18px;
  padding-top: 16px;
  border-top: 1px dashed var(--line);
}

.license-counts span {
  display: block;
  color: var(--ink-muted);
  font-size: 0.66rem;
}

.license-counts strong {
  display: block;
  margin-top: 4px;
  color: var(--ink-strong);
  font-size: 1.25rem;
  font-weight: 680;
}

.license-counts small {
  margin-left: 3px;
  color: var(--ink-muted);
  font-size: 0.72rem;
  font-weight: 500;
}

.license-hint {
  margin: 14px 0 0;
  color: var(--ink-muted);
  font-size: 0.72rem;
  line-height: 1.7;
}

.license-hint--muted {
  color: color-mix(in oklab, var(--ink-muted) 80%, transparent);
}

.license-machine {
  display: block;
  margin-top: 16px;
  padding: 14px 16px;
  border: 1px dashed var(--line);
  border-radius: var(--radius-md);
  background: color-mix(in oklab, var(--ink-muted) 6%, transparent);
  color: var(--ink-strong);
  font-family: var(--font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
  font-size: 0.76rem;
  overflow-wrap: anywhere;
}

.license-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 16px;
}

.license-file-input {
  display: none;
}

.license-btn {
  padding: 8px 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
  color: var(--ink);
  font-size: 0.74rem;
  font-weight: 560;
  cursor: pointer;
  transition: border-color 150ms ease, background 150ms ease, color 150ms ease;
}

.license-btn:hover:not(:disabled) {
  border-color: color-mix(in oklab, var(--ink-muted) 40%, var(--line));
  background: color-mix(in oklab, var(--ink-muted) 8%, var(--surface));
}

.license-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.license-btn--primary {
  border-color: transparent;
  background: var(--accent, #c96f2f);
  color: #fff;
}

.license-btn--primary:hover:not(:disabled) {
  background: color-mix(in oklab, var(--accent, #c96f2f) 86%, #000);
}

.license-btn--danger {
  color: #9f2f2c;
}

.license-btn--ghost {
  background: transparent;
}

.license-btn--small {
  padding: 5px 10px;
  font-size: 0.7rem;
}

.license-tabs {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 16px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--line);
}

.license-tab {
  padding: 6px 12px;
  border: 0;
  border-radius: 999px;
  background: transparent;
  color: var(--ink-muted);
  font-size: 0.72rem;
  cursor: pointer;
}

.license-tab.is-active {
  background: color-mix(in oklab, var(--ink-muted) 12%, transparent);
  color: var(--ink-strong);
  font-weight: 620;
}

.license-tab-count {
  margin-left: auto;
  color: var(--ink-muted);
  font-size: 0.68rem;
}

.license-table-wrap {
  margin-top: 8px;
  overflow-x: auto;
}

.license-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.74rem;
}

.license-table th {
  padding: 10px 12px;
  border-bottom: 1px solid var(--line);
  color: var(--ink-muted);
  font-size: 0.66rem;
  font-weight: 620;
  text-align: left;
  white-space: nowrap;
}

.license-table td {
  padding: 12px;
  border-bottom: 1px solid color-mix(in oklab, var(--line) 70%, transparent);
  color: var(--ink);
  vertical-align: top;
}

.license-table tbody tr:hover {
  background: color-mix(in oklab, var(--ink-muted) 4%, transparent);
}

.license-table .align-right {
  text-align: right;
  white-space: nowrap;
}

.license-client-name {
  display: block;
  color: var(--ink-strong);
  font-weight: 600;
}

.license-client-id {
  display: block;
  margin-top: 3px;
  color: var(--ink-muted);
  font-size: 0.66rem;
}

.license-state {
  display: inline-block;
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 0.66rem;
  font-weight: 620;
}

.license-state.is-approved {
  background: color-mix(in oklab, #2f9e6f 16%, transparent);
  color: #1d6b4b;
}

.license-state.is-pending {
  background: color-mix(in oklab, #d9a23b 18%, transparent);
  color: #8a6114;
}

.license-state.is-blocked {
  background: color-mix(in oklab, #d9534f 16%, transparent);
  color: #9f2f2c;
}

.license-empty {
  padding: 28px 12px;
  color: var(--ink-muted);
  text-align: center;
}

@media (max-width: 1080px) {
  .license-grid {
    grid-template-columns: 1fr;
  }
}
</style>
