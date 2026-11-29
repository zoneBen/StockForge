<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { message } from 'ant-design-vue';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import ProductThumb from '@/components/ProductThumb.vue';
import {
  createDocument,
  errorMessage,
  listLedger,
  listProductImages,
  listStock,
  listWarehouses,
  transitionDocument,
} from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDateTime, todayIso } from '@/utils/date';
import { formatQuantity } from '@/utils/money';
import {
  SUPPORTED_DOC_TYPES,
  directionLabel,
  directionTone,
  documentTypeLabel,
} from '@/features/documents/documentModel';
import type { LedgerRow, StockRow, Warehouse } from '@/api/types';

type InventoryTab = 'stock' | 'ledger';

const PAGE_SIZE = 20;

const capabilities = useCapabilitiesStore();
const route = useRoute();

const canViewStock = computed(() => capabilities.can('inventory.stock.view'));
const canViewLedger = computed(() => capabilities.can('inventory.ledger.view'));
const canCorrectStock = computed(
  () =>
    (capabilities.can('inventory.other_in.create') &&
      capabilities.can('inventory.other_in.approve')) ||
    (capabilities.can('inventory.other_out.create') &&
      capabilities.can('inventory.other_out.approve')),
);

const tabs = computed(() =>
  [
    { key: 'stock' as const, label: '库存余额', visible: canViewStock.value },
    { key: 'ledger' as const, label: '库存流水', visible: canViewLedger.value },
  ].filter((tab) => tab.visible),
);

const activeTab = ref<InventoryTab>(
  canViewStock.value ? 'stock' : canViewLedger.value ? 'ledger' : 'stock',
);
const tabLoaded = ref<Record<InventoryTab, boolean>>({
  stock: false,
  ledger: false,
});

const warehouses = ref<Warehouse[]>([]);
const warehousesError = ref<string | null>(null);

const stockKeyword = ref('');
const stockWarehouseId = ref('');
const stockPage = ref(1);
const stockItems = ref<StockRow[]>([]);
const stockTotal = ref(0);
const stockLoading = ref(false);
const stockError = ref<string | null>(null);
const stockImages = ref<Record<string, string>>({});

const correctionOpen = ref(false);
const correcting = ref<StockRow | null>(null);
const correctionDirection = ref<'IN' | 'OUT'>('IN');
const correctionQuantity = ref('');
const correctionReason = ref('');
const correctionSaving = ref(false);

const ledgerKeyword = ref('');
const ledgerWarehouseId = ref('');
const ledgerDocType = ref('');
const ledgerFrom = ref('');
const ledgerTo = ref('');
const ledgerPage = ref(1);
const ledgerItems = ref<LedgerRow[]>([]);
const ledgerTotal = ref(0);
const ledgerLoading = ref(false);
const ledgerError = ref<string | null>(null);

const stockTotalPages = computed(() =>
  Math.max(1, Math.ceil(stockTotal.value / PAGE_SIZE)),
);
const ledgerTotalPages = computed(() =>
  Math.max(1, Math.ceil(ledgerTotal.value / PAGE_SIZE)),
);

onMounted(async () => {
  const initialQuery = route.query.q;
  if (typeof initialQuery === 'string') {
    stockKeyword.value = initialQuery;
  }
  await loadWarehouses();
  if (canViewStock.value) {
    await loadStock();
    tabLoaded.value.stock = true;
  }
  if (canViewLedger.value && (activeTab.value === 'ledger' || !canViewStock.value)) {
    await loadLedger();
    tabLoaded.value.ledger = true;
  }
});

async function loadWarehouses(): Promise<void> {
  warehousesError.value = null;
  try {
    const result = await listWarehouses({ page: 1, pageSize: 200 });
    warehouses.value = result.items;
  } catch (error: unknown) {
    warehousesError.value = errorMessage(error);
  }
}

async function switchTab(tab: InventoryTab): Promise<void> {
  if (activeTab.value === tab) {
    return;
  }
  activeTab.value = tab;
  if (!tabLoaded.value[tab]) {
    if (tab === 'stock') {
      await loadStock();
    } else {
      await loadLedger();
    }
    tabLoaded.value[tab] = true;
  }
}

async function loadStock(): Promise<void> {
  stockLoading.value = true;
  stockError.value = null;
  try {
    const result = await listStock({
      q: stockKeyword.value.trim() || undefined,
      warehouseId: stockWarehouseId.value || undefined,
      page: stockPage.value,
      pageSize: PAGE_SIZE,
    });
    stockItems.value = result.items;
    stockTotal.value = result.total;
    void loadStockImages(result.items);
  } catch (error: unknown) {
    stockError.value = errorMessage(error);
    stockItems.value = [];
    stockTotal.value = 0;
  } finally {
    stockLoading.value = false;
  }
}

/**
 * Thumbnails are a progressive enhancement: a failed lookup leaves the map
 * untouched so every row falls back to the bundled placeholder.
 */
async function loadStockImages(rows: StockRow[]): Promise<void> {
  const productIds = rows.map((row) => row.product_id).filter(Boolean);
  if (productIds.length === 0) {
    return;
  }
  try {
    const images = await listProductImages(productIds);
    if (images.length === 0) {
      return;
    }
    const next = { ...stockImages.value };
    for (const image of images) {
      next[image.product_id] = image.url;
    }
    stockImages.value = next;
  } catch {
    // Keep placeholders; the list itself must stay usable.
  }
}

async function applyStockFilters(): Promise<void> {
  stockPage.value = 1;
  await loadStock();
}

async function resetStockFilters(): Promise<void> {
  stockKeyword.value = '';
  stockWarehouseId.value = '';
  stockPage.value = 1;
  await loadStock();
}

async function goToStockPage(next: number): Promise<void> {
  if (next < 1 || next > stockTotalPages.value || next === stockPage.value) {
    return;
  }
  stockPage.value = next;
  await loadStock();
}

async function loadLedger(): Promise<void> {
  ledgerLoading.value = true;
  ledgerError.value = null;
  try {
    const result = await listLedger({
      q: ledgerKeyword.value.trim() || undefined,
      warehouseId: ledgerWarehouseId.value || undefined,
      docType: ledgerDocType.value || undefined,
      from: ledgerFrom.value || undefined,
      to: ledgerTo.value || undefined,
      page: ledgerPage.value,
      pageSize: PAGE_SIZE,
    });
    ledgerItems.value = result.items;
    ledgerTotal.value = result.total;
  } catch (error: unknown) {
    ledgerError.value = errorMessage(error);
    ledgerItems.value = [];
    ledgerTotal.value = 0;
  } finally {
    ledgerLoading.value = false;
  }
}

async function applyLedgerFilters(): Promise<void> {
  ledgerPage.value = 1;
  await loadLedger();
}

async function resetLedgerFilters(): Promise<void> {
  ledgerKeyword.value = '';
  ledgerWarehouseId.value = '';
  ledgerDocType.value = '';
  ledgerFrom.value = '';
  ledgerTo.value = '';
  ledgerPage.value = 1;
  await loadLedger();
}

async function goToLedgerPage(next: number): Promise<void> {
  if (next < 1 || next > ledgerTotalPages.value || next === ledgerPage.value) {
    return;
  }
  ledgerPage.value = next;
  await loadLedger();
}

function openCorrection(row: StockRow): void {
  correcting.value = row;
  correctionDirection.value = 'IN';
  correctionQuantity.value = '';
  correctionReason.value = '';
  correctionOpen.value = true;
}

async function submitCorrection(): Promise<void> {
  const row = correcting.value;
  const quantity = Number(correctionQuantity.value);
  const reason = correctionReason.value.trim();
  if (!row) {
    return;
  }
  if (!Number.isFinite(quantity) || quantity <= 0) {
    message.warning('修正数量必须大于 0');
    return;
  }
  if (correctionDirection.value === 'OUT' && quantity > Number(row.quantity)) {
    message.warning('盘亏数量不能超过当前库存');
    return;
  }
  if (reason.length < 2) {
    message.warning('请填写修正原因');
    return;
  }
  correctionSaving.value = true;
  try {
    const docType = correctionDirection.value === 'IN' ? 'OTHER_IN' : 'OTHER_OUT';
    const created = await createDocument({
      doc_type: docType,
      doc_date: todayIso(),
      warehouse_id: row.warehouse_id,
      remark: `库存修正：${reason}`,
      lines: [
        {
          product_id: row.product_id,
          sku_id: row.sku_id === '0' ? undefined : row.sku_id,
          unit_id: row.unit_id,
          quantity: String(quantity),
          unit_price:
            correctionDirection.value === 'IN' ? row.avg_cost ?? '0' : '0',
          remark: reason,
        },
      ],
    });
    await transitionDocument(created.id, 'submit');
    await transitionDocument(created.id, 'approve');
    message.success(`库存修正已审核，单据号 ${created.doc_no}`);
    correctionOpen.value = false;
    await Promise.all([loadStock(), canViewLedger.value ? loadLedger() : Promise.resolve()]);
  } catch (error: unknown) {
    message.error(errorMessage(error));
  } finally {
    correctionSaving.value = false;
  }
}

function docTypeLabel(docType: string): string {
  return docType ? documentTypeLabel(docType) : '—';
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="INVENTORY / STOCK & LEDGER"
      title="库存查询"
      description="按商品与仓库查看库存余额与流水。成本、均价与金额按字段策略投影，仓库角色只会看到屏蔽值。"
    >
      <template #actions>
        <span class="status-pill status-pill--info">
          {{ capabilities.fieldPolicy('inventory.stock', 'stock_amount') === 'VISIBLE' ? '成本可见' : '成本已屏蔽' }}
        </span>
      </template>
    </PageHeader>

    <div v-if="!canViewStock && !canViewLedger" class="state-block state-block--error">
      <strong>没有库存查看权限</strong>
      <p>当前账号缺少 inventory.stock.view / inventory.ledger.view。</p>
    </div>

    <template v-else>
      <div v-if="warehousesError" class="inline-warning">
        <span>仓库选项未加载：{{ warehousesError }}</span>
        <button type="button" @click="loadWarehouses">重试</button>
      </div>

      <nav class="workspace-tabs" aria-label="库存视图">
        <button
          v-for="tab in tabs"
          :key="tab.key"
          type="button"
          class="workspace-tab"
          :class="{ 'is-active': tab.key === activeTab }"
          @click="switchTab(tab.key)"
        >
          {{ tab.label }}
        </button>
      </nav>

      <template v-if="activeTab === 'stock'">
        <form class="filter-bar" @submit.prevent="applyStockFilters">
          <label class="filter-field filter-field--wide">
            <span>商品 / 条码</span>
            <input
              v-model="stockKeyword"
              type="search"
              placeholder="编码 / 名称 / 条码"
              autocomplete="off"
            />
          </label>
          <label class="filter-field">
            <span>仓库</span>
            <select v-model="stockWarehouseId">
              <option value="">全部仓库</option>
              <option v-for="warehouse in warehouses" :key="warehouse.id" :value="warehouse.id">
                {{ warehouse.code }} · {{ warehouse.name }}
              </option>
            </select>
          </label>
          <div class="filter-actions">
            <button type="submit" class="primary-button">查询</button>
            <button type="button" class="ghost-button" @click="resetStockFilters">清除</button>
            <button
              type="button"
              class="ghost-button"
              :disabled="stockLoading"
              @click="loadStock"
            >
              刷新
            </button>
          </div>
        </form>

        <div v-if="stockError" class="notice-banner notice-banner--error">
          <div>
            <strong>库存余额加载失败</strong>
            <span>{{ stockError }}</span>
          </div>
          <button type="button" @click="loadStock">重新加载</button>
        </div>

        <section v-else class="data-panel">
          <div class="data-head">
            <div>
              <p class="eyebrow">STOCK BALANCE</p>
              <h2>库存余额</h2>
            </div>
            <span class="data-count">{{ stockTotal }} records</span>
          </div>

          <div class="table-scroll">
            <table class="data-table">
              <thead>
                <tr>
                  <th>商品</th>
                  <th>规格</th>
                  <th>仓库</th>
                  <th>单位</th>
                  <th class="align-right">数量</th>
                  <th class="align-right">平均成本</th>
                  <th class="align-right">库存金额</th>
                  <th>更新时间</th>
                  <th v-if="canCorrectStock">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="stockLoading">
                  <td :colspan="canCorrectStock ? 9 : 8" class="table-empty">
                    <span class="table-loading"><span class="spinner" />正在读取库存…</span>
                  </td>
                </tr>
                <template v-else>
                  <tr v-for="row in stockItems" :key="`${row.sku_id}-${row.warehouse_id}`">
                    <td>
                      <div class="product-cell">
                        <ProductThumb
                          :url="stockImages[row.product_id]"
                          :size="36"
                          :alt="row.product_name"
                        />
                        <RouterLink :to="`/products/${row.product_id}`" class="product-link">
                          <strong>{{ row.product_name }}</strong>
                          <span class="sub-line mono">{{ row.product_code }}</span>
                        </RouterLink>
                      </div>
                    </td>
                    <td class="muted-cell">{{ row.spec || '—' }}</td>
                    <td>{{ row.warehouse_name }}</td>
                    <td class="muted-cell">{{ row.unit_name }}</td>
                    <td class="align-right mono-cell">{{ formatQuantity(row.quantity) }}</td>
                    <td class="align-right">
                      <MoneyText
                        :value="row.avg_cost"
                        resource="inventory.stock"
                        field="avg_cost"
                      />
                    </td>
                    <td class="align-right">
                      <MoneyText
                        :value="row.stock_amount"
                        resource="inventory.stock"
                        field="stock_amount"
                      />
                    </td>
                    <td class="muted-cell">{{ formatDateTime(row.updated_at) }}</td>
                    <td v-if="canCorrectStock">
                      <button type="button" class="row-link" @click="openCorrection(row)">
                        修正
                      </button>
                    </td>
                  </tr>
                </template>
                <tr v-if="!stockLoading && stockItems.length === 0">
                  <td colspan="8" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">∅</span>
                      <strong>没有库存记录</strong>
                      <p>审核采购入库后，库存会在这里出现。</p>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <footer class="data-foot">
            <span>第 {{ stockPage }} / {{ stockTotalPages }} 页 · 每页 {{ PAGE_SIZE }} 条</span>
            <div class="pager">
              <button
                type="button"
                :disabled="stockPage <= 1 || stockLoading"
                @click="goToStockPage(stockPage - 1)"
              >
                上一页
              </button>
              <button
                type="button"
                :disabled="stockPage >= stockTotalPages || stockLoading"
                @click="goToStockPage(stockPage + 1)"
              >
                下一页
              </button>
            </div>
          </footer>
        </section>
      </template>

      <template v-else>
        <form class="filter-bar" @submit.prevent="applyLedgerFilters">
          <label class="filter-field filter-field--wide">
            <span>商品 / 单据号</span>
            <input
              v-model="ledgerKeyword"
              type="search"
              placeholder="商品或单据号"
              autocomplete="off"
            />
          </label>
          <label class="filter-field">
            <span>仓库</span>
            <select v-model="ledgerWarehouseId">
              <option value="">全部仓库</option>
              <option v-for="warehouse in warehouses" :key="warehouse.id" :value="warehouse.id">
                {{ warehouse.code }} · {{ warehouse.name }}
              </option>
            </select>
          </label>
          <label class="filter-field">
            <span>单据类型</span>
            <select v-model="ledgerDocType">
              <option value="">全部类型</option>
              <option v-for="type in SUPPORTED_DOC_TYPES" :key="type" :value="type">
                {{ documentTypeLabel(type) }}
              </option>
            </select>
          </label>
          <label class="filter-field">
            <span>起始日期</span>
            <input v-model="ledgerFrom" type="date" />
          </label>
          <label class="filter-field">
            <span>结束日期</span>
            <input v-model="ledgerTo" type="date" />
          </label>
          <div class="filter-actions">
            <button type="submit" class="primary-button">查询</button>
            <button type="button" class="ghost-button" @click="resetLedgerFilters">清除</button>
          </div>
        </form>

        <div v-if="ledgerError" class="notice-banner notice-banner--error">
          <div>
            <strong>库存流水加载失败</strong>
            <span>{{ ledgerError }}</span>
          </div>
          <button type="button" @click="loadLedger">重新加载</button>
        </div>

        <section v-else class="data-panel">
          <div class="data-head">
            <div>
              <p class="eyebrow">STOCK LEDGER</p>
              <h2>库存流水</h2>
            </div>
            <span class="data-count">{{ ledgerTotal }} records</span>
          </div>

          <div class="table-scroll">
            <table class="data-table">
              <thead>
                <tr>
                  <th>发生时间</th>
                  <th>单据号</th>
                  <th>类型</th>
                  <th>商品</th>
                  <th>仓库</th>
                  <th>方向</th>
                  <th class="align-right">数量</th>
                  <th class="align-right">单位成本</th>
                  <th class="align-right">金额</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="ledgerLoading">
                  <td colspan="9" class="table-empty">
                    <span class="table-loading"><span class="spinner" />正在读取流水…</span>
                  </td>
                </tr>
                <template v-else>
                  <tr v-for="row in ledgerItems" :key="row.id">
                    <td class="mono-cell">{{ formatDateTime(row.occurred_at) }}</td>
                    <td class="mono-cell">{{ row.doc_no || '—' }}</td>
                    <td class="muted-cell">{{ docTypeLabel(row.doc_type) }}</td>
                    <td>
                      <RouterLink :to="`/products/${row.product_id}`" class="product-link">
                        <strong>{{ row.product_name }}</strong>
                        <span class="sub-line mono">{{ row.product_code }}</span>
                      </RouterLink>
                    </td>
                    <td class="muted-cell">{{ row.warehouse_name }}</td>
                    <td>
                      <span class="status-pill" :class="directionTone(row.direction)">
                        {{ directionLabel(row.direction) }}
                      </span>
                    </td>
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
                </template>
                <tr v-if="!ledgerLoading && ledgerItems.length === 0">
                  <td colspan="9" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">∅</span>
                      <strong>没有流水记录</strong>
                      <p>调整筛选条件，或先审核一张采购入库单据。</p>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <footer class="data-foot">
            <span>第 {{ ledgerPage }} / {{ ledgerTotalPages }} 页 · 每页 {{ PAGE_SIZE }} 条</span>
            <div class="pager">
              <button
                type="button"
                :disabled="ledgerPage <= 1 || ledgerLoading"
                @click="goToLedgerPage(ledgerPage - 1)"
              >
                上一页
              </button>
              <button
                type="button"
                :disabled="ledgerPage >= ledgerTotalPages || ledgerLoading"
                @click="goToLedgerPage(ledgerPage + 1)"
              >
                下一页
              </button>
            </div>
          </footer>
        </section>
      </template>
    </template>

    <div v-if="correctionOpen && correcting" class="modal-mask" @click.self="correctionOpen = false">
      <div class="modal-card" role="dialog" aria-modal="true">
        <h3>库存修正 · {{ correcting.product_name }}</h3>
        <p class="correction-meta">
          {{ correcting.warehouse_name }} · 当前库存
          <strong>{{ formatQuantity(correcting.quantity) }} {{ correcting.unit_name }}</strong>
        </p>
        <div class="form-grid">
          <label class="form-field">
            <span>修正方向</span>
            <select v-model="correctionDirection">
              <option value="IN">盘盈（增加库存）</option>
              <option value="OUT">盘亏（减少库存）</option>
            </select>
          </label>
          <label class="form-field">
            <span>数量</span>
            <input v-model="correctionQuantity" inputmode="decimal" placeholder="修正数量" />
          </label>
        </div>
        <label class="form-field">
          <span>修正原因（必填）</span>
          <textarea
            v-model="correctionReason"
            class="correction-reason"
            maxlength="200"
            placeholder="例如：盘点差异、历史数据纠正、退货未入库"
          />
        </label>
        <p class="correction-hint">
          保存后将生成并审核一张“{{ correctionDirection === 'IN' ? '其他入库' : '其他出库' }}”单据，
          库存流水与审计日志保留完整痕迹；历史流水不会被修改。
        </p>
        <div class="modal-actions">
          <button type="button" class="ghost-button" @click="correctionOpen = false">取消</button>
          <button
            type="button"
            class="primary-button"
            :disabled="correctionSaving"
            @click="submitCorrection"
          >
            {{ correctionSaving ? '提交中…' : '保存修正' }}
          </button>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.sub-line {
  display: block;
  margin-top: 2px;
  color: var(--ink-faint);
  font-size: 0.62rem;
}

.row-link {
  border: 0;
  background: transparent;
  color: var(--flow-blue);
  font-size: 0.72rem;
  font-weight: 620;
  cursor: pointer;
}

.row-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.product-cell {
  display: flex;
  align-items: center;
  gap: 10px;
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

.correction-meta {
  margin: -6px 0 16px;
  color: var(--ink-muted);
  font-size: 0.72rem;
}

.correction-reason {
  min-height: 90px;
}

.correction-hint {
  margin: 12px 0 0;
  color: var(--ink-faint);
  font-size: 0.66rem;
  line-height: 1.6;
}

.modal-mask {
  position: fixed;
  inset: 0;
  z-index: 1200;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(15, 23, 42, 0.38);
}

.modal-card {
  width: min(560px, 96vw);
  max-height: 90vh;
  padding: 24px;
  overflow-y: auto;
  border-radius: 10px;
  background: var(--surface-raised);
  box-shadow: var(--shadow-md);
}

.modal-card h3 {
  margin: 0 0 18px;
  color: var(--ink-strong);
  font-size: 1rem;
}

.modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 20px;
}
</style>
