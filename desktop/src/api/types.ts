/**
 * Hand-written, deliberately minimal runtime contracts.
 *
 * These types mirror the wire format documented in `docs/08-多端工程架构.md`
 * (§5.6, §6.3, §6.4) and the current `server/api/openapi.json`. They are the
 * client-side view model for the shared document endpoints; the generated
 * `src/api/schema.d.ts` remains the authority for raw OpenAPI shapes. Do not
 * grow this file into a second hand-maintained API schema.
 */

export interface ApiMeta {
  page?: number;
  page_size?: number;
  total?: number;
  trace_id?: string;
  [key: string]: unknown;
}

/** Envelope used by every successful API response. */
export interface Envelope<T> {
  data: T;
  meta?: ApiMeta;
}

export interface FieldError {
  field: string;
  message: string;
  message_zh?: string;
}

export interface ApiErrorPayload {
  code: string;
  message: string;
  message_zh?: string;
  message_key?: string;
  details?: FieldError[];
  trace_id?: string;
}

export interface ApiErrorEnvelope {
  error: ApiErrorPayload;
}

export interface SessionUser {
  id: string;
  displayName: string;
  username?: string;
  roles: string[];
}

/** Normalized login result. The refresh token is never part of this object. */
export interface LoginResult {
  accessToken: string;
  expiresIn: number;
  tokenType: string;
}

export interface RefreshResult {
  accessToken: string;
  expiresIn: number;
  tokenType: string;
}

export interface AuthStatus {
  authenticated: boolean;
  serverUrl: string;
}

export interface MeResult {
  id: string;
  display_name: string;
  username?: string;
  roles?: string[];
  [key: string]: unknown;
}

export type FieldPolicy = 'VISIBLE' | 'MASKED' | 'HIDDEN';

export interface DataScope {
  type: 'ALL' | 'CUSTOM' | 'NONE' | string;
  warehouse_ids?: string[];
  department_ids?: string[];
  [key: string]: unknown;
}

export interface Capabilities {
  user: {
    id: string;
    display_name: string;
    roles: string[];
  };
  permissions: string[];
  data_scopes: Record<string, DataScope>;
  field_policies: Record<string, Record<string, FieldPolicy>>;
  permission_version: number;
  server_version: string;
  min_client_version: {
    desktop: string;
    mobile: string;
  };
}

export interface DocumentTypeSummary {
  doc_type: string;
  name: string;
  inventory_effect?: 'IN' | 'OUT' | 'NONE' | string;
  permissions?: Record<string, string>;
}

export type DocumentFieldValue = string | number | boolean | null;

export interface DocumentFieldOption {
  value: string;
  label: string;
}

export interface DocumentField {
  key: string;
  label: string;
  /** Known values are hints only; unknown server field types must render safely. */
  type: string;
  required?: boolean;
  readonly?: boolean;
  computed?: string;
  field_policy?: string;
  min?: string | number;
  max?: string | number;
  max_length?: number;
  depends_on?: string;
  visible_when?: string;
  partner_type?: string;
  options?: DocumentFieldOption[];
}

export interface DocumentType {
  schema_version: number;
  doc_type: string;
  name: string;
  inventory_effect: string;
  permissions: Record<string, string>;
  header_fields: DocumentField[];
  line_fields: DocumentField[];
  custom_fields: DocumentField[];
  actions: string[];
  defaults: Record<string, DocumentFieldValue>;
  print?: {
    template_doc_type?: string;
  };
}

export interface DocumentRef {
  id: string;
  name: string;
}

/** Minimal user reference attached to documents (salesperson / handler). */
export interface PersonRef {
  id: string;
  name: string;
}

/** Enabled tenant user shown in people pickers. */
export interface UserOption {
  id: string;
  display_name: string;
}

/**
 * Why the server refuses to unapprove (priority: DOWNSTREAM > INVENTORY >
 * HISTORICAL > FINANCE).
 */
export type UnapproveBlockedReason =
  | 'DOWNSTREAM'
  | 'INVENTORY'
  | 'HISTORICAL'
  | 'FINANCE'
  | string;

export interface DocumentSummary {
  id: string;
  doc_no: string;
  doc_type: string;
  doc_date: string;
  status: string;
  /** Order-like documents only: NONE / PARTIAL / COMPLETE. */
  fulfillment_status: string;
  version: number;
  total_qty: string;
  /** Null when the server masks the amount (field policy MASKED). */
  total_amount: string | null;
  discount_amount: string | null;
  tax_amount: string | null;
  /** Accounts receivable / payable for the document (nullable when masked). */
  debt_amount: string | null;
  /** Amount already paid/refunded (retail documents settle immediately). */
  paid_amount?: string | null;
  /** Retail only: CASH / WECHAT / ALIPAY / BANK. */
  payment_method?: string | null;
  /** Upstream document, present for delivery / return / purchase-return. */
  source_doc_id?: string | null;
  source_doc_no?: string;
  remark: string;
  logistics_company?: string;
  logistics_no?: string;
  recipient_name?: string;
  recipient_phone?: string;
  recipient_company?: string;
  recipient_address?: string;
  shipping_fee?: string | null;
  created_by: string;
  created_by_name: string;
  approved_by_name: string;
  /** Salesperson (user reference) assigned to the document. */
  salesperson: PersonRef | null;
  /** Stock handler (outbound) assigned to the document. */
  handler: PersonRef | null;
  /** Retail documents only: finance account used to settle. */
  account_id?: string | null;
  account_name?: string | null;
  /** Server-computed: whether the current user may unapprove right now. */
  can_unapprove: boolean;
  /** Why unapprove is blocked: downstream documents or finance settlement. */
  unapprove_blocked_reason?: UnapproveBlockedReason;
  partner: DocumentRef | null;
  warehouse: DocumentRef | null;
  updated_at?: string | null;
}

export interface DocumentLine {
  id: string;
  line_no: number;
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string | null;
  sku_id: string;
  unit_id: string;
  unit_name: string;
  /** Decimal places configured on the entry unit. */
  unit_decimals?: number;
  /** Decimal places configured on the product's base unit. */
  base_unit_decimals?: number;
  quantity: string;
  base_quantity: string;
  /** Null when the server masks the unit price. */
  unit_price: string | null;
  /** Null when the server masks the line amount. */
  amount: string | null;
  /** Warehouse that holds (or releases) the stock for this line. */
  warehouse_id: string;
  target_warehouse_id?: string | null;
  target_warehouse_name?: string;
  batch_no: string;
  remark: string;
  source_line_id?: string | null;
  /** Base-unit quantity already fulfilled by downstream documents. */
  fulfilled_quantity: string;
  /** Base-unit quantity already returned against this line. */
  returned_quantity: string;
  counted_quantity?: string | null;
}

export interface DocumentDetail extends DocumentSummary {
  approved_by: string | null;
  approved_at: string | null;
  lines: DocumentLine[];
  /** Non-blocking server notes produced while approving (for example fallback cost). */
  warnings?: string[];
}

export interface DocumentListParams {
  docType?: string;
  status?: string;
  partnerId?: string;
  warehouseId?: string;
  from?: string;
  to?: string;
  q?: string;
  page?: number;
  pageSize?: number;
}

export interface DocumentLineInput {
  product_id: string;
  sku_id?: string;
  unit_id?: string;
  quantity: string;
  unit_price?: string;
  batch_no?: string;
  remark?: string;
  source_line_id?: string;
  target_warehouse_id?: string;
  counted_quantity?: string;
}

export interface DocumentInput {
  doc_type: string;
  doc_date: string;
  /** Omitted for TRANSFER / STOCKTAKE_* document types. */
  partner_id?: string;
  warehouse_id: string;
  source_doc_id?: string;
  /** Retail only: CASH / WECHAT / ALIPAY / BANK. */
  payment_method?: string;
  /** Optional user id; omit to keep the server default. */
  salesperson_id?: string;
  /** Optional user id; omit to keep the server default. */
  handler_id?: string;
  /** Retail only: finance account id; omit for server auto-matching. */
  account_id?: string;
  remark?: string;
  logistics_company?: string;
  logistics_no?: string;
  recipient_name?: string;
  recipient_phone?: string;
  recipient_company?: string;
  recipient_address?: string;
  shipping_fee?: string;
  version?: number;
  lines: DocumentLineInput[];
}

/** One express/logistics company maintained by the tenant. */
export interface Courier {
  id: string;
  code: string;
  name: string;
  phone: string;
  enabled: boolean;
}

export interface CourierInput {
  code: string;
  name: string;
  phone?: string;
  enabled?: boolean;
}

/* ------------------------------------------------------------------ */
/* Retail (M4-A counter)                                              */
/* ------------------------------------------------------------------ */

export type RetailPaymentMethod = 'CASH' | 'WECHAT' | 'ALIPAY' | 'BANK' | string;

export interface RetailDailyCloseMethod {
  payment_method: RetailPaymentMethod;
  sale_count: number;
  sales_amount: string;
  return_count: number;
  return_amount: string;
  net_amount: string;
}

export interface RetailDailyCloseTotals {
  sale_count: number;
  sales_amount: string;
  return_count: number;
  return_amount: string;
  net_amount: string;
  cash_expected: string;
}

export interface RetailDailyClose {
  date: string;
  warehouse_id?: string;
  methods: RetailDailyCloseMethod[];
  totals: RetailDailyCloseTotals;
}

/* ------------------------------------------------------------------ */
/* Master data                                                        */
/* ------------------------------------------------------------------ */

export interface Unit {
  id: string;
  name: string;
  decimals: number;
}

export interface CreateUnitInput {
  name: string;
  decimals: number;
}

export interface Category {
  id: string;
  parent_id: string | null;
  name: string;
  sort_no: number;
}

export interface CreateCategoryInput {
  name: string;
  parent_id?: string;
  sort_no?: number;
}

export interface Warehouse {
  id: string;
  code: string;
  name: string;
  address: string | null;
  is_default: boolean;
  enabled: boolean;
}

export interface WarehouseInput {
  code: string;
  name: string;
  address?: string;
  is_default?: boolean;
  enabled?: boolean;
}

export interface Partner {
  id: string;
  code: string;
  name: string;
  partner_type: string;
  enabled: boolean;
  contact: string | null;
  phone: string | null;
  address: string | null;
  tax_no: string | null;
  bank_name: string | null;
  bank_account: string | null;
  credit_limit: string;
  payment_days: number;
}

export interface PartnerInput {
  code: string;
  name: string;
  partner_type: string;
  enabled?: boolean;
  contact?: string;
  phone?: string;
  address?: string;
  tax_no?: string;
  bank_name?: string;
  bank_account?: string;
  credit_limit?: string;
  payment_days?: number;
}

export interface UnitConversion {
  unit_id: string;
  unit_name: string;
  ratio_to_base: string;
}

export interface Product {
  id: string;
  code: string;
  name: string;
  category_id: string | null;
  category_name: string | null;
  product_type: string;
  base_unit_id: string;
  base_unit_name: string;
  brand: string | null;
  model: string | null;
  spec: string | null;
  detail_note: string | null;
  barcode_default: string | null;
  track_batch: boolean;
  track_serial: boolean;
  shelf_life_days: number | null;
  low_safe_stock: string;
  high_safe_stock: string | null;
  enabled: boolean;
  default_sku_id: string;
  /** Price fields are null when the server masks them. */
  purchase_price: string | null;
  retail_price: string | null;
  wholesale_price: string | null;
  min_price: string | null;
  unit_conversions: UnitConversion[];
  /** Signed, server-relative primary image URL; null when there is no image. */
  primary_image_url: string | null;
}

export interface UnitConversionInput {
  unit_id: string;
  ratio_to_base: string;
}

export interface ProductInput {
  code: string;
  name: string;
  category_id?: string;
  product_type?: string;
  base_unit_id: string;
  brand?: string;
  model?: string;
  spec?: string;
  detail_note?: string;
  barcode_default?: string;
  track_batch?: boolean;
  track_serial?: boolean;
  shelf_life_days?: number;
  low_safe_stock?: string;
  high_safe_stock?: string;
  enabled?: boolean;
  purchase_price?: string;
  retail_price?: string;
  wholesale_price?: string;
  min_price?: string;
  unit_conversions?: UnitConversionInput[];
}

export interface ProductComponent {
  product_id: string;
  code: string;
  name: string;
  spec: string | null;
  unit: string;
  qty_per: string;
  scrap_rate: string;
  is_optional: boolean;
  remark: string | null;
}

export interface ProductRecentSale {
  document_id: string;
  doc_no: string;
  doc_type: string;
  doc_date: string;
  partner_name: string;
  quantity: string;
  unit: string;
  unit_price: string;
  amount: string;
}

/** One warehouse row in the product stock distribution. */
export interface ProductStockRow {
  warehouse_id: string;
  warehouse_name: string;
  quantity: string;
}

export interface ProductDetail {
  product: Product;
  components: ProductComponent[];
  recent_sales: ProductRecentSale[];
  media_count: number;
  attachment_count: number;
  /** Stock distribution; null when the server cannot compute it. */
  stock_by_warehouse: ProductStockRow[] | null;
  stock_total: string;
  stock_unit: string;
  /** False when the user cannot see any stock for this product. */
  stock_visible: boolean;
  /** True when data scope hides some warehouses, so the total is partial. */
  stock_scope_limited: boolean;
}

/** Signed primary-image URL for one product (only products with an image). */
export interface ProductImageRef {
  product_id: string;
  url: string;
}

export interface ProductListParams {
  q?: string;
  categoryId?: string;
  enabled?: boolean;
  page?: number;
  pageSize?: number;
}

export interface PartnerListParams {
  partnerType?: string;
  q?: string;
  enabled?: boolean;
  page?: number;
  pageSize?: number;
}

/* ------------------------------------------------------------------ */
/* Inventory                                                          */
/* ------------------------------------------------------------------ */

export interface StockRow {
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string | null;
  sku_id: string;
  sku_barcode: string | null;
  warehouse_id: string;
  warehouse_code: string;
  warehouse_name: string;
  unit_id: string;
  unit_name: string;
  quantity: string;
  avg_cost: string | null;
  stock_amount: string | null;
  updated_at: string;
}

export interface LedgerRow {
  id: string;
  occurred_at: string;
  document_id: string;
  doc_no: string;
  doc_type: string;
  product_id: string;
  product_code: string;
  product_name: string;
  sku_id: string;
  warehouse_id: string;
  warehouse_name: string;
  biz_type: string;
  direction: number;
  quantity: string;
  unit_cost: string | null;
  amount: string | null;
  batch_no: string;
}

export interface StockListParams {
  productId?: string;
  warehouseId?: string;
  q?: string;
  page?: number;
  pageSize?: number;
}

export interface LedgerListParams extends StockListParams {
  from?: string;
  to?: string;
  docType?: string;
  /** 1 = inbound only, -1 = outbound only. */
  direction?: 1 | -1;
}

/* ------------------------------------------------------------------ */
/* Inventory document trace (source / consumer lineage)               */
/* ------------------------------------------------------------------ */

export interface TraceDocRef {
  id: string;
  doc_no: string;
  doc_type: string;
  doc_date: string;
}

export interface TraceDocument extends TraceDocRef {
  status: string;
  warehouse_id: string;
  warehouse_name: string;
  /** IN / OUT. */
  direction: string;
}

export interface TraceSource {
  lot_id: string;
  quantity: string;
  batch_no: string;
  /** Null when the server masks cost. */
  unit_cost?: string | null;
  /** Null when the server masks cost. */
  amount?: string | null;
  origin_type: string;
  document?: TraceDocRef | null;
  line_id?: string;
  upstream: TraceSource[];
  depth: number;
}

export interface TraceConsumedBy {
  document?: TraceDocRef | null;
  line_id: string;
  quantity: string;
  /** Null when the server masks cost. */
  amount?: string | null;
  date: string;
}

export interface TraceLine {
  line_id: string;
  line_no: number;
  product_id: string;
  product_code: string;
  product_name: string;
  sku_id: string;
  unit_name: string;
  quantity: string;
  batch_no: string;
  /** IN / OUT. */
  direction: string;
  has_source_data: boolean;
  no_source_reason: '' | 'HISTORICAL' | 'NOT_CONSUMED' | 'NO_INVENTORY_EFFECT' | string;
  sources: TraceSource[];
  consumed_by: TraceConsumedBy[];
}

/** A document referenced by a cross-document relation. */
export interface RelationDocRef {
  id: string;
  doc_no: string;
  doc_type: string;
  doc_date: string;
  status: string;
}

/** One downstream line that consumed a source document line. */
export interface RelatedLineRef {
  document: RelationDocRef;
  line_id: string;
  line_no: number;
  quantity: string;
  base_quantity: string;
  unit_name: string;
  base_unit_name: string;
}

/** Per-line fulfillment breakdown of an order-like document. */
export interface FulfillmentLine {
  line_id: string;
  line_no: number;
  product_code: string;
  product_name: string;
  unit_name: string;
  base_unit_name: string;
  quantity: string;
  base_quantity: string;
  fulfilled_quantity: string;
  returned_quantity: string;
  remaining_quantity: string;
  fulfillment_status: 'NONE' | 'PARTIAL' | 'COMPLETE' | string;
  deliveries: RelatedLineRef[];
  returns: RelatedLineRef[];
}

export interface DocumentRelations {
  document: RelationDocRef;
  fulfillment_status: string;
  source: RelationDocRef | null;
  related: RelationDocRef[];
  lines: FulfillmentLine[];
}

export interface DocumentTrace {
  document: TraceDocument;
  lines: TraceLine[];
  truncated: boolean;
  node_count: number;
}

/* ------------------------------------------------------------------ */
/* Finance (M2-B accounts, payments, AR/AP)                           */
/* ------------------------------------------------------------------ */

export type AccountType = 'CASH' | 'BANK' | 'WECHAT' | 'ALIPAY' | 'OTHER' | string;
export type FinancePaymentType =
  | 'RECEIPT'
  | 'PAYMENT'
  | 'TRANSFER_FUND'
  | string;
export type FinanceStatus = 'DRAFT' | 'APPROVED' | 'VOID' | string;

export interface FinancePartnerRef {
  id: string;
  name: string;
}

export interface FinanceAccountRef {
  id: string;
  name: string;
}

/** Money fields are null when the server applies a MASKED field policy. */
export interface FinanceAccount {
  id: string;
  name: string;
  account_type: AccountType;
  initial_amount: string | null;
  balance: string | null;
  enabled: boolean;
}

export interface FinanceAccountInput {
  name: string;
  account_type: string;
  /** Only applied on create; ignored by the server on update. */
  initial_amount?: string;
  enabled?: boolean;
}

export interface AccountListParams {
  q?: string;
  accountType?: string;
  enabled?: boolean;
  page?: number;
  pageSize?: number;
}

export interface AccountLedgerParams {
  from?: string;
  to?: string;
  page?: number;
  pageSize?: number;
}

export interface AccountLedgerRow {
  id: string;
  doc_no: string;
  payment_type: FinancePaymentType | string;
  /** PAYMENT or ADJUSTMENT. */
  source_kind: 'PAYMENT' | 'ADJUSTMENT' | string;
  doc_date: string;
  partner: FinancePartnerRef | null;
  direction: 'IN' | 'OUT' | string;
  amount: string | null;
  signed_amount: string | null;
  balance_before: string;
  balance_after: string;
  remark: string;
}

export interface PaymentAllocation {
  id: string;
  bill_id: string;
  bill_doc_no: string;
  bill_doc_type: string;
  bill_date: string;
  bill_total: string | null;
  bill_paid: string | null;
  bill_open_debt: string | null;
  amount: string | null;
}

export interface PaymentSummary {
  id: string;
  doc_no: string;
  payment_type: FinancePaymentType;
  partner: FinancePartnerRef | null;
  account: FinanceAccountRef | null;
  target_account: FinanceAccountRef | null;
  amount: string | null;
  doc_date: string;
  status: FinanceStatus;
  remark: string;
  serial_no?: string;
  created_by: string;
  approved_by: string | null;
  approved_at: string | null;
  created_at: string;
  version: number;
}

export interface PaymentCredit {
  id: string;
  return_bill_id: string;
  return_doc_no: string;
  target_bill_id: string;
  target_doc_no: string;
  amount: string | null;
}

export interface PaymentAttachment {
  id: string;
  file_id: string;
  file_name: string;
  content_type: string;
  size_bytes: number;
  sort_order: number;
  url?: string;
  expires_at?: string;
}

export interface PaymentDetail extends PaymentSummary {
  allocations?: PaymentAllocation[] | null;
  credits?: PaymentCredit[] | null;
  attachments?: PaymentAttachment[] | null;
}

export interface PaymentAllocationInput {
  bill_id: string;
  amount: string;
}

export interface PaymentCreditInput {
  return_bill_id: string;
  target_bill_id: string;
  amount: string;
}

export interface PaymentInput {
  payment_type: string;
  partner_id?: string;
  account_id: string;
  target_account_id?: string;
  amount: string;
  doc_date: string;
  remark?: string;
  serial_no?: string;
  attachment_file_ids?: string[];
  version?: number;
  allocations?: PaymentAllocationInput[];
  credits?: PaymentCreditInput[];
}

export interface PaymentListParams {
  paymentType?: string;
  partnerId?: string;
  status?: string;
  from?: string;
  to?: string;
  q?: string;
  page?: number;
  pageSize?: number;
}

export interface ArApBillSourceDoc {
  id: string;
  doc_no: string;
  doc_type: string;
}

export interface ArApBill {
  id: string;
  doc_no: string;
  doc_type: string;
  doc_date: string;
  partner: FinancePartnerRef | null;
  total_amount: string | null;
  paid_amount: string | null;
  open_debt: string | null;
  due_date: string;
  status: string;
  source_doc?: ArApBillSourceDoc | null;
  serial_no?: string;
  voucher_count?: number;
}

export interface ArApTotals {
  total_amount: string | null;
  paid_amount: string | null;
  open_debt: string | null;
}

export interface ArApPage {
  rows: ArApBill[] | null;
  totals: ArApTotals;
}

export interface ArApResult {
  rows: ArApBill[];
  totals: ArApTotals;
  total: number;
  page: number;
  pageSize: number;
}

export interface ArApListParams {
  type: 'AR' | 'AP';
  partnerId?: string;
  from?: string;
  to?: string;
  page?: number;
  pageSize?: number;
}

export interface AgingBuckets {
  bucket_0_30: string | null;
  bucket_31_60: string | null;
  bucket_61_90: string | null;
  bucket_over_90: string | null;
  total: string | null;
}

export interface PartnerAging {
  partner: FinancePartnerRef | null;
  buckets: AgingBuckets;
}

export interface AgingResult {
  as_of: string;
  type: string;
  partners: PartnerAging[] | null;
  totals: AgingBuckets;
}

export interface AgingParams {
  type: 'AR' | 'AP';
  asOf?: string;
  partnerId?: string;
}

/** One enabled account row of the finance general ledger. */
export interface GeneralLedgerAccountRow {
  id: string;
  name: string;
  type: AccountType;
  balance: string | null;
}

/**
 * One approved cash movement. Transfers produce two rows (source and target)
 * sharing the same payment id; direction is +1 inflow and -1 outflow.
 */
export interface GeneralLedgerEntry {
  id: string;
  doc_no: string;
  doc_date: string;
  payment_type: FinancePaymentType;
  account_id: string;
  account_name: string;
  partner_name: string;
  amount: string | null;
  direction: number;
  remark: string;
  created_at: string;
}

export interface GeneralLedgerPeriod {
  from: string;
  to: string;
}

export interface GeneralLedgerResult {
  as_of: string;
  period: GeneralLedgerPeriod;
  total_balance: string | null;
  receivable: string | null;
  payable: string | null;
  net_balance: string | null;
  accounts: GeneralLedgerAccountRow[] | null;
  entries: GeneralLedgerEntry[] | null;
}

export interface GeneralLedgerParams {
  from?: string;
  to?: string;
}

/* ------------------------------------------------------------------ */
/* Printing (M2-C)                                                     */
/* ------------------------------------------------------------------ */

export type PrintTemplateStatus = 'DRAFT' | 'ACTIVE' | 'INACTIVE';

/**
 * TemplateModel is server-owned and versioned (schema_version=1). The client
 * only carries it through; validation stays on the server, with a light
 * structural pre-flight in `features/printing/printingModel.ts`.
 */
export interface PrintSealSpec {
  enabled: boolean;
  page?: 'FIRST' | 'LAST' | 'ALL';
  /** Millimetres from the physical page top-left. */
  x: number;
  y: number;
  width?: number;
  opacity?: number;
}

export type PrintTemplateModel = Record<string, unknown> & {
  seal?: PrintSealSpec;
};

export interface PrintTemplate {
  id: string;
  code: string;
  name: string;
  doc_type: string;
  engine: string;
  status: PrintTemplateStatus | string;
  current_version: number;
  is_default: boolean;
  page_size: string;
  orientation: string;
  /** Default server-queue printer for this template, or empty for the server default. */
  default_printer?: string;
  model: PrintTemplateModel;
  /** Bound clause-library entry, or null when none is attached. */
  terms_id: string | null;
  terms_name?: string;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface PrintTemplateInput {
  code: string;
  name: string;
  doc_type: string;
  engine?: string;
  status?: string;
  is_default?: boolean;
  model: PrintTemplateModel;
  terms_id?: string;
  /** Server-queue printer used when a job does not name one. */
  default_printer?: string;
  change_note?: string;
}

export interface PrintTemplateUpdate {
  name?: string;
  status?: string;
  is_default?: boolean;
  model?: PrintTemplateModel;
  /** An empty string clears the bound clause entry. */
  terms_id?: string;
  /** An empty string clears the template default printer. */
  default_printer?: string;
  change_note?: string;
}

/** One printer reported by the server print queue. */
export interface ServerPrinter {
  name: string;
  is_default: boolean;
}

/** One Windows printer form reported by the server host. */
export interface ServerPaperForm {
  name: string;
  width_mm: number;
  height_mm: number;
}

/** Server print job returned by /print/jobs. */
export interface PrintJob {
  id: string;
  doc_type: string;
  doc_id: string;
  doc_no: string;
  template_id: string | null;
  copies: number;
  printer_name?: string;
  paper_name?: string;
  status: string;
  attempts: number;
  error_message?: string;
  sha256: string;
  size_bytes: number;
  device?: string;
  created_at: string;
  started_at?: string;
  finished_at?: string;
}

export interface PrintJobInput {
  doc_type: string;
  doc_id: string;
  template_id?: string;
  copies?: number;
  printer_name?: string;
  /** Windows printer form; defaults to the template's page.paper_name. */
  paper_name?: string;
  /** Label jobs only: selected product ids (empty = every line). */
  product_ids?: string[];
}

/** Reusable plain-text clause library entry for print templates. */
export interface PrintTerms {
  id: string;
  code: string;
  name: string;
  content: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface PrintTermsInput {
  code: string;
  name: string;
  content: string;
  enabled?: boolean;
}

export interface PrintBinding {
  id: string;
  template_id: string;
  template_code: string;
  template_name: string;
  doc_type: string;
  partner_id: string | null;
  partner_type: string | null;
  priority: number;
  is_default: boolean;
}

export interface PrintBindingInput {
  template_id: string;
  doc_type: string;
  partner_id?: string;
  partner_type?: string;
  priority?: number;
  is_default?: boolean;
}

export interface PrintRenderPayload {
  doc_type: string;
  doc_id: string;
  template_id?: string;
  copies?: number;
  /** Bypass the render cache; used by an explicit "regenerate" action. */
  force?: boolean;
  /** Records where the render came from (DESKTOP, MOBILE, SERVER, API). */
  trigger_source?: string;
  /** Label templates only: selected product ids (empty = every line). */
  product_ids?: string[];
}

export interface PrintRenderResult {
  file_name: string;
  content_type: string;
  sha256: string;
  size_bytes: number;
  pdf_base64: string;
  page_count: number | null;
  template_id: string;
  template_version: number;
  cached: boolean;
}

export type LabelScene =
  | 'SALES_ORDER'
  | 'SALES_DELIVERY'
  | 'PURCHASE_RECEIPT'
  | 'PRODUCT';

export interface PrintBatchResult {
  file_name: string;
  content_type: string;
  sha256: string;
  size_bytes: number;
  pdf_base64: string;
  doc_count: number;
}

export interface PrintPreviewResult {
  file_name: string;
  content_type: string;
  html?: string;
  pdf_base64?: string;
  sha256?: string;
  size_bytes?: number;
  template_id: string;
  template_version: number;
}

export interface PrintLog {
  id: string;
  user_id: string;
  user_name: string;
  template_id: string;
  template_name: string;
  template_version: number;
  doc_type: string;
  doc_id: string;
  doc_no: string;
  copies: number;
  page_count: number | null;
  result: string;
  error_message?: string;
  ip?: string;
  device?: string;
  /** Permanent archived PDF copy, when archiving is enabled. */
  file_name?: string;
  file_path?: string;
  /** DESKTOP / MOBILE / SERVER / API / BATCH. */
  trigger_source?: string;
  sha256?: string;
  size_bytes?: number;
  created_at: string;
}

export interface PrintLogParams {
  docType?: string;
  docId?: string;
  page?: number;
  pageSize?: number;
}

/* ------------------------------------------------------------------ */
/* Manufacturing (M3-A)                                               */
/* ------------------------------------------------------------------ */

export interface BomSummary {
  id: string;
  product_id: string;
  product_code: string;
  product_name: string;
  product_type: string;
  version: string;
  name: string;
  base_qty: string;
  status: string;
  effective_from: string | null;
  effective_to: string | null;
  line_count: number;
  operation_count: number;
  updated_at: string;
  version_no: number;
}

export interface BomLine {
  id: string;
  line_no: number;
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string | null;
  sku_id: string;
  unit_id: string;
  unit_name: string;
  qty_per: string;
  scrap_rate: string;
  is_optional: boolean;
  substitute_group?: string;
  remark: string;
}

export interface BomOperation {
  id: string;
  seq_no: number;
  operation_type: string;
  name: string;
  work_center: string;
  setup_minutes: string;
  run_minutes: string;
  cost_mode: string;
  cost_rate: string;
  remark: string;
}

export interface BomDetail extends BomSummary {
  remark: string;
  lines: BomLine[];
  operations: BomOperation[];
  can_edit: boolean;
}

export interface BomLineInput {
  product_id: string;
  sku_id?: string;
  unit_id?: string;
  qty_per: string;
  scrap_rate?: string;
  is_optional?: boolean;
  substitute_group?: string;
  remark?: string;
}

export interface BomOperationInput {
  seq_no?: number;
  operation_type: string;
  name: string;
  work_center?: string;
  setup_minutes?: string;
  run_minutes?: string;
  cost_mode?: string;
  cost_rate?: string;
  remark?: string;
}

export interface BomInput {
  product_id: string;
  version?: string;
  name: string;
  base_qty?: string;
  status?: string;
  effective_from?: string;
  effective_to?: string;
  remark?: string;
  version_no?: number;
  lines: BomLineInput[];
  operations: BomOperationInput[];
}

export interface BomCostLine {
  kind: 'MATERIAL' | 'OPERATION' | string;
  name: string;
  code?: string;
  quantity: string;
  unit_cost: string;
  scrap_rate?: string;
  amount: string;
  cost_mode?: string;
  setup_minutes?: string;
  run_minutes?: string;
}

export interface BomCost {
  bom_id: string;
  product_id: string;
  version: string;
  quantity: string;
  base_qty: string;
  basis: string;
  material_cost: string;
  operation_cost: string;
  total_cost: string;
  unit_cost: string;
  lines: BomCostLine[];
  warnings?: string[];
}

export interface BomNode {
  level: number;
  parent_code: string;
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string | null;
  sku_id: string;
  unit_name: string;
  bom_id: string | null;
  bom_version?: string;
  qty_per: string;
  scrap_rate: string;
  required_qty: string;
  has_bom: boolean;
}

export interface BomRequirement {
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string | null;
  sku_id: string;
  unit_name: string;
  required_qty: string;
  unit_cost?: string;
  amount?: string;
}

export interface BomExplosion {
  bom_id: string;
  product_id: string;
  version: string;
  quantity: string;
  base_qty: string;
  max_depth: number;
  tree: BomNode[];
  requirements: BomRequirement[];
  total_material_cost?: string;
  warnings?: string[];
}

export interface BomUsage {
  bom_id: string;
  product_id: string;
  product_code: string;
  product_name: string;
  version: string;
  qty_per: string;
  scrap_rate: string;
  base_qty: string;
}

export interface WorkOrderSummary {
  id: string;
  doc_no: string;
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string | null;
  bom_id: string | null;
  bom_version: string;
  source_doc_id: string | null;
  source_doc_no: string;
  partner_id: string | null;
  partner_name: string;
  planned_qty: string;
  completed_qty: string;
  status: string;
  planned_start: string | null;
  planned_end: string | null;
  actual_start: string | null;
  actual_end: string | null;
  updated_at: string;
  version: number;
}

export interface WorkOrderMaterial {
  id: string;
  line_no: number;
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string | null;
  sku_id: string;
  unit_id: string;
  unit_name: string;
  required_qty: string;
  issued_qty: string;
  remaining_qty: string;
  issued_amount: string;
  warehouse_id: string;
  remark: string;
}

export interface WorkOrderOperation {
  id: string;
  seq_no: number;
  operation_type: string;
  name: string;
  work_center: string;
  status: string;
  operator_id?: string | null;
  started_at?: string | null;
  finished_at?: string | null;
  good_qty: string;
  scrap_qty: string;
  setup_minutes: string;
  run_minutes: string;
  cost_mode: string;
  cost_rate: string;
  cost: string;
  custom_fields?: Record<string, unknown>;
  remark: string;
}

export interface WorkOrderCost {
  material_cost: string;
  operation_cost: string;
  total_cost: string;
  completed_qty: string;
  planned_qty: string;
  unit_cost: string;
}

export interface ProductionDocRef {
  id: string;
  doc_type: string;
  doc_type_name: string;
  doc_no: string;
  doc_date: string;
  total_qty: string;
}

export interface WorkOrderDetail extends WorkOrderSummary {
  custom_fields?: Record<string, unknown>;
  remark: string;
  materials: WorkOrderMaterial[];
  operations: WorkOrderOperation[];
  cost: WorkOrderCost;
  production_docs: ProductionDocRef[];
  issue_doc_id?: string | null;
  return_doc_id?: string | null;
  receipt_doc_id?: string | null;
}

export interface WorkOrderInput {
  product_id?: string;
  bom_id?: string;
  warehouse_id?: string;
  partner_id?: string;
  source_doc_id?: string;
  planned_qty: string;
  planned_start?: string;
  planned_end?: string;
  custom_fields?: Record<string, unknown>;
  remark?: string;
}

export interface WorkOrderUpdate {
  planned_qty?: string;
  planned_start?: string;
  planned_end?: string;
  custom_fields?: Record<string, unknown>;
  remark?: string;
  version?: number;
}

export interface MaterialLineInput {
  material_id: string;
  quantity: string;
  batch_no?: string;
}

export interface MaterialMovementInput {
  warehouse_id?: string;
  occurred_at?: string;
  remark?: string;
  lines: MaterialLineInput[];
}

export interface OperationReportInput {
  operation_id: string;
  good_qty?: string;
  scrap_qty?: string;
  operator_id?: string;
  started_at?: string;
  finished_at?: string;
  custom_fields?: Record<string, unknown>;
  remark?: string;
}

export interface CompletionInput {
  quantity: string;
  warehouse_id: string;
  batch_no?: string;
  occurred_at?: string;
  remark?: string;
}

export interface ShortageRow {
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string | null;
  sku_id: string;
  warehouse_id: string;
  warehouse_name: string;
  required_qty: string;
  issued_qty: string;
  available_qty: string;
  shortage_qty: string;
  work_order_count: number;
}

export interface PaginatedResult<T> {
  items: T[];
  total: number;
  page: number;
  pageSize: number;
}

export interface SystemInfo {
  name: string;
  version: string;
  tauriVersion: string;
  os: string;
  arch: string;
  debug: boolean;
}

/* Dashboard (M4-B) -------------------------------------------------------- */

export interface DashboardPeriod {
  from: string;
  to: string;
}

export interface DashboardSalesSummary {
  amount: string;
  doc_count: number;
  retail_amount: string;
  retail_count: number;
  return_amount: string;
  debt_amount: string;
}

export interface DashboardPurchaseSummary {
  amount: string;
  doc_count: number;
  return_amount: string;
}

export interface DashboardBalanceSummary {
  open_amount: string;
  open_count: number;
  overdue_amount: string;
  overdue_count: number;
}

export interface DashboardStockSummary {
  sku_count: number;
  low_stock_count: number;
  /** Null when the caller lacks inventory.stock.view_cost. */
  stock_value: string | null;
}

export interface DashboardManufacturingSummary {
  open_count: number;
  in_progress_count: number;
  overdue_count: number;
  completed_in_period: number;
}

export interface DashboardCashSummary {
  balance: string;
  payables: string | null;
  net_balance: string;
}

export interface DashboardSummary {
  period: DashboardPeriod;
  sales: DashboardSalesSummary | null;
  purchases: DashboardPurchaseSummary | null;
  receivables: DashboardBalanceSummary | null;
  payables: DashboardBalanceSummary | null;
  stock: DashboardStockSummary | null;
  manufacturing: DashboardManufacturingSummary | null;
  cash: DashboardCashSummary | null;
  generated_at: string;
}

export interface DashboardTrendPoint {
  date: string;
  value: string;
}

export interface DashboardTrendSeries {
  code: string;
  label: string;
  total: string;
  points: DashboardTrendPoint[];
}

export interface DashboardTrends {
  period: DashboardPeriod;
  series: DashboardTrendSeries[];
  generated_at: string;
}

export interface DashboardTodo {
  code: string;
  title: string;
  detail: string;
  count: number;
  amount: string | null;
  severity: 'info' | 'warning' | 'danger' | string;
  link: string;
}

export interface DashboardTodos {
  items: DashboardTodo[];
  generated_at: string;
}

/* Dashboard drill-downs ------------------------------------------------ */

export interface DashboardPagination {
  page: number;
  page_size: number;
  total: number;
}

export interface DashboardDocumentRow {
  id: string;
  doc_no: string;
  doc_type: string;
  doc_date: string;
  partner_name: string;
  warehouse_name: string;
  total_amount: string;
  debt_amount: string;
  status: string;
}

export interface DashboardDocumentPage {
  period: DashboardPeriod;
  items: DashboardDocumentRow[];
  totals: { amount: string; count: number };
  pagination: DashboardPagination;
}

export interface DashboardReceivableRow {
  id: string;
  doc_no: string;
  doc_type: string;
  doc_date: string;
  customer: string;
  total_amount: string;
  paid_amount: string;
  debt_amount: string;
  due_date: string;
  overdue_days: number;
  status: string;
}

export interface DashboardReceivablesPage {
  as_of: string;
  items: DashboardReceivableRow[];
  totals: {
    open_amount: string;
    open_count: number;
    overdue_amount: string;
    overdue_count: number;
  };
  pagination: DashboardPagination;
}

export interface DashboardStockAlertRow {
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string | null;
  sku: string | null;
  warehouse_id: string | null;
  warehouse_name: string | null;
  current_qty: string;
  safe_stock: string;
  shortage: string;
  unit: string;
}

export interface DashboardStockAlertsPage {
  items: DashboardStockAlertRow[];
  totals: { alert_count: number };
  pagination: DashboardPagination;
}

export interface DashboardWorkOrderRow {
  id: string;
  doc_no: string;
  product_code: string;
  product_name: string;
  unit: string;
  planned_qty: string;
  completed_qty: string;
  progress_percent: number;
  status: string;
  planned_finish: string | null;
  overdue: boolean;
  overdue_days: number;
}

export interface DashboardWorkOrdersPage {
  as_of: string;
  items: DashboardWorkOrderRow[];
  totals: {
    open_count: number;
    in_progress_count: number;
    overdue_count: number;
  };
  pagination: DashboardPagination;
}

export interface DashboardCashAccount {
  id: string;
  name: string;
  account_type: string;
  balance: string;
}

export interface DashboardCashAccounts {
  as_of: string;
  accounts: DashboardCashAccount[];
  totals: {
    total_balance: string;
    payables: string | null;
    net_cash: string;
  };
}

/* Role & user administration (M4-C foundation) -------------------------- */

export interface RoleRef {
  id: string;
  code: string;
  name: string;
}

export interface RoleSummary {
  id: string;
  code: string;
  name: string;
  description: string;
  is_system: boolean;
  permission_count: number;
  data_scope_count: number;
  field_policy_count: number;
  user_count: number;
}

export interface RoleDataScope {
  resource: string;
  scope_type: 'ALL' | 'CUSTOM';
  warehouse_ids: string[];
  partner_ids: string[];
  account_ids: string[];
}

export interface RoleFieldPolicy {
  resource: string;
  field_key: string;
  access: 'VISIBLE' | 'MASKED' | 'HIDDEN';
}

export interface RoleDetail extends RoleSummary {
  permissions: string[];
  data_scopes: RoleDataScope[];
  field_policies: RoleFieldPolicy[];
}

export interface AccessField {
  key: string;
  label: string;
}

export interface AccessResource {
  resource: string;
  label: string;
  fields: AccessField[];
}

export interface PermissionDef {
  code: string;
  name: string;
  type: string;
  parent_code?: string;
  sort_no: number;
}

export interface AccessCatalog {
  permissions: PermissionDef[];
  resources: AccessResource[];
  scope_types: string[];
  field_access: string[];
}

export interface UserAdmin {
  id: string;
  login_name: string;
  display_name: string;
  status: number;
  must_change_password: boolean;
  roles: RoleRef[];
  last_login_at: string | null;
  created_at: string;
}

/* Customer-specific prices (M4-C) ---------------------------------------- */

export interface PartnerPrice {
  id: string;
  partner_id: string;
  partner_name: string;
  product_id: string;
  product_code: string;
  product_name: string;
  spec: string | null;
  sku_id: string;
  sku_barcode: string | null;
  min_qty: string;
  price: string;
  valid_from: string | null;
  valid_to: string | null;
  enabled: boolean;
  updated_at: string;
}

export interface PartnerPriceInput {
  partner_id: string;
  product_id: string;
  sku_id?: string;
  min_qty?: string;
  price: string;
  valid_from?: string;
  valid_to?: string;
  enabled?: boolean;
}

export interface PartnerPriceResolution {
  found: boolean;
  id: string | null;
  price: string | null;
  min_qty: string | null;
  valid_from: string | null;
  valid_to: string | null;
  source: string;
}

/* Company profile (system settings / print templates) ------------------- */

export interface CompanyProfile {
  name: string;
  short_name: string | null;
  logo_file_id: string | null;
  seal_file_id: string | null;
  signature_file_id: string | null;
  address: string | null;
  phone: string | null;
  email: string | null;
  tax_no: string | null;
  bank_name: string | null;
  bank_account: string | null;
  website: string | null;
  updated_at: string | null;
}

export interface CompanyProfileInput {
  name: string;
  short_name?: string;
  /** An empty string clears the uploaded logo. */
  logo_file_id?: string;
  seal_file_id?: string;
  address?: string;
  phone?: string;
  email?: string;
  tax_no?: string;
  bank_name?: string;
  bank_account?: string;
  website?: string;
}

/* ------------------------------------------------------------------ */
/* Software license and client registry                                */
/* ------------------------------------------------------------------ */

export interface LicenseLimits {
  desktop_clients: number;
  mobile_clients: number;
}

export interface LicenseCounts {
  desktop_approved: number;
  mobile_approved: number;
  desktop_pending: number;
  mobile_pending: number;
}

export interface LicenseStatus {
  state: string;
  valid: boolean;
  edition_known: boolean;
  code?: string;
  message?: string;
  license_id?: string;
  product?: string;
  customer?: string;
  edition: string;
  modules: string[];
  mobile_allowed: boolean;
  not_before?: number;
  expires_at?: number;
  machine_mode: string;
  machine_score_bp: number;
  machine_code: string;
  machine_os: string;
  machine_arch: string;
  limits: LicenseLimits;
  counts: LicenseCounts;
  verified_at: string;
  core_pinned: boolean;
  issuer_key_id?: string;
}

export interface LicenseClient {
  /** Snowflake encoded as a string to avoid JavaScript precision loss. */
  id: string;
  client_id: string;
  type: string;
  name: string;
  status: string;
  app_version: string;
  os: string;
  first_ip: string;
  last_ip: string;
  first_seen_at: string;
  last_seen_at: string;
  approved_at?: string;
  blocked_at?: string;
}

export interface LicenseClientList {
  items: LicenseClient[];
  counts: LicenseCounts;
}

export interface LicenseMachineInfo {
  machine_code: string;
  os: string;
  arch: string;
  profile: unknown;
}

export interface LicenseExport {
  file_name: string;
  license_base64: string;
}

export interface LicenseFileExport {
  file_name: string;
  content_base64: string;
}
