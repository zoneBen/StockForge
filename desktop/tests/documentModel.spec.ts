import { describe, expect, it } from 'vitest';
import {
  documentBehavior,
  documentStatusLabel,
  documentStatusTone,
  documentTypeLabel,
  fulfillmentStatusLabel,
  partnerKindLabel,
  permissionForDocType,
  policyResourceForDocType,
} from '../src/features/documents/documentModel';
import {
  documentTotals,
  emptyDocumentForm,
  emptyDocumentLine,
  lineAmount,
  lineFromProduct,
  mapDocumentLineToForm,
  mapDocumentToForm,
  sourceLinesToFormLines,
  sourceRemainingBase,
  sourceRemainingQuantity,
  toDocumentInput,
  unitOptionsForProduct,
  validateDocumentForm,
} from '../src/features/documents/documentForm';
import type { DocumentLineModel } from '../src/features/documents/documentForm';
import type { DocumentDetail, DocumentLine, Product } from '../src/api/types';

function line(overrides: Partial<DocumentLineModel> = {}): DocumentLineModel {
  return {
    ...emptyDocumentLine(),
    key: 'line-test',
    product_id: 'p1',
    product_code: 'RAW-001',
    product_name: '金属片',
    spec: '原材料',
    sku_id: 's1',
    unit_id: 'u1',
    unit_name: '张',
    ratio_to_base: '1',
    quantity: '1',
    unit_price: '2.5',
    ...overrides,
  };
}

function savedLine(overrides: Partial<DocumentLine> = {}): DocumentLine {
  return {
    id: 'l1',
    line_no: 1,
    product_id: 'p1',
    product_code: 'RAW-001',
    product_name: '金属片',
    spec: '原材料',
    sku_id: 's1',
    unit_id: 'u1',
    unit_name: '张',
    quantity: '2.000000',
    base_quantity: '2.000000',
    unit_price: '2.500000',
    amount: '5.0000',
    warehouse_id: 'wh-1',
    batch_no: '',
    remark: '',
    fulfilled_quantity: '0.000000',
    returned_quantity: '0.000000',
    ...overrides,
  };
}

function doc(overrides: Partial<DocumentDetail> = {}): DocumentDetail {
  return {
    id: 'doc-1',
    doc_no: 'CG-202611-00001',
    doc_type: 'PURCHASE_RECEIPT',
    doc_date: '2026-11-27',
    status: 'DRAFT',
    fulfillment_status: 'NONE',
    version: 3,
    total_qty: '38.000000',
    total_amount: '8.0000',
    discount_amount: '0.0000',
    tax_amount: '0.0000',
    debt_amount: '0.0000',
    remark: 'smoke',
    created_by: 'u9',
    created_by_name: '示例用户',
    approved_by_name: '',
    salesperson: null,
    handler: null,
    can_unapprove: false,
    partner: { id: 'sup-1', name: '示例供应商' },
    warehouse: { id: 'wh-1', name: '主仓' },
    approved_by: null,
    approved_at: null,
    lines: [savedLine()],
    ...overrides,
  };
}

const product: Product = {
  id: 'p1',
  code: 'RAW-001',
  name: '金属片',
  category_id: null,
  category_name: null,
  product_type: 'RAW',
  base_unit_id: 'u1',
  base_unit_name: '张',
  brand: null,
  model: null,
  spec: null,
  detail_note: null,
  barcode_default: null,
  track_batch: true,
  track_serial: false,
  shelf_life_days: null,
  low_safe_stock: '0',
  high_safe_stock: null,
  enabled: true,
  default_sku_id: 's1',
  purchase_price: '2.5',
  retail_price: '9',
  wholesale_price: '7',
  min_price: '0',
  unit_conversions: [{ unit_id: 'u2', unit_name: '箱', ratio_to_base: '12' }],
  primary_image_url: null,
};

describe('document type registry', () => {
  it('covers the M2-A types and maps policy resources', () => {
    expect(documentTypeLabel('SALES_ORDER')).toBe('销售订单');
    expect(documentTypeLabel('SALES_DELIVERY')).toBe('销售出库');
    expect(documentTypeLabel('SALES_RETURN')).toBe('销售退货');
    expect(documentTypeLabel('PURCHASE_RETURN')).toBe('采购退货');
    expect(documentTypeLabel('TRANSFER')).toBe('调拨单');
    expect(documentTypeLabel('STOCKTAKE_ENTRY')).toBe('盘点录入');
    expect(documentTypeLabel('STOCKTAKE_ADJUST')).toBe('盘点复盘');
    expect(documentTypeLabel('RETAIL_SALE')).toBe('零售出库');
    expect(documentTypeLabel('RETAIL_RETURN')).toBe('零售退货');
    expect(policyResourceForDocType('SALES_DELIVERY')).toBe('sales.sales_delivery');
    expect(policyResourceForDocType('RETAIL_SALE')).toBe('sales.retail_sale');
    expect(policyResourceForDocType('RETAIL_RETURN')).toBe('sales.retail_return');
    expect(policyResourceForDocType('TRANSFER')).toBe('inventory.transfer');
    expect(policyResourceForDocType('STOCKTAKE_ADJUST')).toBe('inventory.stocktake');
    expect(permissionForDocType('SALES_RETURN', 'approve')).toBe(
      'sales.sales_return.approve',
    );
  });

  it('declares partner, source, transfer and counted behaviour', () => {
    expect(documentBehavior('SALES_ORDER')?.partnerKind).toBe('CUSTOMER');
    expect(documentBehavior('PURCHASE_RETURN')?.partnerKind).toBe('SUPPLIER');
    expect(documentBehavior('TRANSFER')?.partnerKind).toBeNull();
    expect(documentBehavior('TRANSFER')?.nextWarehouse).toBe(true);
    expect(documentBehavior('STOCKTAKE_ADJUST')?.counted).toBe(true);
    expect(documentBehavior('SALES_DELIVERY')?.sourceType).toBe('SALES_ORDER');
    expect(documentBehavior('SALES_RETURN')?.sourceType).toBe('SALES_DELIVERY');
    expect(documentBehavior('PURCHASE_RETURN')?.sourceType).toBe('PURCHASE_RECEIPT');
    expect(documentBehavior('RETAIL_SALE')?.partnerKind).toBeNull();
    expect(documentBehavior('RETAIL_SALE')?.retail).toBe(true);
    expect(documentBehavior('RETAIL_RETURN')?.sourceType).toBe('RETAIL_SALE');
    expect(documentBehavior('RETAIL_RETURN')?.effect).toBe('IN');
    expect(documentBehavior('NOPE')).toBeNull();
    expect(partnerKindLabel('CUSTOMER')).toBe('客户');
  });

  it('maps status and fulfillment labels', () => {
    expect(documentStatusLabel('DRAFT')).toBe('草稿');
    expect(documentStatusLabel('SUBMITTED')).toBe('待审核');
    expect(documentStatusLabel('APPROVED')).toBe('已审核');
    expect(documentStatusLabel('VOID')).toBe('已作废');
    expect(documentStatusTone('DRAFT')).toBe('status-pill--warn');
    expect(documentStatusTone('APPROVED')).toBe('status-pill--ok');
    expect(fulfillmentStatusLabel('NONE')).toBe('未履约');
    expect(fulfillmentStatusLabel('PARTIAL')).toBe('部分履约');
    expect(fulfillmentStatusLabel('COMPLETE')).toBe('已完成');
  });

  it('returns unit options including conversions', () => {
    expect(unitOptionsForProduct(product)).toEqual([
      { id: 'u1', name: '张', ratio: '1' },
      { id: 'u2', name: '箱', ratio: '12' },
    ]);
  });

  it('picks customer or supplier price when selecting a product', () => {
    expect(lineFromProduct(product, documentBehavior('SALES_ORDER')).unit_price).toBe('9');
    expect(lineFromProduct(product, documentBehavior('PURCHASE_RECEIPT')).unit_price).toBe(
      '2.5',
    );
    expect(lineFromProduct(product, documentBehavior('RETAIL_SALE')).unit_price).toBe('9');
    expect(lineFromProduct(product, documentBehavior('RETAIL_RETURN')).unit_price).toBe('9');
    expect(lineFromProduct(product, documentBehavior('TRANSFER')).unit_price).toBe('');
  });
});

describe('document totals', () => {
  it('uses unit ratios and quantity*price', () => {
    const totals = documentTotals(
      [
        line({ quantity: '2', unit_price: '2.5', ratio_to_base: '1' }),
        line({ key: 'line-2', quantity: '3', unit_price: '1', ratio_to_base: '12' }),
      ],
      { docType: 'PURCHASE_RECEIPT' },
    );
    expect(totals.totalQty).toBe('38.000000');
    expect(totals.totalAmount).toBe('8.0000');
    expect(totals.hasMaskedPrice).toBe(false);
  });

  it('flags masked prices and excludes them from the amount', () => {
    const totals = documentTotals(
      [
        line({ quantity: '2', unit_price: '2.5' }),
        line({ key: 'line-2', quantity: '1', unit_price: '', hasMaskedPrice: true }),
      ],
      { docType: 'SALES_DELIVERY' },
    );
    expect(totals.totalAmount).toBe('5.0000');
    expect(totals.hasMaskedPrice).toBe(true);
  });

  it('totals counted quantities and omits amounts for non-priced types', () => {
    const totals = documentTotals(
      [
        line({ quantity: '', counted_quantity: '3', ratio_to_base: '1' }),
        line({ key: 'line-2', quantity: '', counted_quantity: '2', ratio_to_base: '12' }),
      ],
      { docType: 'STOCKTAKE_ADJUST' },
    );
    expect(totals.totalQty).toBe('27.000000');
    expect(totals.totalAmount).toBe('0.0000');
    expect(lineAmount(line(), false)).toBe('');
  });
});

describe('document mapping', () => {
  it('maps saved lines including source and target warehouses', () => {
    const mapped = mapDocumentLineToForm(
      savedLine({
        source_line_id: 'src-1',
        target_warehouse_id: 'wh-2',
        target_warehouse_name: '二号仓',
        counted_quantity: '4',
        fulfilled_quantity: '1.000000',
        returned_quantity: '0.500000',
      }),
      { priceMasked: true, priced: true },
    );
    expect(mapped.source_line_id).toBe('src-1');
    expect(mapped.target_warehouse_id).toBe('wh-2');
    expect(mapped.counted_quantity).toBe('4');
    expect(mapped.fulfilled_quantity).toBe('1.000000');
    expect(mapped.returned_quantity).toBe('0.500000');
    expect(mapped.hasMaskedPrice).toBe(true);
    expect(mapped.unit_price).toBe('');
  });

  it('trims trailing decimal zeros when mapping saved lines for editing', () => {
    const mapped = mapDocumentLineToForm(
      savedLine({
        quantity: '6.000000',
        unit_price: '2.500000',
        counted_quantity: '2.500000',
      }),
    );
    expect(mapped.quantity).toBe('6');
    expect(mapped.unit_price).toBe('2.5');
    expect(mapped.counted_quantity).toBe('2.5');
  });

  it('maps a whole delivery and merges source line information', () => {
    const source = doc({
      id: 'so-1',
      doc_no: 'XS-202611-00001',
      doc_type: 'SALES_ORDER',
      partner: { id: 'cus-1', name: '客户甲' },
      lines: [
        savedLine({
          id: 'so-l1',
          base_quantity: '12.000000',
          fulfilled_quantity: '5.000000',
        }),
      ],
    });
    const delivery = doc({
      id: 'sd-1',
      doc_type: 'SALES_DELIVERY',
      source_doc_id: 'so-1',
      source_doc_no: 'XS-202611-00001',
      partner: { id: 'cus-1', name: '客户甲' },
      lines: [savedLine({ source_line_id: 'so-l1', warehouse_id: 'wh-1' })],
    });
    const form = mapDocumentToForm(delivery, {
      priceMasked: false,
      products: [product],
      sourceDocument: source,
    });
    expect(form.source_doc_id).toBe('so-1');
    expect(form.source_doc_no).toBe('XS-202611-00001');
    expect(form.source_partner_id).toBe('cus-1');
    expect(form.lines[0].source_line_id).toBe('so-l1');
    expect(form.lines[0].source_ordered).toBe('12.000000');
    expect(form.lines[0].source_fulfilled).toBe('5.000000');
  });

  it('serializes by document behaviour', () => {
    const receipt = emptyDocumentForm('PURCHASE_RECEIPT', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
      partnerId: 'sup-1',
    });
    receipt.lines = [line()];
    const receiptInput = toDocumentInput(receipt);
    expect(receiptInput.partner_id).toBe('sup-1');
    expect(receiptInput.source_doc_id).toBeUndefined();
    expect(receiptInput.lines[0].unit_price).toBe('2.5');

    const transfer = emptyDocumentForm('TRANSFER', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
    });
    transfer.lines = [
      line({ target_warehouse_id: 'wh-2', unit_price: '99' }),
    ];
    const transferInput = toDocumentInput(transfer);
    expect(transferInput.partner_id).toBeUndefined();
    expect(transferInput.lines[0].target_warehouse_id).toBe('wh-2');
    expect(transferInput.lines[0].unit_price).toBe('0');

    const stocktake = emptyDocumentForm('STOCKTAKE_ENTRY', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
    });
    stocktake.lines = [line({ quantity: '', counted_quantity: '8' })];
    const stocktakeInput = toDocumentInput(stocktake);
    expect(stocktakeInput.partner_id).toBeUndefined();
    expect(stocktakeInput.lines[0].counted_quantity).toBe('8');
    expect(stocktakeInput.lines[0].quantity).toBe('8');
    expect(stocktakeInput.lines[0].unit_price).toBe('0');
    expect(stocktakeInput.version).toBeUndefined();
  });

  it('keeps the retail payment method through mapping and serialization', () => {
    const retail = doc({
      doc_type: 'RETAIL_SALE',
      partner: null,
      payment_method: 'WECHAT',
      paid_amount: '9.0000',
    });
    const form = mapDocumentToForm(retail, { products: [product] });
    expect(form.payment_method).toBe('WECHAT');
    expect(toDocumentInput(form).payment_method).toBe('WECHAT');

    const sale = emptyDocumentForm('RETAIL_SALE', {
      docDate: '2026-11-28',
      warehouseId: 'wh-1',
    });
    sale.lines = [line()];
    const saleInput = toDocumentInput(sale);
    expect(saleInput.partner_id).toBeUndefined();
    expect(saleInput.payment_method).toBe('CASH');

    const returned = emptyDocumentForm('RETAIL_RETURN', {
      docDate: '2026-11-28',
      warehouseId: 'wh-1',
    });
    returned.lines = [line()];
    expect(toDocumentInput(returned).payment_method).toBeUndefined();
  });
});

describe('source prefill and remaining quantities', () => {
  const source = doc({
    id: 'so-1',
    doc_no: 'XS-202611-00001',
    doc_type: 'SALES_ORDER',
    partner: { id: 'cus-1', name: '客户甲' },
    lines: [
      savedLine({
        id: 'so-l1',
        quantity: '1.000000',
        base_quantity: '12.000000',
        unit_id: 'u2',
        unit_name: '箱',
        fulfilled_quantity: '5.000000',
      }),
      savedLine({
        id: 'so-l2',
        product_id: 'p2',
        quantity: '5.000000',
        base_quantity: '5.000000',
        fulfilled_quantity: '5.000000',
      }),
    ],
  });

  it('prefills only remaining source lines with source line ids', () => {
    const lines = sourceLinesToFormLines(source, 'SALES_DELIVERY', {
      products: [product],
    });
    expect(lines).toHaveLength(1);
    expect(lines[0].source_line_id).toBe('so-l1');
    expect(lines[0].unit_id).toBe('u2');
    expect(lines[0].quantity).toBe('0.583333');
    expect(lines[0].source_ordered).toBe('12.000000');
    expect(sourceRemainingBase(lines[0], 'SALES_DELIVERY')).toBe('7.000000');
    expect(sourceRemainingQuantity(lines[0], 'SALES_DELIVERY')).toBe('0.583333');
  });

  it('uses returned quantity for return documents', () => {
    const returnLine = line({
      source_line_id: 'sd-l1',
      source_ordered: '10.000000',
      source_fulfilled: '10.000000',
      source_returned: '4.000000',
      ratio_to_base: '1',
    });
    expect(sourceRemainingBase(returnLine, 'SALES_RETURN')).toBe('6.000000');
    expect(sourceRemainingBase(returnLine, 'PURCHASE_RETURN')).toBe('6.000000');
    expect(sourceRemainingBase(returnLine, 'RETAIL_RETURN')).toBe('6.000000');
    expect(sourceRemainingBase(returnLine, 'SALES_DELIVERY')).toBe('0.000000');
  });
});

describe('document validation', () => {
  it('reports missing header and line values per type', () => {
    const receipt = emptyDocumentForm('PURCHASE_RECEIPT');
    const errors = validateDocumentForm(receipt);
    expect(errors).toContain('请选择单据日期');
    expect(errors).toContain('请选择供应商');
    expect(errors).toContain('第 1 行：请选择商品');

    const order = emptyDocumentForm('SALES_ORDER');
    expect(validateDocumentForm(order)).toContain('请选择客户');
  });

  it('requires an approved source for delivery and returns', () => {
    const delivery = emptyDocumentForm('SALES_DELIVERY', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
      partnerId: 'cus-1',
    });
    delivery.lines = [line()];
    expect(validateDocumentForm(delivery)).toContain('请选择销售订单作为源单');
  });

  it('enforces delivery warehouse match and source remaining limits', () => {
    const delivery = emptyDocumentForm('SALES_DELIVERY', {
      docDate: '2026-11-27',
      warehouseId: 'wh-2',
      partnerId: 'cus-1',
    });
    delivery.source_doc_id = 'so-1';
    delivery.source_warehouse_id = 'wh-1';
    delivery.lines = [
      line({
        source_line_id: 'so-l1',
        source_ordered: '10.000000',
        source_fulfilled: '8.000000',
        quantity: '3',
      }),
    ];
    const errors = validateDocumentForm(delivery);
    expect(errors).toContain('销售出库仓库必须与销售订单仓库一致');
    expect(errors.join(' ')).toContain('数量超过源单剩余可处理数量');
  });

  it('validates transfer target warehouses without prices', () => {
    const transfer = emptyDocumentForm('TRANSFER', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
    });
    transfer.lines = [line({ target_warehouse_id: '' })];
    expect(validateDocumentForm(transfer)).toContain('第 1 行：请选择调入仓库');
    transfer.lines = [line({ target_warehouse_id: 'wh-1' })];
    expect(validateDocumentForm(transfer)).toContain(
      '第 1 行：调入仓库必须不同于调出仓库',
    );
    transfer.lines = [line({ target_warehouse_id: 'wh-2', unit_price: '' })];
    expect(validateDocumentForm(transfer)).toEqual([]);
  });

  it('validates counted quantities and duplicate products', () => {
    const stocktake = emptyDocumentForm('STOCKTAKE_ENTRY', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
    });
    stocktake.lines = [line({ quantity: '', counted_quantity: '' })];
    expect(validateDocumentForm(stocktake)).toContain('第 1 行：请填写实盘数量');
    stocktake.lines = [
      line({ key: 'a', quantity: '', counted_quantity: '1' }),
      line({ key: 'b', quantity: '', counted_quantity: '2' }),
    ];
    expect(validateDocumentForm(stocktake)).toContain(
      '第 2 行：盘点单中商品/SKU 不能重复',
    );
    stocktake.lines = [line({ key: 'a', quantity: '', counted_quantity: '0' })];
    expect(validateDocumentForm(stocktake)).toEqual([]);
  });

  it('requires a positive retail price on retail documents', () => {
    const retail = emptyDocumentForm('RETAIL_SALE', {
      docDate: '2026-11-28',
      warehouseId: 'wh-1',
    });
    retail.lines = [line({ unit_price: '0' })];
    expect(validateDocumentForm(retail)).toContain('第 1 行：零售单价必须大于 0');
    retail.lines = [line({ unit_price: '2.5' })];
    expect(validateDocumentForm(retail)).toEqual([]);
  });

  it('requires a re-entered price when the loaded price was masked', () => {
    const receipt = emptyDocumentForm('PURCHASE_RECEIPT', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
      partnerId: 'sup-1',
    });
    receipt.lines = [line({ unit_price: '', hasMaskedPrice: true })];
    expect(validateDocumentForm(receipt).join(' ')).toContain('重新输入单价');
  });

  it('accepts a complete draft', () => {
    const form = emptyDocumentForm('PURCHASE_RECEIPT', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
      partnerId: 'sup-1',
    });
    form.lines = [line()];
    expect(validateDocumentForm(form)).toEqual([]);
  });
});
