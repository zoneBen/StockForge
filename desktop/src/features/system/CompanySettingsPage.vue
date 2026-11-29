<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import PageHeader from '@/components/PageHeader.vue';
import { getCompany, updateCompany } from '@/api/client';
import {
  absoluteFileUrl,
  getFile,
  uploadProductFile,
} from '@/api/files';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { describeError } from '@/utils/errors';
import type { CompanyProfile, CompanyProfileInput } from '@/api/types';
import CompanyAssetsPanel from './CompanyAssetsPanel.vue';

const capabilities = useCapabilitiesStore();
const canManage = computed(() => capabilities.can('system.company.manage'));

interface CompanyForm {
  name: string;
  short_name: string;
  logo_file_id: string;
  seal_file_id: string;
  address: string;
  phone: string;
  email: string;
  tax_no: string;
  bank_name: string;
  bank_account: string;
  website: string;
}

const form = reactive<CompanyForm>(blankForm());
const loading = ref(false);
const saving = ref(false);
const loadError = ref<string | null>(null);
const saveError = ref<string | null>(null);
const updatedAt = ref<string | null>(null);
const sealUrl = ref('');
const sealUploading = ref(false);
const logoUrl = ref('');
const logoUploading = ref(false);

onMounted(load);

async function load(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  try {
    assign(await getCompany());
  } catch (error: unknown) {
    loadError.value = describeError(error).message;
  } finally {
    loading.value = false;
  }
}

async function save(): Promise<void> {
  if (saving.value || !canManage.value) {
    return;
  }
  saveError.value = null;
  if (!form.name.trim()) {
    saveError.value = '公司名称必填';
    return;
  }
  saving.value = true;
  try {
    assign(await updateCompany(toInput()));
  } catch (error: unknown) {
    saveError.value = describeError(error).message;
  } finally {
    saving.value = false;
  }
}

function assign(profile: CompanyProfile): void {
  form.name = profile.name ?? '';
  form.short_name = profile.short_name ?? '';
  form.logo_file_id = profile.logo_file_id ?? '';
  logoUrl.value = '';
  if (form.logo_file_id) {
    void loadLogoPreview(form.logo_file_id);
  }
  form.seal_file_id = profile.seal_file_id ?? '';
  sealUrl.value = '';
  if (form.seal_file_id) {
    void loadSealPreview(form.seal_file_id);
  }
  form.address = profile.address ?? '';
  form.phone = profile.phone ?? '';
  form.email = profile.email ?? '';
  form.tax_no = profile.tax_no ?? '';
  form.bank_name = profile.bank_name ?? '';
  form.bank_account = profile.bank_account ?? '';
  form.website = profile.website ?? '';
  updatedAt.value = profile.updated_at;
}

function toInput(): CompanyProfileInput {
  return {
    name: form.name.trim(),
    short_name: form.short_name.trim(),
    logo_file_id: form.logo_file_id,
    seal_file_id: form.seal_file_id || undefined,
    address: form.address.trim(),
    phone: form.phone.trim(),
    email: form.email.trim(),
    tax_no: form.tax_no.trim(),
    bank_name: form.bank_name.trim(),
    bank_account: form.bank_account.trim(),
    website: form.website.trim(),
  };
}

function blankForm(): CompanyForm {
  return {
    name: '',
    short_name: '',
    logo_file_id: '',
    seal_file_id: '',
    address: '',
    phone: '',
    email: '',
    tax_no: '',
    bank_name: '',
    bank_account: '',
    website: '',
  };
}

async function loadSealPreview(fileId: string): Promise<void> {
  try {
    const file = await getFile(fileId);
    sealUrl.value = absoluteFileUrl(file.url);
  } catch {
    sealUrl.value = '';
  }
}

async function onSealSelected(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file || !canManage.value) {
    return;
  }
  if (!/^image\/(png|jpeg|webp)$/i.test(file.type)) {
    saveError.value = '请选择 PNG、JPEG 或 WebP 透明背景图片';
    return;
  }
  if (file.size > 15 * 1024 * 1024) {
    saveError.value = '签章图片不能超过 15 MB';
    return;
  }
  sealUploading.value = true;
  saveError.value = null;
  try {
    const uploaded = await uploadProductFile(file, 'image');
    form.seal_file_id = uploaded.id;
    sealUrl.value = absoluteFileUrl(uploaded.url);
  } catch (error: unknown) {
    saveError.value = describeError(error).message;
  } finally {
    sealUploading.value = false;
  }
}

function clearSeal(): void {
  form.seal_file_id = '';
  sealUrl.value = '';
}

async function loadLogoPreview(fileId: string): Promise<void> {
  try {
    const file = await getFile(fileId);
    logoUrl.value = absoluteFileUrl(file.url);
  } catch {
    logoUrl.value = '';
  }
}

async function onLogoSelected(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file || !canManage.value) {
    return;
  }
  if (!/^image\//i.test(file.type)) {
    saveError.value = '请选择图片文件（建议使用透明背景 PNG）';
    return;
  }
  if (file.size > 15 * 1024 * 1024) {
    saveError.value = '公司标志图片不能超过 15 MB';
    return;
  }
  logoUploading.value = true;
  saveError.value = null;
  try {
    const uploaded = await uploadProductFile(file, 'image');
    form.logo_file_id = uploaded.id;
    logoUrl.value = absoluteFileUrl(uploaded.url);
  } catch (error: unknown) {
    saveError.value = describeError(error).message;
  } finally {
    logoUploading.value = false;
  }
}

function clearLogo(): void {
  form.logo_file_id = '';
  logoUrl.value = '';
}

function formatUpdatedAt(value: string | null): string {
  if (!value) {
    return '';
  }
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN');
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader eyebrow="" title="公司信息" />

    <div v-if="loadError" class="notice-banner notice-banner--error" role="alert">
      <div>
        <strong>公司信息加载失败</strong>
        <span>{{ loadError }}</span>
      </div>
      <button type="button" @click="load">重新加载</button>
    </div>

    <section class="data-panel company-card">
      <div class="data-head">
        <div>
          <h2>基本资料</h2>
        </div>
        <span v-if="updatedAt" class="data-count">
          更新于 {{ formatUpdatedAt(updatedAt) }}
        </span>
      </div>

      <form class="company-form" @submit.prevent="save">
        <div class="form-grid">
          <label class="form-field">
            <span>公司名称 <em>*</em></span>
            <input
              v-model="form.name"
              type="text"
              maxlength="128"
              autocomplete="organization"
              :disabled="!canManage || loading"
            />
          </label>
          <label class="form-field">
            <span>公司简称</span>
            <input
              v-model="form.short_name"
              type="text"
              maxlength="64"
              :disabled="!canManage || loading"
            />
          </label>
          <label class="form-field form-field--full">
            <span>公司地址</span>
            <input
              v-model="form.address"
              type="text"
              maxlength="255"
              autocomplete="street-address"
              :disabled="!canManage || loading"
            />
          </label>
          <label class="form-field">
            <span>联系电话</span>
            <input
              v-model="form.phone"
              type="tel"
              maxlength="32"
              autocomplete="tel"
              :disabled="!canManage || loading"
            />
          </label>
          <label class="form-field">
            <span>电子邮箱</span>
            <input
              v-model="form.email"
              type="email"
              maxlength="128"
              autocomplete="email"
              :disabled="!canManage || loading"
            />
          </label>
          <label class="form-field">
            <span>税号</span>
            <input
              v-model="form.tax_no"
              type="text"
              maxlength="64"
              :disabled="!canManage || loading"
            />
          </label>
          <label class="form-field">
            <span>开户银行</span>
            <input
              v-model="form.bank_name"
              type="text"
              maxlength="128"
              :disabled="!canManage || loading"
            />
          </label>
          <label class="form-field">
            <span>银行账号</span>
            <input
              v-model="form.bank_account"
              type="text"
              maxlength="64"
              :disabled="!canManage || loading"
            />
          </label>
          <label class="form-field">
            <span>公司网站</span>
            <input
              v-model="form.website"
              type="url"
              maxlength="128"
              placeholder="https://"
              :disabled="!canManage || loading"
            />
          </label>
        </div>

        <div class="company-assets-grid">
          <div class="seal-card">
            <div>
              <span class="seal-card__label">电子签章</span>
              <p class="seal-card__hint">
                上传透明背景的 PNG/JPEG 签章图片。启用签章的打印模板会把该图片盖到指定页面的指定位置。
              </p>
            </div>
            <div class="seal-card__body">
              <div class="seal-preview">
                <img v-if="sealUrl" :src="sealUrl" alt="电子签章" />
                <span v-else>未上传</span>
              </div>
              <div class="seal-card__actions">
                <label class="ghost-button" :class="{ 'is-disabled': !canManage || sealUploading }">
                  {{ sealUploading ? '上传中…' : sealUrl ? '更换签章' : '上传签章' }}
                  <input
                    type="file"
                    accept="image/png,image/jpeg,image/webp"
                    hidden
                    :disabled="!canManage || sealUploading"
                    @change="onSealSelected"
                  />
                </label>
                <button
                  v-if="sealUrl"
                  type="button"
                  class="ghost-button"
                  :disabled="!canManage || sealUploading"
                  @click="clearSeal"
                >
                  移除
                </button>
              </div>
            </div>
          </div>

          <div class="seal-card">
            <div>
              <span class="seal-card__label">公司标志 / Logo</span>
              <p class="seal-card__hint">
                用于打印模板页眉，也可作为图片图层插入任意位置；建议使用透明背景 PNG。
              </p>
            </div>
            <div class="seal-card__body">
              <div class="seal-preview">
                <img v-if="logoUrl" :src="logoUrl" alt="公司标志" />
                <span v-else>未上传</span>
              </div>
              <div class="seal-card__actions">
                <label class="ghost-button" :class="{ 'is-disabled': !canManage || logoUploading }">
                  {{ logoUploading ? '上传中…' : logoUrl ? '更换标志' : '上传标志' }}
                  <input
                    type="file"
                    accept="image/*"
                    hidden
                    :disabled="!canManage || logoUploading"
                    @change="onLogoSelected"
                  />
                </label>
                <button
                  v-if="logoUrl"
                  type="button"
                  class="ghost-button"
                  :disabled="!canManage || logoUploading"
                  @click="clearLogo"
                >
                  移除
                </button>
              </div>
            </div>
          </div>
        </div>

        <CompanyAssetsPanel :can-manage="canManage" />

        <div v-if="saveError" class="form-error" role="alert">{{ saveError }}</div>

        <div class="company-actions">
          <span v-if="!canManage" class="create-hint">
            当前账号无编辑公司信息权限
          </span>
          <span v-else-if="loading" class="create-hint">读取中…</span>
          <button
            type="submit"
            class="primary-button"
            :disabled="!canManage || saving || loading"
          >
            {{ saving ? '保存中…' : '保存公司信息' }}
          </button>
        </div>
      </form>
    </section>
  </section>
</template>

<style scoped>
.company-card {
  padding: 20px 22px 22px;
}

.company-assets-grid {
  display: grid;
  gap: 14px;
  margin: 18px 0 8px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.company-assets-grid .seal-card {
  flex-direction: column;
  align-items: stretch;
  gap: 14px;
  margin: 0;
}

.company-assets-grid .seal-card__body {
  justify-content: flex-start;
}

.seal-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  margin: 18px 0 8px;
  padding: 16px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
}

.seal-card__label {
  color: var(--ink-strong);
  font-weight: 650;
}

.seal-card__hint {
  max-width: 520px;
  margin: 6px 0 0;
  color: var(--ink-faint);
  font-size: 0.68rem;
  line-height: 1.6;
}

.seal-card__body {
  display: flex;
  align-items: center;
  gap: 14px;
}

.seal-preview {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 96px;
  height: 96px;
  overflow: hidden;
  border: 1px dashed var(--line-strong);
  border-radius: 8px;
  background-color: #fff;
  background-image:
    linear-gradient(45deg, #eef1f5 25%, transparent 25%),
    linear-gradient(-45deg, #eef1f5 25%, transparent 25%),
    linear-gradient(45deg, transparent 75%, #eef1f5 75%),
    linear-gradient(-45deg, transparent 75%, #eef1f5 75%);
  background-position: 0 0, 0 8px, 8px -8px, -8px 0;
  background-size: 16px 16px;
  color: var(--ink-faint);
  font-size: 0.66rem;
}

.seal-preview img {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
}

.seal-card__actions {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.is-disabled {
  pointer-events: none;
  opacity: 0.5;
}

.company-form {
  margin-top: 8px;
}

.company-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
  margin-top: 20px;
  padding-top: 16px;
  border-top: 1px solid var(--line);
}

@media (max-width: 900px) {
  .company-assets-grid {
    grid-template-columns: 1fr;
  }
}
</style>
