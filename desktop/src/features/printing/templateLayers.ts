/**
 * Layer model for print templates.
 *
 * Layers are PDF overlays stamped after flow rendering. Coordinates are
 * millimetres from the physical page top-left. The server owns final
 * validation; this module provides the client-side pre-flight, the legacy
 * migration used by the editor and the exact JSON shape written back into
 * `TemplateModel.layers`.
 */

export type PrintLayerType = 'barcode' | 'qrcode' | 'image' | 'seal';
export type PrintLayerPage = 'FIRST' | 'LAST' | 'ALL';
export type PrintBarcodeType = 'CODE128' | 'CODE39' | 'EAN13';

export interface PrintLayer {
  id: string;
  type: PrintLayerType;
  page: PrintLayerPage;
  /** Millimetres from the physical page top-left. */
  x: number;
  y: number;
  /** Millimetres. `0` means preserve the natural aspect/size. */
  width: number;
  /** Millimetres. `0` means preserve the natural aspect/size. */
  height: number;
  opacity: number;
  /** Rotation in degrees (-180..180); `0` keeps barcodes/QR upright. */
  rotation: number;
  /** barcode / qrcode template expression. */
  content?: string;
  barcode_type?: PrintBarcodeType;
  show_text?: boolean;
  /** image: `company.asset.<code>`. */
  source?: string;
}

export interface PrintLayerOption<T extends string = string> {
  value: T;
  label: string;
}

export interface LayerValidation {
  ok: boolean;
  errors: Record<string, string>;
}

export const PRINT_LAYER_TYPE_OPTIONS: readonly PrintLayerOption<PrintLayerType>[] = [
  { value: 'barcode', label: '条形码' },
  { value: 'qrcode', label: '二维码' },
  { value: 'image', label: '图片' },
  { value: 'seal', label: '签章' },
];

export const PRINT_LAYER_PAGE_OPTIONS: readonly PrintLayerOption<PrintLayerPage>[] = [
  { value: 'FIRST', label: '第一页' },
  { value: 'LAST', label: '最后一页' },
  { value: 'ALL', label: '所有页' },
];

export const PRINT_BARCODE_TYPE_OPTIONS: readonly PrintLayerOption<PrintBarcodeType>[] = [
  { value: 'CODE128', label: 'CODE128' },
  { value: 'CODE39', label: 'CODE39' },
  { value: 'EAN13', label: 'EAN13（12 或 13 位数字）' },
];

/** Fixed image source pointing at the company profile logo. */
export const COMPANY_LOGO_SOURCE = 'company.logo';
export const COMPANY_LOGO_LABEL = '公司标志（company.logo）';

const LAYER_TYPES = new Set<PrintLayerType>(['barcode', 'qrcode', 'image', 'seal']);
const LAYER_PAGES = new Set<PrintLayerPage>(['FIRST', 'LAST', 'ALL']);
const BARCODE_TYPES = new Set<PrintBarcodeType>(['CODE128', 'CODE39', 'EAN13']);

const MIN_LAYER_SIZE_MM = 5;
const MAX_LAYER_SIZE_MM = 200;

/** Mirrors the server's page dimensions used to bound overlay positions. */
const PAGE_SIZE_MM: Record<string, { width: number; height: number }> = {
  A3: { width: 297, height: 420 },
  A4: { width: 210, height: 297 },
  A5: { width: 148, height: 210 },
  LETTER: { width: 215.9, height: 279.4 },
  '241X279': { width: 241, height: 279.4 },
  '241X140': { width: 241, height: 140 },
  '241X93': { width: 241, height: 93 },
  '381X279': { width: 381, height: 279.4 },
  '381X140': { width: 381, height: 140 },
  '381X93': { width: 381, height: 93 },
  '58MM': { width: 58, height: 300 },
  '80MM': { width: 80, height: 300 },
};

/** Fan-fold impact forms keep their feed orientation. */
function isFormPaperSize(size: string): boolean {
  return size.startsWith('241X') || size.startsWith('381X');
}

export interface PageBoundsMm {
  width: number;
  height: number;
}

/** Derives overlay bounds from `model.page` (defaults to A4 portrait). */
export function pageBoundsMm(page: unknown): PageBoundsMm {
  const record = isRecord(page) ? page : {};
  const size = typeof record.size === 'string' ? record.size.trim().toUpperCase() : 'A4';
  const orientation =
    typeof record.orientation === 'string' ? record.orientation.trim().toUpperCase() : 'PORTRAIT';
  const base = PAGE_SIZE_MM[size] ?? PAGE_SIZE_MM.A4;
  let { width, height } = base;
  if (!isFormPaperSize(size) && orientation === 'LANDSCAPE' && width < height) {
    [width, height] = [height, width];
  }
  return { width, height };
}

export function layerTypeLabel(type: PrintLayerType): string {
  return PRINT_LAYER_TYPE_OPTIONS.find((option) => option.value === type)?.label ?? type;
}

export function layerPageLabel(page: PrintLayerPage): string {
  return PRINT_LAYER_PAGE_OPTIONS.find((option) => option.value === page)?.label ?? page;
}

/** Human-readable summary for the 内容/来源 column. */
export function layerContentLabel(layer: PrintLayer): string {
  switch (layer.type) {
    case 'barcode':
    case 'qrcode':
      return layer.content?.trim() || '—';
    case 'image':
      return layer.source?.trim() || '未选择图片';
    case 'seal':
      return '公司电子签章';
    default:
      return '—';
  }
}

/** Width/height column; free-size layers show natural-size markers. */
export function layerSizeLabel(layer: PrintLayer): string {
  const width = formatMm(layer.width);
  if (layer.type === 'image' || layer.type === 'seal') {
    return layer.height > 0 ? `${width} × ${formatMm(layer.height)}` : `${width} × 按比例`;
  }
  return `${width} × ${formatMm(layer.height)}`;
}

export function layerOpacityLabel(layer: PrintLayer): string {
  return `${Math.round(layer.opacity * 100)}%`;
}

export function layerRotationLabel(layer: PrintLayer): string {
  return `${formatRotation(layer.rotation)}°`;
}

/** Returns the next free `lN` identifier so example/template ids stay stable. */
export function nextLayerId(layers: readonly Pick<PrintLayer, 'id'>[]): string {
  const used = new Set(layers.map((layer) => layer.id));
  let index = 1;
  while (used.has(`l${index}`)) {
    index += 1;
  }
  return `l${index}`;
}

/**
 * Builds a sensible default layer for the add action. Position defaults mirror
 * the documented A4 examples: barcode top-left, QR/image/seal lower right.
 */
export function createDefaultLayer(
  type: PrintLayerType,
  existing: readonly Pick<PrintLayer, 'id'>[] = [],
): PrintLayer {
  const id = nextLayerId(existing);
  switch (type) {
    case 'barcode':
      return {
        id,
        type,
        page: 'FIRST',
        x: 15,
        y: 10,
        width: 50,
        height: 15,
        opacity: 1,
        rotation: 0,
        content: '{{document.no}}',
        barcode_type: 'CODE128',
        show_text: true,
      };
    case 'qrcode':
      return {
        id,
        type,
        page: 'LAST',
        x: 160,
        y: 250,
        width: 25,
        height: 25,
        opacity: 1,
        rotation: 0,
        content: '{{document.no}}',
      };
    case 'image':
      return {
        id,
        type,
        page: 'LAST',
        x: 20,
        y: 250,
        width: 30,
        height: 0,
        opacity: 1,
        rotation: 0,
        source: '',
      };
    case 'seal':
    default:
      return {
        id,
        type: 'seal',
        page: 'LAST',
        x: 145,
        y: 228,
        width: 42,
        height: 0,
        opacity: 0.9,
        rotation: 0,
      };
  }
}

/**
 * Serializes a layer into the public JSON shape. Undefined optional fields are
 * omitted so barcode/qrcode/image/seal shapes stay distinct and compact.
 */
export function serializeLayer(layer: PrintLayer): Record<string, unknown> {
  const base: Record<string, unknown> = {
    id: layer.id,
    type: layer.type,
    page: layer.page,
    x: roundMm(layer.x),
    y: roundMm(layer.y),
    width: roundMm(layer.width),
    height: roundMm(layer.height),
    rotation: roundDegrees(layer.rotation),
  };
  if (layer.type === 'barcode') {
    base.content = layer.content ?? '';
    base.barcode_type = layer.barcode_type ?? 'CODE128';
    base.show_text = layer.show_text ?? true;
  } else if (layer.type === 'qrcode') {
    base.content = layer.content ?? '';
  } else if (layer.type === 'image') {
    base.source = layer.source ?? '';
  }
  base.opacity = layer.opacity;
  return base;
}

/** Normalizes a `layers` JSON array (drops entries without a known type). */
export function readLayers(raw: unknown): PrintLayer[] {
  if (!Array.isArray(raw)) {
    return [];
  }
  const layers: PrintLayer[] = [];
  const usedIds = new Set<string>();
  for (const entry of raw) {
    const layer = parseLayer(entry, usedIds);
    if (!layer) {
      continue;
    }
    usedIds.add(layer.id);
    layers.push(layer);
  }
  return layers;
}

/**
 * Layers shown when the editor opens:
 * 1. explicit `model.layers` (modern templates), then
 * 2. migrated `model.seal` and top-level barcode/qrcode/image blocks.
 *
 * Only top-level blocks are inspected; header/body/logo images stay untouched.
 */
export function extractTemplateLayers(
  model: Record<string, unknown> | null | undefined,
): PrintLayer[] {
  if (!model) {
    return [];
  }
  const layers = readLayers(model.layers);
  const used = layers.map((layer) => layer.id);
  const migrated = migrateLegacyLayers(model, used);
  return [...layers, ...migrated];
}

function migrateLegacyLayers(
  model: Record<string, unknown>,
  existingIds: readonly string[],
): PrintLayer[] {
  const layers: PrintLayer[] = [];
  const ids = [...existingIds];

  const seal = isRecord(model.seal) ? model.seal : null;
  if (seal && seal.enabled !== false) {
    const page = normalizePage(seal.page, 'LAST');
    const id = nextLayerId(ids.map((value) => ({ id: value })));
    ids.push(id);
    layers.push({
      id,
      type: 'seal',
      page,
      x: numberOr(seal.x, 0),
      y: numberOr(seal.y, 0),
      width: positiveOr(numberOr(seal.width, 42), 42),
      height: 0,
      opacity: clampOpacity(numberOr(seal.opacity, 0.9)),
      rotation: 0,
    });
  }

  const blocks = Array.isArray(model.blocks) ? model.blocks : [];
  for (const rawBlock of blocks) {
    if (!isRecord(rawBlock)) {
      continue;
    }
    const type = typeof rawBlock.type === 'string' ? rawBlock.type.toLowerCase() : '';
    if (type !== 'barcode' && type !== 'qrcode' && type !== 'image') {
      continue;
    }
    const id = nextLayerId(ids.map((value) => ({ id: value })));
    ids.push(id);
    if (type === 'barcode') {
      layers.push({
        id,
        type: 'barcode',
        page: 'FIRST',
        x: 15,
        y: 10,
        width: positiveOr(numberOr(rawBlock.width, 50), 50),
        height: positiveOr(numberOr(rawBlock.height, 15), 15),
        opacity: 1,
        rotation: 0,
        content: typeof rawBlock.content === 'string' ? rawBlock.content : '',
        barcode_type: normalizeBarcodeType(rawBlock.barcode_type),
        show_text: rawBlock.show_text !== false,
      });
    } else if (type === 'qrcode') {
      const width = positiveOr(numberOr(rawBlock.width, 25), 25);
      layers.push({
        id,
        type: 'qrcode',
        page: 'FIRST',
        x: 15,
        y: 10,
        width,
        height: positiveOr(numberOr(rawBlock.height, width), width),
        opacity: 1,
        rotation: 0,
        content: typeof rawBlock.content === 'string' ? rawBlock.content : '',
      });
    } else {
      // Legacy image widths are CSS pixels; convert to an approximate mm width.
      const widthPx = numberOr(rawBlock.width, 0);
      layers.push({
        id,
        type: 'image',
        page: 'FIRST',
        x: 15,
        y: 10,
        width: widthPx > 0 ? pxToMm(widthPx) : 0,
        height: 0,
        opacity: 1,
        rotation: 0,
        source: typeof rawBlock.source === 'string' ? rawBlock.source : '',
      });
    }
  }

  return layers;
}

export interface ApplyLayersOptions {
  /**
   * Keep the legacy `seal` spec and top-level barcode/qrcode/image blocks in
   * the model. The visual editor passes `true` on save so flow blocks that
   * still render server-side are not stripped unexpectedly.
   */
  keepLegacyBlocks?: boolean;
}

/**
 * Applies the editor's layer list to a parsed model and drops `layers` when the
 * list is empty. Legacy seal/top-level barcode/qrcode/image blocks are stripped
 * unless `keepLegacyBlocks` (default `false`) is set; visual saves pass `true`.
 */
export function applyLayersToModel(
  model: Record<string, unknown>,
  layers: readonly PrintLayer[],
  options: ApplyLayersOptions = {},
): Record<string, unknown> {
  const next: Record<string, unknown> = { ...model };

  if (!options.keepLegacyBlocks) {
    delete next.seal;
    if (Array.isArray(next.blocks)) {
      next.blocks = next.blocks.filter((block) => !isMigratableLegacyBlock(block));
    }
  }

  if (layers.length > 0) {
    next.layers = layers.map(serializeLayer);
  } else {
    delete next.layers;
  }
  return next;
}

export interface NormalizedTemplateVisual {
  model: Record<string, unknown>;
  layers: PrintLayer[];
}

/**
 * Prepares a stored model for visual editing: explicit `model.layers` take
 * precedence; otherwise legacy seal/top-level barcode/qrcode/image blocks are
 * migrated once and removed. Layers are written back so a second call is a
 * no-op.
 */
export function normalizeTemplateForVisualEditing(
  raw: Record<string, unknown> | null | undefined,
): NormalizedTemplateVisual {
  if (!raw) {
    return { model: {}, layers: [] };
  }

  const model: Record<string, unknown> = { ...raw };
  const hasExplicitLayers = Array.isArray(raw.layers);
  const layers = hasExplicitLayers
    ? readLayers(raw.layers)
    : migrateLegacyLayers(raw, []);

  delete model.seal;
  if (Array.isArray(model.blocks)) {
    model.blocks = model.blocks.filter((block) => !isMigratableLegacyBlock(block));
  }
  if (layers.length > 0) {
    model.layers = layers.map(serializeLayer);
  } else {
    delete model.layers;
  }

  return { model, layers };
}

export function isMigratableLegacyBlock(block: unknown): boolean {
  if (!isRecord(block) || typeof block.type !== 'string') {
    return false;
  }
  const type = block.type.toLowerCase();
  return type === 'barcode' || type === 'qrcode' || type === 'image';
}

/**
 * Client pre-flight. Returns field-keyed Chinese messages so the modal can
 * point at the offending input instead of only showing a banner.
 */
export function validateLayer(
  layer: PrintLayer,
  bounds: PageBoundsMm = pageBoundsMm(null),
): LayerValidation {
  const errors: Record<string, string> = {};

  if (!LAYER_TYPES.has(layer.type)) {
    errors.type = '请选择图层类型';
  }
  if (!LAYER_PAGES.has(layer.page)) {
    errors.page = '请选择页面';
  }

  if (!Number.isFinite(layer.x) || layer.x < 0) {
    errors.x = 'X 坐标必须为不小于 0 的数字（mm）';
  } else if (layer.x > bounds.width) {
    errors.x = `X 坐标不能超出页面宽度（${bounds.width} mm）`;
  }
  if (!Number.isFinite(layer.y) || layer.y < 0) {
    errors.y = 'Y 坐标必须为不小于 0 的数字（mm）';
  } else if (layer.y > bounds.height) {
    errors.y = `Y 坐标不能超出页面高度（${bounds.height} mm）`;
  }

  if (!Number.isFinite(layer.opacity) || layer.opacity < 0.1 || layer.opacity > 1) {
    errors.opacity = '不透明度必须在 0.1 到 1 之间';
  }

  if (!Number.isFinite(layer.rotation) || layer.rotation < -180 || layer.rotation > 180) {
    errors.rotation = '旋转角度必须在 -180 到 180 度之间';
  }

  if (!Number.isFinite(layer.width) || layer.width < 0) {
    errors.width = '宽度必须为不小于 0 的数字（mm）';
  }
  if (!Number.isFinite(layer.height) || layer.height < 0) {
    errors.height = '高度必须为不小于 0 的数字（mm）';
  }

  if (layer.type === 'barcode' || layer.type === 'qrcode') {
    if (!(layer.width >= MIN_LAYER_SIZE_MM && layer.width <= MAX_LAYER_SIZE_MM)) {
      delete errors.width;
      errors.width = `宽度必须在 ${MIN_LAYER_SIZE_MM}–${MAX_LAYER_SIZE_MM} mm 之间`;
    }
    if (!(layer.height >= MIN_LAYER_SIZE_MM && layer.height <= MAX_LAYER_SIZE_MM)) {
      delete errors.height;
      errors.height = `高度必须在 ${MIN_LAYER_SIZE_MM}–${MAX_LAYER_SIZE_MM} mm 之间`;
    }
    const content = layer.content?.trim() ?? '';
    if (!content) {
      errors.content =
        layer.type === 'barcode' ? '请填写条形码内容（支持模板变量）' : '请填写二维码内容';
    }
    if (layer.type === 'barcode' && !BARCODE_TYPES.has(layer.barcode_type ?? 'CODE128')) {
      errors.barcode_type = '条形码类型无效';
    }
  } else {
    // Image and seal may leave size blank (0) to preserve the natural size.
    if (layer.width > 0 && layer.width < MIN_LAYER_SIZE_MM) {
      errors.width = `宽度不能小于 ${MIN_LAYER_SIZE_MM} mm（或填 0 按原比例）`;
    } else if (layer.width > MAX_LAYER_SIZE_MM) {
      errors.width = `宽度不能超过 ${MAX_LAYER_SIZE_MM} mm`;
    }
    if (layer.height > 0 && layer.height < MIN_LAYER_SIZE_MM) {
      errors.height = `高度不能小于 ${MIN_LAYER_SIZE_MM} mm（或填 0 按原比例）`;
    } else if (layer.height > MAX_LAYER_SIZE_MM) {
      errors.height = `高度不能超过 ${MAX_LAYER_SIZE_MM} mm`;
    }
    if (layer.type === 'image') {
      const source = layer.source?.trim() ?? '';
      if (!source) {
        errors.source = '请选择公司打印图片';
      } else if (!isKnownImageSource(source)) {
        errors.source = '图片必须引用公司打印图片或已注册的图片变量';
      }
    }
  }

  if (!errors.width && layer.width > 0 && layer.x + layer.width > bounds.width) {
    errors.width = `图层右边界超出页面宽度（最大 ${bounds.width} mm）`;
  }
  if (!errors.height && layer.height > 0 && layer.y + layer.height > bounds.height) {
    errors.height = `图层下边界超出页面高度（最大 ${bounds.height} mm）`;
  }

  return { ok: Object.keys(errors).length === 0, errors };
}

/**
 * Validates every layer; returns the first human-readable failure. Pass
 * `model.page` to bound positions/sizes to the actual paper dimensions.
 */
export function validateLayers(
  layers: readonly PrintLayer[],
  page?: unknown,
): string | null {
  const bounds = pageBoundsMm(page);
  for (let index = 0; index < layers.length; index += 1) {
    const result = validateLayer(layers[index], bounds);
    const first = Object.values(result.errors)[0];
    if (first) {
      return `图层 ${index + 1}：${first}`;
    }
  }
  return null;
}

/** 96 CSS-DPI pixels to millimetres, rounded to 0.1 mm. */
export function pxToMm(px: number): number {
  if (!Number.isFinite(px) || px <= 0) {
    return 0;
  }
  return Math.round(((px * 25.4) / 96) * 10) / 10;
}

/** Millimetres to 96 CSS-DPI pixels, rounded to 0.01 px. Inverse of pxToMm. */
export function mmToPx(mm: number): number {
  if (!Number.isFinite(mm) || mm <= 0) {
    return 0;
  }
  return Math.round(((mm * 96) / 25.4) * 100) / 100;
}

/** Axis-aligned rectangle in millimetres from the page top-left. */
export interface LayerRectMm {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** Clamps a layer to the page and per-type size limits (image/seal keep 0 = natural). */
export function clampLayerRect(
  rect: LayerRectMm,
  bounds: PageBoundsMm,
  type: PrintLayerType,
): LayerRectMm {
  const maxWidth = Math.max(0, Math.min(MAX_LAYER_SIZE_MM, bounds.width));
  const maxHeight = Math.max(0, Math.min(MAX_LAYER_SIZE_MM, bounds.height));
  const width = clampLayerSize(rect.width, maxWidth, type);
  const height = clampLayerSize(rect.height, maxHeight, type);
  return {
    x: clampAxis(rect.x, bounds.width, width),
    y: clampAxis(rect.y, bounds.height, height),
    width,
    height,
  };
}

function clampLayerSize(value: number, max: number, type: PrintLayerType): number {
  const allowsNatural = type === 'image' || type === 'seal';
  if (!Number.isFinite(value)) {
    return allowsNatural ? 0 : MIN_LAYER_SIZE_MM;
  }
  if (allowsNatural && value <= 0) {
    return 0;
  }
  return Math.min(max, Math.max(MIN_LAYER_SIZE_MM, value));
}

function clampAxis(value: number, limit: number, size: number): number {
  const max = size > 0 ? Math.max(0, limit - size) : limit;
  const parsed = Number.isFinite(value) ? value : 0;
  return Math.min(max, Math.max(0, parsed));
}

export interface LayerBoxMm {
  width: number;
  height: number;
}

/**
 * Resolves the box actually drawn/stamped for a layer in millimetres.
 *
 * Barcode/QR use their stored size or the server defaults; image/seal use a
 * stored size, otherwise `naturalMm` (intrinsic image size) while preserving
 * the aspect ratio.
 */
export function effectiveLayerBoxMm(
  layer: PrintLayer,
  naturalMm?: LayerBoxMm,
): LayerBoxMm {
  const natural =
    naturalMm && Number.isFinite(naturalMm.width) && naturalMm.width > 0
      ? naturalMm
      : undefined;

  switch (layer.type) {
    case 'barcode':
      return {
        width: positiveOr(layer.width, 50),
        height: positiveOr(layer.height, 15),
      };
    case 'qrcode': {
      const width = positiveOr(layer.width, 25);
      return { width, height: positiveOr(layer.height, width) };
    }
    case 'seal': {
      const width = positiveOr(layer.width, 42);
      if (layer.height > 0) {
        return { width, height: layer.height };
      }
      return {
        width,
        height: natural ? roundMmPrecise((width * natural.height) / natural.width) : width,
      };
    }
    case 'image':
    default: {
      const width = layer.width > 0 ? layer.width : (natural?.width ?? 0);
      if (layer.height > 0) {
        return { width, height: layer.height };
      }
      if (natural && natural.width > 0) {
        return {
          width,
          height: roundMmPrecise((width * natural.height) / natural.width),
        };
      }
      return { width, height: 0 };
    }
  }
}

function roundMmPrecise(value: number): number {
  return Number.isFinite(value) ? Math.round(value * 100) / 100 : 0;
}

function parseLayer(raw: unknown, used: Set<string>): PrintLayer | null {
  if (!isRecord(raw)) {
    return null;
  }
  const type = typeof raw.type === 'string' ? raw.type.toLowerCase() : '';
  if (!LAYER_TYPES.has(type as PrintLayerType)) {
    return null;
  }
  const layerType = type as PrintLayerType;
  let id = typeof raw.id === 'string' && raw.id.trim() ? raw.id.trim() : '';
  if (!id || used.has(id)) {
    id = nextLayerId([...used].map((value) => ({ id: value })));
  }

  const width = numberOr(raw.width, 0);
  const layer: PrintLayer = {
    id,
    type: layerType,
    page: normalizePage(raw.page, 'LAST'),
    x: numberOr(raw.x, 0),
    y: numberOr(raw.y, 0),
    width,
    height: numberOr(raw.height, 0),
    opacity: clampOpacity(numberOr(raw.opacity, 1)),
    rotation: numberOr(raw.rotation, 0),
  };

  if (layerType === 'barcode') {
    layer.content = stringOr(raw.content);
    layer.barcode_type = normalizeBarcodeType(raw.barcode_type);
    layer.show_text = raw.show_text !== false;
  } else if (layerType === 'qrcode') {
    layer.content = stringOr(raw.content);
  } else if (layerType === 'image') {
    layer.source = stringOr(raw.source);
  }
  return layer;
}

function normalizePage(raw: unknown, fallback: PrintLayerPage): PrintLayerPage {
  const value = typeof raw === 'string' ? raw.toUpperCase() : '';
  return LAYER_PAGES.has(value as PrintLayerPage) ? (value as PrintLayerPage) : fallback;
}

function normalizeBarcodeType(raw: unknown): PrintBarcodeType {
  const value = typeof raw === 'string' ? raw.toUpperCase() : '';
  return BARCODE_TYPES.has(value as PrintBarcodeType)
    ? (value as PrintBarcodeType)
    : 'CODE128';
}

function stringOr(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function numberOr(value: unknown, fallback: number): number {
  const parsed =
    typeof value === 'number'
      ? value
      : typeof value === 'string' && value.trim()
        ? Number(value)
        : Number.NaN;
  return Number.isFinite(parsed) ? parsed : fallback;
}

function positiveOr(value: number, fallback: number): number {
  return value > 0 ? value : fallback;
}

function clampOpacity(value: number): number {
  if (!Number.isFinite(value)) {
    return 1;
  }
  return Math.min(1, Math.max(0.1, value));
}

function roundMm(value: number): number {
  return Number.isFinite(value) ? Math.round(value * 100) / 100 : 0;
}

/** Rotation is stored with two decimals; the server applies it verbatim. */
function roundDegrees(value: number): number {
  return Number.isFinite(value) ? Math.round(value * 100) / 100 : 0;
}

function formatRotation(value: number): number {
  const rounded = Number.isFinite(value) ? Math.round(value * 100) / 100 : 0;
  return Object.is(rounded, -0) ? 0 : rounded;
}

function formatMm(value: number): string {
  const rounded = Math.round(value * 10) / 10;
  return `${rounded} mm`;
}

/** Mirrors the server: company assets, registered dotted variables and data URIs. */
function isKnownImageSource(source: string): boolean {
  if (source.startsWith('data:image/')) {
    return true;
  }
  if (source === COMPANY_LOGO_SOURCE) {
    return true;
  }
  if (/^company\.asset\.[a-z0-9_]{1,32}$/.test(source)) {
    return true;
  }
  return /^[a-z_]+(\.[a-z_]+)*$/.test(source);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
