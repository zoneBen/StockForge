<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { message } from 'ant-design-vue';
import PageHeader from '@/components/PageHeader.vue';
import { errorMessage, getProductDetail } from '@/api/client';
import {
  absoluteFileUrl,
  listProductAttachments,
  listProductMedia,
  openFileUrl,
  type ProductAttachment,
  type ProductMedia,
} from '@/api/files';
import { productTypeLabel, documentTypeLabel } from '@/features/documents/documentModel';
import { formatDate } from '@/utils/date';
import { formatMoney, formatQuantity } from '@/utils/money';
import type { ProductDetail } from '@/api/types';

const DEFAULT_PRODUCT_IMAGE = '/product-placeholder.svg';

const route = useRoute();
const productId = computed(() => String(route.params.id ?? ''));

const detail = ref<ProductDetail | null>(null);
const loading = ref(true);
const error = ref<string | null>(null);

const media = ref<ProductMedia[]>([]);
const mediaLoading = ref(false);
const mediaError = ref<string | null>(null);

const attachments = ref<ProductAttachment[]>([]);
const attachmentsLoading = ref(false);
const attachmentsError = ref<string | null>(null);

const activeImage = ref(0);

const images = computed(() =>
  media.value
    .filter((item) => item.media_type === 'IMAGE' && item.file?.url)
    .sort(compareMedia),
);
const videos = computed(() =>
  media.value
    .filter((item) => item.media_type === 'VIDEO' && item.file?.url)
    .sort(compareMedia),
);
const components = computed(() => detail.value?.components ?? []);
const recentSales = computed(() => detail.value?.recent_sales ?? []);
const detailNote = computed(() => detail.value?.product.detail_note?.trim() ?? '');

const activeImageUrl = computed(() => {
  const item = images.value[activeImage.value];
  return item ? absoluteFileUrl(item.file.url) : DEFAULT_PRODUCT_IMAGE;
});

const primaryImageUrl = computed(() => {
  const url = detail.value?.product.primary_image_url;
  const resolved = absoluteFileUrl(url);
  return resolved || DEFAULT_PRODUCT_IMAGE;
});

onMounted(load);

async function load(): Promise<void> {
  if (!productId.value) {
    error.value = '缺少商品编号';
    loading.value = false;
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    detail.value = await getProductDetail(productId.value);
    activeImage.value = 0;
  } catch (err: unknown) {
    error.value = errorMessage(err);
    loading.value = false;
    return;
  }
  loading.value = false;
  await Promise.all([loadMedia(), loadAttachments()]);
}

async function loadMedia(): Promise<void> {
  mediaLoading.value = true;
  mediaError.value = null;
  try {
    media.value = await listProductMedia(productId.value);
    if (activeImage.value >= images.value.length) {
      activeImage.value = 0;
    }
  } catch (err: unknown) {
    mediaError.value = errorMessage(err);
    media.value = [];
  } finally {
    mediaLoading.value = false;
  }
}

async function loadAttachments(): Promise<void> {
  attachmentsLoading.value = true;
  attachmentsError.value = null;
  try {
    attachments.value = await listProductAttachments(productId.value);
  } catch (err: unknown) {
    attachmentsError.value = errorMessage(err);
    attachments.value = [];
  } finally {
    attachmentsLoading.value = false;
  }
}

function compareMedia(a: ProductMedia, b: ProductMedia): number {
  if (a.is_primary !== b.is_primary) {
    return a.is_primary ? -1 : 1;
  }
  if (a.sort_order !== b.sort_order) {
    return a.sort_order - b.sort_order;
  }
  return a.id.localeCompare(b.id);
}

function mediaUrl(item: ProductMedia): string {
  return absoluteFileUrl(item.file?.url);
}

function onImageError(event: Event): void {
  const image = event.target as HTMLImageElement;
  if (image.dataset.fallback === '1') {
    return;
  }
  image.dataset.fallback = '1';
  image.src = DEFAULT_PRODUCT_IMAGE;
}

async function openAttachment(item: ProductAttachment): Promise<void> {
  const url = item.file?.url;
  if (!url) {
    return;
  }
  try {
    await openFileUrl(url, true);
  } catch (err: unknown) {
    message.error(errorMessage(err));
  }
}

async function openVideo(item: ProductMedia): Promise<void> {
  const url = item.file?.url;
  if (!url) {
    return;
  }
  try {
    await openFileUrl(url);
  } catch (err: unknown) {
    message.error(errorMessage(err));
  }
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="MASTERDATA / PRODUCT DETAIL"
      :title="detail?.product.name ?? '商品详情'"
      :description="detail ? `${detail.product.code} · ${detail.product.base_unit_name}` : '查看商品图片、附件、BOM 组件与近期销售。'"
    >
      <template #actions>
        <RouterLink to="/masterdata" class="ghost-button">返回商品目录</RouterLink>
      </template>
    </PageHeader>

    <div v-if="loading" class="state-block">
      <span class="table-loading"><span class="spinner" />正在加载商品详情…</span>
    </div>

    <div v-else-if="error" class="state-block state-block--error">
      <strong>商品详情加载失败</strong>
      <p>{{ error }}</p>
      <button type="button" class="primary-button" @click="load">重新加载</button>
    </div>

    <template v-else-if="detail">
      <div class="detail-grid">
        <section class="data-panel detail-gallery">
          <div class="data-head">
            <div>
              <p class="eyebrow">PRODUCT MEDIA</p>
              <h2>商品图片</h2>
            </div>
            <span class="data-count">{{ images.length }} 张 · {{ videos.length }} 个视频</span>
          </div>

          <div v-if="mediaError" class="inline-warning">
            <span>图片加载失败：{{ mediaError }}</span>
            <button type="button" @click="loadMedia">重试</button>
          </div>

          <div v-else-if="mediaLoading" class="mini-loading">
            <span class="spinner" />正在读取图片…
          </div>

          <template v-else>
            <div class="detail-hero-image">
              <img
                :src="images.length ? activeImageUrl : primaryImageUrl"
                alt="商品主图"
                loading="lazy"
                @error="onImageError"
              />
            </div>
            <div v-if="images.length > 1" class="thumb-strip">
              <button
                v-for="(item, index) in images"
                :key="item.id"
                type="button"
                class="thumb-button"
                :class="{ 'is-active': index === activeImage }"
                @click="activeImage = index"
              >
                <img :src="mediaUrl(item)" :alt="item.title || '商品图片'" @error="onImageError" />
              </button>
            </div>

            <div v-if="videos.length" class="video-list">
              <p class="form-section-title">商品视频</p>
              <button
                v-for="video in videos"
                :key="video.id"
                type="button"
                class="video-row"
                @click="openVideo(video)"
              >
                <span class="video-play">▶</span>
                <span class="video-copy">
                  <strong>{{ video.title || video.file?.file_name || '商品视频' }}</strong>
                  <small>点击打开视频</small>
                </span>
              </button>
            </div>
          </template>
        </section>

        <section class="data-panel detail-summary">
          <div class="data-head">
            <div>
              <p class="eyebrow">PRODUCT PROFILE</p>
              <h2>基础信息</h2>
            </div>
            <span
              class="status-pill"
              :class="detail.product.enabled ? 'status-pill--ok' : 'status-pill--danger'"
            >
              {{ detail.product.enabled ? '启用' : '停用' }}
            </span>
          </div>

          <dl class="info-list">
            <div><dt>编码</dt><dd class="mono-cell">{{ detail.product.code }}</dd></div>
            <div><dt>名称</dt><dd>{{ detail.product.name }}</dd></div>
            <div><dt>规格</dt><dd>{{ detail.product.spec || '—' }}</dd></div>
            <div><dt>品牌</dt><dd>{{ detail.product.brand || '—' }}</dd></div>
            <div><dt>型号</dt><dd>{{ detail.product.model || '—' }}</dd></div>
            <div><dt>类型</dt><dd>{{ productTypeLabel(detail.product.product_type) }}</dd></div>
            <div><dt>分类</dt><dd>{{ detail.product.category_name || '未分类' }}</dd></div>
            <div><dt>单位</dt><dd>{{ detail.product.base_unit_name }}</dd></div>
            <div><dt>条码</dt><dd class="mono-cell">{{ detail.product.barcode_default || '—' }}</dd></div>
            <div><dt>资料</dt><dd>{{ detail.media_count }} 个媒体 · {{ detail.attachment_count }} 个附件</dd></div>
          </dl>

          <div v-if="detailNote" class="detail-note">
            <p class="form-section-title">详情说明</p>
            <p class="detail-note__body">{{ detailNote }}</p>
          </div>
          <div v-else class="detail-note detail-note--empty">
            <p class="form-section-title">详情说明</p>
            <p>暂无详情说明，可在商品编辑中补充。</p>
          </div>
        </section>
      </div>

      <section class="data-panel">
        <div class="data-head">
          <div>
            <p class="eyebrow">ATTACHMENTS</p>
            <h2>附件资料</h2>
          </div>
          <span class="data-count">{{ attachments.length }} 个</span>
        </div>

        <div v-if="attachmentsError" class="inline-warning">
          <span>附件加载失败：{{ attachmentsError }}</span>
          <button type="button" @click="loadAttachments">重试</button>
        </div>
        <div v-else-if="attachmentsLoading" class="mini-loading">
          <span class="spinner" />正在读取附件…
        </div>
        <div v-else-if="attachments.length === 0" class="mini-empty">
          暂无附件资料。
        </div>
        <ul v-else class="attachment-list">
          <li v-for="item in attachments" :key="item.id">
            <button type="button" class="attachment-row" @click="openAttachment(item)">
              <span class="attachment-icon">▤</span>
              <span class="attachment-copy">
                <strong>{{ item.title }}</strong>
                <small>
                  {{ item.file?.file_name }} · {{ item.remark || '点击下载' }}
                </small>
              </span>
              <span class="attachment-action">下载</span>
            </button>
          </li>
        </ul>
      </section>

      <section v-if="components.length" class="data-panel">
        <div class="data-head">
          <div>
            <p class="eyebrow">BOM COMPONENTS</p>
            <h2>BOM 组件</h2>
          </div>
          <span class="data-count">{{ components.length }} 行</span>
        </div>
        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>组件编码</th>
                <th>名称</th>
                <th>规格</th>
                <th>单位</th>
                <th class="align-right">单耗</th>
                <th class="align-right">损耗率</th>
                <th>可选</th>
                <th>备注</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in components" :key="row.product_id">
                <td class="mono-cell">
                  <RouterLink
                    class="product-link"
                    :to="{ name: 'product-detail', params: { id: row.product_id } }"
                  >
                    {{ row.code }}
                  </RouterLink>
                </td>
                <td>{{ row.name }}</td>
                <td class="muted-cell">{{ row.spec || '—' }}</td>
                <td class="muted-cell">{{ row.unit }}</td>
                <td class="align-right mono-cell">{{ formatQuantity(row.qty_per) }}</td>
                <td class="align-right mono-cell">{{ formatQuantity(row.scrap_rate) }}</td>
                <td>{{ row.is_optional ? '是' : '否' }}</td>
                <td class="muted-cell">{{ row.remark || '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section v-if="recentSales.length" class="data-panel">
        <div class="data-head">
          <div>
            <p class="eyebrow">RECENT SALES</p>
            <h2>近期销售</h2>
          </div>
          <span class="data-count">最近 {{ recentSales.length }} 行</span>
        </div>
        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>日期</th>
                <th>单据号</th>
                <th>类型</th>
                <th>客户</th>
                <th class="align-right">数量</th>
                <th class="align-right">单价</th>
                <th class="align-right">金额</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="sale in recentSales" :key="`${sale.document_id}-${sale.doc_no}`">
                <td class="mono-cell">{{ formatDate(sale.doc_date) }}</td>
                <td class="mono-cell">{{ sale.doc_no }}</td>
                <td class="muted-cell">{{ documentTypeLabel(sale.doc_type) }}</td>
                <td>{{ sale.partner_name || '—' }}</td>
                <td class="align-right mono-cell">
                  {{ formatQuantity(sale.quantity) }} {{ sale.unit }}
                </td>
                <td class="align-right mono-cell">{{ formatMoney(sale.unit_price) }}</td>
                <td class="align-right mono-cell">{{ formatMoney(sale.amount) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
  </section>
</template>

<style scoped>
.detail-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 16px;
}

.detail-hero-image {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 280px;
  border-radius: 12px;
  overflow: hidden;
  background: var(--surface-sunken, #eef1f5);
}

.detail-hero-image img {
  display: block;
  width: 100%;
  max-height: 380px;
  object-fit: contain;
}

.thumb-strip {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 12px;
}

.thumb-button {
  padding: 0;
  width: 64px;
  height: 64px;
  border: 1px solid var(--line-soft, #d8dee6);
  border-radius: 8px;
  overflow: hidden;
  background: transparent;
  cursor: pointer;
}

.thumb-button.is-active {
  border-color: var(--flow-blue, #2563eb);
  box-shadow: 0 0 0 2px rgba(37, 99, 235, 0.18);
}

.thumb-button img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.video-list {
  margin-top: 16px;
}

.video-row,
.attachment-row {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 10px 12px;
  border: 1px solid var(--line-soft, #d8dee6);
  border-radius: 10px;
  background: var(--surface-raised, #fff);
  text-align: left;
  cursor: pointer;
}

.video-row + .video-row,
.attachment-list li + li {
  margin-top: 8px;
}

.video-play {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  border-radius: 50%;
  background: var(--surface-sunken, #eef1f5);
  color: var(--ink-muted, #475569);
}

.video-copy,
.attachment-copy {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
}

.video-copy small,
.attachment-copy small {
  color: var(--ink-faint, #64748b);
  font-size: 0.68rem;
}

.info-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px 16px;
  margin: 0;
}

.info-list div {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.info-list dt {
  color: var(--ink-faint, #64748b);
  font-size: 0.68rem;
}

.info-list dd {
  margin: 0;
  color: var(--ink-strong, #0f172a);
  font-weight: 600;
}

.detail-note {
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px dashed var(--line-soft, #d8dee6);
}

.detail-note__body {
  margin: 0;
  white-space: pre-wrap;
  line-height: 1.7;
  color: var(--ink-muted, #334155);
}

.detail-note--empty p:last-child {
  margin: 0;
  color: var(--ink-faint, #64748b);
  font-size: 0.78rem;
}

.attachment-list {
  list-style: none;
  margin: 0;
  padding: 0;
}

.attachment-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  border-radius: 8px;
  background: var(--surface-sunken, #eef1f5);
  color: var(--ink-muted, #475569);
}

.attachment-action {
  color: var(--flow-blue, #2563eb);
  font-size: 0.72rem;
  font-weight: 620;
}

.product-link {
  color: inherit;
  text-decoration: none;
}

.product-link:hover {
  color: var(--flow-blue);
  text-decoration: underline;
  text-underline-offset: 3px;
}

.mini-loading,
.mini-empty {
  padding: 14px 2px;
  color: var(--ink-faint, #64748b);
  font-size: 0.8rem;
  display: flex;
  align-items: center;
  gap: 8px;
}

@media (max-width: 900px) {
  .detail-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
