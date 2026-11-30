<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue';
import {
  BACKUP_AUTO_SAVE_KEY,
  BACKUP_DIR_KEY,
  BACKUP_SAVED_KEY,
  DEFAULT_BACKUP_DIR,
  DEFAULT_BACKUP_POLICIES,
  backupKindFromName,
  backupKindLabel,
  downloadBackup,
  findNewArchives,
  getBackupStatus,
  getLatestBackups,
  listBackupPolicies,
  listBackupRuns,
  listBackups,
  mergeSavedBackup,
  parseSavedBackups,
  saveBackupToFile,
  savedArchiveKey,
  startBackupRun,
  updateBackupPolicies,
  validateBackupPolicy,
  type BackupArchive,
  type BackupInfo,
  type BackupKind,
  type BackupPolicy,
  type BackupPolicyDraft,
  type BackupPolicyKind,
  type BackupRun,
  type BackupSchedule,
  type BackupStatus,
  type LatestBackups,
  type RestoreResult,
} from '@/api/backups';
import { formatFileSize } from '@/api/files';
import { isTauriRuntime } from '@/api/transport';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { describeError } from '@/utils/errors';
import BackupPolicyCard from './BackupPolicyCard.vue';
import BackupRestorePanel from './BackupRestorePanel.vue';

type TabKey = 'overview' | 'policy' | 'restore' | 'runs';

const capabilities = useCapabilitiesStore();
const canView = computed(() => capabilities.can('system.backup.view'));
const canManage = computed(() => capabilities.can('system.backup.manage'));
const tauri = isTauriRuntime();

const tabs: readonly { key: TabKey; label: string }[] = [
  { key: 'overview', label: '概览' },
  { key: 'policy', label: '备份策略' },
  { key: 'restore', label: '还原' },
  { key: 'runs', label: '运行记录' },
];

const runKindOptions: readonly { value: BackupKind; label: string }[] = [
  { value: 'DB', label: '数据库' },
  { value: 'FILES', label: '文件' },
  { value: 'BOTH', label: '全部' },
];

const weekdayOptions = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];
const scheduleOptions: readonly { value: BackupSchedule; label: string }[] = [
  { value: 'HOURLY', label: '每小时' },
  { value: 'DAILY', label: '每天' },
  { value: 'WEEKLY', label: '每周' },
];

const activeTab = ref<TabKey>('overview');
const backups = ref<BackupInfo[]>([]);
const latest = ref<LatestBackups>({ db: null, files: null });
const status = ref<BackupStatus>({ maintenance: false, running: false });
const runs = ref<BackupRun[]>([]);
const loading = ref(false);
const runsLoading = ref(false);
const loadError = ref<string | null>(null);
const actionError = ref<string | null>(null);
const actionNote = ref<string | null>(null);

const runKinds = ref<BackupKind>('BOTH');
const running = ref(false);
const runMessage = ref('');
const downloading = ref<string | null>(null);
const savingName = ref<string | null>(null);

const policyDrafts = ref<Record<BackupPolicyKind, BackupPolicyDraft>>({
  DB: { ...DEFAULT_BACKUP_POLICIES.DB },
  FILES: { ...DEFAULT_BACKUP_POLICIES.FILES },
});
const policyList = computed(() => [policyDrafts.value.DB, policyDrafts.value.FILES]);
const policyBusy = ref<BackupPolicyKind | null>(null);
const policyErrors = ref<Record<BackupPolicyKind, string[]>>({ DB: [], FILES: [] });
const policySavedAt = ref<Record<BackupPolicyKind, string | null>>({ DB: null, FILES: null });

const restorePanel = ref<InstanceType<typeof BackupRestorePanel> | null>(null);

const autoSave = ref(false);
const autoDir = ref(DEFAULT_BACKUP_DIR);
const savedNames = ref<string[]>([]);
const autoSaving = ref(false);
const autoPending = ref(false);
const autoStatus = ref('');
const lastSavedPath = ref<string | null>(null);
const lastSavedName = ref<string | null>(null);

let pollTimer: number | undefined;
let disposed = false;

const latestCards = computed(() => [
  { kind: 'DB' as const, label: '最新数据库归档', archive: latest.value.db },
  { kind: 'FILES' as const, label: '最新文件归档', archive: latest.value.files },
]);

const lastRunSummary = computed(() => {
  const run = runs.value[0];
  if (!run) {
    return '暂无记录';
  }
  return `${runStatusLabel(run.status)} · ${formatTime(run.started_at)}`;
});

onMounted(() => {
  loadAutoSettings();
  if (!canView.value) {
    return;
  }
  void loadAll();
  pollTimer = window.setInterval(() => {
    void pollLatest();
  }, 60_000);
});

onUnmounted(() => {
  disposed = true;
  if (pollTimer !== undefined) {
    window.clearInterval(pollTimer);
  }
});

async function loadAll(): Promise<void> {
  if (!canView.value) {
    return;
  }
  loading.value = true;
  loadError.value = null;
  try {
    const [archiveList, latestData, statusData, policyData, runList] = await Promise.all([
      listBackups(),
      getLatestBackups(),
      getBackupStatus(),
      listBackupPolicies(),
      listBackupRuns(50),
    ]);
    backups.value = Array.isArray(archiveList) ? archiveList : [];
    latest.value = latestData ?? { db: null, files: null };
    status.value = statusData ?? { maintenance: false, running: false };
    hydratePolicies(Array.isArray(policyData) ? policyData : []);
    runs.value = Array.isArray(runList) ? runList : [];
    await autoPull();
  } catch (error: unknown) {
    loadError.value = describeError(error).message;
  } finally {
    loading.value = false;
  }
}

async function pollLatest(): Promise<void> {
  if (!canView.value || disposed) {
    return;
  }
  try {
    const [latestData, statusData] = await Promise.all([
      getLatestBackups(),
      getBackupStatus(),
    ]);
    if (disposed) {
      return;
    }
    latest.value = latestData ?? { db: null, files: null };
    status.value = statusData ?? status.value;
    if (status.value.running) {
      runs.value = await listBackupRuns(50);
    }
    await autoPull();
  } catch {
    // Background polling must not replace the last good snapshot with an error.
  }
}

async function refreshRuns(): Promise<void> {
  if (runsLoading.value) {
    return;
  }
  runsLoading.value = true;
  actionError.value = null;
  try {
    runs.value = await listBackupRuns(50);
  } catch (error: unknown) {
    actionError.value = describeError(error).message;
  } finally {
    runsLoading.value = false;
  }
}

/* ------------------------------ manual run ------------------------------ */

async function runBackup(): Promise<void> {
  if (!canManage.value || running.value) {
    return;
  }
  running.value = true;
  actionError.value = null;
  actionNote.value = null;
  runMessage.value = '正在提交备份任务…';
  try {
    await startBackupRun(runKinds.value);
    status.value = { ...status.value, running: true };
    actionNote.value = `已提交${runKindLabel(runKinds.value)}备份任务，正在后台执行。`;
    runMessage.value = '备份执行中，正在轮询状态与运行记录…';
    await waitForRunCompletion();
    const failed = runs.value.find((run) => run.status === 'FAILED');
    if (failed) {
      actionNote.value = null;
      actionError.value =
        failed.error_message || failed.message || '备份任务执行失败';
    } else {
      actionNote.value = `${runKindLabel(runKinds.value)}备份任务已完成。`;
    }
  } catch (error: unknown) {
    actionNote.value = null;
    actionError.value = describeError(error).message;
  } finally {
    running.value = false;
    runMessage.value = '';
  }
}

async function waitForRunCompletion(): Promise<void> {
  for (let attempt = 0; attempt < 100 && !disposed; attempt += 1) {
    await delay(2_500);
    if (disposed) {
      return;
    }
    const [statusData, runList] = await Promise.all([
      getBackupStatus(),
      listBackupRuns(20),
    ]);
    status.value = statusData;
    runs.value = runList;
    if (!statusData.running && !runList.some((run) => run.status === 'RUNNING')) {
      break;
    }
  }
  const [archiveList, latestData] = await Promise.all([
    listBackups(),
    getLatestBackups(),
  ]);
  backups.value = Array.isArray(archiveList) ? archiveList : [];
  latest.value = latestData ?? latest.value;
  await autoPull();
}

function runKindLabel(kind: BackupKind): string {
  if (kind === 'DB') {
    return '数据库';
  }
  if (kind === 'FILES') {
    return '文件';
  }
  return '数据库与文件';
}

/* --------------------------- archive actions ---------------------------- */

async function download(item: BackupInfo): Promise<void> {
  if (!canManage.value || downloading.value) {
    return;
  }
  downloading.value = item.name;
  actionError.value = null;
  actionNote.value = null;
  try {
    await downloadBackup(item.name);
    actionNote.value = `已开始下载 ${item.name}`;
  } catch (error: unknown) {
    actionError.value = describeError(error).message;
  } finally {
    downloading.value = null;
  }
}

async function saveToLocal(item: BackupInfo): Promise<void> {
  if (!canManage.value || savingName.value) {
    return;
  }
  savingName.value = item.name;
  actionError.value = null;
  actionNote.value = null;
  try {
    const path = await saveBackupToFile(item.name, autoDir.value.trim() || undefined);
    if (path) {
      recordSaved(backupKindOf(item), item.name, path);
      actionNote.value = `已保存 ${item.name} 到 ${path}`;
    } else {
      actionNote.value = `浏览器已开始下载 ${item.name}`;
    }
  } catch (error: unknown) {
    actionError.value = describeError(error).message;
  } finally {
    savingName.value = null;
  }
}

function saveArchive(archive: BackupArchive): void {
  void saveToLocal({
    name: archive.name,
    size_bytes: archive.size_bytes,
    created_at: archive.created_at,
    kind: archive.kind,
  });
}

async function openRestore(item: BackupInfo): Promise<void> {
  activeTab.value = 'restore';
  await nextTick();
  restorePanel.value?.selectArchive(item.name);
}

function onRestoreCompleted(result: RestoreResult): void {
  actionError.value = null;
  actionNote.value = result.message || '还原完成。';
  void loadAll();
}

function backupKindOf(item: BackupInfo): BackupKind {
  return item.kind ?? backupKindFromName(item.name) ?? 'BOTH';
}

function lastVerifiedFor(item: BackupInfo): string {
  for (const archive of [latest.value.db, latest.value.files]) {
    if (archive && archive.name === item.name) {
      return formatTime(archive.last_verified_at);
    }
  }
  return '—';
}

/* ---------------------------- policy actions ---------------------------- */

function hydratePolicies(items: BackupPolicy[]): void {
  for (const kind of ['DB', 'FILES'] as const) {
    const found = items.find((item) => item.kind === kind);
    policyDrafts.value = {
      ...policyDrafts.value,
      [kind]: found ? normalizePolicy(found) : { ...DEFAULT_BACKUP_POLICIES[kind] },
    };
  }
}

function normalizePolicy(policy: BackupPolicy): BackupPolicyDraft {
  const schedule = ['HOURLY', 'DAILY', 'WEEKLY'].includes(policy.schedule)
    ? policy.schedule
    : 'DAILY';
  return {
    kind: policy.kind,
    enabled: Boolean(policy.enabled),
    schedule: schedule as BackupSchedule,
    interval_hours: Number(policy.interval_hours) || 24,
    at_time: policy.at_time || '02:00',
    weekday: Number.isInteger(policy.weekday) ? policy.weekday : 1,
    retention_days: Number(policy.retention_days) || 30,
    updated_at: policy.updated_at,
  };
}

function updatePolicy(kind: BackupPolicyKind, patch: Partial<BackupPolicyDraft>): void {
  policyDrafts.value = {
    ...policyDrafts.value,
    [kind]: { ...policyDrafts.value[kind], ...patch },
  };
  policyErrors.value = { ...policyErrors.value, [kind]: [] };
}

async function savePolicy(kind: BackupPolicyKind): Promise<void> {
  if (!canManage.value || policyBusy.value) {
    return;
  }
  const draft = policyDrafts.value[kind];
  const errors = validateBackupPolicy(draft);
  policyErrors.value = { ...policyErrors.value, [kind]: errors };
  if (errors.length > 0) {
    return;
  }
  policyBusy.value = kind;
  actionError.value = null;
  actionNote.value = null;
  try {
    const input = {
      enabled: draft.enabled,
      schedule: draft.schedule,
      interval_hours: Number(draft.interval_hours),
      at_time: draft.at_time.trim(),
      weekday: Number(draft.weekday),
      retention_days: Number(draft.retention_days),
    };
    const updated = await updateBackupPolicies(
      kind === 'DB' ? { db: input } : { files: input },
    );
    const saved = updated.find((policy) => policy.kind === kind);
    if (saved) {
      policyDrafts.value = {
        ...policyDrafts.value,
        [kind]: normalizePolicy(saved),
      };
    }
    policySavedAt.value = {
      ...policySavedAt.value,
      [kind]: formatTime(new Date().toISOString()),
    };
    actionNote.value = `${kind === 'DB' ? '数据库' : '文件'}备份策略已保存。`;
  } catch (error: unknown) {
    policyErrors.value = {
      ...policyErrors.value,
      [kind]: [describeError(error).message],
    };
  } finally {
    policyBusy.value = null;
  }
}

function policyUpdatedLabel(draft: BackupPolicyDraft): string {
  const savedAt = policySavedAt.value[draft.kind];
  if (savedAt) {
    return savedAt;
  }
  return draft.updated_at ? formatTime(draft.updated_at) : '尚未保存';
}

/* ----------------------------- auto-save -------------------------------- */

function loadAutoSettings(): void {
  autoSave.value = storageGet(BACKUP_AUTO_SAVE_KEY) === 'true';
  autoDir.value = storageGet(BACKUP_DIR_KEY)?.trim() || DEFAULT_BACKUP_DIR;
  savedNames.value = parseSavedBackups(storageGet(BACKUP_SAVED_KEY));
}

function onAutoSaveToggle(event: Event): void {
  autoSave.value = (event.target as HTMLInputElement).checked;
  storageSet(BACKUP_AUTO_SAVE_KEY, autoSave.value ? 'true' : 'false');
  if (autoSave.value && !tauri) {
    autoStatus.value = '浏览器模式不支持自动保存，请使用桌面客户端';
    return;
  }
  if (autoSave.value) {
    autoStatus.value = '已启用，正在检查最新归档…';
    void autoPull();
  } else {
    autoStatus.value = '已关闭自动保存';
  }
}

function onAutoDirChange(event: Event): void {
  const value = (event.target as HTMLInputElement).value.trim() || DEFAULT_BACKUP_DIR;
  autoDir.value = value;
  storageSet(BACKUP_DIR_KEY, value);
  autoStatus.value = `保存目录已设为 ${value}`;
}

async function autoPull(): Promise<void> {
  if (!autoSave.value || !tauri || !canManage.value || disposed) {
    return;
  }
  if (status.value.maintenance || status.value.running) {
    return;
  }
  if (autoSaving.value) {
    autoPending.value = true;
    return;
  }
  const candidates = findNewArchives(latest.value, savedNames.value);
  if (candidates.length === 0) {
    return;
  }
  autoSaving.value = true;
  autoStatus.value = '检测到新归档，正在保存到本机…';
  try {
    for (const archive of candidates) {
      if (disposed) {
        break;
      }
      if (savedNames.value.includes(savedArchiveKey(archive.kind, archive.name))) {
        continue;
      }
      const path = await saveBackupToFile(
        archive.name,
        autoDir.value.trim() || undefined,
      );
      if (!path) {
        break;
      }
      recordSaved(archive.kind, archive.name, path);
    }
  } catch (error: unknown) {
    autoStatus.value = `自动保存失败：${describeError(error).message}`;
  } finally {
    autoSaving.value = false;
    if (autoPending.value) {
      autoPending.value = false;
      void autoPull();
    }
  }
}

function recordSaved(kind: BackupKind | string, name: string, path: string): void {
  savedNames.value = mergeSavedBackup(savedNames.value, kind, name);
  storageSet(BACKUP_SAVED_KEY, JSON.stringify(savedNames.value));
  lastSavedPath.value = path;
  lastSavedName.value = name;
  autoStatus.value = `已保存 ${name}`;
}

function storageGet(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function storageSet(key: string, value: string): void {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // Private mode or a full quota must not break the panel.
  }
}

/* ------------------------------- helpers -------------------------------- */

function kindBadgeClass(kind: BackupKind): string {
  return `kind-badge--${kind.toLowerCase()}`;
}

function runStatusLabel(value: BackupRun['status']): string {
  switch (value) {
    case 'SUCCESS':
      return '成功';
    case 'RUNNING':
      return '运行中';
    case 'FAILED':
      return '失败';
    case 'SKIPPED':
      return '已跳过';
    default:
      return value;
  }
}

function runStatusClass(value: BackupRun['status']): string {
  switch (value) {
    case 'SUCCESS':
      return 'status-pill--ok';
    case 'RUNNING':
      return 'status-pill--info';
    case 'FAILED':
      return 'status-pill--danger';
    case 'SKIPPED':
      return 'status-pill--warn';
    default:
      return '';
  }
}

function triggerLabel(value: BackupRun['trigger']): string {
  switch (value) {
    case 'MANUAL':
      return '手动';
    case 'SCHEDULE':
      return '定时';
    case 'RESTORE':
      return '还原前安全备份';
    default:
      return value;
  }
}

function runDetail(run: BackupRun): string {
  return run.skipped_reason || run.error_message || run.message || '—';
}

function formatTime(value?: string | null): string {
  if (!value) {
    return '—';
  }
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN');
}

function delay(milliseconds: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, milliseconds));
}
</script>

<template>
  <section v-if="canView" class="data-panel backup-center">
    <header class="backup-hero">
      <div class="backup-hero__copy">
        <span class="backup-eyebrow">SYSTEM / BACKUP CENTER</span>
        <h2>数据备份中心</h2>
        <p>
          管理数据库与上传文件快照、定时策略与还原。还原会进入维护模式，并由服务端自动重启。
        </p>
      </div>
      <div class="backup-hero__status">
        <span
          :class="[
            'status-pill',
            status.maintenance ? 'status-pill--danger' : 'status-pill--ok',
          ]"
        >
          {{ status.maintenance ? '维护模式' : '正常运行' }}
        </span>
        <span
          :class="['status-pill', status.running ? 'status-pill--info' : 'status-pill--ok']"
        >
          {{ status.running ? '任务运行中' : '空闲' }}
        </span>
        <span class="status-pill status-pill--info">最近运行 · {{ lastRunSummary }}</span>
      </div>
    </header>

    <nav class="workspace-tabs backup-tabs" aria-label="备份中心视图">
      <button
        v-for="tab in tabs"
        :key="tab.key"
        type="button"
        class="workspace-tab"
        :class="{ 'is-active': activeTab === tab.key }"
        @click="activeTab = tab.key"
      >
        {{ tab.label }}
      </button>
    </nav>

    <div v-if="loadError" class="notice-banner notice-banner--error" role="alert">
      <div>
        <strong>备份中心加载失败</strong>
        <span>{{ loadError }}</span>
      </div>
      <button type="button" @click="loadAll">重新加载</button>
    </div>

    <div v-if="actionError" class="notice-banner notice-banner--error" role="alert">
      <div>
        <strong>备份操作失败</strong>
        <span>{{ actionError }}</span>
      </div>
      <button type="button" @click="actionError = null">关闭</button>
    </div>

    <div v-if="actionNote" class="notice-banner notice-banner--success" role="status">
      <div>
        <strong>操作完成</strong>
        <span>{{ actionNote }}</span>
      </div>
      <button type="button" @click="actionNote = null">关闭</button>
    </div>

    <div v-if="activeTab === 'overview'" class="backup-view">
      <div class="run-strip">
        <div class="run-strip__copy">
          <strong>立即备份</strong>
          <span>异步执行，提交后自动轮询状态与运行记录。</span>
        </div>
        <div class="kind-switch" role="group" aria-label="备份范围">
          <button
            v-for="option in runKindOptions"
            :key="option.value"
            type="button"
            :class="{ 'is-active': runKinds === option.value }"
            @click="runKinds = option.value"
          >
            {{ option.label }}
          </button>
        </div>
        <button
          v-if="canManage"
          type="button"
          class="primary-button"
          :disabled="running || status.running"
          @click="runBackup"
        >
          {{ running ? '执行中…' : '立即备份' }}
        </button>
        <span v-else class="muted run-strip__denied">需要管理权限</span>
      </div>
      <p v-if="runMessage" class="run-feedback" role="status">{{ runMessage }}</p>

      <div class="latest-grid">
        <article
          v-for="card in latestCards"
          :key="card.kind"
          :class="['latest-card', `latest-card--${card.kind.toLowerCase()}`]"
        >
          <span class="latest-card__kind">{{ card.label }}</span>
          <template v-if="card.archive">
            <strong class="latest-card__name">{{ card.archive.name }}</strong>
            <span class="latest-card__meta">
              {{ formatFileSize(card.archive.size_bytes) }} ·
              {{ formatTime(card.archive.created_at) }}
            </span>
            <span v-if="card.archive.last_verified_at" class="latest-card__meta">
              最近校验 {{ formatTime(card.archive.last_verified_at) }}
            </span>
            <button
              v-if="canManage"
              type="button"
              class="ghost-button small-button latest-card__action"
              :disabled="savingName !== null"
              @click="saveArchive(card.archive)"
            >
              保存到本机
            </button>
          </template>
          <span v-else class="latest-card__empty">暂无{{ card.label }}</span>
        </article>
      </div>

      <section class="auto-card">
        <div class="auto-card__head">
          <div>
            <strong>自动保存到本机</strong>
            <p>
              服务器无法主动推送文件；桌面端登录后每 60 秒检查最新数据库/文件归档并拉取到本机。
              相同归档只保存一次。
            </p>
          </div>
          <label class="form-check">
            <input
              type="checkbox"
              :checked="autoSave"
              :disabled="!canManage"
              @change="onAutoSaveToggle"
            />
            启用
          </label>
        </div>
        <div class="auto-card__body">
          <label class="form-field auto-card__dir">
            <span>目标文件夹</span>
            <input
              :value="autoDir"
              :disabled="!canManage"
              spellcheck="false"
              @change="onAutoDirChange"
            />
          </label>
          <div class="auto-card__state">
            <span v-if="!tauri" class="status-pill status-pill--warn">
              自动保存需要桌面客户端
            </span>
            <span v-else-if="autoSaving" class="status-pill status-pill--info">正在保存…</span>
            <span v-else-if="autoSave" class="status-pill status-pill--ok">
              已启用 · 已记录 {{ savedNames.length }} 个归档
            </span>
            <span v-else class="status-pill">未启用</span>
            <span v-if="autoStatus" class="auto-card__note">{{ autoStatus }}</span>
            <span v-if="lastSavedPath" class="auto-card__path mono">
              {{ lastSavedName }} → {{ lastSavedPath }}
            </span>
          </div>
        </div>
      </section>

      <section class="archive-section">
        <div class="view-toolbar">
          <div>
            <strong>归档列表</strong>
            <span>共 {{ backups.length }} 个归档；历史整包来自旧版本，仍可下载与还原。</span>
          </div>
          <button type="button" class="ghost-button" :disabled="loading" @click="loadAll">
            {{ loading ? '刷新中…' : '刷新' }}
          </button>
        </div>
        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>类型</th>
                <th>文件名</th>
                <th class="align-right">大小</th>
                <th>创建时间</th>
                <th>最后校验</th>
                <th class="align-right">操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="6" class="table-loading">读取备份列表中…</td>
              </tr>
              <tr v-else-if="backups.length === 0">
                <td colspan="6" class="table-empty">
                  <div class="empty-copy">
                    <span class="empty-copy__mark">ZIP</span>
                    <strong>暂无备份归档</strong>
                    <p>点击“立即备份”生成第一份数据库或文件归档。</p>
                  </div>
                </td>
              </tr>
              <template v-else>
                <tr v-for="item in backups" :key="item.name">
                  <td>
                    <span :class="['kind-badge', kindBadgeClass(backupKindOf(item))]">
                      {{ backupKindLabel(backupKindOf(item)) }}
                    </span>
                  </td>
                  <td class="mono-cell">{{ item.name }}</td>
                  <td class="align-right mono-cell">{{ formatFileSize(item.size_bytes) }}</td>
                  <td class="muted-cell">{{ formatTime(item.created_at) }}</td>
                  <td class="muted-cell">{{ lastVerifiedFor(item) }}</td>
                  <td class="align-right action-cell">
                    <template v-if="canManage">
                      <button
                        type="button"
                        class="ghost-button small-button"
                        :disabled="downloading !== null"
                        @click="download(item)"
                      >
                        {{ downloading === item.name ? '下载中…' : '下载' }}
                      </button>
                      <button
                        type="button"
                        class="ghost-button small-button"
                        :disabled="savingName !== null"
                        @click="saveToLocal(item)"
                      >
                        {{ savingName === item.name ? '保存中…' : '保存到本机' }}
                      </button>
                      <button
                        type="button"
                        class="danger-link small-button"
                        @click="openRestore(item)"
                      >
                        还原
                      </button>
                    </template>
                    <span v-else class="muted-cell">仅查看</span>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
      </section>

      <p v-if="!canManage" class="backup-hint backup-hint--muted">
        当前账号仅可查看备份。立即备份、下载、本机保存与还原需要“管理数据备份”权限。
      </p>
    </div>

    <div v-if="activeTab === 'policy'" class="backup-view">
      <div class="view-toolbar">
        <div>
          <strong>定时备份策略</strong>
          <span>数据库与文件分别调度；时间均为服务器本地时间。</span>
        </div>
        <span class="tag">manage only</span>
      </div>
      <div class="policy-grid">
        <BackupPolicyCard
          v-for="draft in policyList"
          :key="draft.kind"
          :draft="draft"
          :busy="policyBusy === draft.kind"
          :disabled="!canManage"
          :errors="policyErrors[draft.kind]"
          :saved-label="policyUpdatedLabel(draft)"
          :schedule-options="scheduleOptions"
          :weekday-options="weekdayOptions"
          @save="savePolicy(draft.kind)"
          @patch="updatePolicy(draft.kind, $event)"
        />
      </div>

      <div class="notice-banner policy-note">
        <div>
          <strong>文件快照说明</strong>
          <span>
            文件内容与上一次完全一致时，本轮会记录为 SKIPPED 并跳过压缩；
            已验证的文件归档会刷新保留期限，不会因为“无变化”而提前删除。
          </span>
        </div>
      </div>
    </div>

    <div v-if="activeTab === 'restore'" class="backup-view">
      <BackupRestorePanel
        ref="restorePanel"
        :backups="backups"
        :can-manage="canManage"
        @completed="onRestoreCompleted"
      />
    </div>

    <div v-if="activeTab === 'runs'" class="backup-view">
      <div class="view-toolbar">
        <div>
          <strong>运行记录</strong>
          <span>手动、定时与还原触发的最新 50 条记录。</span>
        </div>
        <button
          type="button"
          class="ghost-button"
          :disabled="runsLoading"
          @click="refreshRuns"
        >
          {{ runsLoading ? '刷新中…' : '刷新' }}
        </button>
      </div>
      <div class="table-scroll">
        <table class="data-table">
          <thead>
            <tr>
              <th>状态</th>
              <th>类型</th>
              <th>触发</th>
              <th>开始</th>
              <th>结束</th>
              <th>归档</th>
              <th>说明</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="7" class="table-loading">读取运行记录中…</td>
            </tr>
            <tr v-else-if="runs.length === 0">
              <td colspan="7" class="table-empty">暂无运行记录</td>
            </tr>
            <tr v-else v-for="run in runs" :key="run.id">
              <td>
                <span :class="['status-pill', runStatusClass(run.status)]">
                  {{ runStatusLabel(run.status) }}
                </span>
              </td>
              <td>{{ backupKindLabel(run.kind) }}</td>
              <td>{{ triggerLabel(run.trigger) }}</td>
              <td class="muted-cell">{{ formatTime(run.started_at) }}</td>
              <td class="muted-cell">{{ formatTime(run.finished_at) }}</td>
              <td class="mono-cell">{{ run.archive_name || '—' }}</td>
              <td class="run-note">{{ runDetail(run) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>

<style scoped src="./BackupPanel.css"></style>
