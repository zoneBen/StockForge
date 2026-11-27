import type {
  DocumentDetail,
  DocumentInput,
  DocumentLine,
  Product,
} from '@/api/types';
import {
  decimalDivide,
  decimalMultiply,
  decimalSum,
  decimalToFixed,
} from '@/utils/decimal';

export const PURCHASE_RECEIPT = 'PURCHASE_RECEIPT';

/** M1 only exposes the purchase receipt document type. */
export const SUPPORTED_DOC_TYPES: readonly string[] = [PURCHASE_RECEIPT];

const STATUS_LABELS: Record<string, string> = {
  DRAFT: '草稿',
  SUBMITTED: '待审核',
  APPROVED: '已审核',
  COMPLETED: '已完成',
  VOID: '已作废',
};

const STATUS_TONES: Record<string, string> = {
  DRAFT: 'warn',
  SUBMITTED: 'info',
  APPROVED: 'ok',
  COMPLETED: 'ok',
  VOID: 'danger',
};

export const DOCUMENT_STATUS_OPTIONS = [
  { value: 'DRAFT', label: STATUS_LABELS.DRAFT },
  { value: 'SUBMITTED', label: STATUS_LABELS.SUBMITTED },
  { value: 'APPROVED', label: STATUS_LABELS.APPROVED },
  { value: 'VOID', label: STATUS_LABELS.VOID },
] as const;

export const PRODUCT_TYPE_OPTIONS = [
  { value: 'RAW', label: '原材料' },
  { value: 'SEMI', label: '半成品' },
  { value: 'FINISHED', label: '成品' },
  { value: 'SERVICE', label: '服务' },
] as const;

export const PARTNER_TYPE_OPTIONS = [
  { value: 'CUSTOMER', label: '客户' },
  { value: 'SUPPLIER', label: '供应商' },
  { value: 'BOTH', label: '客户 / 供应商' },
] as const;

export function policyResourceForDocType(docType: string): string {
  switch (docType.toUpperCase()) {
    case PURCHASE_RECEIPT:
      return 'purchasing.purchase_receipt';
    case 'SALES_DELIVERY':
      return 'sales.sales_delivery';
    case 'OTHER_IN':
      return 'inventory.other_in';
    case 'OTHER_OUT':
      return 'inventory.other_out';
    default:
      return docType.toLowerCase();
  }
}

export function documentStatusLabel(status: string | null | undefined): string {
  if (!status) {
    return '—';
  }
  return STATUS_LABELS[status] ?? status;
}

export function documentStatusTone(status: string | null | undefined): string {
  if (!status) {
    return '';
  }
  const tone = STATUS_TONES[status];
  return tone ? `status-pill--${tone}` : '';
}

export function isEditableStatus(status: string | null | undefined): boolean {
  return status === 'DRAFT';
}

export function productTypeLabel(type: string | null | undefined): string {
  return (
    PRODUCT_TYPE_OPTIONS.find((option) => option.value === type)?.label ?? type ?? '—'
  );
}

export function partnerTypeLabel(type: string | null | undefined): string {
  return (
    PARTNER_TYPE_OPTIONS.find((option) => option.value === type)?.label ?? type ?? '—'
  );
}

export function directionLabel(direction: number | null | undefined): string {
  if (direction === undefined || direction === null) {
    return '—';
  }
  return direction >= 0 ? '入' : '出';
}

export function directionTone(direction: number | null | undefined): string {
  if (direction === undefined || direction === null) {
    return '';
  }
  return direction >= 0 ? 'status-pill--ok' : 'status-pill--warn';
}

/* ------------------------------------------------------------------ */
/* Receipt editor model                                               */
/* ------------------------------------------------------------------ */

export interface ReceiptLineModel {
  key: string;
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string;
  sku_id: string;
  unit_id: string;
  unit_name: string;
  ratio_to_base: string;
  quantity: string;
  unit_price: string;
  batch_no: string;
  remark: string;
  track_batch: boolean;
  /** Unit price was masked by the server; the user must re-enter it to save. */
  hasMaskedPrice: boolean;
}

export interface ReceiptFormModel {
  id: string | null;
  doc_no: string;
  doc_type: string;
  doc_date: string;
  partner_id: string;
  warehouse_id: string;
  remark: string;
  version: number;
  status: string;
  lines: ReceiptLineModel[];
}

let lineSequence = 0;

export function newLineKey(): string {
  lineSequence += 1;
  return `line-${lineSequence}`;
}

export function emptyReceiptLine(): ReceiptLineModel {
  return {
    key: newLineKey(),
    product_id: '',
    product_code: '',
    product_name: '',
    spec: '',
    sku_id: '',
    unit_id: '',
    unit_name: '',
    ratio_to_base: '1',
    quantity: '',
    unit_price: '',
    batch_no: '',
    remark: '',
    track_batch: false,
    hasMaskedPrice: false,
  };
}

export function emptyReceiptForm(
  docType: string,
  options: { docDate?: string; warehouseId?: string; partnerId?: string } = {},
): ReceiptFormModel {
  return {
    id: null,
    doc_no: '',
    doc_type: docType,
    doc_date: options.docDate ?? '',
    partner_id: options.partnerId ?? '',
    warehouse_id: options.warehouseId ?? '',
    remark: '',
    version: 0,
    status: 'DRAFT',
    lines: [emptyReceiptLine()],
  };
}

export function unitOptionsForProduct(
  product: Product | undefined,
  fallback?: { unit_id: string; unit_name: string },
): Array<{ id: string; name: string; ratio: string }> {
  if (!product) {
    return fallback ? [{ id: fallback.unit_id, name: fallback.unit_name, ratio: '1' }] : [];
  }
  const options = [
    {
      id: product.base_unit_id,
      name: product.base_unit_name,
      ratio: '1',
    },
  ];
  for (const conversion of product.unit_conversions ?? []) {
    if (conversion.unit_id !== product.base_unit_id) {
      options.push({
        id: conversion.unit_id,
        name: conversion.unit_name,
        ratio: conversion.ratio_to_base,
      });
    }
  }
  if (fallback && !options.some((option) => option.id === fallback.unit_id)) {
    options.push({
      id: fallback.unit_id,
      name: fallback.unit_name,
      ratio: '1',
    });
  }
  return options;
}

export function receiptLineFromProduct(product: Product): ReceiptLineModel {
  const line = emptyReceiptLine();
  return {
    ...line,
    product_id: product.id,
    product_code: product.code,
    product_name: product.name,
    spec: product.spec ?? '',
    sku_id: product.default_sku_id,
    unit_id: product.base_unit_id,
    unit_name: product.base_unit_name,
    ratio_to_base: '1',
    unit_price:
      product.purchase_price && product.purchase_price !== '0.000000'
        ? product.purchase_price
        : '',
    track_batch: product.track_batch,
  };
}

/** Saved line -> editable line. Ratios are derived from base_quantity/quantity. */
export function mapDocumentLineToForm(
  line: DocumentLine,
  options: { priceMasked?: boolean; trackBatch?: boolean; ratio?: string } = {},
): ReceiptLineModel {
  const ratio =
    options.ratio ??
    (line.quantity && line.base_quantity
      ? decimalDivide(line.base_quantity, line.quantity, 6)
      : '1');
  const masked = Boolean(options.priceMasked) || line.unit_price === null;
  return {
    key: newLineKey(),
    product_id: line.product_id,
    product_code: line.product_code,
    product_name: line.product_name,
    spec: line.spec ?? '',
    sku_id: line.sku_id,
    unit_id: line.unit_id,
    unit_name: line.unit_name,
    ratio_to_base: ratio || '1',
    quantity: line.quantity,
    unit_price: masked ? '' : (line.unit_price ?? ''),
    batch_no: line.batch_no,
    remark: line.remark,
    track_batch: Boolean(options.trackBatch),
    hasMaskedPrice: masked,
  };
}

export function mapDocumentToForm(
  document: DocumentDetail,
  options: { priceMasked?: boolean; products?: readonly Product[] } = {},
): ReceiptFormModel {
  const productsById = new Map(
    (options.products ?? []).map((product) => [product.id, product]),
  );
  return {
    id: document.id,
    doc_no: document.doc_no,
    doc_type: document.doc_type,
    doc_date: document.doc_date,
    partner_id: document.partner?.id ?? '',
    warehouse_id: document.warehouse?.id ?? '',
    remark: document.remark ?? '',
    version: document.version,
    status: document.status,
    lines: document.lines.map((line) => {
      const product = productsById.get(line.product_id);
      const conversion = product?.unit_conversions?.find(
        (item) => item.unit_id === line.unit_id,
      );
      return mapDocumentLineToForm(line, {
        priceMasked: options.priceMasked,
        trackBatch: product?.track_batch,
        ratio: conversion?.ratio_to_base,
      });
    }),
  };
}

export function toDocumentInput(form: ReceiptFormModel): DocumentInput {
  return {
    doc_type: form.doc_type,
    doc_date: form.doc_date,
    partner_id: form.partner_id,
    warehouse_id: form.warehouse_id,
    remark: form.remark,
    version: form.id ? form.version : undefined,
    lines: form.lines.map((line) => ({
      product_id: line.product_id,
      sku_id: line.sku_id || undefined,
      unit_id: line.unit_id || undefined,
      quantity: line.quantity.trim() || '0',
      unit_price: line.unit_price.trim() || '0',
      batch_no: line.batch_no.trim() || undefined,
      remark: line.remark.trim() || undefined,
    })),
  };
}

export function receiptLineAmount(line: ReceiptLineModel): string {
  if (line.hasMaskedPrice) {
    return '';
  }
  return decimalMultiply(line.quantity, line.unit_price, 4);
}

export function receiptLineBaseQuantity(line: ReceiptLineModel): string {
  const ratio = line.ratio_to_base || '1';
  return decimalMultiply(line.quantity, ratio, 6);
}

export interface ReceiptTotals {
  totalQty: string;
  totalAmount: string;
  hasMaskedPrice: boolean;
}

export function receiptTotals(lines: readonly ReceiptLineModel[]): ReceiptTotals {
  const totalQty = decimalSum(
    lines.map((line) => receiptLineBaseQuantity(line)),
    6,
  );
  const totalAmount = decimalSum(
    lines.filter((line) => !line.hasMaskedPrice).map((line) => receiptLineAmount(line)),
    4,
  );
  return {
    totalQty: decimalToFixed(totalQty || '0', 6),
    totalAmount: decimalToFixed(totalAmount || '0', 4),
    hasMaskedPrice: lines.some((line) => line.hasMaskedPrice),
  };
}

export function validateReceiptForm(
  form: ReceiptFormModel,
): string[] {
  const errors: string[] = [];
  if (!form.doc_date.trim()) {
    errors.push('请选择单据日期');
  }
  if (!form.partner_id) {
    errors.push('请选择供应商');
  }
  if (!form.warehouse_id) {
    errors.push('请选择仓库');
  }
  if (form.lines.length === 0) {
    errors.push('至少需要一行明细');
  }
  for (const [index, line] of form.lines.entries()) {
    const label = `第 ${index + 1} 行`;
    if (!line.product_id) {
      errors.push(`${label}：请选择商品`);
    }
    if (!line.quantity.trim()) {
      errors.push(`${label}：请填写数量`);
    } else if (!(Number(line.quantity) > 0)) {
      errors.push(`${label}：数量必须大于 0`);
    }
    if (line.unit_price.trim() && Number(line.unit_price) < 0) {
      errors.push(`${label}：单价不能为负数`);
    }
    if (line.hasMaskedPrice && !line.unit_price.trim()) {
      errors.push(`${label}：当前账号无单价查看权限，保存前请重新输入单价`);
    }
  }
  return errors;
}
