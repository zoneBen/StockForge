export const PURCHASE_RECEIPT = 'PURCHASE_RECEIPT';

export type PartnerKind = 'CUSTOMER' | 'SUPPLIER';

export interface DocumentBehavior {
  code: string;
  label: string;
  group: 'purchase' | 'sales' | 'inventory';
  resource: string;
  /** Inventory effect from the server metadata: IN / OUT / BOTH / NONE. */
  effect: 'IN' | 'OUT' | 'BOTH' | 'NONE';
  partnerKind: PartnerKind | null;
  /** Upstream document type accepted as source_doc_id. */
  sourceType: string | null;
  /** Every line must carry target_warehouse_id (transfer). */
  nextWarehouse: boolean;
  /** Lines carry absolute counted_quantity instead of quantity/price. */
  counted: boolean;
  /** Whether unit price / amount are meaningful for this type. */
  priced: boolean;
  /** Retail counter document: no partner, retail price and payment_method. */
  retail: boolean;
}

const BEHAVIORS: Record<string, DocumentBehavior> = {
  PURCHASE_RECEIPT: {
    code: 'PURCHASE_RECEIPT', label: '采购入库', group: 'purchase',
    resource: 'purchasing.purchase_receipt', effect: 'IN',
    partnerKind: 'SUPPLIER', sourceType: null,
    nextWarehouse: false, counted: false, priced: true, retail: false,
  },
  PURCHASE_RETURN: {
    code: 'PURCHASE_RETURN', label: '采购退货', group: 'purchase',
    resource: 'purchasing.purchase_return', effect: 'OUT',
    partnerKind: 'SUPPLIER', sourceType: 'PURCHASE_RECEIPT',
    nextWarehouse: false, counted: false, priced: true, retail: false,
  },
  SALES_ORDER: {
    code: 'SALES_ORDER', label: '销售订单', group: 'sales',
    resource: 'sales.sales_order', effect: 'NONE',
    partnerKind: 'CUSTOMER', sourceType: null,
    nextWarehouse: false, counted: false, priced: true, retail: false,
  },
  SALES_DELIVERY: {
    code: 'SALES_DELIVERY', label: '销售出库', group: 'sales',
    resource: 'sales.sales_delivery', effect: 'OUT',
    partnerKind: 'CUSTOMER', sourceType: 'SALES_ORDER',
    nextWarehouse: false, counted: false, priced: true, retail: false,
  },
  SALES_RETURN: {
    code: 'SALES_RETURN', label: '销售退货', group: 'sales',
    resource: 'sales.sales_return', effect: 'IN',
    partnerKind: 'CUSTOMER', sourceType: 'SALES_DELIVERY',
    nextWarehouse: false, counted: false, priced: true, retail: false,
  },
  RETAIL_SALE: {
    code: 'RETAIL_SALE', label: '零售出库', group: 'sales',
    resource: 'sales.retail_sale', effect: 'OUT',
    partnerKind: null, sourceType: null,
    nextWarehouse: false, counted: false, priced: true, retail: true,
  },
  RETAIL_RETURN: {
    code: 'RETAIL_RETURN', label: '零售退货', group: 'sales',
    resource: 'sales.retail_return', effect: 'IN',
    partnerKind: null, sourceType: 'RETAIL_SALE',
    nextWarehouse: false, counted: false, priced: true, retail: true,
  },
  TRANSFER: {
    code: 'TRANSFER', label: '调拨单', group: 'inventory',
    resource: 'inventory.transfer', effect: 'BOTH',
    partnerKind: null, sourceType: null,
    nextWarehouse: true, counted: false, priced: false, retail: false,
  },
  STOCKTAKE_ENTRY: {
    code: 'STOCKTAKE_ENTRY', label: '盘点录入', group: 'inventory',
    resource: 'inventory.stocktake', effect: 'NONE',
    partnerKind: null, sourceType: null,
    nextWarehouse: false, counted: true, priced: false, retail: false,
  },
  STOCKTAKE_ADJUST: {
    code: 'STOCKTAKE_ADJUST', label: '盘点复盘', group: 'inventory',
    resource: 'inventory.stocktake', effect: 'BOTH',
    partnerKind: null, sourceType: null,
    nextWarehouse: false, counted: true, priced: false, retail: false,
  },
};

/** Every document type the shared /documents endpoints implement. */
export const SUPPORTED_DOC_TYPES: readonly string[] = Object.keys(BEHAVIORS);

/** Read-only production documents shown in the document center (M3). */
export const PRODUCTION_DOC_TYPES: readonly string[] = [
  'PRODUCTION_ISSUE',
  'PRODUCTION_RETURN',
  'PRODUCTION_RECEIPT',
];

const PRODUCTION_DOC_LABELS: Record<string, string> = {
  PRODUCTION_ISSUE: '生产领料',
  PRODUCTION_RETURN: '生产退料',
  PRODUCTION_RECEIPT: '完工入库',
};

/** Synthetic finance documents that have no editor of their own. */
const EXTRA_DOC_LABELS: Record<string, string> = {
  COURIER_FEE: '快递运费',
};

export function isProductionDocType(
  docType: string | null | undefined,
): boolean {
  return docType ? PRODUCTION_DOC_TYPES.includes(docType.toUpperCase()) : false;
}

/** Statuses the server accepts as an upstream source. */
export const SOURCE_USABLE_STATUSES: readonly string[] = [
  'APPROVED',
  'PARTIALLY_COMPLETED',
  'COMPLETED',
];

const STATUS_LABELS: Record<string, string> = {
  DRAFT: '草稿',
  SUBMITTED: '待审核',
  APPROVED: '已审核',
  COMPLETED: '已完成',
  PARTIALLY_COMPLETED: '部分完成',
  VOID: '已作废',
};

const STATUS_TONES: Record<string, string> = {
  DRAFT: 'warn',
  SUBMITTED: 'info',
  APPROVED: 'ok',
  COMPLETED: 'ok',
  PARTIALLY_COMPLETED: 'info',
  VOID: 'danger',
};

const FULFILLMENT_LABELS: Record<string, string> = {
  NONE: '未履约',
  PARTIAL: '部分履约',
  COMPLETE: '已完成',
};

const FULFILLMENT_TONES: Record<string, string> = {
  NONE: '',
  PARTIAL: 'info',
  COMPLETE: 'ok',
};

export const DOCUMENT_STATUS_OPTIONS = [
  { value: 'DRAFT', label: STATUS_LABELS.DRAFT },
  { value: 'SUBMITTED', label: STATUS_LABELS.SUBMITTED },
  { value: 'APPROVED', label: STATUS_LABELS.APPROVED },
  { value: 'VOID', label: STATUS_LABELS.VOID },
] as const;

/** Retail counter payment methods (server: CASH / WECHAT / ALIPAY / BANK). */
export const PAYMENT_METHOD_OPTIONS = [
  { value: 'CASH', label: '现金' },
  { value: 'WECHAT', label: '微信' },
  { value: 'ALIPAY', label: '支付宝' },
  { value: 'BANK', label: '银行卡' },
] as const;

export function paymentMethodLabel(value: string | null | undefined): string {
  if (!value) {
    return '—';
  }
  const normalized = value.toUpperCase();
  return (
    PAYMENT_METHOD_OPTIONS.find((option) => option.value === normalized)?.label ??
    value
  );
}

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

export function documentBehavior(docType: string | null | undefined): DocumentBehavior | null {
  if (!docType) {
    return null;
  }
  return BEHAVIORS[docType.toUpperCase()] ?? null;
}

export function documentTypeLabel(docType: string | null | undefined): string {
  if (!docType) {
    return '单据';
  }
  const upper = docType.toUpperCase();
  return (
    documentBehavior(upper)?.label ??
    PRODUCTION_DOC_LABELS[upper] ??
    EXTRA_DOC_LABELS[upper] ??
    upper
  );
}

export function documentTypeGroupLabel(docType: string | null | undefined): string {
  if (isProductionDocType(docType)) {
    return '生产';
  }
  switch (documentBehavior(docType)?.group) {
    case 'purchase':
      return '采购';
    case 'sales':
      return '销售';
    case 'inventory':
      return '库存';
    default:
      return 'DOCUMENTS';
  }
}

export function policyResourceForDocType(docType: string): string {
  if (isProductionDocType(docType)) {
    return 'manufacturing.work_order';
  }
  const behavior = documentBehavior(docType);
  if (behavior) {
    return behavior.resource;
  }
  switch (docType.toUpperCase()) {
    case 'OTHER_IN':
      return 'inventory.other_in';
    case 'OTHER_OUT':
      return 'inventory.other_out';
    default:
      return docType.toLowerCase();
  }
}

export function permissionForDocType(docType: string, action: string): string {
  return `${policyResourceForDocType(docType)}.${action}`;
}

export function partnerKindLabel(kind: PartnerKind | null): string {
  if (kind === 'CUSTOMER') {
    return '客户';
  }
  if (kind === 'SUPPLIER') {
    return '供应商';
  }
  return '往来单位';
}

export function partnerMatchesKind(partnerType: string, kind: PartnerKind | null): boolean {
  if (!kind) {
    return false;
  }
  return partnerType === kind || partnerType === 'BOTH';
}

export function isSourceUsable(status: string | null | undefined): boolean {
  return Boolean(status && SOURCE_USABLE_STATUSES.includes(status));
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

export function fulfillmentStatusLabel(status: string | null | undefined): string {
  if (!status) {
    return '—';
  }
  return FULFILLMENT_LABELS[status] ?? status;
}

export function fulfillmentStatusTone(status: string | null | undefined): string {
  if (!status) {
    return '';
  }
  const tone = FULFILLMENT_TONES[status];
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
