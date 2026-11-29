<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import ProductPicker from '@/components/ProductPicker.vue';
import PrintPreviewDrawer from '@/features/printing/PrintPreviewDrawer.vue';
import {
  createDocument,
  errorMessage,
  listStock,
  listWarehouses,
  transitionDocument,
  updateDocument,
} from '@/api/client';
import { listFinanceAccounts } from '@/api/finance';
import { PAYMENT_METHOD_OPTIONS } from '@/features/documents/documentModel';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { todayIso } from '@/utils/date';
import { decimalCompare, decimalSum, decimalToTrimmed } from '@/utils/decimal';
import { formatMoney } from '@/utils/money';
import {
  addProductToCart,
  aggregateStockByProduct,
  cartLineAmount,
  cartToDocumentLines,
  cartTotals,
  cartValidationError,
  findStockShortages,
  removeCartLine,
  updateCartLine,
} from './retailModel';
import type { CartLine } from './retailModel';
import type { DocumentDetail, FinanceAccount, Product, Warehouse } from '@/api/types';

const capabilities = useCapabilitiesStore();
const canView = computed(() => capabilities.can('sales.retail_sale.view'));
const canCreate = computed(() => capabilities.can('sales.retail_sale.create'));
const canApprove = computed(() => capabilities.can('sales.retail_sale.approve'));
const canPrint = computed(() => capabilities.can('printing.print.execute'));
const canViewAccounts = computed(() =>
  capabilities.can('finance.account.view'),
);

const knownProducts: Product[] = [];

const warehouses = ref<Warehouse[]>([]);
const warehouseId = ref('');
const paymentMethod = ref('CASH');
const accounts = ref<FinanceAccount[]>([]);
const accountId = ref('');
const accountManual = ref(false);
const accountsLoaded = ref(false);
const remark = ref('');
const cart = ref<CartLine[]>([]);

const optionsLoading = ref(false);
const optionsError = ref<string | null>(null);
const formError = ref<string | null>(null);
const notice = ref<string | null>(null);
const noticeTone = ref<'success' | 'error'>('success');
const busy = ref(false);

/** Draft already created for a failed submit/approve retry (avoids duplicates). */
const pending = ref<DocumentDetail | null>(null);
const printOpen = ref(false);
const printDoc = ref<DocumentDetail | null>(null);

const totals = computed(() => cartTotals(cart.value));

/* ------------------------------------------------------------------ */
/* Warehouse stock availability                                      */
/* ------------------------------------------------------------------ */

interface AlternativeStock {
  warehouseName: string;
  quantity: string;
  unit: string;
}

const stockByProduct = ref<Map<string, string>>(new Map());
const stockLoading = ref(false);
const stockReady = ref(false);
const stockError = ref<string | null>(null);
const alternativeStock = ref<Map<string, AlternativeStock>>(new Map());
let stockRequestSequence = 0;
let alternativeRequestSequence = 0;
let stockTimer: ReturnType<typeof setTimeout> | null = null;
let alternativeTimer: ReturnType<typeof setTimeout> | null = null;

const cartProductIds = computed(() => {
  const ids = new Set<string>();
  for (const line of cart.value) {
    if (line.product_id) {
      ids.add(line.product_id);
    }
  }
  return [...ids].sort();
});
/** Only changes when cart products change, not when quantities are edited. */
const cartProductKey = computed(() => cartProductIds.value.join('|'));

const shortages = computed(() =>
  stockReady.value && !stockError.value
    ? findStockShortages(cart.value, stockByProduct.value)
    : [],
);
const shortProductIds = computed(
  () => new Set(shortages.value.map((shortage) => shortage.product_id)),
);
/** A submitted document must stay retryable even if stock changed meanwhile. */
const stockBlocked = computed(
  () =>
    shortages.value.length > 0 &&
    pending.value?.status !== 'SUBMITTED',
);
const shortageMessage = computed(() => {
  const first = shortages.value[0];
  if (!first) {
    return null;
  }
  const warehouse = warehouses.value.find(
    (item) => item.id === warehouseId.value,
  );
  const warehouseLabel = warehouse?.name || warehouseId.value;
  return `商品 ${first.product_name} 在仓库 ${warehouseLabel} 可用 ${first.available}，购物车 ${first.required}，请调整数量或切换仓库`;
});

function lineStockLabel(line: CartLine): string {
  if (!warehouseId.value) {
    return '请选择仓库';
  }
  if (stockError.value) {
    return '库存未知，结算以服务端为准';
  }
  const available = stockByProduct.value.get(line.product_id);
  if (available === undefined) {
    return stockReady.value ? '当前仓库无库存' : '库存校验中…';
  }
  if (decimalCompare(available, '0') <= 0) {
    return '当前仓库无库存';
  }
  return `可用 ${available}${line.unit_name ? ` ${line.unit_name}` : ''}`;
}

function lineIsShort(line: CartLine): boolean {
  return shortProductIds.value.has(line.product_id);
}

function alternativeHint(productId: string): string | null {
  if (!shortProductIds.value.has(productId)) {
    return null;
  }
  const alternative = alternativeStock.value.get(productId);
  if (!alternative) {
    return null;
  }
  const unit = alternative.unit ? ` ${alternative.unit}` : '';
  return `该商品在 ${alternative.warehouseName} 有库存 ${alternative.quantity}${unit}，可切换仓库`;
}

const warehouseOptions = computed(() =>
  [...warehouses.value]
    .filter((warehouse) => warehouse.enabled)
    .sort((left, right) => {
      if (left.is_default === right.is_default) {
        return left.code.localeCompare(right.code);
      }
      return left.is_default ? -1 : 1;
    }),
);
const accountOptions = computed(() =>
  accounts.value
    .filter((account) => account.enabled)
    .sort((left, right) => left.name.localeCompare(right.name)),
);
const canSettle = computed(
  () =>
    canView.value &&
    canCreate.value &&
    !busy.value &&
    cart.value.length > 0 &&
    Boolean(warehouseId.value) &&
    Boolean(paymentMethod.value) &&
    !stockBlocked.value,
);
const settleLabel = computed(() => {
  if (busy.value) {
    return pending.value ? '正在继续结算…' : '正在结算…';
  }
  return canApprove.value ? '结算并审核' : '结算并提交';
});
/** A submitted-but-unapproved retry must not accept cart edits any more. */
const cartLocked = computed(
  () =>
    !canCreate.value ||
    busy.value ||
    pending.value?.status === 'SUBMITTED',
);

onMounted(async () => {
  if (canView.value) {
    await loadWarehouses();
  }
  if (canViewAccounts.value) {
    await loadAccounts();
  }
});

watch(
  () => capabilities.loaded,
  (loaded) => {
    if (!loaded) {
      return;
    }
    if (canView.value && warehouses.value.length === 0) {
      void loadWarehouses();
    }
    if (canViewAccounts.value && !accountsLoaded.value) {
      void loadAccounts();
    }
  },
);

watch(paymentMethod, (method) => {
  if (!accountManual.value) {
    applyAccountDefault(method);
  }
});

watch(warehouseId, () => {
  // Drop the previous warehouse immediately so stale availability never shows.
  stockRequestSequence += 1;
  alternativeRequestSequence += 1;
  stockByProduct.value = new Map();
  alternativeStock.value = new Map();
  stockReady.value = false;
  stockError.value = null;
  stockLoading.value = false;
  scheduleStockLoad(true);
});

watch(cartProductKey, () => {
  scheduleStockLoad(false);
});

// Surface blocked checkout reasons inline without waiting for a click.
let stockFormMessage: string | null = null;
watch(
  [shortageMessage, () => pending.value?.status],
  ([message, status]) => {
    if (message && status !== 'SUBMITTED') {
      stockFormMessage = message;
      formError.value = message;
      notice.value = null;
      return;
    }
    if (stockFormMessage && formError.value === stockFormMessage) {
      formError.value = null;
    }
    stockFormMessage = null;
  },
);

watch(
  () => shortages.value.map((shortage) => shortage.product_id).join('|'),
  () => {
    scheduleAlternativeHints();
  },
);

function scheduleStockLoad(immediate: boolean): void {
  if (stockTimer !== null) {
    clearTimeout(stockTimer);
    stockTimer = null;
  }
  if (immediate) {
    void loadStock();
    return;
  }
  stockTimer = setTimeout(() => {
    stockTimer = null;
    void loadStock();
  }, 250);
}

async function loadStock(): Promise<void> {
  const warehouse = warehouseId.value;
  const productIds = new Set(cartProductIds.value);
  stockRequestSequence += 1;
  const sequence = stockRequestSequence;
  if (!warehouse || productIds.size === 0) {
    stockByProduct.value = new Map();
    alternativeStock.value = new Map();
    stockReady.value = false;
    stockLoading.value = false;
    stockError.value = null;
    return;
  }
  stockLoading.value = true;
  stockError.value = null;
  stockReady.value = false;
  try {
    const result = await listStock({ warehouseId: warehouse, pageSize: 200 });
    if (sequence !== stockRequestSequence) {
      return;
    }
    const rows = result.items.filter((row) =>
      productIds.has(row.product_id),
    );
    stockByProduct.value = aggregateStockByProduct(rows);
    stockReady.value = true;
  } catch (error: unknown) {
    if (sequence !== stockRequestSequence) {
      return;
    }
    stockByProduct.value = new Map();
    stockReady.value = false;
    stockError.value = errorMessage(error);
  } finally {
    if (sequence === stockRequestSequence) {
      stockLoading.value = false;
    }
  }
}

function scheduleAlternativeHints(): void {
  if (alternativeTimer !== null) {
    clearTimeout(alternativeTimer);
  }
  alternativeTimer = setTimeout(() => {
    alternativeTimer = null;
    void loadAlternativeHints();
  }, 250);
}

/**
 * For short products, find one enabled warehouse (other than the selected one)
 * that has stock. Runs at most one listStock query per short product.
 */
async function loadAlternativeHints(): Promise<void> {
  const warehouse = warehouseId.value;
  const enabled = new Map<string, Warehouse>(
    warehouses.value
      .filter((item) => item.enabled)
      .map((item) => [item.id, item] as const),
  );
  const targets = shortages.value
    .map((shortage) => shortage.product_id)
    .filter((productId) => !alternativeStock.value.has(productId));
  if (!warehouse || enabled.size === 0 || targets.length === 0) {
    return;
  }
  alternativeRequestSequence += 1;
  const sequence = alternativeRequestSequence;
  const next = new Map(alternativeStock.value);
  for (const productId of targets) {
    try {
      const result = await listStock({ productId, pageSize: 200 });
      if (sequence !== alternativeRequestSequence || warehouse !== warehouseId.value) {
        return;
      }
      const buckets = new Map<string, { quantities: string[]; unit: string }>();
      for (const row of result.items) {
        if (row.warehouse_id === warehouse || !enabled.has(row.warehouse_id)) {
          continue;
        }
        const bucket = buckets.get(row.warehouse_id);
        if (bucket) {
          bucket.quantities.push(row.quantity);
        } else {
          buckets.set(row.warehouse_id, {
            quantities: [row.quantity],
            unit: row.unit_name,
          });
        }
      }
      let best: { warehouseId: string; quantity: string; unit: string } | null =
        null;
      for (const [warehouseKey, bucket] of buckets) {
        const quantity =
          decimalToTrimmed(decimalSum(bucket.quantities, 6), 6) || '0';
        if (decimalCompare(quantity, '0') <= 0) {
          continue;
        }
        if (!best || decimalCompare(quantity, best.quantity) > 0) {
          best = { warehouseId: warehouseKey, quantity, unit: bucket.unit };
        }
      }
      if (best) {
        const target = enabled.get(best.warehouseId);
        next.set(productId, {
          warehouseName: target?.name || target?.code || best.warehouseId,
          quantity: best.quantity,
          unit: best.unit,
        });
      }
    } catch {
      // Hints are optional; lookup failures must not affect checkout.
    }
  }
  if (sequence === alternativeRequestSequence) {
    alternativeStock.value = next;
  }
}

async function loadWarehouses(): Promise<void> {
  optionsLoading.value = true;
  optionsError.value = null;
  try {
    const result = await listWarehouses({ page: 1, pageSize: 200 });
    warehouses.value = result.items;
    if (!warehouseId.value) {
      warehouseId.value = defaultWarehouseId(result.items);
    }
  } catch (error: unknown) {
    optionsError.value = errorMessage(error);
  } finally {
    optionsLoading.value = false;
  }
}

function defaultWarehouseId(items: readonly Warehouse[]): string {
  const enabled = items.filter((warehouse) => warehouse.enabled);
  return (
    enabled.find((warehouse) => warehouse.is_default)?.id ??
    enabled[0]?.id ??
    items[0]?.id ??
    ''
  );
}

async function loadAccounts(): Promise<void> {
  accountsLoaded.value = true;
  try {
    const result = await listFinanceAccounts({
      enabled: true,
      page: 1,
      pageSize: 200,
    });
    accounts.value = result.items;
  } catch {
    accounts.value = [];
  }
  applyAccountDefault();
}

function accountTypeForPayment(method: string): string {
  switch (method.toUpperCase()) {
    case 'CASH':
      return 'CASH';
    case 'WECHAT':
      return 'WECHAT';
    case 'ALIPAY':
      return 'ALIPAY';
    case 'CARD':
    case 'BANK':
      return 'BANK';
    default:
      return '';
  }
}

function applyAccountDefault(method = paymentMethod.value): void {
  if (!canViewAccounts.value || accountOptions.value.length === 0) {
    accountId.value = '';
    return;
  }
  const targetType = accountTypeForPayment(method);
  const match =
    accountOptions.value.find(
      (account) => account.account_type?.toUpperCase() === targetType,
    ) ?? accountOptions.value[0];
  accountId.value = match?.id ?? '';
}

function onAccountChange(): void {
  accountManual.value = true;
}

function addProduct(product: Product): void {
  if (cartLocked.value) {
    return;
  }
  cart.value = addProductToCart(cart.value, product);
  formError.value = null;
  notice.value = null;
}

function onLineInput(key: string, field: 'quantity' | 'unit_price', event: Event): void {
  const value = (event.target as HTMLInputElement).value;
  cart.value = updateCartLine(
    cart.value,
    key,
    field === 'quantity' ? { quantity: value } : { unit_price: value },
  );
}

function removeLine(key: string): void {
  cart.value = removeCartLine(cart.value, key);
}

function clearCart(): void {
  if (cartLocked.value) {
    return;
  }
  cart.value = [];
  formError.value = null;
  notice.value = null;
}

function buildInput() {
  return {
    doc_type: 'RETAIL_SALE',
    doc_date: todayIso(),
    warehouse_id: warehouseId.value,
    payment_method: paymentMethod.value,
    account_id:
      canViewAccounts.value && accountId.value ? accountId.value : undefined,
    remark: remark.value.trim() || undefined,
    lines: cartToDocumentLines(cart.value),
  };
}

async function settle(): Promise<void> {
  if (stockBlocked.value) {
    formError.value =
      shortageMessage.value ?? '当前仓库库存不足，请调整数量或切换仓库';
    notice.value = null;
    return;
  }
  if (!canSettle.value) {
    return;
  }
  const validation = cartValidationError(cart.value);
  if (validation) {
    formError.value = validation;
    notice.value = null;
    return;
  }
  formError.value = null;
  notice.value = null;
  busy.value = true;
  try {
    if (!pending.value) {
      pending.value = await createDocument(buildInput());
    } else if (pending.value.status === 'DRAFT') {
      pending.value = await updateDocument(pending.value.id, {
        ...buildInput(),
        version: pending.value.version,
      });
    }

    if (pending.value.status === 'DRAFT') {
      pending.value = await transitionDocument(pending.value.id, 'submit');
    }
    if (canApprove.value && pending.value.status === 'SUBMITTED') {
      pending.value = await transitionDocument(pending.value.id, 'approve');
    }

    const document = pending.value;
    if (document.status === 'APPROVED' || document.status === 'SUBMITTED') {
      noticeTone.value = 'success';
      notice.value =
        document.status === 'APPROVED'
          ? `结算完成：${document.doc_no}，实收 ${formatMoney(document.total_amount)}`
          : `已提交：${document.doc_no}，等待审核后完成收款`;
      printDoc.value = document;
      if (canPrint.value) {
        printOpen.value = true;
      }
      cart.value = [];
      remark.value = '';
      paymentMethod.value = 'CASH';
      accountManual.value = false;
      applyAccountDefault('CASH');
      pending.value = null;
    } else {
      formError.value = `单据 ${document.doc_no} 当前状态为 ${document.status}，未完成结算`;
    }
  } catch (error: unknown) {
    formError.value = errorMessage(error);
    if (pending.value) {
      formError.value = `${formError.value}（单据 ${pending.value.doc_no} 已创建，可再次点击继续提交/审核）`;
    }
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <section class="workspace-page cashier-page">
    <PageHeader
      eyebrow="RETAIL / POS"
      title="零售收银台"
      description="扫码或搜索商品加入购物车，选择仓库与收款方式后一次完成零售出库、提交与审核。金额由服务端按零售价结算，客户端只做分币预览。"
    >
      <template #actions>
        <RouterLink to="/retail/documents" class="ghost-button">
          零售单据
        </RouterLink>
        <RouterLink to="/retail/daily-close" class="ghost-button">
          日结
        </RouterLink>
      </template>
    </PageHeader>

    <div v-if="!canView" class="notice-banner notice-banner--error">
      <span>当前账号无零售出库查看权限（sales.retail_sale.view）。</span>
    </div>

    <template v-else>
      <div v-if="optionsError" class="inline-warning">
        <span>仓库选项加载失败：{{ optionsError }}</span>
        <button type="button" @click="loadWarehouses">重试</button>
      </div>

      <div v-if="formError" class="notice-banner notice-banner--error" role="alert">
        <div>
          <strong>结算未完成</strong>
          <span>{{ formError }}</span>
        </div>
        <RouterLink v-if="pending" to="/retail/documents" class="banner-link">
          查看单据
        </RouterLink>
      </div>

      <div
        v-if="notice"
        class="notice-banner"
        :class="{ 'notice-banner--success': noticeTone === 'success' }"
        role="status"
      >
        <div>
          <strong>{{ notice }}</strong>
          <span v-if="printDoc && canPrint">已打开 58mm 小票预览，可直接打印。</span>
          <span v-else-if="printDoc">当前账号无打印权限，可到单据中心查看。</span>
        </div>
        <button type="button" @click="notice = null">关闭</button>
      </div>

      <div v-if="!canCreate" class="notice-banner">
        <span>当前账号无零售出库创建权限，购物车只读。</span>
      </div>

      <div class="pos-layout">
        <div class="pos-main">
          <section class="panel pos-search">
            <div class="pos-search__copy">
              <p class="eyebrow">SCAN / SEARCH</p>
              <h2>商品扫描</h2>
              <p>扫描条码，或输入商品编码 / 名称（至少 2 个字符）检索。</p>
            </div>
            <ProductPicker
              :products="knownProducts"
              :disabled="cartLocked"
              placeholder="扫描条码 / 搜索商品编码、名称"
              @select="addProduct"
            />
          </section>

          <section class="panel pos-cart">
            <div class="pos-cart__head">
              <div>
                <p class="eyebrow">CART / 购物车</p>
                <h2>本次交易 <span class="mono">{{ cart.length }}</span> 行</h2>
              </div>
              <button
                type="button"
                class="ghost-button small-button"
                :disabled="cart.length === 0 || cartLocked"
                @click="clearCart"
              >
                清空购物车
              </button>
            </div>

            <div v-if="cart.length === 0" class="pos-empty">
              <span class="pos-empty__mark">∅</span>
              <strong>还没有商品</strong>
              <p>从上方扫描或搜索商品加入购物车。</p>
            </div>

            <div v-else class="pos-cart__scroll">
              <table class="pos-table">
                <thead>
                  <tr>
                    <th>商品</th>
                    <th class="align-right">数量</th>
                    <th class="align-right">单价</th>
                    <th class="align-right">金额</th>
                    <th class="align-right">操作</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="line in cart" :key="line.key">
                    <td>
                      <div class="cart-product">
                        <span class="cart-product__code">{{ line.product_code }}</span>
                        <span class="cart-product__name">{{ line.product_name }}</span>
                        <span class="cart-product__meta">
                          {{ line.spec || '—' }} · {{ line.unit_name }}
                          <template v-if="line.track_batch"> · 批次追踪</template>
                        </span>
                      </div>
                    </td>
                    <td class="align-right qty-cell">
                      <input
                        class="pos-input pos-input--qty"
                        type="text"
                        inputmode="decimal"
                        :value="line.quantity"
                        :disabled="cartLocked"
                        aria-label="数量"
                        autocomplete="off"
                        @input="onLineInput(line.key, 'quantity', $event)"
                      />
                      <span
                        class="cart-stock"
                        :class="{ 'cart-stock--short': lineIsShort(line) }"
                      >
                        {{ lineStockLabel(line) }}
                      </span>
                      <span
                        v-if="alternativeHint(line.product_id)"
                        class="cart-stock cart-stock--hint"
                      >
                        {{ alternativeHint(line.product_id) }}
                      </span>
                    </td>
                    <td class="align-right">
                      <input
                        class="pos-input pos-input--price"
                        type="text"
                        inputmode="decimal"
                        :value="line.unit_price"
                        :disabled="cartLocked"
                        aria-label="单价"
                        autocomplete="off"
                        @input="onLineInput(line.key, 'unit_price', $event)"
                      />
                    </td>
                    <td class="align-right">
                      <MoneyText
                        :value="cartLineAmount(line) || null"
                        resource="sales.retail_sale"
                        field="amount"
                      />
                    </td>
                    <td class="align-right">
                      <button
                        type="button"
                        class="remove-line"
                        :disabled="cartLocked"
                        @click="removeLine(line.key)"
                      >
                        移除
                      </button>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>
        </div>

        <aside class="panel pos-settle">
          <p class="eyebrow">SETTLEMENT / 结算</p>
          <h2>收款</h2>

          <label class="form-field">
            <span>出货仓库 <em>*</em></span>
            <select
              v-model="warehouseId"
              :disabled="optionsLoading || cartLocked"
            >
              <option value="">请选择仓库</option>
              <option
                v-for="warehouse in warehouseOptions"
                :key="warehouse.id"
                :value="warehouse.id"
              >
                {{ warehouse.code }} · {{ warehouse.name }}
              </option>
            </select>
          </label>

          <label class="form-field">
            <span>收款方式 <em>*</em></span>
            <select v-model="paymentMethod" :disabled="cartLocked">
              <option
                v-for="option in PAYMENT_METHOD_OPTIONS"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
              </option>
            </select>
          </label>

          <label
            v-if="canViewAccounts && accountOptions.length > 0"
            class="form-field"
          >
            <span>收款账户</span>
            <select
              v-model="accountId"
              :disabled="cartLocked"
              @change="onAccountChange"
            >
              <option value="">自动匹配收款方式</option>
              <option
                v-for="account in accountOptions"
                :key="account.id"
                :value="account.id"
              >
                {{ account.name }} · {{ account.account_type }}
              </option>
            </select>
          </label>
          <p v-else class="settle-hint">
            将按收款方式自动匹配
          </p>

          <label class="form-field">
            <span>备注</span>
            <textarea
              v-model="remark"
              rows="2"
              maxlength="1000"
              :disabled="cartLocked"
              placeholder="选填，例如会员号、特殊说明"
            />
          </label>

          <dl class="pos-totals">
            <div>
              <dt>数量合计</dt>
              <dd class="mono">{{ totals.totalQty }}</dd>
            </div>
            <div class="pos-totals__grand">
              <dt>应收金额</dt>
              <dd>
                <MoneyText
                  :value="totals.totalAmount"
                  resource="sales.retail_sale"
                  field="total_amount"
                  strong
                />
              </dd>
            </div>
          </dl>

          <p v-if="!canApprove" class="settle-hint">
            当前账号无审核权限，结算后单据停留在待审核。
          </p>

          <p v-if="stockError" class="settle-hint stock-hint--warn">
            库存校验暂不可用（{{ stockError }}），结算仍以服务端校验为准。
          </p>
          <p v-else-if="stockLoading" class="settle-hint">
            正在校验当前仓库库存…
          </p>

          <button
            type="button"
            class="primary-button settle-button"
            :disabled="!canSettle"
            @click="settle"
          >
            {{ settleLabel }}
          </button>

          <p class="settle-policy">
            审核后由服务端写入库存台账并将实收记为应收金额，客户端不做权威记账。
          </p>
        </aside>
      </div>
    </template>

    <PrintPreviewDrawer
      v-if="canPrint && printDoc"
      :open="printOpen"
      doc-type="RETAIL_SALE"
      :doc-id="printDoc.id"
      :doc-no="printDoc.doc_no"
      @close="printOpen = false"
    />
  </section>
</template>

<style scoped>
.cashier-page {
  width: min(1380px, 100%);
}

.pos-layout {
  display: grid;
  align-items: start;
  gap: 16px;
  grid-template-columns: minmax(0, 1fr) 340px;
}

.pos-main {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 16px;
}

.pos-search {
  display: grid;
  align-items: center;
  gap: 18px;
  padding: 18px 20px;
  grid-template-columns: minmax(0, 0.9fr) minmax(280px, 1.1fr);
}

.pos-search__copy h2,
.pos-cart__head h2,
.pos-settle h2 {
  margin: 4px 0 0;
  color: var(--ink-strong);
  font-size: 1.06rem;
  font-weight: 680;
}

.pos-search__copy p {
  margin: 6px 0 0;
  color: var(--ink-muted);
  font-size: 0.72rem;
  line-height: 1.55;
}

.pos-cart {
  overflow: hidden;
}

.pos-cart__head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  padding: 18px 20px 14px;
}

.pos-cart__head h2 span {
  color: var(--ink-faint);
  font-size: 0.8rem;
  font-weight: 500;
}

.pos-cart__scroll {
  overflow-x: auto;
  border-top: 1px solid var(--line);
}

.pos-table {
  width: 100%;
  min-width: 640px;
  border-collapse: collapse;
}

.pos-table th {
  padding: 9px 12px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  font-weight: 650;
  letter-spacing: 0.08em;
  text-align: left;
  text-transform: uppercase;
}

.pos-table td {
  padding: 10px 12px;
  border-bottom: 1px solid var(--line);
  font-size: 0.76rem;
  vertical-align: middle;
}

.pos-table .align-right {
  text-align: right;
}

.pos-table tbody tr:last-child td {
  border-bottom: 0;
}

.cart-product {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 1px;
}

.cart-product__code {
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  font-weight: 650;
}

.cart-product__name {
  color: var(--ink-strong);
  font-weight: 620;
}

.cart-product__meta {
  color: var(--ink-faint);
  font-size: 0.6rem;
}

.pos-input {
  width: 82px;
  height: 30px;
  padding: 0 8px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  background: var(--surface-raised);
  color: var(--ink);
  font-family: var(--font-mono);
  font-size: 0.74rem;
  text-align: right;
}

.pos-input--price {
  width: 96px;
}

.pos-input:focus {
  border-color: var(--forge-orange);
  outline: none;
  box-shadow: 0 0 0 3px rgba(43, 90, 156, 0.1);
}

.pos-input:disabled {
  background: var(--surface-muted);
  color: var(--ink-faint);
}

.qty-cell {
  white-space: normal;
}

.cart-stock {
  display: block;
  margin-top: 3px;
  color: var(--ink-faint);
  font-size: 0.6rem;
  line-height: 1.35;
  text-align: right;
  white-space: normal;
}

.cart-stock--short {
  color: var(--danger);
  font-weight: 650;
}

.cart-stock--hint {
  color: var(--flow-blue);
}

.stock-hint--warn {
  color: var(--danger);
}

.remove-line {
  border: 0;
  background: transparent;
  color: var(--ink-faint);
  font-size: 0.68rem;
  cursor: pointer;
}

.remove-line:hover:not(:disabled) {
  color: var(--danger);
}

.pos-empty {
  display: flex;
  align-items: center;
  flex-direction: column;
  gap: 6px;
  padding: 52px 20px;
  border-top: 1px solid var(--line);
  text-align: center;
}

.pos-empty__mark {
  color: var(--line-strong);
  font-family: var(--font-mono);
  font-size: 1.9rem;
}

.pos-empty strong {
  color: var(--ink-strong);
  font-size: 0.86rem;
}

.pos-empty p {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.72rem;
}

.pos-settle {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 20px;
}

.pos-settle h2 {
  margin-bottom: 2px;
}

.pos-totals {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 4px 0 0;
  padding-top: 14px;
  border-top: 1px solid var(--line);
}

.pos-totals > div {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}

.pos-totals dt {
  color: var(--ink-faint);
  font-size: 0.7rem;
}

.pos-totals dd {
  margin: 0;
  color: var(--ink);
  font-family: var(--font-money);
  font-variant-numeric: tabular-nums;
  font-size: 0.78rem;
}

.pos-totals__grand {
  padding-top: 10px;
  border-top: 1px dashed var(--line-strong);
}

.pos-totals__grand dt {
  color: var(--ink-muted);
  font-weight: 650;
}

.pos-totals__grand dd {
  color: var(--forge-orange-deep);
  font-size: 1.45rem;
  font-weight: 720;
}

.settle-button {
  width: 100%;
  height: 44px;
  margin-top: 2px;
  font-size: 0.86rem;
}

.settle-hint,
.settle-policy {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.63rem;
  line-height: 1.55;
}

.banner-link {
  flex: 0 0 auto;
  color: inherit;
  font-size: 0.72rem;
  font-weight: 700;
  text-decoration: underline;
  text-underline-offset: 3px;
}

@media (max-width: 1080px) {
  .pos-layout {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 720px) {
  .pos-search {
    grid-template-columns: 1fr;
  }
}
</style>
