<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { errorMessage } from '@/api/client';
import {
  UPLOAD_LIMITS,
  absoluteFileUrl,
  createDocumentMedia,
  deleteDocumentMedia,
  formatFileSize,
  listDocumentMedia,
  openFileUrl,
  uploadProductFile,
} from '@/api/files';
import type { DocumentMedia, ProductMediaType } from '@/api/files';

interface Props {
  documentId: string;
  editable: boolean;
}

const props = defineProps<Props>();

const items = ref<DocumentMedia[]>([]);
const loading = ref(false);
const loadError = ref<string | null>(null);
const actionError = ref<string | null>(null);
const uploading = ref(false);
const deletingId = ref<string | null>(null);
const fileInput = ref<HTMLInputElement | null>(null);

const canUpload = computed(() => props.editable && Boolean(props.documentId));

onMounted(load);

watch(
  () => props.documentId,
  () => {
    void load();
  },
);

async function load(): Promise<void> {
  if (!props.documentId) {
    items.value = [];
    return;
  }
  loading.value = true;
  loadError.value = null;
  try {
    items.value = await listDocumentMedia(props.documentId);
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
    items.value = [];
  } finally {
    loading.value = false;
  }
}

function triggerPicker(): void {
  fileInput.value?.click();
}

async function onFilesSelected(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const files = Array.from(input.files ?? []);
  input.value = '';
  if (!files.length || uploading.value) {
    return;
  }
  actionError.value = null;
  uploading.value = true;
  try {
    let sortOrder = items.value.length;
    for (const file of files) {
      const kind = file.type.startsWith('video/') ? 'video' : 'image';
      const limit = UPLOAD_LIMITS[kind];
      if (file.size > limit) {
        throw new Error(
          `${file.name} 超过大小限制（${formatFileSize(limit)}）`,
        );
      }
      const mediaType: ProductMediaType =
        kind === 'video' ? 'VIDEO' : 'IMAGE';
      const uploaded = await uploadProductFile(file, kind);
      const created = await createDocumentMedia(props.documentId, {
        file_id: uploaded.id,
        media_type: mediaType,
        title: file.name,
        sort_order: sortOrder,
      });
      items.value = [...items.value, created];
      sortOrder += 1;
    }
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
    await load();
  } finally {
    uploading.value = false;
  }
}

async function remove(item: DocumentMedia): Promise<void> {
  if (!props.editable || deletingId.value) {
    return;
  }
  if (!window.confirm(`确认删除「${item.title || item.file.file_name}」？`)) {
    return;
  }
  deletingId.value = item.id;
  actionError.value = null;
  try {
    await deleteDocumentMedia(props.documentId, item.id);
    items.value = items.value.filter((media) => media.id !== item.id);
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
  } finally {
    deletingId.value = null;
  }
}

async function open(item: DocumentMedia): Promise<void> {
  actionError.value = null;
  try {
    await openFileUrl(item.file.url);
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
  }
}

function displayTitle(item: DocumentMedia): string {
  return item.title?.trim() || item.file.file_name;
}
</script>

<template>
  <section class="panel media-panel">
    <div class="sheet-head">
      <div>
        <p class="eyebrow">PROOF / 发货留证</p>
        <h2>图片与视频 <span class="mono">{{ items.length }}</span></h2>
      </div>
      <div class="media-actions">
        <input
          ref="fileInput"
          class="media-input"
          type="file"
          accept="image/*,video/*"
          multiple
          @change="onFilesSelected"
        />
        <button
          type="button"
          class="primary-button"
          :disabled="!canUpload || uploading"
          @click="triggerPicker"
        >
          {{ uploading ? '上传中…' : '+ 上传图片 / 视频' }}
        </button>
      </div>
    </div>

    <p class="form-hint">
      可上传多张图片或多个视频，作为发货、签收与售后的回溯凭证。
    </p>

    <div v-if="loadError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ loadError }}</span>
      <button type="button" @click="load">重试</button>
    </div>
    <div v-if="actionError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ actionError }}</span>
      <button type="button" @click="actionError = null">关闭</button>
    </div>

    <div v-if="loading" class="media-state">
      <div class="spinner" />
      <span>正在加载留证媒体…</span>
    </div>

    <div v-else-if="items.length" class="media-grid">
      <figure v-for="item in items" :key="item.id" class="media-card">
        <button type="button" class="media-thumb" @click="open(item)">
          <img
            v-if="item.media_type === 'IMAGE'"
            :src="absoluteFileUrl(item.file.url)"
            :alt="displayTitle(item)"
            loading="lazy"
          />
          <span v-else class="media-video">
            <span class="media-play">▶</span>
            <span>视频</span>
          </span>
        </button>
        <figcaption>
          <span class="media-title" :title="displayTitle(item)">
            {{ displayTitle(item) }}
          </span>
          <span class="media-meta">{{ formatFileSize(item.file.size_bytes) }}</span>
        </figcaption>
        <button
          v-if="editable"
          type="button"
          class="media-remove"
          :disabled="deletingId === item.id"
          @click="remove(item)"
        >
          删除
        </button>
      </figure>
    </div>

    <p v-else class="media-state">
      暂无留证媒体。{{ editable ? '可上传图片或视频。' : '' }}
    </p>
  </section>
</template>

<style scoped>
.media-panel {
  padding: clamp(18px, 2.2vw, 26px);
}

.media-panel .sheet-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 18px;
  margin-bottom: 8px;
}

.media-panel h2 {
  margin: 5px 0 0;
  color: var(--ink-strong);
  font-size: 1.12rem;
  font-weight: 680;
}

.media-panel h2 span {
  color: var(--ink-faint);
  font-size: 0.8rem;
  font-weight: 500;
}

.media-input {
  display: none;
}

.media-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}

.media-state {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 14px 0 0;
  color: var(--ink-muted);
  font-size: 0.85rem;
}

.media-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
  gap: 14px;
  margin-top: 16px;
}

.media-card {
  position: relative;
  display: flex;
  flex-direction: column;
  margin: 0;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--surface);
}

.media-thumb {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  aspect-ratio: 4 / 3;
  padding: 0;
  border: 0;
  background: var(--surface-muted, #f1f5f9);
  cursor: pointer;
}

.media-thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.media-video {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  color: var(--ink-muted);
  font-size: 0.78rem;
}

.media-play {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  border-radius: 50%;
  background: rgba(15, 23, 42, 0.72);
  color: #fff;
  font-size: 0.9rem;
}

.media-card figcaption {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
}

.media-title {
  overflow: hidden;
  color: var(--ink-strong);
  font-size: 0.78rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.media-meta {
  color: var(--ink-faint);
  font-size: 0.7rem;
}

.media-remove {
  position: absolute;
  top: 6px;
  right: 6px;
  padding: 3px 8px;
  border: 0;
  border-radius: 999px;
  background: rgba(15, 23, 42, 0.72);
  color: #fff;
  font-size: 0.68rem;
  cursor: pointer;
  opacity: 0;
  transition: opacity 0.15s ease;
}

.media-card:hover .media-remove,
.media-remove:focus-visible {
  opacity: 1;
}
</style>
