import type {
  DocumentDetail,
  DocumentInput,
  DocumentLine,
  Product,
} from '@/api/types';
import {
  decimalCompare,
  decimalDivide,
  decimalMultiply,
  decimalSubtract,
  decimalSum,
  decimalToFixed,
} from '@/utils/decimal';
import {
  documentBehavior,
  documentTypeLabel,
  partnerKindLabel,
} from './documentModel';
import type { DocumentBehavior, PartnerKind } from './documentModel';

export interface DocumentLineModel {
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
  warehouse_id: string;
  warehouse_name: string;
  /** Transfer only. */
  target_warehouse_id: string;
  target_warehouse_name: string;
  /** Stocktake only. */
  counted_quantity: string;
  /** Source allocation (delivery / return / purchase return). */
  source_line_id: string;
  source_ordered: string;
  source_fulfilled: string;
  source_returned: string;
  /** Downstream fulfilment of this line when the document is itself a source. */
  fulfilled_quantity: string;
  returned_quantity: string;
}

export interface DocumentFormModel {
  id: string | null;
  doc_no: string;
  doc_type: string;
  doc_date: string;
  partner_id: string;
  warehouse_id: string;
  source_doc_id: string;
  source_doc_no: string;
  source_partner_id: string;
  source_warehouse_id: string;
  /** Retail docs only: CASH / WECHAT / ALIPAY / BANK. */
  payment_method: string;
  /** Optional people assignment; empty means the server default. */
  salesperson_id: string;
  handler_id: string;
  /** Retail docs only: finance account id; empty means auto-match. */
  account_id: string;
  account_name: string;
  /** Sales delivery logistics; optional. */
  logistics_company: string;
  logistics_no: string;
  recipient_name: string;
  recipient_phone: string;
  recipient_company: string;
  recipient_address: string;
  shipping_fee: string;
  can_unapprove: boolean;
  creator_name: string;
  approver_name: string;
  salesperson_name: string;
  handler_name: string;
  remark: string;
  version: number;
  status: string;
  fulfillment_status: string;
  total_amount: string | null;
  debt_amount: string | null;
  lines: DocumentLineModel[];
}

/** Drops trailing zeros from a server decimal for display in inputs. */
export function trimDecimalText(value: string): string {
  if (!value.includes('.')) {
    return value;
  }
  return value.replace(/0+$/, '').replace(/\.$/, '');
}

let lineSequence = 0;

export function newLineKey(): string {
  lineSequence += 1;
  return `line-${lineSequence}`;
}

export function emptyDocumentLine(): DocumentLineModel {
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
    warehouse_id: '',
    warehouse_name: '',
    target_warehouse_id: '',
    target_warehouse_name: '',
    counted_quantity: '',
    source_line_id: '',
    source_ordered: '',
    source_fulfilled: '',
    source_returned: '',
    fulfilled_quantity: '0',
    returned_quantity: '0',
  };
}

export function emptyDocumentForm(
  docType: string,
  options: { docDate?: string; warehouseId?: string; partnerId?: string } = {},
): DocumentFormModel {
  const behavior = documentBehavior(docType);
  return {
    id: null,
    doc_no: '',
    doc_type: docType,
    doc_date: options.docDate ?? '',
    partner_id: options.partnerId ?? '',
    warehouse_id: options.warehouseId ?? '',
    source_doc_id: '',
    source_doc_no: '',
    source_partner_id: '',
    source_warehouse_id: '',
    payment_method:
      behavior?.retail && docType.toUpperCase() === 'RETAIL_SALE' ? 'CASH' : '',
    salesperson_id: '',
    handler_id: '',
    account_id: '',
    account_name: '',
    logistics_company: '',
    logistics_no: '',
    recipient_name: '',
    recipient_phone: '',
    recipient_company: '',
    recipient_address: '',
    shipping_fee: '',
    can_unapprove: false,
    creator_name: '',
    approver_name: '',
    salesperson_name: '',
    handler_name: '',
    remark: '',
    version: 0,
    status: 'DRAFT',
    fulfillment_status: 'NONE',
    total_amount: null,
    debt_amount: null,
    lines: [emptyDocumentLine()],
  };
}

export function unitOptionsForProduct(
  product: Product | undefined,
  fallback?: { unit_id: string; unit_name: string; ratio?: string },
): Array<{ id: string; name: string; ratio: string }> {
  if (!product) {
    return fallback
      ? [{
          id: fallback.unit_id,
          name: fallback.unit_name,
          ratio: fallback.ratio ?? '1',
        }]
      : [];
  }
  const options = [
    { id: product.base_unit_id, name: product.base_unit_name, ratio: '1' },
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
      ratio: fallback.ratio ?? '1',
    });
  }
  return options;
}

export function defaultPriceForProduct(
  product: Product,
  kind: PartnerKind | null,
  retail = false,
): string {
  const candidates =
    retail || kind === 'CUSTOMER'
      ? [product.retail_price, product.wholesale_price]
      : [product.purchase_price];
  const value = candidates.find(
    (item) => item && item !== '0' && item !== '0.000000',
  );
  return value ?? '';
}

export function lineFromProduct(
  product: Product,
  behavior: DocumentBehavior | null,
): DocumentLineModel {
  const line = emptyDocumentLine();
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
      behavior?.priced
        ? defaultPriceForProduct(product, behavior.partnerKind, behavior.retail)
        : '',
    track_batch: product.track_batch,
  };
}

export interface MapLineOptions {
  priceMasked?: boolean;
  priced?: boolean;
  trackBatch?: boolean;
  ratio?: string;
  warehouseId?: string;
  warehouseName?: string;
  sourceLine?: DocumentLine;
}

/** Saved line -> editable line. Ratios are derived from base_quantity/quantity. */
export function mapDocumentLineToForm(
  line: DocumentLine,
  options: MapLineOptions = {},
): DocumentLineModel {
  const priced = options.priced ?? true;
  const ratio =
    options.ratio ??
    (line.quantity && line.base_quantity
      ? decimalDivide(line.base_quantity, line.quantity, 6)
      : '1');
  const masked = priced && (Boolean(options.priceMasked) || line.unit_price === null);
  const source = options.sourceLine;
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
    quantity: trimDecimalText(line.quantity),
    unit_price:
      priced && !masked ? trimDecimalText(line.unit_price ?? '') : '',
    batch_no: line.batch_no,
    remark: line.remark,
    track_batch: Boolean(options.trackBatch),
    hasMaskedPrice: masked,
    warehouse_id: line.warehouse_id || options.warehouseId || '',
    warehouse_name: options.warehouseName ?? '',
    target_warehouse_id: line.target_warehouse_id ?? '',
    target_warehouse_name: line.target_warehouse_name ?? '',
    counted_quantity: line.counted_quantity
      ? trimDecimalText(line.counted_quantity)
      : '',
    source_line_id: line.source_line_id ?? '',
    source_ordered: source?.base_quantity ?? '',
    source_fulfilled: source?.fulfilled_quantity ?? '',
    source_returned: source?.returned_quantity ?? '',
    fulfilled_quantity: line.fulfilled_quantity ?? '0',
    returned_quantity: line.returned_quantity ?? '0',
  };
}

export interface MapDocumentOptions {
  priceMasked?: boolean;
  products?: readonly Product[];
  sourceDocument?: DocumentDetail | null;
}

export function mapDocumentToForm(
  document: DocumentDetail,
  options: MapDocumentOptions = {},
): DocumentFormModel {
  const behavior = documentBehavior(document.doc_type);
  const productsById = new Map(
    (options.products ?? []).map((product) => [product.id, product]),
  );
  const sourceLinesById = new Map(
    (options.sourceDocument?.lines ?? []).map((line) => [line.id, line]),
  );
  return {
    id: document.id,
    doc_no: document.doc_no,
    doc_type: document.doc_type,
    doc_date: document.doc_date,
    partner_id: document.partner?.id ?? '',
    warehouse_id: document.warehouse?.id ?? '',
    source_doc_id: document.source_doc_id ?? '',
    source_doc_no: document.source_doc_no ?? '',
    source_partner_id: options.sourceDocument?.partner?.id ?? '',
    source_warehouse_id: options.sourceDocument?.warehouse?.id ?? '',
    payment_method: document.payment_method ?? '',
    salesperson_id: document.salesperson?.id ?? '',
    handler_id: document.handler?.id ?? '',
    account_id: document.account_id ?? '',
    account_name: document.account_name ?? '',
    logistics_company: document.logistics_company ?? '',
    logistics_no: document.logistics_no ?? '',
    recipient_name: document.recipient_name ?? '',
    recipient_phone: document.recipient_phone ?? '',
    recipient_company: document.recipient_company ?? '',
    recipient_address: document.recipient_address ?? '',
    shipping_fee: trimDecimalText(document.shipping_fee ?? '') || '',
    can_unapprove: Boolean(document.can_unapprove),
    creator_name: document.created_by_name ?? '',
    approver_name: document.approved_by_name ?? '',
    salesperson_name: document.salesperson?.name ?? '',
    handler_name: document.handler?.name ?? '',
    remark: document.remark ?? '',
    version: document.version,
    status: document.status,
    fulfillment_status: document.fulfillment_status ?? 'NONE',
    total_amount: document.total_amount,
    debt_amount: document.debt_amount,
    lines: document.lines.map((line) => {
      const product = productsById.get(line.product_id);
      const conversion = product?.unit_conversions?.find(
        (item) => item.unit_id === line.unit_id,
      );
      return mapDocumentLineToForm(line, {
        priceMasked: options.priceMasked,
        priced: behavior?.priced ?? true,
        trackBatch: product?.track_batch,
        ratio: conversion?.ratio_to_base,
        warehouseId: document.warehouse?.id,
        warehouseName: document.warehouse?.name,
        sourceLine: line.source_line_id
          ? sourceLinesById.get(line.source_line_id)
          : undefined,
      });
    }),
  };
}

export function toDocumentInput(form: DocumentFormModel): DocumentInput {
  const behavior = documentBehavior(form.doc_type);
  const counted = behavior?.counted ?? false;
  const priced = behavior?.priced ?? true;
  const nextWarehouse = behavior?.nextWarehouse ?? false;
  const needsPartner = Boolean(behavior?.partnerKind);
  return {
    doc_type: form.doc_type,
    doc_date: form.doc_date,
    partner_id: needsPartner && form.partner_id ? form.partner_id : undefined,
    warehouse_id: form.warehouse_id,
    source_doc_id: behavior?.sourceType && form.source_doc_id
      ? form.source_doc_id
      : undefined,
    payment_method: behavior?.retail && form.payment_method
      ? form.payment_method
      : undefined,
    salesperson_id: form.salesperson_id || undefined,
    handler_id: form.handler_id || undefined,
    account_id: behavior?.retail && form.account_id
      ? form.account_id
      : undefined,
    remark: form.remark,
    logistics_company: form.logistics_company.trim() || undefined,
    logistics_no: form.logistics_no.trim() || undefined,
    recipient_name: form.recipient_name.trim() || undefined,
    recipient_phone: form.recipient_phone.trim() || undefined,
    recipient_company: form.recipient_company.trim() || undefined,
    recipient_address: form.recipient_address.trim() || undefined,
    shipping_fee: form.shipping_fee.trim() || undefined,
    version: form.id ? form.version : undefined,
    lines: form.lines.map((line) => {
      const countedValue = line.counted_quantity.trim() || '0';
      return {
        product_id: line.product_id,
        sku_id: line.sku_id || undefined,
        unit_id: line.unit_id || undefined,
        quantity: counted ? countedValue : line.quantity.trim() || '0',
        unit_price: priced ? line.unit_price.trim() || '0' : '0',
        batch_no: line.batch_no.trim() || undefined,
        remark: line.remark.trim() || undefined,
        source_line_id: line.source_line_id || undefined,
        target_warehouse_id: nextWarehouse
          ? line.target_warehouse_id || undefined
          : undefined,
        counted_quantity: counted ? countedValue : undefined,
      };
    }),
  };
}

export function lineAmount(line: DocumentLineModel, priced = true): string {
  if (!priced || line.hasMaskedPrice) {
    return '';
  }
  return decimalMultiply(line.quantity, line.unit_price, 4);
}

export function lineBaseQuantity(line: DocumentLineModel): string {
  return decimalMultiply(line.quantity, line.ratio_to_base || '1', 6);
}

export function countedBaseQuantity(line: DocumentLineModel): string {
  return decimalMultiply(line.counted_quantity, line.ratio_to_base || '1', 6);
}

export interface DocumentTotals {
  totalQty: string;
  totalAmount: string;
  hasMaskedPrice: boolean;
}

export function documentTotals(
  lines: readonly DocumentLineModel[],
  options: { docType?: string } = {},
): DocumentTotals {
  const behavior = documentBehavior(options.docType);
  const counted = behavior?.counted ?? false;
  const priced = behavior?.priced ?? true;
  const totalQty = decimalSum(
    lines.map((line) =>
      counted ? countedBaseQuantity(line) : lineBaseQuantity(line),
    ),
    6,
  );
  const totalAmount = decimalSum(
    priced
      ? lines
          .filter((line) => !line.hasMaskedPrice)
          .map((line) => lineAmount(line, priced))
      : [],
    4,
  );
  return {
    totalQty: decimalToFixed(totalQty || '0', 6),
    totalAmount: decimalToFixed(totalAmount || '0', 4),
    hasMaskedPrice: priced && lines.some((line) => line.hasMaskedPrice),
  };
}

function remainingOf(ordered: string, used: string): string {
  const remaining = decimalSubtract(ordered, used || '0', 6);
  return decimalCompare(remaining, '0') > 0 ? remaining : '0.000000';
}

/** Return documents consume the source's returned_quantity, not fulfilled. */
function usesReturnedQuantity(docType: string): boolean {
  const behavior = documentBehavior(docType);
  return (
    behavior?.sourceType === 'SALES_DELIVERY' ||
    behavior?.sourceType === 'RETAIL_SALE' ||
    docType.toUpperCase() === 'PURCHASE_RETURN' ||
    docType.toUpperCase() === 'RETAIL_RETURN'
  );
}

/** Remaining source quantity in base units, after fulfilled or returned usage. */
export function sourceRemainingBase(
  line: DocumentLineModel,
  docType: string,
): string {
  const isReturn = usesReturnedQuantity(docType);
  const used = isReturn ? line.source_returned : line.source_fulfilled;
  // Fall back to the line's own base quantity when the source document could
  // not be fetched; the server remains the final arbiter.
  const ordered = line.source_ordered || lineBaseQuantity(line);
  return remainingOf(ordered, used);
}

/** Remaining source quantity expressed in the line's entry unit. */
export function sourceRemainingQuantity(
  line: DocumentLineModel,
  docType: string,
): string {
  const remaining = sourceRemainingBase(line, docType);
  return decimalDivide(remaining, line.ratio_to_base || '1', 6);
}

/** Returned quantity for documents that can be returned against (base units). */
export function lineReturnedBase(line: DocumentLineModel): string {
  return line.returned_quantity || '0';
}

/** Remaining deliverable quantity of an order line, in base units. */
export function lineRemainingBase(line: DocumentLineModel): string {
  return remainingOf(lineBaseQuantity(line), line.fulfilled_quantity);
}

export interface SourcePrefillOptions {
  products?: readonly Product[];
  priceMasked?: boolean;
}

/** Builds editable lines from a source document, keeping only remaining stock. */
export function sourceLinesToFormLines(
  source: DocumentDetail,
  docType: string,
  options: SourcePrefillOptions = {},
): DocumentLineModel[] {
  const behavior = documentBehavior(docType);
  const priced = behavior?.priced ?? true;
  const productsById = new Map(
    (options.products ?? []).map((product) => [product.id, product]),
  );
  const isReturn = usesReturnedQuantity(docType);
  const lines: DocumentLineModel[] = [];
  for (const sourceLine of source.lines) {
    const product = productsById.get(sourceLine.product_id);
    const conversion = product?.unit_conversions?.find(
      (item) => item.unit_id === sourceLine.unit_id,
    );
    const ratio =
      conversion?.ratio_to_base ||
      (sourceLine.quantity && sourceLine.base_quantity
        ? decimalDivide(sourceLine.base_quantity, sourceLine.quantity, 6)
        : '1') ||
      '1';
    const used = isReturn
      ? sourceLine.returned_quantity
      : sourceLine.fulfilled_quantity;
    const remainingBase = remainingOf(sourceLine.base_quantity, used);
    if (decimalCompare(remainingBase, '0') <= 0) {
      continue;
    }
    const quantity = decimalDivide(remainingBase, ratio, 6);
    const masked = priced && sourceLine.unit_price === null;
    lines.push({
      ...emptyDocumentLine(),
      product_id: sourceLine.product_id,
      product_code: sourceLine.product_code,
      product_name: sourceLine.product_name,
      spec: sourceLine.spec ?? '',
      sku_id: sourceLine.sku_id,
      unit_id: sourceLine.unit_id,
      unit_name: sourceLine.unit_name,
      ratio_to_base: ratio,
      quantity: trimDecimalText(quantity),
      unit_price:
        priced && !masked ? trimDecimalText(sourceLine.unit_price ?? '') : '',
      batch_no: sourceLine.batch_no,
      remark: '',
      track_batch: Boolean(product?.track_batch),
      hasMaskedPrice: masked,
      warehouse_id: source.warehouse?.id ?? '',
      warehouse_name: source.warehouse?.name ?? '',
      source_line_id: sourceLine.id,
      source_ordered: sourceLine.base_quantity,
      source_fulfilled: sourceLine.fulfilled_quantity,
      source_returned: sourceLine.returned_quantity,
    });
  }
  return lines;
}

export function validateDocumentForm(
  form: DocumentFormModel,
  docType = form.doc_type,
): string[] {
  const behavior = documentBehavior(docType);
  const errors: string[] = [];
  if (!behavior) {
    return [`不支持的单据类型：${docType}`];
  }
  if (!form.doc_date.trim()) {
    errors.push('请选择单据日期');
  }
  if (!form.warehouse_id) {
    errors.push(behavior.nextWarehouse ? '请选择调出仓库' : '请选择仓库');
  }
  if (behavior.partnerKind && !form.partner_id) {
    errors.push(`请选择${partnerKindLabel(behavior.partnerKind)}`);
  }
  if (behavior.partnerKind && form.source_partner_id
    && form.partner_id && form.partner_id !== form.source_partner_id) {
    errors.push(`${partnerKindLabel(behavior.partnerKind)}必须与源单一致`);
  }
  if (behavior.sourceType && !form.source_doc_id) {
    errors.push(`请选择${documentTypeLabel(behavior.sourceType)}作为源单`);
  }
  if (docType.toUpperCase() === 'SALES_DELIVERY'
    && form.source_warehouse_id && form.warehouse_id
    && form.warehouse_id !== form.source_warehouse_id) {
    errors.push('销售出库仓库必须与销售订单仓库一致');
  }
  if (form.lines.length === 0) {
    errors.push('至少需要一行明细');
  }
  const seenCounted = new Set<string>();
  for (const [index, line] of form.lines.entries()) {
    const label = `第 ${index + 1} 行`;
    if (!line.product_id) {
      errors.push(`${label}：请选择商品`);
    }
    if (behavior.counted) {
      if (!line.counted_quantity.trim()) {
        errors.push(`${label}：请填写实盘数量`);
      } else if (!(Number(line.counted_quantity) >= 0)) {
        errors.push(`${label}：实盘数量不能为负数`);
      }
      const key = `${line.product_id}:${line.sku_id}`;
      if (line.product_id && seenCounted.has(key)) {
        errors.push(`${label}：盘点单中商品/SKU 不能重复`);
      }
      seenCounted.add(key);
      continue;
    }
    if (!line.quantity.trim()) {
      errors.push(`${label}：请填写数量`);
    } else if (!(Number(line.quantity) > 0)) {
      errors.push(`${label}：数量必须大于 0`);
    }
    if (behavior.priced) {
      if (line.unit_price.trim() && Number(line.unit_price) < 0) {
        errors.push(`${label}：单价不能为负数`);
      }
      if (line.hasMaskedPrice && !line.unit_price.trim()) {
        errors.push(`${label}：当前账号无单价查看权限，保存前请重新输入单价`);
      }
      if (behavior.retail) {
        if (!line.unit_price.trim()) {
          if (!line.hasMaskedPrice) {
            errors.push(`${label}：请填写零售单价`);
          }
        } else if (decimalCompare(line.unit_price, '0') <= 0) {
          errors.push(`${label}：零售单价必须大于 0`);
        }
      }
    }
    if (behavior.nextWarehouse) {
      if (!line.target_warehouse_id) {
        errors.push(`${label}：请选择调入仓库`);
      } else if (line.target_warehouse_id === form.warehouse_id) {
        errors.push(`${label}：调入仓库必须不同于调出仓库`);
      }
    }
    if (form.source_doc_id && line.source_line_id) {
      const remaining = sourceRemainingBase(line, docType);
      if (decimalCompare(lineBaseQuantity(line), remaining) > 0) {
        errors.push(`${label}：数量超过源单剩余可处理数量`);
      }
    }
  }
  return errors;
}
