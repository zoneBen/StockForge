<script setup lang="ts">
import { onMounted, ref } from 'vue';
import {
  createCompanyAsset,
  deleteCompanyAsset,
  isValidAssetCode,
  listCompanyAssets,
  normalizeAssetCode,
  updateCompanyAsset,
  type CompanyAsset,
} from '@/api/companyAssets';
import {
  absoluteFileUrl,
  getFile,
  uploadProductFile,
} from '@/api/files';
import { describeError } from '@/utils/errors';

/**
 * Named company images used by print templates as company.asset.<code>.
 * Kept out of CompanySettingsPage so the profile form stays readable.
 */
const props = defineProps<{ canManage: boolean }>();

interface AssetDraft {
  id: string | null;
  code: string;
  name: string;
  file_id: string;
  sort_order: number;
  previewUrl: string;
}

const assets = ref<CompanyAsset[]>([]);
const assetUrls = ref<Record<string, string>>({});
const assetsLoading = ref(false);
const assetBusy = ref(false);
const assetError = ref<string | null>(null);
const assetDraft = ref<AssetDraft | null>(null);

onMounted(loadAssets);

async function loadAssets(): Promise<void> {
  assetsLoading.value = true;
  assetError.value = null;
  try {
    assets.value = await listCompanyAssets();
    const urls: Record<string, string> = {};
    await Promise.all(
      assets.value.map(async (asset) => {
        try {
          const file = await getFile(asset.file_id);
          urls[asset.id] = absoluteFileUrl(file.url);
        } catch {
          // A stale/missing thumbnail must not block editing the asset list.
          urls[asset.id] = '';
        }
      }),
    );
    assetUrls.value = urls;
  } catch (error: unknown) {
    assetError.value = describeError(error).message;
  } finally {
    assetsLoading.value = false;
  }
}

function validateAssetFile(file: File): string | null {
  if (!/^image\/(png|jpeg|webp)$/i.test(file.type)) {
    return '请选择 PNG、JPEG 或 WebP 图片';
  }
  if (file.size > 15 * 1024 * 1024) {
    return '打印图片不能超过 15 MB';
  }
  return null;
}

async function onAssetSelected(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file || !props.canManage) {
    return;
  }
  const invalid = validateAssetFile(file);
  if (invalid) {
    assetError.value = invalid;
    return;
  }
  assetBusy.value = true;
  assetError.value = null;
  try {
    const uploaded = await uploadProductFile(file, 'image');
    const base = file.name.replace(/\.[^.]+$/, '').slice(0, 64) || '打印图片';
    assetDraft.value = {
      id: null,
      code: suggestAssetCode(file.name),
      name: base,
      file_id: uploaded.id,
      sort_order: (assets.value.length + 1) * 10,
      previewUrl: absoluteFileUrl(uploaded.url),
    };
  } catch (error: unknown) {
    assetError.value = describeError(error).message;
  } finally {
    assetBusy.value = false;
  }
}

async function onAssetReplacementSelected(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  const draft = assetDraft.value;
  if (!file || !draft || !props.canManage) {
    return;
  }
  const invalid = validateAssetFile(file);
  if (invalid) {
    assetError.value = invalid;
    return;
  }
  assetBusy.value = true;
  assetError.value = null;
  try {
    const uploaded = await uploadProductFile(file, 'image');
    assetDraft.value = {
      ...draft,
      file_id: uploaded.id,
      previewUrl: absoluteFileUrl(uploaded.url),
    };
  } catch (error: unknown) {
    assetError.value = describeError(error).message;
  } finally {
    assetBusy.value = false;
  }
}

function suggestAssetCode(fileName: string): string {
  const base = fileName.replace(/\.[^.]+$/, '');
  const code = normalizeAssetCode(base)
    .replace(/[^a-z0-9_]+/g, '_')
    .replace(/^_+|_+$/g, '')
    .slice(0, 32);
  return code || `image_${Date.now().toString(36)}`;
}

function editAsset(asset: CompanyAsset): void {
  assetError.value = null;
  assetDraft.value = {
    id: asset.id,
    code: asset.code,
    name: asset.name,
    file_id: asset.file_id,
    sort_order: asset.sort_order,
    previewUrl: assetUrls.value[asset.id] ?? '',
  };
}

async function saveAssetDraft(): Promise<void> {
  const draft = assetDraft.value;
  if (!draft || assetBusy.value || !props.canManage) {
    return;
  }
  const name = draft.name.trim();
  if (!name) {
    assetError.value = '请填写图片名称';
    return;
  }
  const code = normalizeAssetCode(draft.code);
  if (!draft.id && !isValidAssetCode(code)) {
    assetError.value = '编码仅支持 1-32 位小写字母、数字和下划线';
    return;
  }
  const sortOrder = Number(draft.sort_order);
  if (!Number.isFinite(sortOrder) || sortOrder < 0 || sortOrder > 10000) {
    assetError.value = '排序值必须在 0 到 10000 之间';
    return;
  }
  assetBusy.value = true;
  assetError.value = null;
  try {
    if (draft.id) {
      await updateCompanyAsset(draft.id, {
        name,
        file_id: draft.file_id,
        sort_order: sortOrder,
      });
    } else {
      await createCompanyAsset({
        code,
        name,
        file_id: draft.file_id,
        sort_order: sortOrder,
      });
    }
    assetDraft.value = null;
    await loadAssets();
  } catch (error: unknown) {
    assetError.value = describeError(error).message;
  } finally {
    assetBusy.value = false;
  }
}

async function deleteAsset(asset: CompanyAsset): Promise<void> {
  if (!props.canManage || assetBusy.value) {
    return;
  }
  if (!window.confirm(`确定删除打印图片“${asset.name}”吗？引用它的模板将无法再打印该图片。`)) {
    return;
  }
  assetBusy.value = true;
  assetError.value = null;
  try {
    await deleteCompanyAsset(asset.id);
    if (assetDraft.value?.id === asset.id) {
      assetDraft.value = null;
    }
    await loadAssets();
  } catch (error: unknown) {
    assetError.value = describeError(error).message;
  } finally {
    assetBusy.value = false;
  }
}
</script>

<template>
  <div class="asset-section">
    <div class="asset-section__head">
      <div>
        <span class="asset-section__label">打印图片</span>
        <p class="asset-section__hint">
          添加公司 Logo、资质章、收款码等图片。打印模板通过
          <code>company.asset.&lt;code&gt;</code> 引用，编码须为小写字母、数字或下划线。
        </p>
      </div>
      <label
        class="ghost-button"
        :class="{ 'is-disabled': !canManage || assetBusy }"
      >
        {{ assetBusy ? '处理中…' : '新增打印图片' }}
        <input
          type="file"
          accept="image/png,image/jpeg,image/webp"
          hidden
          :disabled="!canManage || assetBusy"
          @change="onAssetSelected"
        />
      </label>
    </div>

    <p v-if="assetError" class="form-error" role="alert">{{ assetError }}</p>
    <p v-if="assetsLoading" class="create-hint">读取打印图片中…</p>
    <p v-else-if="assets.length === 0" class="create-hint">
      尚未添加打印图片
    </p>
    <ul v-else class="asset-list">
      <li v-for="asset in assets" :key="asset.id" class="asset-row">
        <div class="asset-thumb">
          <img v-if="assetUrls[asset.id]" :src="assetUrls[asset.id]" :alt="asset.name" />
          <span v-else>无预览</span>
        </div>
        <div class="asset-meta">
          <strong>{{ asset.name }}</strong>
          <code>company.asset.{{ asset.code }}</code>
          <span>排序 {{ asset.sort_order }}</span>
        </div>
        <div v-if="canManage" class="asset-actions">
          <button
            type="button"
            class="ghost-button small-button"
            :disabled="assetBusy"
            @click="editAsset(asset)"
          >
            编辑
          </button>
          <button
            type="button"
            class="ghost-button small-button"
            :disabled="assetBusy"
            @click="deleteAsset(asset)"
          >
            删除
          </button>
        </div>
      </li>
    </ul>

    <div v-if="assetDraft" class="asset-draft">
      <div class="asset-draft__title">
        {{ assetDraft.id ? '编辑打印图片' : '保存打印图片' }}
      </div>
      <div class="asset-draft__body">
        <div class="asset-thumb asset-thumb--large">
          <img v-if="assetDraft.previewUrl" :src="assetDraft.previewUrl" alt="" />
          <span v-else>无预览</span>
        </div>
        <div class="form-grid asset-draft__fields">
          <label class="form-field">
            <span>编码</span>
            <input
              v-model="assetDraft.code"
              type="text"
              maxlength="32"
              :disabled="Boolean(assetDraft.id)"
              placeholder="如 logo 或 bank_qr"
            />
            <small class="form-hint">
              模板引用 company.asset.{{ assetDraft.code || 'code' }}；小写字母、数字、下划线。
            </small>
          </label>
          <label class="form-field">
            <span>名称 <em>*</em></span>
            <input v-model="assetDraft.name" type="text" maxlength="64" />
          </label>
          <label class="form-field">
            <span>排序</span>
            <input v-model.number="assetDraft.sort_order" type="number" min="0" max="10000" />
          </label>
          <label
            class="ghost-button"
            :class="{ 'is-disabled': !canManage || assetBusy }"
          >
            {{ assetBusy ? '上传中…' : '更换图片' }}
            <input
              type="file"
              accept="image/png,image/jpeg,image/webp"
              hidden
              :disabled="!canManage || assetBusy"
              @change="onAssetReplacementSelected"
            />
          </label>
        </div>
      </div>
      <div class="asset-draft__actions">
        <button
          type="button"
          class="ghost-button"
          :disabled="assetBusy"
          @click="assetDraft = null"
        >
          取消
        </button>
        <button
          type="button"
          class="primary-button"
          :disabled="assetBusy"
          @click="saveAssetDraft"
        >
          {{ assetBusy ? '保存中…' : '保存图片' }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.asset-section {
  margin: 18px 0 8px;
  padding: 16px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.asset-section__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 20px;
}

.asset-section__label {
  color: var(--ink-strong);
  font-weight: 650;
}

.asset-section__hint {
  max-width: 520px;
  margin: 6px 0 0;
  color: var(--ink-faint);
  font-size: 0.68rem;
  line-height: 1.6;
}

.asset-section__head code,
.asset-meta code {
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--surface-raised);
  color: var(--ink-muted);
  font-family: var(--font-mono);
  font-size: 0.66rem;
}

.asset-list {
  display: grid;
  gap: 8px;
  margin: 14px 0 0;
  padding: 0;
  list-style: none;
}

.asset-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 10px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface-raised);
}

.asset-thumb {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 52px;
  height: 52px;
  overflow: hidden;
  border: 1px dashed var(--line-strong);
  border-radius: 6px;
  background-color: #fff;
  color: var(--ink-faint);
  font-size: 0.6rem;
}

.asset-thumb--large {
  width: 88px;
  height: 88px;
}

.asset-thumb img {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
}

.asset-meta {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.asset-meta strong {
  color: var(--ink-strong);
  font-weight: 650;
}

.asset-meta span {
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.asset-actions {
  display: flex;
  gap: 6px;
}

.asset-draft {
  margin-top: 14px;
  padding: 14px;
  border: 1px solid var(--line-strong);
  border-radius: 8px;
  background: var(--surface-raised);
}

.asset-draft__title {
  margin-bottom: 10px;
  color: var(--ink-strong);
  font-weight: 650;
}

.asset-draft__body {
  display: flex;
  align-items: flex-start;
  gap: 16px;
}

.asset-draft__fields {
  flex: 1 1 auto;
}

.asset-draft__actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 12px;
}

.is-disabled {
  pointer-events: none;
  opacity: 0.5;
}
</style>
