<script setup lang="ts">
import { computed } from 'vue';
import MoneyText from '@/components/MoneyText.vue';
import ProductPicker from '@/components/ProductPicker.vue';
import { resolvePartnerPrice } from '@/api/client';
import { formatQuantity } from '@/utils/money';
import {
  decimalCompare,
  decimalDivide,
  decimalSubtract,
  decimalSum,
} from '@/utils/decimal';
import {
  documentBehavior,
  policyResourceForDocType,
} from './documentModel';
import {
  countedBaseQuantity,
  documentTotals,
  emptyDocumentLine,
  lineAmount,
  lineBaseQuantity,
  lineFromProduct,
  lineRemainingBase,
  lineReturnedBase,
  sourceRemainingQuantity,
  unitOptionsForProduct,
} from './documentForm';
import type { Product, Warehouse } from '@/api/types';
import type { DocumentLineModel } from './documentForm';

interface Props {
  lines: readonly DocumentLineModel[];
  products: readonly Product[];
  warehouses: readonly Warehouse[];
  disabled: boolean;
  priceMasked: boolean;
  docType: string;
  sourceLocked?: boolean;
  partnerId?: string;
  /** Available base quantity keyed by `${product_id}|${sku_id}`. */
  stockMap?: Record<string, string>;
  /** Whether stock sufficiency applies to this document type. */
  stockApplicable?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  sourceLocked: false,
  stockMap: () => ({}),
  stockApplicable: false,
});

const emit = defineEmits<{
  'update:lines': [lines: DocumentLineModel[]];
}>();

const behavior = computed(() => documentBehavior(props.docType));
const priced = computed(() => behavior.value?.priced ?? true);
const counted = computed(() => behavior.value?.counted ?? false);
const nextWarehouse = computed(() => behavior.value?.nextWarehouse ?? false);
const isReturnSource = computed(() =>
  props.docType === 'SALES_RETURN' ||
  props.docType === 'PURCHASE_RETURN' ||
  props.docType === 'RETAIL_RETURN',
);
const productsById = computed(
  () => new Map(props.products.map((product) => [product.id, product])),
);
const totals = computed(() =>
  documentTotals(props.lines, { docType: props.docType }),
);
const amountResource = computed(() => policyResourceForDocType(props.docType));
const warehouseOptions = computed(() =>
  props.warehouses.filter((warehouse) => warehouse.enabled),
);

interface LineStockStatus {
  available: string;
  needed: string;
  enough: boolean;
  shortage: string;
}

/**
 * Compares each line's cumulative base quantity against the warehouse stock
 * keyed by product + SKU. Cumulative because two lines of the same product
 * compete for the same balance.
 */
const stockStatus = computed(() => {
  const out = new Map<string, LineStockStatus>();
  if (!props.stockApplicable) {
    return out;
  }
  const consumed = new Map<string, string>();
  for (const line of props.lines) {
    if (!line.product_id) {
      continue;
    }
    const key = stockKey(line);
    const needed = decimalSum([consumed.get(key) ?? '0', lineBaseQuantity(line)], 6);
    consumed.set(key, needed);
    const available = props.stockMap[key] ?? '0';
    const enough = decimalCompare(needed, available) <= 0;
    out.set(line.key, {
      available,
      needed,
      enough,
      shortage: enough ? '0' : decimalSubtract(needed, available, 6),
    });
  }
  return out;
});

function stockKey(line: DocumentLineModel): string {
  return `${line.product_id}|${line.sku_id || '0'}`;
}

function lineStock(line: DocumentLineModel): LineStockStatus & { show: boolean } {
  const status = stockStatus.value.get(line.key);
  if (!status) {
    return { show: false, available: '0', needed: '0', enough: true, shortage: '0' };
  }
  return { show: true, ...status };
}

function updateLine(index: number, patch: Partial<DocumentLineModel>): void {
  emit(
    'update:lines',
    props.lines.map((line, lineIndex) =>
      lineIndex === index ? { ...line, ...patch } : line,
    ),
  );
}

async function selectProduct(index: number, product: Product): Promise<void> {
  const current = props.lines[index];
  const next = lineFromProduct(product, behavior.value);
  emit(
    'update:lines',
    props.lines.map((line, lineIndex) =>
      lineIndex === index
        ? {
            ...next,
            key: current?.key ?? next.key,
            quantity: current?.quantity ?? '',
            remark: current?.remark ?? '',
            batch_no: current?.batch_no ?? '',
            target_warehouse_id: current?.target_warehouse_id ?? '',
            counted_quantity: current?.counted_quantity ?? '',
          }
        : line,
    ),
  );

  // Apply the customer-specific price when one resolves for this quantity.
  if (!props.partnerId || !priced.value || props.priceMasked) {
    return;
  }
  try {
    const resolved = await resolvePartnerPrice({
      partnerId: props.partnerId,
      productId: product.id,
      skuId: product.default_sku_id,
      quantity: current?.quantity?.trim() || '1',
    });
    if (!resolved.found || !resolved.price) {
      return;
    }
    emit(
      'update:lines',
      props.lines.map((line) =>
        line.product_id === product.id && line.unit_price === next.unit_price
          ? { ...line, unit_price: resolved.price as string }
          : line,
      ),
    );
  } catch {
    // A missing price is not an error; the product default price stays.
  }
}

function clearProduct(index: number): void {
  const current = props.lines[index];
  const blank = emptyDocumentLine();
  emit(
    'update:lines',
    props.lines.map((line, lineIndex) =>
      lineIndex === index ? { ...blank, key: current?.key ?? blank.key } : line,
    ),
  );
}

function addLine(): void {
  if (props.sourceLocked) {
    return;
  }
  emit('update:lines', [...props.lines, emptyDocumentLine()]);
}

function removeLine(index: number): void {
  if (props.lines.length <= 1) {
    if (!props.sourceLocked) {
      emit('update:lines', [emptyDocumentLine()]);
    }
    return;
  }
  emit(
    'update:lines',
    props.lines.filter((_, lineIndex) => lineIndex !== index),
  );
}

function unitOptions(line: DocumentLineModel): Array<{ id: string; name: string; ratio: string }> {
  return unitOptionsForProduct(productsById.value.get(line.product_id), {
    unit_id: line.unit_id,
    unit_name: line.unit_name,
    ratio: line.ratio_to_base,
  });
}

function onUnitChange(index: number, unitId: string): void {
  const line = props.lines[index];
  if (!line) {
    return;
  }
  const option = unitOptions(line).find((item) => item.id === unitId);
  updateLine(index, {
    unit_id: unitId,
    unit_name: option?.name ?? '',
    ratio_to_base: option?.ratio ?? '1',
  });
}

function productLabel(line: DocumentLineModel): string {
  if (!line.product_id) {
    return '';
  }
  const details = [line.product_code, line.product_name, line.spec]
    .filter((value) => Boolean(value))
    .join(' · ');
  return details || line.product_id;
}

function onTargetWarehouseChange(index: number, warehouseId: string): void {
  const warehouse = props.warehouses.find((item) => item.id === warehouseId);
  updateLine(index, {
    target_warehouse_id: warehouseId,
    target_warehouse_name: warehouse?.name ?? '',
  });
}

function sourceHint(line: DocumentLineModel): string {
  if (!line.source_line_id) {
    return '';
  }
  const ratio = line.ratio_to_base || '1';
  const orderedBase = line.source_ordered || lineBaseQuantity(line);
  const used = isReturnSource.value ? line.source_returned : line.source_fulfilled;
  const ordered = decimalDivide(orderedBase, ratio, 6);
  const usedQty = decimalDivide(used || '0', ratio, 6);
  const remaining = sourceRemainingQuantity(line, props.docType);
  const usedLabel = isReturnSource.value ? '已退货' : '已出库';
  return `源单 ${formatQuantity(ordered)} ${line.unit_name} · ${usedLabel} ${formatQuantity(usedQty)} · 剩余 ${formatQuantity(remaining)}`;
}

function fulfillmentHint(line: DocumentLineModel): string {
  if (line.source_line_id) {
    return '';
  }
  const ratio = line.ratio_to_base || '1';
  if (props.docType === 'SALES_ORDER') {
    const fulfilled = decimalDivide(line.fulfilled_quantity || '0', ratio, 6);
    const remaining = decimalDivide(lineRemainingBase(line), ratio, 6);
    return `已出库 ${formatQuantity(fulfilled)} ${line.unit_name} · 剩余 ${formatQuantity(remaining)}`;
  }
  if (props.docType === 'SALES_DELIVERY' || props.docType === 'PURCHASE_RECEIPT') {
    const returned = lineReturnedBase(line);
    if (decimalCompare(returned, '0') > 0) {
      const remaining = decimalSubtract(lineBaseQuantity(line), returned, 6);
      return `已退货 ${formatQuantity(decimalDivide(returned, ratio, 6))} ${
        line.unit_name
      } · 可退 ${formatQuantity(decimalDivide(remaining, ratio, 6))}`;
    }
  }
  return '';
}

function quantityField(): 'quantity' | 'counted_quantity' {
  return counted.value ? 'counted_quantity' : 'quantity';
}

function onQuantityEnter(event: Event, index: number): void {
  const input = event.target as HTMLInputElement;
  const row = input.closest('tr');
  const nextRow = row?.nextElementSibling;
  const nextInput = nextRow?.querySelector<HTMLInputElement>(
    `input[data-field="${quantityField()}"]`,
  );
  if (nextInput) {
    nextInput.focus();
    nextInput.select();
    return;
  }
  if (index === props.lines.length - 1) {
    addLine();
  }
}
</script>

<template>
  <section>
    <div class="lines-scroll">
      <table class="lines-table">
        <thead>
          <tr>
            <th class="col-index">#</th>
            <th class="col-product">商品</th>
            <th class="col-qty">{{ counted ? '实盘数量' : '数量' }}</th>
            <th class="col-unit">单位</th>
            <th v-if="priced" class="col-price">单价</th>
            <th v-if="priced" class="col-amount">金额</th>
            <th v-if="stockApplicable" class="col-stock">可用库存（基本单位）</th>
            <th v-if="nextWarehouse" class="col-warehouse">调入仓库</th>
            <th class="col-batch">批次</th>
            <th class="col-remark">备注</th>
            <th class="col-action">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(line, index) in lines" :key="line.key">
            <td class="line-index">{{ index + 1 }}</td>

            <td class="line-cell line-cell--product">
              <ProductPicker
                v-if="!disabled && !sourceLocked"
                :products="products"
                :display-value="productLabel(line)"
                @select="(product) => selectProduct(index, product)"
                @clear="clearProduct(index)"
              />
              <span v-else class="line-static">{{ productLabel(line) || '—' }}</span>
              <span v-if="line.product_id" class="line-hint">
                基本数量
                {{ formatQuantity(counted ? countedBaseQuantity(line) : lineBaseQuantity(line)) }}
                <template v-if="line.track_batch"> · 批次追踪</template>
              </span>
              <span v-if="sourceHint(line)" class="line-hint line-hint--source">
                {{ sourceHint(line) }}
              </span>
              <span v-else-if="fulfillmentHint(line)" class="line-hint">
                {{ fulfillmentHint(line) }}
              </span>
            </td>

            <td class="line-cell">
              <input
                class="line-input"
                type="text"
                inputmode="decimal"
                :data-field="quantityField()"
                :value="counted ? line.counted_quantity : line.quantity"
                :disabled="disabled"
                :placeholder="counted ? '实盘数' : '0'"
                autocomplete="off"
                @input="
                  updateLine(
                    index,
                    counted
                      ? { counted_quantity: ($event.target as HTMLInputElement).value }
                      : { quantity: ($event.target as HTMLInputElement).value },
                  )
                "
                @keydown.enter.prevent="onQuantityEnter($event, index)"
              />
            </td>

            <td class="line-cell">
              <select
                class="line-input"
                :value="line.unit_id"
                :disabled="disabled || !line.product_id"
                @change="onUnitChange(index, ($event.target as HTMLSelectElement).value)"
              >
                <option v-for="option in unitOptions(line)" :key="option.id" :value="option.id">
                  {{ option.name }}
                </option>
              </select>
            </td>

            <td v-if="priced" class="line-cell">
              <MoneyText
                v-if="disabled"
                :value="line.unit_price || null"
                :resource="amountResource"
                field="unit_price"
              />
              <input
                v-else
                class="line-input"
                type="text"
                inputmode="decimal"
                :value="line.unit_price"
                :placeholder="priceMasked && line.hasMaskedPrice ? '已屏蔽，请重新输入' : '0.00'"
                autocomplete="off"
                @input="
                  updateLine(index, {
                    unit_price: ($event.target as HTMLInputElement).value,
                    hasMaskedPrice: false,
                  })
                "
              />
            </td>

            <td v-if="priced" class="line-cell line-cell--amount">
              <MoneyText
                :value="lineAmount(line, priced) || null"
                :resource="amountResource"
                field="amount"
              />
            </td>

            <td v-if="stockApplicable" class="line-cell line-cell--stock">
              <template v-if="lineStock(line).show">
                <span
                  class="stock-badge"
                  :class="lineStock(line).enough ? 'stock-badge--ok' : 'stock-badge--short'"
                >
                  {{ lineStock(line).enough ? '充足' : '不足' }}
                </span>
                <span
                  class="stock-qty"
                  :class="lineStock(line).enough ? 'stock-qty--ok' : 'stock-qty--short'"
                >
                  可用 {{ formatQuantity(lineStock(line).available) }}
                </span>
                <span v-if="!lineStock(line).enough" class="stock-short">
                  缺 {{ formatQuantity(lineStock(line).shortage) }}
                </span>
              </template>
              <span v-else class="line-hint">—</span>
            </td>

            <td v-if="nextWarehouse" class="line-cell">
              <select
                class="line-input"
                :value="line.target_warehouse_id"
                :disabled="disabled"
                @change="
                  onTargetWarehouseChange(
                    index,
                    ($event.target as HTMLSelectElement).value,
                  )
                "
              >
                <option value="">调入仓库</option>
                <option
                  v-for="warehouse in warehouseOptions"
                  :key="warehouse.id"
                  :value="warehouse.id"
                >
                  {{ warehouse.name }}
                </option>
              </select>
            </td>

            <td class="line-cell">
              <input
                class="line-input"
                type="text"
                :value="line.batch_no"
                :disabled="disabled"
                placeholder="批次"
                autocomplete="off"
                @input="updateLine(index, { batch_no: ($event.target as HTMLInputElement).value })"
              />
            </td>

            <td class="line-cell">
              <input
                class="line-input"
                type="text"
                :value="line.remark"
                :disabled="disabled"
                placeholder="备注"
                autocomplete="off"
                @input="updateLine(index, { remark: ($event.target as HTMLInputElement).value })"
              />
            </td>

            <td class="line-cell line-cell--action">
              <button
                v-if="!disabled"
                type="button"
                class="remove-line"
                :aria-label="`删除第 ${index + 1} 行`"
                @click="removeLine(index)"
              >
                移除
              </button>
              <span v-else class="muted-cell">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div class="lines-foot">
      <div class="lines-foot__actions">
        <button
          v-if="!disabled && !sourceLocked"
          type="button"
          class="ghost-button small-button"
          @click="addLine"
        >
          + 新增明细
        </button>
        <span v-if="sourceLocked" class="lines-hint">
          明细来自源单，可在剩余数量内调整；商品与源单行保持关联。
        </span>
        <span v-else class="lines-hint">
          回车跳到下一行数量；最后一行回车会新增一行。
        </span>
        <span v-if="counted" class="lines-hint">
          {{ docType === 'STOCKTAKE_ADJUST' ? '审核时按实盘差异生成调整流水。' : '仅记录实盘数量，不影响库存。' }}
        </span>
      </div>
      <div class="lines-totals">
        <span>
          数量合计
          <strong class="mono">{{ formatQuantity(totals.totalQty) }}</strong>
        </span>
        <span v-if="priced">
          金额合计
          <MoneyText
            :value="totals.totalAmount"
            :resource="amountResource"
            field="total_amount"
            strong
          />
        </span>
      </div>
    </div>
  </section>
</template>

<style scoped>
.lines-scroll {
  overflow-x: auto;
  border-top: 1px solid var(--line);
  border-bottom: 1px solid var(--line);
}

.lines-table {
  width: 100%;
  min-width: 920px;
  border-collapse: collapse;
}

.lines-table th {
  padding: 9px 8px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.57rem;
  font-weight: 650;
  letter-spacing: 0.07em;
  text-align: left;
  text-transform: uppercase;
  white-space: nowrap;
}

.lines-table td {
  padding: 6px 8px;
  border-top: 1px solid var(--line);
  vertical-align: middle;
}

.lines-table tr:first-child td {
  border-top: 0;
}

.col-index {
  width: 34px;
  text-align: center;
}

.col-product {
  min-width: 230px;
}

.col-qty {
  width: 96px;
}

.col-unit {
  width: 90px;
}

.col-price,
.col-amount {
  width: 104px;
  text-align: right;
}

.col-stock {
  width: 132px;
}

.col-warehouse {
  width: 132px;
}

.line-cell--stock {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 6px;
  font-family: var(--font-money);
  font-size: 0.66rem;
  white-space: nowrap;
}

.stock-badge {
  padding: 1px 6px;
  border-radius: 999px;
  font-family: var(--font-mono);
  font-size: 0.58rem;
  font-weight: 700;
  letter-spacing: 0.04em;
}

.stock-badge--ok {
  background: var(--success-wash);
  color: var(--success);
}

.stock-badge--short {
  background: var(--danger-wash);
  color: var(--danger);
}

.stock-qty--ok {
  color: var(--success);
}

.stock-qty--short {
  color: var(--danger);
  font-weight: 650;
}

.stock-short {
  color: var(--danger);
  font-weight: 650;
}

.col-batch {
  width: 108px;
}

.col-remark {
  width: 150px;
}

.col-action {
  width: 58px;
}

.line-index {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  text-align: center;
}

.line-cell {
  min-width: 0;
}

.line-cell--product {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.line-cell--amount {
  color: var(--ink-strong);
  font-family: var(--font-money);
  text-align: right;
}

.line-input {
  width: 100%;
  min-width: 0;
  height: 32px;
  padding: 0 8px;
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--surface-raised);
  color: var(--ink);
  font-size: 0.75rem;
}

.line-input:focus {
  border-color: var(--forge-orange);
  outline: none;
  box-shadow: 0 0 0 3px rgba(43, 90, 156, 0.1);
}

.line-input:disabled {
  background: var(--surface-muted);
  color: var(--ink-faint);
}

.line-static {
  overflow: hidden;
  min-height: 32px;
  padding: 7px 8px;
  border: 1px dashed var(--line);
  border-radius: 5px;
  background: var(--surface-muted);
  color: var(--ink);
  font-size: 0.74rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.line-hint {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.55rem;
}

.line-hint--source {
  color: var(--flow-blue);
}

.line-cell--action {
  text-align: center;
}

.remove-line {
  border: 0;
  background: transparent;
  color: var(--ink-faint);
  font-size: 0.67rem;
  cursor: pointer;
}

.remove-line:hover {
  color: var(--danger);
}

.lines-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 14px;
  padding: 12px 18px;
}

.lines-foot__actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
}

.lines-hint {
  color: var(--ink-faint);
  font-size: 0.62rem;
}

.lines-totals {
  display: flex;
  align-items: center;
  gap: 22px;
  color: var(--ink-muted);
  font-size: 0.7rem;
}

.lines-totals strong {
  margin-left: 6px;
  color: var(--ink-strong);
  font-size: 0.8rem;
}
</style>
