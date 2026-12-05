/**
 * Static catalog mirrored from the server printing module.
 *
 * KEEP IN SYNC WITH `server/internal/modules/printing/variables.go` and the
 * option sets in `models.go`. The server is authoritative: a variable, filter
 * or table field missing here is still rejected/accepted by the server, and a
 * stale entry here will fail on save. Update both sides together.
 */

export interface VariableDef {
  path: string;
  label: string;
  /** Mirrors the server's `Sensitive` flag. */
  sensitive?: boolean;
}

export interface VariableGroup {
  key: string;
  label: string;
  variables: readonly VariableDef[];
}

export interface FilterOption {
  name: string;
  label: string;
  /** The filter takes a single argument, e.g. `default("—")`. */
  acceptsArgument: boolean;
  /** The argument is mandatory, e.g. `default`. */
  requiresArgument: boolean;
  argumentHint?: string;
}

export interface LineFieldDef {
  field: string;
  label: string;
}

export interface TableSourceDef {
  value: string;
  label: string;
  fields: readonly LineFieldDef[];
}

export interface SelectOption<T extends string = string> {
  value: T;
  label: string;
}

/* ------------------------------------------------------------------ */
/* Variables (variables.go variableRegistry)                          */
/* ------------------------------------------------------------------ */

export const VARIABLE_GROUPS: readonly VariableGroup[] = [
  {
    key: 'company',
    label: '公司信息',
    variables: [
      { path: 'company.name', label: '公司名称' },
      { path: 'company.short_name', label: '公司简称' },
      { path: 'company.address', label: '公司地址' },
      { path: 'company.phone', label: '公司电话' },
      { path: 'company.email', label: '公司邮箱' },
      { path: 'company.tax_no', label: '公司税号' },
      { path: 'company.bank_name', label: '开户行' },
      { path: 'company.bank_account', label: '银行账号' },
      { path: 'company.website', label: '公司网站' },
      { path: 'company.logo', label: '公司 Logo' },
      { path: 'company.seal', label: '公司印章' },
    ],
  },
  {
    key: 'partner',
    label: '往来单位',
    variables: [
      { path: 'partner.name', label: '往来单位名称' },
      { path: 'partner.code', label: '往来单位编码' },
      { path: 'partner.partner_type', label: '往来单位类型' },
      { path: 'partner.contact', label: '联系人' },
      { path: 'partner.phone', label: '联系电话' },
      { path: 'partner.address', label: '地址' },
      { path: 'partner.tax_no', label: '税号' },
      { path: 'partner.bank_name', label: '开户行' },
      { path: 'partner.bank_account', label: '银行账号' },
      { path: 'partner.seal', label: '对方印章' },
    ],
  },
  {
    key: 'document',
    label: '单据信息',
    variables: [
      { path: 'document.no', label: '单据编号' },
      { path: 'document.doc_no', label: '单据编号' },
      { path: 'document.doc_type', label: '单据类型' },
      { path: 'document.doc_type_name', label: '单据类型名称' },
      { path: 'document.doc_date', label: '单据日期' },
      { path: 'document.status', label: '单据状态' },
      { path: 'document.status_name', label: '单据状态名称' },
      { path: 'document.total_qty', label: '数量合计' },
      { path: 'document.total_amount', label: '金额合计', sensitive: true },
      { path: 'document.discount_amount', label: '折扣金额', sensitive: true },
      { path: 'document.tax_amount', label: '税额', sensitive: true },
      { path: 'document.debt_amount', label: '未结金额', sensitive: true },
      { path: 'document.payment_method', label: '支付方式' },
      { path: 'document.payment_method_name', label: '支付方式名称' },
      { path: 'document.remark', label: '备注' },
      { path: 'document.source_doc_no', label: '源单号' },
      { path: 'document.warehouse_name', label: '仓库' },
      { path: 'document.partner_name', label: '往来单位' },
      { path: 'document.approved_at', label: '审核时间' },
      { path: 'document.created_by_name', label: '制单人' },
      { path: 'document.approved_by_name', label: '审核人' },
      { path: 'document.salesperson_name', label: '销售人员' },
      { path: 'document.handler_name', label: '出库人员' },
    ],
  },
  {
    key: 'product',
    label: '商品（标签）',
    variables: [
      { path: 'product.id', label: '商品ID' },
      { path: 'product.code', label: '商品编码' },
      { path: 'product.name', label: '商品名称' },
      { path: 'product.spec', label: '规格型号' },
      { path: 'product.model', label: '型号' },
      { path: 'product.brand', label: '品牌' },
      { path: 'product.barcode', label: '条码' },
      { path: 'product.unit_name', label: '单位' },
      { path: 'product.category_name', label: '商品分类' },
      { path: 'product.product_type', label: '商品类型' },
    ],
  },
  {
    key: 'page',
    label: '页码',
    variables: [
      { path: 'page.current', label: '当前页' },
      { path: 'page.total', label: '总页数' },
    ],
  },
  {
    key: 'user',
    label: '用户',
    variables: [{ path: 'user.display_name', label: '当前用户' }],
  },
  {
    key: 'system',
    label: '系统',
    variables: [
      { path: 'system.today', label: '系统日期' },
      { path: 'system.company_name', label: '公司名称' },
    ],
  },
  {
    key: 'terms',
    label: '条款',
    variables: [
      { path: 'terms.code', label: '条款代码' },
      { path: 'terms.name', label: '条款名称' },
      { path: 'terms.content', label: '条款内容' },
    ],
  },
  {
    key: 'statement',
    label: '对账',
    variables: [
      { path: 'statement.period', label: '对账期间' },
      { path: 'statement.period_start', label: '对账起始日期' },
      { path: 'statement.period_end', label: '对账截止日期' },
      { path: 'statement.opening_balance', label: '期初余额', sensitive: true },
      { path: 'statement.increase_total', label: '本期增加合计', sensitive: true },
      { path: 'statement.decrease_total', label: '本期减少合计', sensitive: true },
      { path: 'statement.closing_balance', label: '期末余额', sensitive: true },
      { path: 'statement.line_count', label: '对账明细数量' },
      { path: 'statement.status', label: '对账状态' },
      { path: 'statement.status_name', label: '对账状态名称' },
    ],
  },
];

const VARIABLE_LABELS: ReadonlyMap<string, string> = new Map(
  VARIABLE_GROUPS.flatMap((group) =>
    group.variables.map((variable) => [variable.path, variable.label] as const),
  ),
);

/** Static image variables, plus the dynamic `company.asset.<code>` family. */
const IMAGE_VARIABLE_PATHS = new Set<string>([
  'company.logo',
  'company.seal',
  'partner.seal',
]);

const COMPANY_ASSET_RE = /^company\.asset\.[a-z0-9_]{1,32}$/;

export function variableGroups(): readonly VariableGroup[] {
  return VARIABLE_GROUPS;
}

/** Label for a registry path, or `null` when the path is unknown. */
export function variableLabel(path: string): string | null {
  return VARIABLE_LABELS.get(path) ?? null;
}

export function isImageVariable(path: string): boolean {
  const trimmed = path.trim().replace(/^\./, '');
  return IMAGE_VARIABLE_PATHS.has(trimmed) || COMPANY_ASSET_RE.test(trimmed);
}

/* ------------------------------------------------------------------ */
/* Table sources (variables.go registries)                            */
/* ------------------------------------------------------------------ */

const DOCUMENT_LINE_FIELDS: readonly LineFieldDef[] = [
  { field: 'line_no', label: '序号' },
  { field: 'product_code', label: '商品编码' },
  { field: 'product_name', label: '商品名称' },
  { field: 'spec', label: '规格型号' },
  { field: 'unit_name', label: '单位' },
  { field: 'quantity', label: '数量' },
  { field: 'unit_price', label: '单价' },
  { field: 'amount', label: '金额' },
  { field: 'batch_no', label: '批次' },
  { field: 'remark', label: '备注' },
  { field: 'fulfilled_quantity', label: '已出库数量' },
  { field: 'returned_quantity', label: '已退货数量' },
  { field: 'counted_quantity', label: '实盘数量' },
];

const STATEMENT_LINE_FIELDS: readonly LineFieldDef[] = [
  { field: 'date', label: '日期' },
  { field: 'doc_no', label: '单号' },
  { field: 'type', label: '类型' },
  { field: 'type_name', label: '类型名称' },
  { field: 'summary', label: '摘要' },
  { field: 'increase', label: '增加' },
  { field: 'decrease', label: '减少' },
  { field: 'balance', label: '余额' },
];

export const TABLE_SOURCES: readonly TableSourceDef[] = [
  { value: 'document.lines', label: '商品明细', fields: DOCUMENT_LINE_FIELDS },
  { value: 'statement.lines', label: '对账明细', fields: STATEMENT_LINE_FIELDS },
];

export function tableSources(): readonly TableSourceDef[] {
  return TABLE_SOURCES;
}

export function lineFieldsForSource(source: string): readonly LineFieldDef[] {
  return TABLE_SOURCES.find((entry) => entry.value === source)?.fields ?? [];
}

/* ------------------------------------------------------------------ */
/* Filters (variables.go allowedFilters)                              */
/* ------------------------------------------------------------------ */

export const FILTER_OPTIONS: readonly FilterOption[] = [
  {
    name: 'money',
    label: '金额（千分位）',
    acceptsArgument: false,
    requiresArgument: false,
  },
  {
    name: 'money4',
    label: '金额（4 位小数）',
    acceptsArgument: false,
    requiresArgument: false,
  },
  {
    name: 'amount_cn',
    label: '金额大写',
    acceptsArgument: false,
    requiresArgument: false,
  },
  { name: 'date', label: '日期', acceptsArgument: false, requiresArgument: false },
  { name: 'datetime', label: '日期时间', acceptsArgument: false, requiresArgument: false },
  { name: 'upper', label: '转大写', acceptsArgument: false, requiresArgument: false },
  {
    name: 'default',
    label: '默认值',
    acceptsArgument: true,
    requiresArgument: true,
    argumentHint: '为空时的回退文本，例如 —',
  },
  { name: 'mask', label: '脱敏', acceptsArgument: false, requiresArgument: false },
  { name: 'number', label: '数字', acceptsArgument: false, requiresArgument: false },
  {
    name: 'truncate',
    label: '限制字数（加省略号）',
    acceptsArgument: true,
    requiresArgument: true,
    argumentHint: '最多保留几个字，如 8',
  },
  {
    name: 'cut',
    label: '限制字数（不加省略号）',
    acceptsArgument: true,
    requiresArgument: true,
    argumentHint: '最多保留几个字，如 12',
  },
  {
    name: 'trim',
    label: '去掉首尾空格',
    acceptsArgument: false,
    requiresArgument: false,
  },
  {
    name: 'lower',
    label: '转小写',
    acceptsArgument: false,
    requiresArgument: false,
  },
  {
    name: 'pad',
    label: '补零到指定位数',
    acceptsArgument: true,
    requiresArgument: true,
    argumentHint: '总位数，如 8',
  },
  {
    name: 'replace',
    label: '替换文本',
    acceptsArgument: true,
    requiresArgument: true,
    argumentHint: '旧内容=>新内容，如 有限公司=>公司',
  },
  {
    name: 'firstline',
    label: '只取第一行',
    acceptsArgument: false,
    requiresArgument: false,
  },
];

export function filterOptions(): readonly FilterOption[] {
  return FILTER_OPTIONS;
}

export function filterLabel(name: string): string {
  return FILTER_OPTIONS.find((filter) => filter.name === name)?.label ?? name;
}

/* ------------------------------------------------------------------ */
/* Block option sets (models.go)                                      */
/* ------------------------------------------------------------------ */

export type AlignValue = '' | 'left' | 'center' | 'right' | 'justify';

export const ALIGN_OPTIONS: readonly SelectOption<AlignValue>[] = [
  { value: 'left', label: '左对齐' },
  { value: 'center', label: '居中' },
  { value: 'right', label: '右对齐' },
  { value: 'justify', label: '两端对齐' },
];

export type CellFormatValue =
  | ''
  | 'money'
  | 'money4'
  | 'amount_cn'
  | 'date'
  | 'datetime'
  | 'upper'
  | 'default'
  | 'mask'
  | 'number'
  | 'truncate8'
  | 'truncate12'
  | 'truncate20';

export const FORMAT_OPTIONS: readonly SelectOption<CellFormatValue>[] = [
  { value: '', label: '默认' },
  { value: 'money', label: '金额（千分位）' },
  { value: 'money4', label: '金额（4 位小数）' },
  { value: 'amount_cn', label: '人民币大写' },
  { value: 'date', label: '日期' },
  { value: 'datetime', label: '日期时间' },
  { value: 'upper', label: '大写' },
  { value: 'default', label: '默认值' },
  { value: 'mask', label: '脱敏' },
  { value: 'number', label: '数字' },
  { value: 'truncate8', label: '限制 8 字（加省略号）' },
  { value: 'truncate12', label: '限制 12 字（加省略号）' },
  { value: 'truncate20', label: '限制 20 字（加省略号）' },
];

export const PAGE_SIZE_OPTIONS: readonly SelectOption[] = [
  { value: 'A4', label: 'A4（210 × 297 mm）' },
  { value: 'A5', label: 'A5（148 × 210 mm）' },
  { value: 'A3', label: 'A3（297 × 420 mm）' },
  { value: 'LETTER', label: 'Letter（215.9 × 279.4 mm）' },
  { value: '241X279', label: '241 型针式纸 · 整张（241 × 279 mm）' },
  { value: '241X140', label: '241 型针式纸 · 二等分（241 × 140 mm）' },
  { value: '241X93', label: '241 型针式纸 · 三等分（241 × 93 mm）' },
  { value: '381X279', label: '381 型针式纸 · 整张（381 × 279 mm）' },
  { value: '381X140', label: '381 型针式纸 · 二等分（381 × 140 mm）' },
  { value: '381X93', label: '381 型针式纸 · 三等分（381 × 93 mm）' },
  { value: '58MM', label: '58 mm 热敏纸' },
  { value: '80MM', label: '80 mm 热敏纸' },
  { value: '40X30', label: '标签 40 × 30 mm' },
  { value: '50X30', label: '标签 50 × 30 mm' },
  { value: '60X40', label: '标签 60 × 40 mm' },
  { value: '70X40', label: '标签 70 × 40 mm' },
  { value: '80X50', label: '标签 80 × 50 mm' },
  { value: '100X60', label: '标签 100 × 60 mm' },
  { value: '100X80', label: '标签 100 × 80 mm' },
  { value: '100X100', label: '标签 100 × 100 mm' },
  { value: '100X150', label: '标签 100 × 150 mm' },
];

/** Fan-fold impact-printer forms; their feed direction is fixed. */
export const FORM_PAGE_SIZE_VALUES: readonly string[] = [
  '241X279',
  '241X140',
  '241X93',
  '381X279',
  '381X140',
  '381X93',
];

export function isFormPageSize(value: string | null | undefined): boolean {
  return FORM_PAGE_SIZE_VALUES.includes((value ?? '').trim().toUpperCase());
}

export type PrinterTypeValue = 'STANDARD' | 'DOT_MATRIX';

/**
 * Output tuning. STANDARD keeps the coloured layout for laser/inkjet printers;
 * DOT_MATRIX produces pure-black, fill-free, larger-type output for impact
 * (针式) printers.
 */
export const PRINTER_TYPE_OPTIONS: readonly SelectOption<PrinterTypeValue>[] = [
  { value: 'STANDARD', label: '普通打印机（激光 / 喷墨）' },
  { value: 'DOT_MATRIX', label: '针式打印机（单色高对比）' },
];

export type OrientationValue = 'PORTRAIT' | 'LANDSCAPE';

export const ORIENTATION_OPTIONS: readonly SelectOption<OrientationValue>[] = [
  { value: 'PORTRAIT', label: '纵向' },
  { value: 'LANDSCAPE', label: '横向' },
];

export type FontPresetValue =
  | 'cjk'
  | 'sans'
  | 'serif'
  | 'mono';

export interface FontPreset {
  value: FontPresetValue;
  label: string;
  fontFamily: string;
}

export const FONT_PRESET_OPTIONS: readonly FontPreset[] = [
  {
    value: 'cjk',
    label: '中文无衬线（推荐）',
    fontFamily:
      '"Noto Sans CJK SC", "Microsoft YaHei", "Source Han Sans SC", sans-serif',
  },
  {
    value: 'sans',
    label: '西文无衬线',
    fontFamily: '"Helvetica Neue", Arial, "Segoe UI", sans-serif',
  },
  {
    value: 'serif',
    label: '衬线（宋体）',
    fontFamily: '"Noto Serif CJK SC", "SimSun", Georgia, serif',
  },
  {
    value: 'mono',
    label: '等宽',
    fontFamily: '"JetBrains Mono", "Cascadia Mono", Consolas, monospace',
  },
];
