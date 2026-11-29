import type { DocumentLineInput, Product, StockRow } from '@/api/types';
import {
  decimalCompare,
  decimalMultiply,
  decimalSum,
  decimalToFixed,
  decimalToTrimmed,
} from '@/utils/decimal';

/** One editable cashier cart line. Money stays a decimal string end-to-end. */
export interface CartLine {
  key: string;
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string;
  sku_id: string;
  unit_id: string;
  unit_name: string;
  quantity: string;
  unit_price: string;
  track_batch: boolean;
}

export interface CartTotals {
  totalQty: string;
  totalAmount: string;
}

let cartSequence = 0;

export function newCartKey(): string {
  cartSequence += 1;
  return `cart-${cartSequence}`;
}

/** Builds a cart line with the product's retail price and base unit. */
export function cartLineFromProduct(product: Product): CartLine {
  return {
    key: newCartKey(),
    product_id: product.id,
    product_code: product.code,
    product_name: product.name,
    spec: product.spec ?? '',
    sku_id: product.default_sku_id,
    unit_id: product.base_unit_id,
    unit_name: product.base_unit_name,
    quantity: '1',
    unit_price: product.retail_price ?? '',
    track_batch: product.track_batch,
  };
}

/**
 * Adds a scanned/searched product. Re-scanning the same product/base SKU bumps
 * the existing quantity instead of creating a duplicate line.
 */
export function addProductToCart(
  lines: readonly CartLine[],
  product: Product,
): CartLine[] {
  const existingIndex = lines.findIndex(
    (line) =>
      line.product_id === product.id &&
      line.sku_id === product.default_sku_id &&
      line.unit_id === product.base_unit_id,
  );
  if (existingIndex < 0) {
    return [...lines, cartLineFromProduct(product)];
  }
  return lines.map((line, index) =>
    index === existingIndex
      ? {
          ...line,
          quantity: decimalToTrimmed(
            decimalSum([line.quantity || '0', '1'], 6),
            6,
          ),
        }
      : line,
  );
}

export function updateCartLine(
  lines: readonly CartLine[],
  key: string,
  patch: Partial<Omit<CartLine, 'key'>>,
): CartLine[] {
  return lines.map((line) => (line.key === key ? { ...line, ...patch } : line));
}

export function removeCartLine(
  lines: readonly CartLine[],
  key: string,
): CartLine[] {
  return lines.filter((line) => line.key !== key);
}

/** Line amount rounded to cents (half away from zero), '' when unparseable. */
export function cartLineAmount(line: CartLine): string {
  return decimalMultiply(line.quantity, line.unit_price, 2);
}

/** Cart totals as decimal strings; the server still computes the final total. */
export function cartTotals(lines: readonly CartLine[]): CartTotals {
  const totalQty = decimalSum(
    lines.map((line) => line.quantity),
    6,
  );
  const totalAmount = decimalSum(
    lines
      .map((line) => cartLineAmount(line))
      .filter((amount) => amount !== ''),
    2,
  );
  return {
    totalQty: decimalToTrimmed(totalQty || '0', 6),
    totalAmount: decimalToFixed(totalAmount || '0', 2),
  };
}

/** Serializes the cart into the shared document line input. */
export function cartToDocumentLines(
  lines: readonly CartLine[],
): DocumentLineInput[] {
  return lines
    .filter((line) => Boolean(line.product_id))
    .map((line) => ({
      product_id: line.product_id,
      sku_id: line.sku_id || undefined,
      unit_id: line.unit_id || undefined,
      quantity: line.quantity.trim() || '0',
      unit_price: line.unit_price.trim() || '0',
    }));
}

/** A cart product requirement distilled for stock checks. */
export interface CartStockRequirement {
  product_id: string;
  product_name: string;
  quantity: string;
}

export interface StockShortage {
  product_id: string;
  product_name: string;
  /** Aggregate cart quantity for this product. */
  required: string;
  /** Aggregate quantity available in the selected warehouse. */
  available: string;
}

/**
 * Aggregates stock rows into `productId -> available quantity`.
 * The stock API can return one row per SKU, so quantities are summed per product.
 */
export function aggregateStockByProduct(
  rows: readonly Pick<StockRow, 'product_id' | 'quantity'>[],
): Map<string, string> {
  const buckets = new Map<string, string[]>();
  for (const row of rows) {
    const quantities = buckets.get(row.product_id);
    if (quantities) {
      quantities.push(row.quantity);
    } else {
      buckets.set(row.product_id, [row.quantity]);
    }
  }
  const result = new Map<string, string>();
  for (const [productId, quantities] of buckets) {
    result.set(
      productId,
      decimalToTrimmed(decimalSum(quantities, 6), 6) || '0',
    );
  }
  return result;
}

/**
 * Returns every cart product whose aggregate quantity exceeds warehouse stock.
 * A product missing from the availability map counts as zero stock.
 */
export function findStockShortages(
  lines: readonly CartStockRequirement[],
  availableByProduct: ReadonlyMap<string, string>,
): StockShortage[] {
  const requiredByProduct = new Map<
    string,
    { product_name: string; quantities: string[] }
  >();
  for (const line of lines) {
    if (!line.product_id) {
      continue;
    }
    const entry = requiredByProduct.get(line.product_id);
    if (entry) {
      entry.quantities.push(line.quantity);
    } else {
      requiredByProduct.set(line.product_id, {
        product_name: line.product_name,
        quantities: [line.quantity],
      });
    }
  }

  const shortages: StockShortage[] = [];
  for (const [productId, entry] of requiredByProduct) {
    const required = decimalToTrimmed(decimalSum(entry.quantities, 6), 6) || '0';
    const available = decimalToTrimmed(
      availableByProduct.get(productId) ?? '0',
      6,
    ) || '0';
    if (decimalCompare(required, available) > 0) {
      shortages.push({
        product_id: productId,
        product_name: entry.product_name,
        required,
        available,
      });
    }
  }
  return shortages;
}

/** Returns the first cart problem, or null when the cart is checkout-ready. */
export function cartValidationError(lines: readonly CartLine[]): string | null {
  if (lines.length === 0) {
    return '购物车为空，请先扫描或搜索商品';
  }
  for (const [index, line] of lines.entries()) {
    const label = `第 ${index + 1} 行`;
    if (!line.quantity.trim()) {
      return `${label}：请填写数量`;
    }
    if (decimalCompare(line.quantity, '0') <= 0) {
      return `${label}：数量必须大于 0`;
    }
    if (!line.unit_price.trim()) {
      return `${label}：请填写单价`;
    }
    if (decimalCompare(line.unit_price, '0') <= 0) {
      return `${label}：零售单价必须大于 0`;
    }
  }
  return null;
}
