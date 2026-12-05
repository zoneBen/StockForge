<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { message } from 'ant-design-vue';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import LabelPrintDrawer from '@/features/printing/LabelPrintDrawer.vue';
import { errorMessage, getProductDetail, listLedger } from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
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
import type { LedgerRow, ProductDetail } from '@/api/types';

const DEFAULT_PRODUCT_IMAGE = '/product-placeholder.svg';
const LEDGER_PAGE_SIZE = 20;

const route = useRoute();
const capabilities = useCapabilitiesStore();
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
const labelOpen = ref(false);
const canPrintLabel = computed(() => capabilities.can('printing.print.execute'));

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
const stockRows = computed(() => detail.value?.stock_by_warehouse ?? []);
const detailNote = computed(() => detail.value?.product.detail_note?.trim() ?? '');

const activeTab = ref<'sales' | 'inbound'>('sales');
const canViewLedger = computed(() => capabilities.can('inventory.ledger.view'));

const inboundRows = ref<LedgerRow[]>([]);
const inboundTotal = ref(0);
const inboundPage = ref(0);
const inboundLoaded = ref(false);
const inboundLoading = ref(false);
const inboundError = ref<string | null>(null);
const inboundHasMore = computed(
  () => inboundRows.value.length < inboundTotal.value,
);
/** Guards against late responses after the product or page changed. */
let inboundRequest = 0;

const activeImageUrl = computed(() => {
  const item = images.value[activeImage.value];
  return item ? absoluteFileUrl(item.file.url) : DEFAULT_PRODUCT_IMAGE;
});

const primaryImageUrl = computed(() => {
  const url = detail.value?.product.primary_image_url;
  const resolved = absoluteFileUrl(url);
  return resolved || DEFAULT_PRODUCT_IMAGE;
});

watch(
  productId,
  () => {
    resetInbound();
    void load();
    if (activeTab.value === 'inbound' && canViewLedger.value) {
      void loadInboundPage(true);
    }
  },
  { immediate: true },
);

watch(activeTab, (tab) => {
  if (tab === 'inbound' && canViewLedger.value && !inboundLoaded.value) {
    void loadInboundPage(true);
  }
});

function resetInbound(): void {
  inboundRequest += 1;
  inboundRows.value = [];
  inboundTotal.value = 0;
  inboundPage.value = 0;
  inboundLoaded.value = false;
  inboundLoading.value = false;
  inboundError.value = null;
}

async function loadInboundPage(reset = false): Promise<void> {
  if (!canViewLedger.value || inboundLoading.value) {
    return;
  }
  if (!reset && inboundLoaded.value && !inboundHasMore.value) {
    return;
  }
  const nextPage = reset ? 1 : inboundPage.value + 1;
  const requestId = (inboundRequest += 1);
  inboundLoading.value = true;
  inboundError.value = null;
  try {
    const result = await listLedger({
      productId: productId.value,
      direction: 1,
      page: nextPage,
      pageSize: LEDGER_PAGE_SIZE,
    });
    if (requestId !== inboundRequest) {
      return;
    }
    inboundPage.value = nextPage;
    inboundRows.value = reset
      ? result.items
      : [...inboundRows.value, ...result.items];
    inboundTotal.value = result.total;
    inboundLoaded.value = true;
  } catch (err: unknown) {
    if (requestId !== inboundRequest) {
      return;
    }
    inboundError.value = errorMessage(err);
    if (reset) {
      inboundRows.value = [];
      inboundTotal.value = 0;
    }
  } finally {
    if (requestId === inboundRequest) {
      inboundLoading.value = false;
    }
  }
}

function ledgerDocRoute(
  row: LedgerRow,
):
  | { name: string; params: Record<string, string> }
  | { name: string; params: Record<string, string>; query: Record<string, string> } {
  if (row.doc_type.startsWith('PRODUCTION_')) {
    return {
      name: 'production-document',
      params: { documentId: row.document_id },
      query: { doc_type: row.doc_type },
    };
  }
  return {
    name: 'document-edit',
    params: { docType: row.doc_type, documentId: row.document_id },
  };
}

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
        <button
          v-if="canPrintLabel && detail"
          type="button"
          class="primary-button"
          @click="labelOpen = true"
        >
          打印标签
        </button>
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

          <div class="panel-body">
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
          </div>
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

          <div class="panel-body">
            <section v-if="detail.stock_visible" class="stock-block">
              <div class="stock-head">
                <h3>库存分布</h3>
                <div class="stock-total">
                  <strong>{{ formatQuantity(detail.stock_total) }} {{ detail.stock_unit }}</strong>
                  <small v-if="detail.stock_scope_limited">可见库存合计</small>
                </div>
              </div>
              <div v-if="stockRows.length" class="stock-list">
                <div v-for="row in stockRows" :key="row.warehouse_id" class="stock-row">
                  <span class="stock-row__name">{{ row.warehouse_name }}</span>
                  <span class="stock-row__qty">{{ formatQuantity(row.quantity) }}</span>
                </div>
              </div>
              <p v-else class="stock-empty">暂无库存</p>
            </section>

            <section class="info-group">
              <div class="group-head">
                <h3>基本信息</h3>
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
            </section>

            <div v-if="detailNote" class="detail-note">
              <p class="form-section-title">详情说明</p>
              <p class="detail-note__body">{{ detailNote }}</p>
            </div>
            <div v-else class="detail-note detail-note--empty">
              <p class="form-section-title">详情说明</p>
              <p>暂无详情说明，可在商品编辑中补充。</p>
            </div>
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

      <section class="data-panel">
        <div class="data-head movement-head">
          <div>
            <p class="eyebrow">MOVEMENTS</p>
            <h2>商品流水</h2>
          </div>
          <nav class="workspace-tabs detail-tabs" aria-label="商品流水">
            <button
              type="button"
              class="workspace-tab"
              :class="{ 'is-active': activeTab === 'sales' }"
              @click="activeTab = 'sales'"
            >
              近期销售
            </button>
            <button
              v-if="canViewLedger"
              type="button"
              class="workspace-tab"
              :class="{ 'is-active': activeTab === 'inbound' }"
              @click="activeTab = 'inbound'"
            >
              入库流水
            </button>
          </nav>
        </div>

        <div v-if="activeTab === 'sales'" class="table-scroll">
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
              <tr v-if="recentSales.length === 0">
                <td colspan="7" class="table-empty">
                  <div class="empty-copy">
                    <span class="empty-copy__mark">∅</span>
                    <strong>暂无近期销售</strong>
                    <p>审核后的销售单据会显示在这里。</p>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <div v-else>
          <div v-if="!canViewLedger" class="mini-empty">
            当前账号无入库流水查看权限。
          </div>
          <div v-else-if="inboundError" class="inline-warning">
            <span>入库流水加载失败：{{ inboundError }}</span>
            <button type="button" @click="loadInboundPage(true)">重试</button>
          </div>
          <div v-else-if="inboundLoading && inboundRows.length === 0" class="mini-loading">
            <span class="spinner" />正在读取入库流水…
          </div>
          <template v-else>
            <div class="table-scroll">
              <table class="data-table">
                <thead>
                  <tr>
                    <th>日期</th>
                    <th>单据号</th>
                    <th>类型</th>
                    <th>仓库</th>
                    <th>批次</th>
                    <th class="align-right">数量</th>
                    <th class="align-right">单价</th>
                    <th class="align-right">金额</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="row in inboundRows" :key="row.id">
                    <td class="mono-cell">{{ formatDate(row.occurred_at) }}</td>
                    <td>
                      <RouterLink :to="ledgerDocRoute(row)" class="product-link mono-cell">
                        {{ row.doc_no }}
                      </RouterLink>
                    </td>
                    <td class="muted-cell">{{ documentTypeLabel(row.doc_type) }}</td>
                    <td class="muted-cell">{{ row.warehouse_name || '—' }}</td>
                    <td class="mono-cell">{{ row.batch_no || '—' }}</td>
                    <td class="align-right mono-cell">{{ formatQuantity(row.quantity) }}</td>
                    <td class="align-right">
                      <MoneyText
                        :value="row.unit_cost"
                        resource="inventory.ledger"
                        field="unit_cost"
                      />
                    </td>
                    <td class="align-right">
                      <MoneyText
                        :value="row.amount"
                        resource="inventory.ledger"
                        field="amount"
                      />
                    </td>
                  </tr>
                  <tr v-if="inboundRows.length === 0">
                    <td colspan="8" class="table-empty">
                      <div class="empty-copy">
                        <span class="empty-copy__mark">∅</span>
                        <strong>暂无入库流水</strong>
                        <p>该商品还没有审核入库记录。</p>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-if="inboundHasMore && inboundRows.length > 0" class="table-more">
              <button
                type="button"
                class="ghost-button small-button"
                :disabled="inboundLoading"
                @click="loadInboundPage()"
              >
                {{ inboundLoading ? '加载中…' : '加载更多' }}
              </button>
            </div>
          </template>
        </div>
      </section>
    </template>

    <LabelPrintDrawer
      v-if="labelOpen && detail"
      :open="labelOpen"
      scene="PRODUCT"
      :product-id="detail.product.id"
      :product-label="detail.product.name"
      @close="labelOpen = false"
    />
  </section>
</template>

<style scoped>
.panel-body {
  padding: 4px 24px 24px;
}

.detail-grid {
  display: grid;
  grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
  align-items: start;
  gap: 20px;
}

.detail-hero-image {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 340px;
  border-radius: 14px;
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

.stock-block {
  padding-bottom: 18px;
}

.stock-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
}

.stock-head h3,
.group-head h3 {
  margin: 0;
  color: var(--ink-strong);
  font-size: 0.82rem;
  font-weight: 680;
}

.stock-total {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
}

.stock-total strong {
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 0.9rem;
  font-variant-numeric: tabular-nums;
}

.stock-total small {
  color: var(--ink-faint, #64748b);
  font-size: 0.62rem;
}

.stock-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: 10px;
}

.stock-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 16px;
  padding: 6px 2px;
  border-bottom: 1px dashed var(--line-soft, #d8dee6);
}

.stock-row:last-child {
  border-bottom: 0;
}

.stock-row__name {
  color: var(--ink-muted, #334155);
  font-size: 0.76rem;
}

.stock-row__qty {
  color: var(--ink-strong, #0f172a);
  font-family: var(--font-mono);
  font-size: 0.76rem;
  font-variant-numeric: tabular-nums;
}

.stock-empty {
  margin: 10px 0 0;
  color: var(--ink-faint, #64748b);
  font-size: 0.76rem;
}

.info-group {
  margin-top: 20px;
  padding-top: 18px;
  border-top: 1px solid var(--line, #e2e8f0);
}

.detail-summary .panel-body > .info-group:first-child {
  margin-top: 0;
  padding-top: 0;
  border-top: 0;
}

.group-head {
  margin-bottom: 12px;
}

.info-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px 24px;
  margin: 0;
}

.info-list div {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--surface-sunken, #eef1f5);
}

.info-list dt {
  color: var(--ink-faint, #64748b);
  font-size: 0.66rem;
}

.info-list dd {
  margin: 0;
  color: var(--ink-strong, #0f172a);
  font-weight: 650;
  line-height: 1.4;
}

.detail-note {
  margin-top: 22px;
  padding: 16px 24px 0;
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

.detail-tabs {
  margin-bottom: 0;
}

.movement-head {
  align-items: center;
  flex-wrap: wrap;
}

.table-more {
  display: flex;
  justify-content: center;
  padding: 14px;
  border-top: 1px solid var(--line, #e2e8f0);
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

.mini-empty {
  padding: 22px 24px;
}

@media (max-width: 1100px) {
  .detail-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
