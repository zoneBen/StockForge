<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import {
  UPLOAD_LIMITS,
  absoluteFileUrl,
  createProductAttachment,
  createProductMedia,
  deleteProductAttachment,
  deleteProductMedia,
  formatFileSize,
  listProductAttachments,
  listProductMedia,
  openFileUrl,
  updateProductAttachment,
  updateProductMedia,
  uploadProductFile,
} from '@/api/files';
import { errorMessage } from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDateTime } from '@/utils/date';
import type {
  ProductAttachment,
  ProductMedia,
  UploadKind,
} from '@/api/files';
import type { Product } from '@/api/types';

interface Props {
  open: boolean;
  product: Product | null;
}

const props = defineProps<Props>();

const emit = defineEmits<{
  close: [];
}>();

type AssetTab = 'image' | 'video' | 'attachment';

const capabilities = useCapabilitiesStore();
const canEdit = computed(() => capabilities.can('masterdata.product.edit'));
const productId = computed(() => props.product?.id ?? '');

const activeTab = ref<AssetTab>('image');
const media = ref<ProductMedia[]>([]);
const attachments = ref<ProductAttachment[]>([]);
const loading = ref(false);
const loadError = ref<string | null>(null);
const actionError = ref<string | null>(null);
const uploadingKind = ref<UploadKind | null>(null);
const busy = ref(false);

const editingMediaId = ref<string | null>(null);
const editingAttachmentId = ref<string | null>(null);
const editTitle = ref('');
const editSort = ref('0');
const editRemark = ref('');

const imageInput = ref<HTMLInputElement | null>(null);
const videoInput = ref<HTMLInputElement | null>(null);
const attachmentInput = ref<HTMLInputElement | null>(null);

const images = computed(() =>
  media.value.filter((item) => item.media_type === 'IMAGE'),
);
const videos = computed(() =>
  media.value.filter((item) => item.media_type === 'VIDEO'),
);
const uploading = computed(() => uploadingKind.value !== null);

watch(
  () => [props.open, props.product?.id] as const,
  ([open]) => {
    if (!open) {
      resetState();
      return;
    }
    void load();
  },
  { immediate: true },
);

function resetState(): void {
  activeTab.value = 'image';
  media.value = [];
  attachments.value = [];
  loading.value = false;
  loadError.value = null;
  actionError.value = null;
  uploadingKind.value = null;
  busy.value = false;
  editingMediaId.value = null;
  editingAttachmentId.value = null;
  editTitle.value = '';
  editSort.value = '0';
  editRemark.value = '';
}

async function load(): Promise<void> {
  const id = productId.value;
  if (!id) {
    return;
  }
  loading.value = true;
  loadError.value = null;
  try {
    const [mediaList, attachmentList] = await Promise.all([
      listProductMedia(id),
      listProductAttachments(id),
    ]);
    // Signed URLs expire after 24 hours, so every reopen refetches both lists.
    media.value = mediaList;
    attachments.value = attachmentList;
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
    media.value = [];
    attachments.value = [];
  } finally {
    loading.value = false;
  }
}

function chooseFile(kind: AssetTab): void {
  if (!canEdit.value || uploading.value) {
    return;
  }
  const input =
    kind === 'image'
      ? imageInput.value
      : kind === 'video'
        ? videoInput.value
        : attachmentInput.value;
  input?.click();
}

async function onFileSelected(event: Event, kind: UploadKind): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0] ?? null;
  input.value = '';
  const product = props.product;
  if (!file || !product) {
    return;
  }
  if (!canEdit.value) {
    actionError.value = '没有维护商品资料的权限';
    return;
  }
  if (file.size <= 0) {
    actionError.value = '文件内容为空';
    return;
  }

  const limit = UPLOAD_LIMITS[kind];
  if (file.size > limit) {
    actionError.value = `文件超过 ${formatFileSize(limit)} 上限：${file.name}`;
    return;
  }
  if (kind === 'image' && file.type && !file.type.startsWith('image/')) {
    actionError.value = '请选择图片文件（JPG / PNG / WEBP / GIF）';
    return;
  }
  if (kind === 'video' && file.type && !file.type.startsWith('video/')) {
    actionError.value = '请选择视频文件（MP4 / WEBM / MOV）';
    return;
  }

  actionError.value = null;
  uploadingKind.value = kind;
  try {
    const uploaded = await uploadProductFile(file, kind);
    if (kind === 'attachment') {
      await createProductAttachment(product.id, {
        file_id: uploaded.id,
        title: file.name,
      });
    } else {
      const target = kind === 'image' ? images.value : videos.value;
      await createProductMedia(product.id, {
        file_id: uploaded.id,
        media_type: kind === 'image' ? 'IMAGE' : 'VIDEO',
        title: stripExtension(file.name) || undefined,
        sort_order: target.length,
        is_primary: kind === 'image' ? target.length === 0 : undefined,
      });
    }
    await load();
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
  } finally {
    uploadingKind.value = null;
  }
}

function startEditMedia(item: ProductMedia): void {
  editingMediaId.value = item.id;
  editTitle.value = item.title ?? '';
  editSort.value = String(item.sort_order);
  actionError.value = null;
}

function cancelEditMedia(): void {
  editingMediaId.value = null;
}

async function saveMedia(item: ProductMedia): Promise<void> {
  const sort = Number(editSort.value);
  if (!Number.isInteger(sort) || sort < 0) {
    actionError.value = '排序值必须是 0 或正整数';
    return;
  }
  actionError.value = null;
  busy.value = true;
  try {
    await updateProductMedia(productId.value, item.id, {
      title: editTitle.value.trim(),
      sort_order: sort,
    });
    editingMediaId.value = null;
    await load();
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
  } finally {
    busy.value = false;
  }
}

async function makePrimary(item: ProductMedia): Promise<void> {
  actionError.value = null;
  busy.value = true;
  try {
    await updateProductMedia(productId.value, item.id, { is_primary: true });
    await load();
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
  } finally {
    busy.value = false;
  }
}

async function removeMedia(item: ProductMedia): Promise<void> {
  if (!confirmDelete(`确定删除「${displayTitle(item)}」？`)) {
    return;
  }
  actionError.value = null;
  busy.value = true;
  try {
    await deleteProductMedia(productId.value, item.id);
    if (editingMediaId.value === item.id) {
      editingMediaId.value = null;
    }
    await load();
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
  } finally {
    busy.value = false;
  }
}

function startEditAttachment(item: ProductAttachment): void {
  editingAttachmentId.value = item.id;
  editTitle.value = item.title;
  editRemark.value = item.remark ?? '';
  actionError.value = null;
}

function cancelEditAttachment(): void {
  editingAttachmentId.value = null;
}

async function saveAttachment(item: ProductAttachment): Promise<void> {
  const title = editTitle.value.trim();
  if (!title) {
    actionError.value = '附件标题不能为空';
    return;
  }
  actionError.value = null;
  busy.value = true;
  try {
    await updateProductAttachment(productId.value, item.id, {
      title,
      remark: editRemark.value.trim(),
    });
    editingAttachmentId.value = null;
    await load();
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
  } finally {
    busy.value = false;
  }
}

async function removeAttachment(item: ProductAttachment): Promise<void> {
  if (!confirmDelete(`确定删除附件「${item.title}」？`)) {
    return;
  }
  actionError.value = null;
  busy.value = true;
  try {
    await deleteProductAttachment(productId.value, item.id);
    if (editingAttachmentId.value === item.id) {
      editingAttachmentId.value = null;
    }
    await load();
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
  } finally {
    busy.value = false;
  }
}

async function openAttachment(
  item: ProductAttachment,
  download: boolean,
): Promise<void> {
  actionError.value = null;
  try {
    await openFileUrl(item.file.url, download);
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
  }
}

async function openVideo(item: ProductMedia): Promise<void> {
  actionError.value = null;
  try {
    await openFileUrl(item.file.url);
  } catch (error: unknown) {
    actionError.value = errorMessage(error);
  }
}

function displayTitle(item: ProductMedia): string {
  const title = item.title?.trim();
  return title || item.file.file_name;
}

function stripExtension(name: string): string {
  const dot = name.lastIndexOf('.');
  return dot > 0 ? name.slice(0, dot) : name;
}

function fileExtension(name: string): string {
  const dot = name.lastIndexOf('.');
  if (dot < 0 || dot === name.length - 1) {
    return '文件';
  }
  return name.slice(dot + 1).toUpperCase().slice(0, 5);
}

function confirmDelete(message: string): boolean {
  if (typeof window === 'undefined' || typeof window.confirm !== 'function') {
    return true;
  }
  return window.confirm(message);
}

function close(): void {
  emit('close');
}
</script>

<template>
  <div v-if="open && product" class="asset-mask" @click.self="close">
    <div class="asset-card" role="dialog" aria-modal="true" aria-labelledby="asset-title">
      <header class="asset-head">
        <div class="asset-heading">
          <h3 id="asset-title">商品资料 · {{ product.code }}</h3>
          <p>{{ product.name }}</p>
        </div>
        <button type="button" class="asset-close" aria-label="关闭" @click="close">
          ×
        </button>
      </header>

      <div class="asset-body">
        <nav class="workspace-tabs asset-tabs" aria-label="资料类型">
          <button
            type="button"
            class="workspace-tab"
            :class="{ 'is-active': activeTab === 'image' }"
            @click="activeTab = 'image'"
          >
            图片 <span class="asset-count">{{ images.length }}</span>
          </button>
          <button
            type="button"
            class="workspace-tab"
            :class="{ 'is-active': activeTab === 'video' }"
            @click="activeTab = 'video'"
          >
            视频 <span class="asset-count">{{ videos.length }}</span>
          </button>
          <button
            type="button"
            class="workspace-tab"
            :class="{ 'is-active': activeTab === 'attachment' }"
            @click="activeTab = 'attachment'"
          >
            附件 <span class="asset-count">{{ attachments.length }}</span>
          </button>
        </nav>

        <div v-if="actionError" class="notice-banner notice-banner--error" role="alert">
          <span>{{ actionError }}</span>
        </div>

        <div v-if="loadError" class="notice-banner notice-banner--error">
          <div>
            <strong>资料加载失败</strong>
            <span>{{ loadError }}</span>
          </div>
          <button type="button" @click="load">重新加载</button>
        </div>

        <div v-else-if="loading" class="asset-loading">
          <span class="spinner" />正在读取商品资料…
        </div>

        <template v-else>
          <!-- 图片 -->
          <section v-if="activeTab === 'image'" class="asset-panel">
            <div class="asset-toolbar">
              <p class="asset-hint">
                第一张图片自动作为主图；排序值越小越靠前。图片支持 JPG、PNG、WEBP、GIF，单张不超过 15 MB。
              </p>
              <button
                v-if="canEdit"
                type="button"
                class="primary-button small-button"
                :disabled="uploading || busy"
                @click="chooseFile('image')"
              >
                {{ uploadingKind === 'image' ? '上传中…' : '上传图片' }}
              </button>
            </div>

            <div v-if="images.length === 0" class="asset-empty">
              尚未上传图片。上传后可在商品列表与打印单据中使用主图。
            </div>
            <div v-else class="image-grid">
              <article v-for="item in images" :key="item.id" class="image-card">
                <div class="image-frame">
                  <img
                    :src="absoluteFileUrl(item.file.url)"
                    :alt="displayTitle(item)"
                    loading="lazy"
                  />
                  <span v-if="item.is_primary" class="status-pill status-pill--ok image-primary">
                    主图
                  </span>
                </div>
                <div class="image-meta">
                  <template v-if="editingMediaId === item.id">
                    <label class="form-field">
                      <span>标题</span>
                      <input v-model="editTitle" type="text" autocomplete="off" />
                    </label>
                    <label class="form-field">
                      <span>排序</span>
                      <input v-model="editSort" type="number" min="0" step="1" />
                    </label>
                    <div class="image-actions">
                      <button type="button" class="ghost-button small-button" @click="cancelEditMedia">
                        取消
                      </button>
                      <button
                        type="button"
                        class="primary-button small-button"
                        :disabled="busy"
                        @click="saveMedia(item)"
                      >
                        保存
                      </button>
                    </div>
                  </template>
                  <template v-else>
                    <strong>{{ displayTitle(item) }}</strong>
                    <p class="image-sub">
                      {{ item.file.file_name }} · {{ formatFileSize(item.file.size_bytes) }}
                    </p>
                    <div class="image-actions">
                      <button
                        v-if="canEdit && !item.is_primary"
                        type="button"
                        class="ghost-button small-button"
                        :disabled="busy"
                        @click="makePrimary(item)"
                      >
                        设为主图
                      </button>
                      <button
                        v-if="canEdit"
                        type="button"
                        class="ghost-button small-button"
                        :disabled="busy"
                        @click="startEditMedia(item)"
                      >
                        编辑
                      </button>
                      <button
                        v-if="canEdit"
                        type="button"
                        class="danger-button small-button"
                        :disabled="busy"
                        @click="removeMedia(item)"
                      >
                        删除
                      </button>
                    </div>
                  </template>
                </div>
              </article>
            </div>
          </section>

          <!-- 视频 -->
          <section v-else-if="activeTab === 'video'" class="asset-panel">
            <div class="asset-toolbar">
              <p class="asset-hint">
                支持 MP4、WEBM、MOV，单个视频不超过 300 MB。视频不会占用主图位置。
              </p>
              <button
                v-if="canEdit"
                type="button"
                class="primary-button small-button"
                :disabled="uploading || busy"
                @click="chooseFile('video')"
              >
                {{ uploadingKind === 'video' ? '上传中…' : '上传视频' }}
              </button>
            </div>

            <div v-if="videos.length === 0" class="asset-empty">
              尚未上传视频。
            </div>
            <div v-else class="video-list">
              <article v-for="item in videos" :key="item.id" class="video-row">
                <video
                  class="video-preview"
                  :src="absoluteFileUrl(item.file.url)"
                  controls
                  preload="metadata"
                />
                <div class="video-body">
                  <template v-if="editingMediaId === item.id">
                    <label class="form-field">
                      <span>标题</span>
                      <input v-model="editTitle" type="text" autocomplete="off" />
                    </label>
                    <label class="form-field">
                      <span>排序</span>
                      <input v-model="editSort" type="number" min="0" step="1" />
                    </label>
                    <div class="image-actions">
                      <button type="button" class="ghost-button small-button" @click="cancelEditMedia">
                        取消
                      </button>
                      <button
                        type="button"
                        class="primary-button small-button"
                        :disabled="busy"
                        @click="saveMedia(item)"
                      >
                        保存
                      </button>
                    </div>
                  </template>
                  <template v-else>
                    <strong>{{ displayTitle(item) }}</strong>
                    <p class="image-sub">
                      {{ item.file.file_name }} · {{ formatFileSize(item.file.size_bytes) }}
                    </p>
                    <div class="image-actions">
                      <button
                        type="button"
                        class="ghost-button small-button"
                        @click="openVideo(item)"
                      >
                        打开
                      </button>
                      <button
                        v-if="canEdit"
                        type="button"
                        class="ghost-button small-button"
                        :disabled="busy"
                        @click="startEditMedia(item)"
                      >
                        编辑
                      </button>
                      <button
                        v-if="canEdit"
                        type="button"
                        class="danger-button small-button"
                        :disabled="busy"
                        @click="removeMedia(item)"
                      >
                        删除
                      </button>
                    </div>
                  </template>
                </div>
              </article>
            </div>
          </section>

          <!-- 附件 -->
          <section v-else class="asset-panel">
            <div class="asset-toolbar">
              <p class="asset-hint">
                支持 PDF、Word、Excel、TXT、CSV、ZIP，单个附件不超过 50 MB。
              </p>
              <button
                v-if="canEdit"
                type="button"
                class="primary-button small-button"
                :disabled="uploading || busy"
                @click="chooseFile('attachment')"
              >
                {{ uploadingKind === 'attachment' ? '上传中…' : '上传附件' }}
              </button>
            </div>

            <div v-if="attachments.length === 0" class="asset-empty">
              尚未上传附件。说明书、检测报告等文件可放在这里。
            </div>
            <div v-else class="attachment-list">
              <article
                v-for="item in attachments"
                :key="item.id"
                class="attachment-row"
              >
                <span class="attachment-ext">{{ fileExtension(item.file.file_name) }}</span>
                <div class="attachment-main">
                  <template v-if="editingAttachmentId === item.id">
                    <label class="form-field">
                      <span>标题</span>
                      <input v-model="editTitle" type="text" autocomplete="off" />
                    </label>
                    <label class="form-field">
                      <span>备注</span>
                      <input v-model="editRemark" type="text" autocomplete="off" />
                    </label>
                    <div class="image-actions">
                      <button
                        type="button"
                        class="ghost-button small-button"
                        @click="cancelEditAttachment"
                      >
                        取消
                      </button>
                      <button
                        type="button"
                        class="primary-button small-button"
                        :disabled="busy"
                        @click="saveAttachment(item)"
                      >
                        保存
                      </button>
                    </div>
                  </template>
                  <template v-else>
                    <strong>{{ item.title }}</strong>
                    <p class="attachment-meta">
                      {{ item.file.file_name }} · {{ formatFileSize(item.file.size_bytes) }}
                      · {{ item.file.content_type || '未知类型' }}
                      · {{ formatDateTime(item.created_at) }}
                    </p>
                    <p v-if="item.remark" class="attachment-remark">{{ item.remark }}</p>
                  </template>
                </div>
                <div class="attachment-actions">
                  <button
                    type="button"
                    class="ghost-button small-button"
                    @click="openAttachment(item, false)"
                  >
                    打开
                  </button>
                  <button
                    type="button"
                    class="ghost-button small-button"
                    @click="openAttachment(item, true)"
                  >
                    下载
                  </button>
                  <button
                    v-if="canEdit"
                    type="button"
                    class="ghost-button small-button"
                    :disabled="busy"
                    @click="startEditAttachment(item)"
                  >
                    编辑
                  </button>
                  <button
                    v-if="canEdit"
                    type="button"
                    class="danger-button small-button"
                    :disabled="busy"
                    @click="removeAttachment(item)"
                  >
                    删除
                  </button>
                </div>
              </article>
            </div>
          </section>
        </template>
      </div>

      <footer class="asset-foot">
        <span class="asset-hint">文件链接 24 小时内有效，重新打开本窗口会自动刷新。</span>
        <button type="button" class="ghost-button" @click="close">关闭</button>
      </footer>

      <input
        ref="imageInput"
        class="asset-file-input"
        type="file"
        accept=".jpg,.jpeg,.png,.webp,.gif,image/jpeg,image/png,image/webp,image/gif"
        @change="onFileSelected($event, 'image')"
      />
      <input
        ref="videoInput"
        class="asset-file-input"
        type="file"
        accept=".mp4,.webm,.mov,video/mp4,video/webm,video/quicktime"
        @change="onFileSelected($event, 'video')"
      />
      <input
        ref="attachmentInput"
        class="asset-file-input"
        type="file"
        accept=".pdf,.txt,.csv,.zip,.doc,.docx,.xls,.xlsx"
        @change="onFileSelected($event, 'attachment')"
      />
    </div>
  </div>
</template>

<style scoped>
.asset-mask {
  position: fixed;
  inset: 0;
  z-index: 1200;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(15, 23, 42, 0.42);
}

.asset-card {
  display: flex;
  width: min(980px, 96vw);
  max-height: 90vh;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface-raised);
  box-shadow: var(--shadow-lg);
}

.asset-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 22px 14px;
  border-bottom: 1px solid var(--line);
}

.asset-heading h3 {
  margin: 0;
  color: var(--ink-strong);
  font-size: 1.02rem;
}

.asset-heading p {
  margin: 4px 0 0;
  color: var(--ink-muted);
  font-size: 0.72rem;
}

.asset-close {
  width: 32px;
  height: 32px;
  flex: 0 0 auto;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background: transparent;
  color: var(--ink-muted);
  font-size: 1.05rem;
  line-height: 1;
  cursor: pointer;
}

.asset-close:hover {
  border-color: var(--ink-faint);
  color: var(--ink-strong);
}

.asset-body {
  flex: 1;
  overflow-y: auto;
  padding: 16px 22px 22px;
}

.asset-tabs {
  margin-bottom: 14px;
}

.asset-count {
  margin-left: 4px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  font-weight: 500;
}

.asset-toolbar {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 14px;
}

.asset-hint {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.66rem;
  line-height: 1.55;
}

.asset-loading {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 48px 0;
  color: var(--ink-muted);
  font-size: 0.76rem;
}

.asset-empty {
  padding: 40px 16px;
  border: 1px dashed var(--line-strong);
  border-radius: var(--radius-md);
  color: var(--ink-muted);
  font-size: 0.74rem;
  text-align: center;
}

.asset-file-input {
  display: none;
}

/* Images */
.image-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 14px;
}

.image-card {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
}

.image-frame {
  position: relative;
  aspect-ratio: 4 / 3;
  background: var(--surface-muted);
}

.image-frame img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.image-primary {
  position: absolute;
  top: 8px;
  left: 8px;
}

.image-meta {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px 12px;
}

.image-meta strong {
  color: var(--ink-strong);
  font-size: 0.75rem;
  word-break: break-all;
}

.image-sub {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.62rem;
  word-break: break-all;
}

.image-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

/* Videos */
.video-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.video-row {
  display: grid;
  grid-template-columns: minmax(220px, 320px) minmax(0, 1fr);
  gap: 14px;
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
}

.video-preview {
  width: 100%;
  max-height: 220px;
  border-radius: 8px;
  background: #000;
}

.video-body {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 8px;
}

.video-body strong {
  color: var(--ink-strong);
  font-size: 0.78rem;
  word-break: break-all;
}

/* Attachments */
.attachment-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.attachment-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
}

.attachment-ext {
  display: inline-flex;
  width: 44px;
  height: 44px;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  border-radius: 8px;
  background: var(--surface-muted);
  color: var(--ink-muted);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  font-weight: 700;
}

.attachment-main {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 4px;
}

.attachment-main strong {
  color: var(--ink-strong);
  font-size: 0.78rem;
  word-break: break-all;
}

.attachment-meta {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.64rem;
  word-break: break-all;
}

.attachment-remark {
  margin: 0;
  color: var(--ink-muted);
  font-size: 0.68rem;
}

.attachment-actions {
  display: flex;
  flex: 0 0 auto;
  flex-wrap: wrap;
  gap: 6px;
}

.asset-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 22px;
  border-top: 1px solid var(--line);
  background: var(--surface-muted);
}

@media (max-width: 760px) {
  .asset-mask {
    padding: 0;
  }

  .asset-card {
    width: 100%;
    max-height: 100vh;
    height: 100vh;
    border: 0;
    border-radius: 0;
  }

  .video-row {
    grid-template-columns: 1fr;
  }

  .attachment-row {
    flex-wrap: wrap;
  }

  .attachment-actions {
    width: 100%;
    justify-content: flex-end;
  }
}
</style>
