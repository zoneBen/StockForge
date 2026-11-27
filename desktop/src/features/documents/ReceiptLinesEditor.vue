<script setup lang="ts">
import { computed } from 'vue';
import MoneyText from '@/components/MoneyText.vue';
import ProductPicker from '@/components/ProductPicker.vue';
import { formatQuantity } from '@/utils/money';
import {
  emptyReceiptLine,
  policyResourceForDocType,
  receiptLineAmount,
  receiptLineBaseQuantity,
  receiptLineFromProduct,
  receiptTotals,
  unitOptionsForProduct,
} from './documentModel';
import type { Product } from '@/api/types';
import type { ReceiptLineModel } from './documentModel';

interface Props {
  lines: readonly ReceiptLineModel[];
  products: readonly Product[];
  disabled: boolean;
  priceMasked: boolean;
  docType?: string;
}

const props = withDefaults(defineProps<Props>(), {
  docType: 'PURCHASE_RECEIPT',
});

const emit = defineEmits<{
  'update:lines': [lines: ReceiptLineModel[]];
}>();

const productsById = computed(
  () => new Map(props.products.map((product) => [product.id, product])),
);
const totals = computed(() => receiptTotals(props.lines));
const amountResource = computed(() => policyResourceForDocType(props.docType));

function updateLine(index: number, patch: Partial<ReceiptLineModel>): void {
  emit(
    'update:lines',
    props.lines.map((line, lineIndex) =>
      lineIndex === index ? { ...line, ...patch } : line,
    ),
  );
}

function selectProduct(index: number, product: Product): void {
  const current = props.lines[index];
  const next = receiptLineFromProduct(product);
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
          }
        : line,
    ),
  );
}

function clearProduct(index: number): void {
  const current = props.lines[index];
  const blank = emptyReceiptLine();
  emit(
    'update:lines',
    props.lines.map((line, lineIndex) =>
      lineIndex === index ? { ...blank, key: current?.key ?? blank.key } : line,
    ),
  );
}

function addLine(): void {
  emit('update:lines', [...props.lines, emptyReceiptLine()]);
}

function removeLine(index: number): void {
  if (props.lines.length <= 1) {
    emit('update:lines', [emptyReceiptLine()]);
    return;
  }
  emit(
    'update:lines',
    props.lines.filter((_, lineIndex) => lineIndex !== index),
  );
}

function unitOptions(line: ReceiptLineModel): Array<{ id: string; name: string; ratio: string }> {
  return unitOptionsForProduct(productsById.value.get(line.product_id), {
    unit_id: line.unit_id,
    unit_name: line.unit_name,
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

function productLabel(line: ReceiptLineModel): string {
  if (!line.product_id) {
    return '';
  }
  const details = [line.product_code, line.product_name, line.spec]
    .filter((value) => Boolean(value))
    .join(' · ');
  return details || line.product_id;
}

function lineAmount(line: ReceiptLineModel): string {
  return receiptLineAmount(line);
}

function baseQuantity(line: ReceiptLineModel): string {
  return receiptLineBaseQuantity(line);
}

function onQuantityEnter(event: Event, index: number): void {
  const input = event.target as HTMLInputElement;
  const row = input.closest('.receipt-line');
  const nextRow = row?.nextElementSibling;
  const nextInput = nextRow?.querySelector<HTMLInputElement>(
    'input[data-field="quantity"]',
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
      <div class="lines-table">
        <div class="receipt-line receipt-line--head">
          <span>#</span>
          <span>商品</span>
          <span>数量</span>
          <span>单位</span>
          <span>单价</span>
          <span>金额</span>
          <span>批次</span>
          <span>备注</span>
          <span>操作</span>
        </div>

        <div
          v-for="(line, index) in lines"
          :key="line.key"
          class="receipt-line"
        >
          <span class="line-index">{{ index + 1 }}</span>

          <span class="line-cell line-cell--product">
            <ProductPicker
              v-if="!disabled"
              :products="products"
              :display-value="productLabel(line)"
              @select="(product) => selectProduct(index, product)"
              @clear="clearProduct(index)"
            />
            <span v-else class="line-static">{{ productLabel(line) || '—' }}</span>
            <span v-if="line.product_id" class="line-hint">
              基本数量 {{ formatQuantity(baseQuantity(line)) }}
              <template v-if="line.track_batch"> · 批量追踪</template>
            </span>
          </span>

          <span class="line-cell">
            <input
              class="line-input"
              type="text"
              inputmode="decimal"
              data-field="quantity"
              :value="line.quantity"
              :disabled="disabled"
              placeholder="0"
              autocomplete="off"
              @input="updateLine(index, { quantity: ($event.target as HTMLInputElement).value })"
              @keydown.enter.prevent="onQuantityEnter($event, index)"
            />
          </span>

          <span class="line-cell">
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
          </span>

          <span class="line-cell">
            <template v-if="disabled">
              <MoneyText
                :value="line.unit_price || null"
                :resource="amountResource"
                field="unit_price"
              />
            </template>
            <input
              v-else
              class="line-input"
              type="text"
              inputmode="decimal"
              :value="line.unit_price"
              :placeholder="priceMasked && line.hasMaskedPrice ? '已屏蔽，请重新输入' : '0.00'"
              autocomplete="off"
              @input="updateLine(index, { unit_price: ($event.target as HTMLInputElement).value, hasMaskedPrice: false })"
            />
          </span>

          <span class="line-cell line-cell--amount">
            <MoneyText
              :value="lineAmount(line) || null"
              :resource="amountResource"
              field="amount"
            />
          </span>

          <span class="line-cell">
            <input
              class="line-input"
              type="text"
              :value="line.batch_no"
              :disabled="disabled"
              placeholder="批次"
              autocomplete="off"
              @input="updateLine(index, { batch_no: ($event.target as HTMLInputElement).value })"
            />
          </span>

          <span class="line-cell">
            <input
              class="line-input"
              type="text"
              :value="line.remark"
              :disabled="disabled"
              placeholder="备注"
              autocomplete="off"
              @input="updateLine(index, { remark: ($event.target as HTMLInputElement).value })"
            />
          </span>

          <span class="line-cell line-cell--action">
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
          </span>
        </div>
      </div>
    </div>

    <div class="lines-foot">
      <div class="lines-foot__actions">
        <button
          v-if="!disabled"
          type="button"
          class="ghost-button small-button"
          @click="addLine"
        >
          + 新增明细
        </button>
        <span class="lines-hint">回车跳到下一行数量；最后一行回车会新增一行。</span>
      </div>
      <div class="lines-totals">
        <span>
          数量合计
          <strong class="mono">{{ formatQuantity(totals.totalQty) }}</strong>
        </span>
        <span>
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
  display: flex;
  min-width: 1080px;
  flex-direction: column;
}

.receipt-line {
  display: grid;
  align-items: center;
  gap: 6px;
  padding: 6px 10px;
  border-bottom: 1px solid var(--line);
  grid-template-columns:
    30px minmax(220px, 1.6fr) minmax(78px, 0.6fr) minmax(86px, 0.7fr)
    minmax(92px, 0.8fr) minmax(90px, 0.8fr) minmax(90px, 0.8fr)
    minmax(100px, 1fr) 54px;
}

.receipt-line:last-child {
  border-bottom: 0;
}

.receipt-line--head {
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.57rem;
  font-weight: 650;
  letter-spacing: 0.07em;
  text-transform: uppercase;
}

.line-index {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  text-align: center;
}

.line-cell {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
}

.line-cell--amount {
  align-items: flex-end;
  color: var(--ink-strong);
  font-size: 0.76rem;
  font-family: var(--font-money);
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
  box-shadow: 0 0 0 3px rgba(228, 87, 46, 0.1);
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

.line-cell--action {
  align-items: center;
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
