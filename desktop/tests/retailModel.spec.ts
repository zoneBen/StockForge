import { describe, expect, it } from 'vitest';
import {
  PAYMENT_METHOD_OPTIONS,
  documentBehavior,
  paymentMethodLabel,
  policyResourceForDocType,
} from '../src/features/documents/documentModel';
import {
  addProductToCart,
  aggregateStockByProduct,
  cartLineAmount,
  cartLineFromProduct,
  cartToDocumentLines,
  cartTotals,
  cartValidationError,
  findStockShortages,
  removeCartLine,
  updateCartLine,
} from '../src/features/retail/retailModel';
import type { CartLine } from '../src/features/retail/retailModel';
import type { Product } from '../src/api/types';

const product: Product = {
  id: 'p1',
  code: 'SKU-001',
  name: '矿泉水',
  category_id: null,
  category_name: null,
  product_type: 'FINISHED',
  base_unit_id: 'u1',
  base_unit_name: '瓶',
  brand: null,
  model: null,
  spec: '550ml',
  detail_note: null,
  barcode_default: '690000000001',
  track_batch: false,
  track_serial: false,
  shelf_life_days: 365,
  low_safe_stock: '0',
  high_safe_stock: null,
  enabled: true,
  default_sku_id: 's1',
  purchase_price: '1.2',
  retail_price: '2.5',
  wholesale_price: '2',
  min_price: '1',
  unit_conversions: [],
  primary_image_url: null,
};

const secondProduct: Product = {
  ...product,
  id: 'p2',
  code: 'SKU-002',
  name: '面包',
  default_sku_id: 's2',
  retail_price: '6.335',
};

function line(overrides: Partial<CartLine> = {}): CartLine {
  return {
    key: 'cart-test',
    product_id: 'p1',
    product_code: 'SKU-001',
    product_name: '矿泉水',
    spec: '550ml',
    sku_id: 's1',
    unit_id: 'u1',
    unit_name: '瓶',
    quantity: '1',
    unit_price: '2.5',
    track_batch: false,
    ...overrides,
  };
}

describe('retail document behaviours', () => {
  it('lists retail sale and return in the sales group', () => {
    const sale = documentBehavior('RETAIL_SALE');
    expect(sale).not.toBeNull();
    expect(sale?.group).toBe('sales');
    expect(sale?.partnerKind).toBeNull();
    expect(sale?.priced).toBe(true);
    expect(sale?.retail).toBe(true);
    expect(sale?.sourceType).toBeNull();
    expect(policyResourceForDocType('RETAIL_SALE')).toBe('sales.retail_sale');

    const returned = documentBehavior('RETAIL_RETURN');
    expect(returned?.group).toBe('sales');
    expect(returned?.partnerKind).toBeNull();
    expect(returned?.effect).toBe('IN');
    expect(returned?.retail).toBe(true);
    expect(returned?.sourceType).toBe('RETAIL_SALE');
    expect(policyResourceForDocType('RETAIL_RETURN')).toBe('sales.retail_return');
  });
});

describe('payment method labels', () => {
  it('maps the four server methods and falls back safely', () => {
    expect(PAYMENT_METHOD_OPTIONS).toHaveLength(4);
    expect(paymentMethodLabel('CASH')).toBe('现金');
    expect(paymentMethodLabel('wechat')).toBe('微信');
    expect(paymentMethodLabel('ALIPAY')).toBe('支付宝');
    expect(paymentMethodLabel('BANK')).toBe('银行卡');
    expect(paymentMethodLabel('OTHER')).toBe('OTHER');
    expect(paymentMethodLabel(null)).toBe('—');
  });
});

describe('cashier cart', () => {
  it('builds a cart line from the product retail price and base unit', () => {
    const cartLine = cartLineFromProduct(product);
    expect(cartLine.product_id).toBe('p1');
    expect(cartLine.sku_id).toBe('s1');
    expect(cartLine.unit_id).toBe('u1');
    expect(cartLine.quantity).toBe('1');
    expect(cartLine.unit_price).toBe('2.5');
  });

  it('merges repeated scans and never mutates the input array', () => {
    const original: CartLine[] = [];
    const first = addProductToCart(original, product);
    const second = addProductToCart(first, product);
    expect(original).toHaveLength(0);
    expect(first).toHaveLength(1);
    expect(second).toHaveLength(1);
    expect(second[0].quantity).toBe('2');
    expect(second[0].unit_price).toBe('2.5');
  });

  it('adds a distinct product as a new line', () => {
    const cart = addProductToCart([], product);
    const next = addProductToCart(cart, secondProduct);
    expect(next).toHaveLength(2);
    expect(next[1].product_code).toBe('SKU-002');
    expect(next[1].unit_price).toBe('6.335');
  });

  it('updates and removes lines immutably', () => {
    const cart = [line()];
    const updated = updateCartLine(cart, 'cart-test', { quantity: '3' });
    expect(cart[0].quantity).toBe('1');
    expect(updated[0].quantity).toBe('3');
    const removed = removeCartLine(updated, 'cart-test');
    expect(removed).toHaveLength(0);
    expect(updated).toHaveLength(1);
  });

  it('rounds line amounts to cents without float drift', () => {
    expect(cartLineAmount(line({ quantity: '3', unit_price: '0.335' }))).toBe('1.01');
    expect(cartLineAmount(line({ quantity: '0.1', unit_price: '1' }))).toBe('0.10');
    expect(cartLineAmount(line({ quantity: '1', unit_price: '' }))).toBe('');
  });

  it('sums quantities and amounts as decimal strings', () => {
    const totals = cartTotals([
      line({ key: 'a', quantity: '2', unit_price: '2.5' }),
      line({ key: 'b', quantity: '3', unit_price: '1' }),
    ]);
    expect(totals.totalQty).toBe('5');
    expect(totals.totalAmount).toBe('8.00');

    const decimalDrift = cartTotals([
      line({ key: 'a', quantity: '0.1', unit_price: '1' }),
      line({ key: 'b', quantity: '0.2', unit_price: '1' }),
    ]);
    expect(decimalDrift.totalQty).toBe('0.3');
    expect(decimalDrift.totalAmount).toBe('0.30');
  });

  it('serializes cart lines into the shared document input', () => {
    const input = cartToDocumentLines([
      line({ quantity: '2', unit_price: '2.5' }),
    ]);
    expect(input).toEqual([
      {
        product_id: 'p1',
        sku_id: 's1',
        unit_id: 'u1',
        quantity: '2',
        unit_price: '2.5',
      },
    ]);
  });

  it('reports the first checkout problem', () => {
    expect(cartValidationError([])).toContain('购物车为空');
    expect(cartValidationError([line({ quantity: '0' })])).toContain('数量必须大于 0');
    expect(cartValidationError([line({ unit_price: '' })])).toContain('请填写单价');
    expect(cartValidationError([line({ unit_price: '0' })])).toContain(
      '零售单价必须大于 0',
    );
    expect(cartValidationError([line()])).toBeNull();
  });
});

describe('warehouse stock availability', () => {
  it('aggregates multiple SKU rows into one product quantity', () => {
    const available = aggregateStockByProduct([
      { product_id: 'p1', quantity: '100.5' },
      { product_id: 'p1', quantity: '17.2' },
      { product_id: 'p2', quantity: '0' },
    ]);
    expect(available.get('p1')).toBe('117.7');
    expect(available.get('p2')).toBe('0');
    expect(available.has('p3')).toBe(false);
  });

  it('flags only cart products that exceed warehouse stock', () => {
    const available = new Map([
      ['p1', '2'],
      ['p2', '10'],
    ]);
    const shortages = findStockShortages(
      [
        { product_id: 'p1', product_name: '矿泉水', quantity: '3' },
        { product_id: 'p2', product_name: '面包', quantity: '1' },
      ],
      available,
    );
    expect(shortages).toEqual([
      {
        product_id: 'p1',
        product_name: '矿泉水',
        required: '3',
        available: '2',
      },
    ]);
  });

  it('treats a product missing from stock as unavailable', () => {
    const shortages = findStockShortages(
      [{ product_id: 'p1', product_name: '矿泉水', quantity: '1' }],
      new Map(),
    );
    expect(shortages).toEqual([
      {
        product_id: 'p1',
        product_name: '矿泉水',
        required: '1',
        available: '0',
      },
    ]);
  });

  it('does not flag a cart that exactly matches available stock', () => {
    const shortages = findStockShortages(
      [{ product_id: 'p1', product_name: '矿泉水', quantity: '2' }],
      new Map([['p1', '2']]),
    );
    expect(shortages).toEqual([]);
  });

  it('aggregates duplicate cart lines per product without float drift', () => {
    const lines = [
      { product_id: 'p1', product_name: '矿泉水', quantity: '0.1' },
      { product_id: 'p1', product_name: '矿泉水', quantity: '0.2' },
    ];
    expect(findStockShortages(lines, new Map([['p1', '0.3']]))).toEqual([]);
    expect(findStockShortages(lines, new Map([['p1', '0.29']]))).toEqual([
      {
        product_id: 'p1',
        product_name: '矿泉水',
        required: '0.3',
        available: '0.29',
      },
    ]);
  });
});
