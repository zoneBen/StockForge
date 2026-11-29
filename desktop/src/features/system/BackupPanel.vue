<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import {
  downloadBackup,
  listBackups,
  runBackupNow,
  type BackupInfo,
} from '@/api/backups';
import { formatFileSize } from '@/api/files';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { describeError } from '@/utils/errors';

const capabilities = useCapabilitiesStore();
const canView = computed(() => capabilities.can('system.backup.view'));
const canManage = computed(() => capabilities.can('system.backup.manage'));

const backups = ref<BackupInfo[]>([]);
const loading = ref(false);
const running = ref(false);
const downloading = ref<string | null>(null);
const loadError = ref<string | null>(null);
const actionError = ref<string | null>(null);
const actionNote = ref<string | null>(null);

onMounted(() => {
  if (canView.value) {
    void load();
  }
});

async function load(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    backups.value = await listBackups();
  } catch (error: unknown) {
    loadError.value = describeError(error).message;
  } finally {
    loading.value = false;
  }
}

async function runNow(): Promise<void> {
  if (!canManage.value || running.value) {
    return;
  }
  running.value = true;
  actionError.value = null;
  actionNote.value = null;
  try {
    const created = await runBackupNow();
    actionNote.value = `已生成备份 ${created.name}（${formatFileSize(created.size_bytes)}）`;
    await load();
  } catch (error: unknown) {
    actionError.value = describeError(error).message;
  } finally {
    running.value = false;
  }
}

async function download(item: BackupInfo): Promise<void> {
  if (!canManage.value || downloading.value) {
    return;
  }
  downloading.value = item.name;
  actionError.value = null;
  actionNote.value = null;
  try {
    await downloadBackup(item.name);
  } catch (error: unknown) {
    actionError.value = describeError(error).message;
  } finally {
    downloading.value = null;
  }
}

function formatTime(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN');
}
</script>

<template>
  <section v-if="canView" class="data-panel backup-panel">
    <div class="data-head">
      <div>
        <span class="backup-eyebrow">SYSTEM / BACKUP</span>
        <h2>数据备份</h2>
      </div>
      <div class="backup-head-actions">
        <span class="data-count">{{ backups.length }} 个备份</span>
        <button
          v-if="canManage"
          type="button"
          class="primary-button"
          :disabled="running || loading"
          @click="runNow"
        >
          {{ running ? '备份中…' : '立即备份' }}
        </button>
      </div>
    </div>

    <p class="backup-hint">
      备份压缩包包含数据库的 mysqldump 导出（database.sql）和已上传的图片、视频与附件
      （files/ 目录），并附带 manifest.json 记录时间、文件数量与版本。服务端按配置的
      间隔自动备份，并只保留最近一段时间的历史备份。
    </p>

    <div v-if="loadError" class="notice-banner notice-banner--error" role="alert">
      <div>
        <strong>备份列表加载失败</strong>
        <span>{{ loadError }}</span>
      </div>
      <button type="button" @click="load">重新加载</button>
    </div>

    <div v-if="actionError" class="notice-banner notice-banner--error" role="alert">
      <div>
        <strong>备份操作失败</strong>
        <span>{{ actionError }}</span>
      </div>
    </div>

    <div v-if="actionNote" class="notice-banner notice-banner--success" role="status">
      <div>
        <strong>备份完成</strong>
        <span>{{ actionNote }}</span>
      </div>
    </div>

    <div class="table-scroll">
      <table class="data-table">
        <thead>
          <tr>
            <th>文件名</th>
            <th class="align-right">大小</th>
            <th>创建时间</th>
            <th class="align-right">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading">
            <td colspan="4" class="table-loading">读取备份列表中…</td>
          </tr>
          <tr v-else-if="backups.length === 0">
            <td colspan="4" class="table-empty">
              <div class="empty-copy">
                <span class="empty-copy__mark">ZIP</span>
                <strong>暂无备份</strong>
                <p>服务端首次定时任务运行后会在这里生成备份；也可点击“立即备份”。</p>
              </div>
            </td>
          </tr>
          <template v-else>
            <tr v-for="item in backups" :key="item.name">
              <td class="mono-cell">{{ item.name }}</td>
              <td class="align-right mono-cell">{{ formatFileSize(item.size_bytes) }}</td>
              <td class="muted-cell">{{ formatTime(item.created_at) }}</td>
              <td class="align-right">
                <button
                  v-if="canManage"
                  type="button"
                  class="ghost-button small-button"
                  :disabled="downloading !== null"
                  @click="download(item)"
                >
                  {{ downloading === item.name ? '下载中…' : '下载' }}
                </button>
                <span v-else class="muted-cell">无下载权限</span>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>

    <p v-if="!canManage" class="backup-hint backup-hint--muted">
      当前账号仅可查看备份。立即备份与下载需要“管理数据备份”权限。
    </p>
  </section>
</template>

<style scoped>
.backup-panel {
  margin-top: 18px;
}

.backup-eyebrow {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  letter-spacing: 0.12em;
  text-transform: uppercase;
}

.backup-head-actions {
  display: flex;
  align-items: center;
  gap: 14px;
}

.backup-hint {
  margin: 0 22px 16px;
  color: var(--ink-muted);
  font-size: 0.72rem;
  line-height: 1.7;
}

.backup-hint--muted {
  margin-top: 14px;
  color: var(--ink-faint);
}

.notice-banner {
  margin: 0 22px 14px;
}
</style>
