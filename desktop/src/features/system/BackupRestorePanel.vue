<script setup lang="ts">
import { ref, watch } from 'vue';
import {
  backupKindFromName,
  backupKindLabel,
  isBackupName,
  restoreBackup,
  restoreBackupUpload,
  type BackupInfo,
  type RestoreResult,
} from '@/api/backups';
import { formatFileSize } from '@/api/files';
import { describeError } from '@/utils/errors';

interface Props {
  backups: BackupInfo[];
  canManage: boolean;
}

const props = defineProps<Props>();
const emit = defineEmits<{ completed: [result: RestoreResult] }>();

const mode = ref<'server' | 'upload'>('server');
const archiveName = ref('');
const uploadFile = ref<File | null>(null);
const confirmText = ref('');
const restoring = ref(false);
const result = ref<RestoreResult | null>(null);
const error = ref<string | null>(null);

watch(
  () => props.backups,
  (items) => {
    if (!archiveName.value && items.length > 0) {
      archiveName.value = items[0].name;
    }
  },
  { immediate: true },
);

function selectArchive(name: string): void {
  mode.value = 'server';
  archiveName.value = name;
  uploadFile.value = null;
  confirmText.value = '';
  result.value = null;
  error.value = null;
}

function onArchiveChange(event: Event): void {
  archiveName.value = (event.target as HTMLSelectElement).value;
}

function onFileChange(event: Event): void {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0] ?? null;
  error.value = null;
  result.value = null;
  if (file && !/\.zip$/i.test(file.name)) {
    error.value = '请选择 .zip 备份文件';
    uploadFile.value = null;
    input.value = '';
    return;
  }
  uploadFile.value = file;
}

async function submit(): Promise<void> {
  if (!props.canManage || restoring.value) {
    return;
  }
  error.value = null;
  result.value = null;

  if (confirmText.value.trim() !== 'RESTORE') {
    error.value = '请输入 RESTORE 以确认还原';
    return;
  }
  if (mode.value === 'server' && !isBackupName(archiveName.value)) {
    error.value = '请选择有效的服务器备份归档';
    return;
  }
  if (mode.value === 'upload' && !uploadFile.value) {
    error.value = '请选择要还原的 zip 备份文件';
    return;
  }

  restoring.value = true;
  try {
    const restored =
      mode.value === 'server'
        ? await restoreBackup(archiveName.value, 'RESTORE')
        : await restoreBackupUpload(uploadFile.value as File, 'RESTORE');
    result.value = restored;
    confirmText.value = '';
    uploadFile.value = null;
    emit('completed', restored);
  } catch (caught: unknown) {
    const detail = describeError(caught).message;
    error.value = /重启|连接|网络|超时|network|restart/i.test(detail)
      ? `${detail}（数据库还原后服务端会自动重启，请稍后刷新）`
      : detail;
  } finally {
    restoring.value = false;
  }
}

function backupKindOf(item: BackupInfo): string {
  return item.kind ?? backupKindFromName(item.name) ?? 'BOTH';
}

defineExpose({ selectArchive });
</script>

<template>
  <div class="backup-view">
    <div v-if="!canManage" class="notice-banner notice-banner--error" role="alert">
      <div>
        <strong>无还原权限</strong>
        <span>还原归档需要“管理数据备份”权限。</span>
      </div>
    </div>

    <div class="restore-grid">
      <div class="restore-panel">
        <div class="mode-switch" role="group" aria-label="还原来源">
          <button
            type="button"
            :class="{ 'is-active': mode === 'server' }"
            @click="mode = 'server'"
          >
            服务器归档
          </button>
          <button
            type="button"
            :class="{ 'is-active': mode === 'upload' }"
            @click="mode = 'upload'"
          >
            上传 zip
          </button>
        </div>

        <label v-if="mode === 'server'" class="form-field">
          <span>选择服务器归档</span>
          <select
            :value="archiveName"
            :disabled="!canManage || restoring"
            @change="onArchiveChange"
          >
            <option value="" disabled>请选择备份</option>
            <option v-for="item in backups" :key="item.name" :value="item.name">
              {{ item.name }} · {{ backupKindLabel(backupKindOf(item)) }}
            </option>
          </select>
        </label>

        <label v-else class="form-field">
          <span>本地 zip 备份</span>
          <input
            type="file"
            accept=".zip,application/zip"
            :disabled="!canManage || restoring"
            @change="onFileChange"
          />
        </label>
        <p v-if="mode === 'upload' && uploadFile" class="form-hint">
          已选择 {{ uploadFile.name }}（{{ formatFileSize(uploadFile.size) }}）
        </p>

        <div class="restore-warning">
          <strong>还原前请确认</strong>
          <ul>
            <li>服务端会先为当前数据库/文件创建安全备份（safety archive）。</li>
            <li>还原期间进入维护模式，其他客户端会短暂无法写入。</li>
            <li>数据库还原完成后服务端会自动重启，当前连接可能中断。</li>
          </ul>
        </div>

        <label class="form-field">
          <span>输入 RESTORE 确认</span>
          <input
            v-model="confirmText"
            :disabled="!canManage || restoring"
            placeholder="RESTORE"
            autocomplete="off"
            spellcheck="false"
          />
        </label>

        <p v-if="error" class="form-error">{{ error }}</p>

        <button
          v-if="canManage"
          type="button"
          class="danger-button restore-submit"
          :disabled="restoring || confirmText.trim() !== 'RESTORE'"
          @click="submit"
        >
          {{ restoring ? '还原中…' : '开始还原' }}
        </button>
      </div>

      <aside class="restore-side">
        <div v-if="result" class="restore-result">
          <strong>还原完成</strong>
          <p>{{ result.message || '服务端已完成还原。' }}</p>
          <dl>
            <div>
              <dt>归档</dt>
              <dd>{{ result.archive_name }}</dd>
            </div>
            <div>
              <dt>已还原</dt>
              <dd>{{ result.restored.join(' / ') || '—' }}</dd>
            </div>
            <div>
              <dt>安全备份</dt>
              <dd>{{ (result.safety_archives ?? []).join(' / ') || '—' }}</dd>
            </div>
            <div>
              <dt>重启</dt>
              <dd>{{ result.restart_required ? '服务端将自动重启' : '无需重启' }}</dd>
            </div>
          </dl>
        </div>
        <div v-else class="restore-empty">
          <span class="restore-empty__mark">ZIP</span>
          <p>还原结果会显示在这里，包括归档名、安全备份与重启提示。</p>
        </div>
      </aside>
    </div>
  </div>
</template>

<style scoped>
.restore-grid {
  display: grid;
  align-items: start;
  gap: 16px;
  grid-template-columns: minmax(0, 1fr) minmax(260px, 340px);
}

.restore-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 20px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
}

.mode-switch {
  display: flex;
  padding: 4px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface-muted);
  width: fit-content;
}

.mode-switch button {
  padding: 7px 15px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--ink-muted);
  font-size: 0.72rem;
  font-weight: 650;
  cursor: pointer;
}

.mode-switch button.is-active {
  background: var(--surface);
  color: var(--ink-strong);
  box-shadow: var(--shadow-sm);
}

.restore-warning {
  padding: 13px 15px;
  border: 1px solid rgba(197, 138, 42, 0.25);
  border-radius: var(--radius-md);
  background: var(--warning-wash);
  color: var(--ink-muted);
  font-size: 0.7rem;
  line-height: 1.65;
}

.restore-warning strong {
  color: var(--warning);
}

.restore-warning ul {
  margin: 6px 0 0;
  padding-left: 18px;
}

.danger-button {
  align-self: flex-start;
  padding: 0 18px;
  border-radius: 7px;
  background: var(--danger);
  color: var(--ink-inverse);
}

.danger-button:hover:not(:disabled) {
  background: #a93f3f;
}

.danger-button:disabled {
  background: var(--line-strong);
  cursor: not-allowed;
}

.restore-side {
  min-width: 0;
}

.restore-result {
  padding: 18px;
  border: 1px solid rgba(60, 140, 94, 0.25);
  border-radius: var(--radius-md);
  background: var(--success-wash);
}

.restore-result > strong {
  color: var(--success);
  font-size: 0.84rem;
}

.restore-result p {
  margin: 6px 0 12px;
  color: var(--ink-muted);
  font-size: 0.7rem;
  line-height: 1.6;
}

.restore-result dl {
  margin: 0;
}

.restore-result dl > div {
  display: flex;
  justify-content: space-between;
  gap: 14px;
  padding: 7px 0;
  border-top: 1px solid rgba(60, 140, 94, 0.16);
}

.restore-result dt {
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.restore-result dd {
  margin: 0;
  overflow-wrap: anywhere;
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  text-align: right;
}

.restore-empty {
  display: flex;
  min-height: 210px;
  align-items: center;
  flex-direction: column;
  justify-content: center;
  gap: 10px;
  padding: 20px;
  border: 1px dashed var(--line-strong);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
  text-align: center;
}

.restore-empty__mark {
  color: var(--line-strong);
  font-family: var(--font-mono);
  font-size: 1.7rem;
}

.restore-empty p {
  max-width: 18rem;
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.68rem;
  line-height: 1.6;
}

@media (max-width: 1080px) {
  .restore-grid {
    grid-template-columns: 1fr;
  }
}
</style>
