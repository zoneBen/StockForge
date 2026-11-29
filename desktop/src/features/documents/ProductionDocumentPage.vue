<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import ProductThumb from '@/components/ProductThumb.vue';
import DocumentLineage from './DocumentLineage.vue';
import PrintPreviewDrawer from '@/features/printing/PrintPreviewDrawer.vue';
import { errorMessage, listProductImages } from '@/api/client';
import { getProductionDocument } from '@/api/manufacturing';
import {
  documentStatusLabel,
  documentStatusTone,
  documentTypeLabel,
  isProductionDocType,
} from './documentModel';
import { formatDate } from '@/utils/date';
import { formatQuantity } from '@/utils/money';
import type { DocumentDetail } from '@/api/types';

const route = useRoute();
const documentId = computed(() => {
  const raw = route.params.documentId;
  return Array.isArray(raw) ? (raw[0] ?? '') : (raw ?? '');
});
const docType = computed(() => {
  const raw = route.query.doc_type;
  return (typeof raw === 'string' ? raw : '').toUpperCase();
});
const validType = computed(() => isProductionDocType(docType.value));
const productionEffect = computed(() => {
  switch (docType.value) {
    case 'PRODUCTION_ISSUE':
      return 'OUT';
    case 'PRODUCTION_RETURN':
    case 'PRODUCTION_RECEIPT':
      return 'IN';
    default:
      return 'NONE';
  }
});

const document = ref<DocumentDetail | null>(null);
const loading = ref(false);
const error = ref<string | null>(null);
const printOpen = ref(false);
const lineImages = ref<Record<string, string>>({});

onMounted(load);

async function load(): Promise<void> {
  if (!documentId.value || !validType.value) {
    error.value = '生产单据参数不正确';
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    document.value = await getProductionDocument(documentId.value, docType.value);
    void loadLineImages(document.value);
  } catch (loadError: unknown) {
    error.value = errorMessage(loadError);
  } finally {
    loading.value = false;
  }
}

/** Thumbnails are best-effort; missing images keep the placeholder. */
async function loadLineImages(detail: DocumentDetail | null): Promise<void> {
  if (!detail) {
    return;
  }
  const productIds = detail.lines.map((line) => line.product_id).filter(Boolean);
  if (productIds.length === 0) {
    return;
  }
  try {
    const images = await listProductImages(productIds);
    if (images.length === 0) {
      return;
    }
    const next = { ...lineImages.value };
    for (const image of images) {
      next[image.product_id] = image.url;
    }
    lineImages.value = next;
  } catch {
    // Keep placeholders; the document must stay readable.
  }
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="MANUFACTURING / PRODUCTION DOCUMENT"
      :title="documentTypeLabel(docType)"
      description="生产单据由工作单领料、退料或完工自动生成，只读；打印与下载使用服务端最终 PDF，成本按字段策略脱敏。"
    >
      <template #actions>
        <button
          v-if="document"
          type="button"
          class="primary-button"
          @click="printOpen = true"
        >
          打印 / 预览 PDF
        </button>
        <RouterLink :to="{ path: '/documents', query: { doc_type: docType } }" class="ghost-button">
          返回单据中心
        </RouterLink>
      </template>
    </PageHeader>

    <div v-if="!validType" class="notice-banner notice-banner--error">
      <span>不支持的生产单据类型 {{ docType || '（空）' }}。</span>
    </div>
    <div v-else-if="loading" class="table-loading"><span class="spinner" />正在读取生产单据…</div>
    <div v-else-if="error" class="notice-banner notice-banner--error">
      <div>
        <strong>生产单据加载失败</strong>
        <span>{{ error }}</span>
      </div>
      <button type="button" @click="load">重新加载</button>
    </div>

    <template v-else-if="document">
      <div class="split-layout">
        <div class="doc-main">
          <section class="panel doc-card">
            <div class="doc-head">
              <div>
                <p class="eyebrow">DOCUMENT</p>
                <h2>{{ document.doc_no }}</h2>
              </div>
              <span class="status-pill" :class="`status-pill--${documentStatusTone(document.status)}`">
                {{ documentStatusLabel(document.status) }}
              </span>
            </div>
            <dl class="summary-list">
              <div><dt>单据类型</dt><dd>{{ documentTypeLabel(docType) }}</dd></div>
              <div><dt>业务日期</dt><dd>{{ formatDate(document.doc_date) }}</dd></div>
              <div><dt>仓库</dt><dd>{{ document.warehouse?.name || '—' }}</dd></div>
              <div><dt>源单</dt><dd>{{ document.source_doc_no || '—' }}</dd></div>
              <div><dt>操作人</dt><dd>{{ document.created_by_name || '—' }}</dd></div>
              <div><dt>审核人</dt><dd>{{ document.approved_by_name || '—' }}</dd></div>
              <div><dt>销售人员</dt><dd>{{ document.salesperson?.name || '—' }}</dd></div>
              <div><dt>出库人员</dt><dd>{{ document.handler?.name || '—' }}</dd></div>
              <div><dt>备注</dt><dd>{{ document.remark || '—' }}</dd></div>
            </dl>
          </section>

          <section class="panel doc-card">
            <div class="doc-head">
              <div>
                <p class="eyebrow">LINES</p>
                <h2>明细</h2>
              </div>
              <span class="data-count">{{ document.lines.length }} lines</span>
            </div>
            <div class="table-scroll">
              <table class="data-table">
                <thead>
                  <tr>
                    <th>#</th>
                    <th>商品</th>
                    <th>规格</th>
                    <th class="align-right">数量</th>
                    <th class="align-right">单价 / 成本</th>
                    <th class="align-right">金额</th>
                    <th>批次</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="line in document.lines" :key="line.id">
                    <td class="mono-cell">{{ line.line_no }}</td>
                    <td>
                      <div class="product-cell">
                        <ProductThumb
                          :url="lineImages[line.product_id]"
                          :size="28"
                          :alt="line.product_name"
                        />
                        <RouterLink :to="`/products/${line.product_id}`" class="mono-cell product-link">
                          {{ line.product_code }}
                        </RouterLink>
                        <span class="muted-cell"> · {{ line.product_name }}</span>
                      </div>
                    </td>
                    <td class="muted-cell">{{ line.spec || '—' }}</td>
                    <td class="align-right mono-cell">{{ formatQuantity(line.quantity) }} {{ line.unit_name }}</td>
                    <td class="align-right">
                      <MoneyText
                        :value="line.unit_price"
                        resource="manufacturing.work_order"
                        field="unit_price"
                      />
                    </td>
                    <td class="align-right">
                      <MoneyText
                        :value="line.amount"
                        resource="manufacturing.work_order"
                        field="amount"
                      />
                    </td>
                    <td class="mono-cell">{{ line.batch_no || '—' }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>

          <DocumentLineage
            :doc-type="docType"
            :doc-id="documentId"
            :effect="productionEffect"
          />
        </div>

        <aside class="split-side">
          <section class="panel side-card">
            <p class="eyebrow">TOTAL</p>
            <dl class="summary-list">
              <div>
                <dt>数量合计</dt>
                <dd class="mono">{{ formatQuantity(document.total_qty) }}</dd>
              </div>
              <div>
                <dt>金额合计</dt>
                <dd>
                  <MoneyText
                    :value="document.total_amount"
                    resource="manufacturing.work_order"
                    field="total_amount"
                  />
                </dd>
              </div>
            </dl>
          </section>
          <section class="policy-note">
            <span class="policy-note__mark">只读</span>
            <p>
              生产单据由工作单自动生成，不能在本页编辑。领料、退料、完工请回到工作单执行；
              打印日志会记录本次打印。
            </p>
          </section>
        </aside>
      </div>

      <PrintPreviewDrawer
        :open="printOpen"
        :doc-type="docType"
        :doc-id="documentId"
        :doc-no="document.doc_no"
        @close="printOpen = false"
      />
    </template>
  </section>
</template>

<style scoped>
.doc-main {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 14px;
}

.doc-card {
  padding: 18px;
}

.doc-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 8px;
}

.doc-head h2 {
  margin: 4px 0 0;
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 1.05rem;
}

.product-cell {
  display: flex;
  align-items: center;
  gap: 8px;
}

.policy-note {
  padding: 15px;
  border-left: 2px solid var(--flow-blue);
  border-radius: 0 var(--radius-md) var(--radius-md) 0;
  background: var(--info-wash);
}

.policy-note__mark {
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  font-weight: 700;
  letter-spacing: 0.14em;
}

.policy-note p {
  margin: 7px 0 0;
  color: var(--ink-muted);
  font-size: 0.67rem;
  line-height: 1.6;
}
</style>
