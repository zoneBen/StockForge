import { describe, expect, it } from 'vitest';
import {
  directionLabel,
  documentStatusLabel,
  documentStatusTone,
  emptyReceiptForm,
  isEditableStatus,
  mapDocumentLineToForm,
  mapDocumentToForm,
  policyResourceForDocType,
  receiptLineAmount,
  receiptTotals,
  toDocumentInput,
  unitOptionsForProduct,
  validateReceiptForm,
} from '../src/features/documents/documentModel';
import type { ReceiptLineModel } from '../src/features/documents/documentModel';
import type { DocumentDetail, Product } from '../src/api/types';

function line(overrides: Partial<ReceiptLineModel> = {}): ReceiptLineModel {
  return {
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
    batch_no: '',
    remark: '',
    track_batch: false,
    hasMaskedPrice: false,
    ...overrides,
  };
}

const document: DocumentDetail = {
  id: 'doc-1',
  doc_no: 'CG-202611-00001',
  doc_type: 'PURCHASE_RECEIPT',
  doc_date: '2026-11-27',
  status: 'DRAFT',
  version: 3,
  total_qty: '38.000000',
  total_amount: '8.0000',
  discount_amount: '0.0000',
  tax_amount: '0.0000',
  remark: 'smoke',
  created_by: 'u9',
  partner: { id: 'sup-1', name: '示例供应商' },
  warehouse: { id: 'wh-1', name: '主仓' },
  approved_by: null,
  approved_at: null,
  lines: [
    {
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
      batch_no: '',
      remark: '',
    },
    {
      id: 'l2',
      line_no: 2,
      product_id: 'p2',
      product_code: 'RAW-002',
      product_name: '包装盒',
      spec: null,
      sku_id: 's2',
      unit_id: 'u2',
      unit_name: '箱',
      quantity: '3.000000',
      base_quantity: '36.000000',
      unit_price: null,
      amount: null,
      batch_no: 'B1',
      remark: '整箱',
    },
  ],
};

describe('document labels', () => {
  it('maps statuses to labels and tones', () => {
    expect(documentStatusLabel('DRAFT')).toBe('草稿');
    expect(documentStatusLabel('SUBMITTED')).toBe('待审核');
    expect(documentStatusLabel('APPROVED')).toBe('已审核');
    expect(documentStatusLabel('VOID')).toBe('已作废');
    expect(documentStatusLabel('CUSTOM')).toBe('CUSTOM');
    expect(documentStatusLabel(undefined)).toBe('—');
    expect(documentStatusTone('DRAFT')).toBe('status-pill--warn');
    expect(documentStatusTone('APPROVED')).toBe('status-pill--ok');
    expect(documentStatusTone('VOID')).toBe('status-pill--danger');
  });

  it('only drafts are editable', () => {
    expect(isEditableStatus('DRAFT')).toBe(true);
    expect(isEditableStatus('SUBMITTED')).toBe(false);
    expect(isEditableStatus('APPROVED')).toBe(false);
  });

  it('maps document types to policy resources', () => {
    expect(policyResourceForDocType('PURCHASE_RECEIPT')).toBe(
      'purchasing.purchase_receipt',
    );
    expect(policyResourceForDocType('SALES_DELIVERY')).toBe('sales.sales_delivery');
  });

  it('labels ledger direction', () => {
    expect(directionLabel(1)).toBe('入');
    expect(directionLabel(-1)).toBe('出');
    expect(directionLabel(0)).toBe('入');
  });
});

describe('receipt totals', () => {
  it('uses unit ratios for base quantity and quantity*price for amount', () => {
    const totals = receiptTotals([
      line({ quantity: '2', unit_price: '2.5', ratio_to_base: '1' }),
      line({ key: 'line-2', quantity: '3', unit_price: '1', ratio_to_base: '12' }),
    ]);
    expect(totals.totalQty).toBe('38.000000');
    expect(totals.totalAmount).toBe('8.0000');
    expect(totals.hasMaskedPrice).toBe(false);
  });

  it('flags masked prices and excludes them from the preview amount', () => {
    const totals = receiptTotals([
      line({ quantity: '2', unit_price: '2.5' }),
      line({ key: 'line-2', quantity: '1', unit_price: '', hasMaskedPrice: true }),
    ]);
    expect(totals.totalAmount).toBe('5.0000');
    expect(totals.hasMaskedPrice).toBe(true);
  });

  it('computes a single line amount', () => {
    expect(receiptLineAmount(line({ quantity: '3', unit_price: '1.25' }))).toBe('3.7500');
    expect(receiptLineAmount(line({ hasMaskedPrice: true }))).toBe('');
  });
});

describe('document mapping', () => {
  it('maps a saved line, deriving its unit ratio and mask flag', () => {
    const mapped = mapDocumentLineToForm(document.lines[1], { priceMasked: true });
    expect(mapped.ratio_to_base).toBe('12.000000');
    expect(mapped.unit_price).toBe('');
    expect(mapped.hasMaskedPrice).toBe(true);
    expect(mapped.batch_no).toBe('B1');
  });

  it('maps a full document into an editable form', () => {
    const form = mapDocumentToForm(document, { priceMasked: true });
    expect(form.id).toBe('doc-1');
    expect(form.partner_id).toBe('sup-1');
    expect(form.warehouse_id).toBe('wh-1');
    expect(form.version).toBe(3);
    expect(form.lines).toHaveLength(2);
    expect(form.lines[0].unit_price).toBe('');
    expect(form.lines[0].hasMaskedPrice).toBe(true);
  });

  it('serializes the form for the API including version', () => {
    const form = mapDocumentToForm(document, { priceMasked: false });
    const input = toDocumentInput(form);
    expect(input.doc_type).toBe('PURCHASE_RECEIPT');
    expect(input.version).toBe(3);
    expect(input.partner_id).toBe('sup-1');
    expect(input.lines[0].unit_price).toBe('2.500000');
    expect(input.lines[1].batch_no).toBe('B1');
  });

  it('omits version for a new form', () => {
    const form = emptyReceiptForm('PURCHASE_RECEIPT', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
    });
    expect(toDocumentInput(form).version).toBeUndefined();
    expect(form.lines).toHaveLength(1);
  });
});

describe('receipt validation', () => {
  it('reports missing header and line values', () => {
    const form = emptyReceiptForm('PURCHASE_RECEIPT');
    const errors = validateReceiptForm(form);
    expect(errors).toContain('请选择单据日期');
    expect(errors).toContain('请选择供应商');
    expect(errors).toContain('第 1 行：请选择商品');
  });

  it('accepts a complete draft', () => {
    const form = emptyReceiptForm('PURCHASE_RECEIPT', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
      partnerId: 'sup-1',
    });
    form.lines = [line()];
    expect(validateReceiptForm(form)).toEqual([]);
  });

  it('requires a re-entered price when the loaded price was masked', () => {
    const form = emptyReceiptForm('PURCHASE_RECEIPT', {
      docDate: '2026-11-27',
      warehouseId: 'wh-1',
      partnerId: 'sup-1',
    });
    form.lines = [line({ unit_price: '', hasMaskedPrice: true })];
    expect(validateReceiptForm(form).join(' ')).toContain('重新输入单价');
  });
});

describe('unit options', () => {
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
    barcode_default: null,
    track_batch: true,
    track_serial: false,
    shelf_life_days: null,
    low_safe_stock: '0',
    high_safe_stock: null,
    enabled: true,
    default_sku_id: 's1',
    purchase_price: '2.5',
    retail_price: '0',
    wholesale_price: '0',
    min_price: '0',
    unit_conversions: [{ unit_id: 'u2', unit_name: '箱', ratio_to_base: '12' }],
  };

  it('returns the base unit and configured conversions', () => {
    expect(unitOptionsForProduct(product)).toEqual([
      { id: 'u1', name: '张', ratio: '1' },
      { id: 'u2', name: '箱', ratio: '12' },
    ]);
  });
});
