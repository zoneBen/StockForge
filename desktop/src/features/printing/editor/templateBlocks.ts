/**
 * Pure, path-addressed helpers for the visual print-template editor.
 *
 * The server owns the canonical model (`TemplateModel`, schema_version 1).
 * These helpers only read and immutably rewrite plain `Record<string, unknown>`
 * JSON so the canvas, block palette and inspector can share one addressing
 * scheme. Nothing here mutates its inputs.
 *
 * Addressing: a `BlockListPath` is the sequence of steps from the root
 * `model.blocks` list down to a nested list. Each step selects a block in the
 * current list and then descends either into that block's `blocks` array or
 * into one of its `columns[i].blocks` arrays. `[]` therefore addresses
 * `model.blocks`.
 */

export type BlockRecord = Record<string, unknown>;

/** Every block type accepted by `printing.TemplateModel.Validate`. */
export type BlockType =
  | 'header'
  | 'body'
  | 'footer'
  | 'text'
  | 'image'
  | 'row'
  | 'column'
  | 'spacer'
  | 'divider'
  | 'table'
  | 'signature'
  | 'page_number'
  | 'watermark'
  | 'page_break'
  | 'barcode'
  | 'qrcode';

export const BLOCK_TYPES: readonly BlockType[] = [
  'header',
  'body',
  'footer',
  'text',
  'image',
  'row',
  'column',
  'spacer',
  'divider',
  'table',
  'signature',
  'page_number',
  'watermark',
  'page_break',
  'barcode',
  'qrcode',
];

/** Mirrors server `maxBlockDepth`. */
export const MAX_BLOCK_DEPTH = 20;
/** Mirrors server `maxBlocks`. */
export const MAX_BLOCKS = 2000;

const CONTAINER_TYPES = new Set<BlockType>(['header', 'body', 'footer', 'row', 'column']);
const ROOT_BLOCK_TYPES = new Set<BlockType>(['header', 'body', 'footer']);

/** One descent step inside a `BlockListPath`. */
export interface ListStep {
  /** Index of the block in the current list. */
  blockIndex: number;
  /** Which child list of that block to descend into. */
  via: 'blocks' | 'column';
  /** Required when `via === 'column'`: index of `block.columns`. */
  columnIndex?: number;
}

/** `[]` addresses the root `model.blocks` list. */
export type BlockListPath = readonly ListStep[];

/** A concrete block: a list path plus its index within that list. */
export interface BlockLocation {
  path: BlockListPath;
  index: number;
}

export const BLOCK_TYPE_LABELS: Readonly<Record<BlockType, string>> = {
  header: '页眉',
  body: '正文',
  footer: '页脚',
  text: '文本',
  image: '图片',
  row: '分栏行',
  column: '分栏',
  spacer: '间距',
  divider: '分隔线',
  table: '明细表',
  signature: '签章',
  page_number: '页码',
  watermark: '水印',
  page_break: '分页符',
  barcode: '条形码',
  qrcode: '二维码',
};

export function blockTypeLabel(type: string | null | undefined): string {
  if (!type) {
    return '未知区块';
  }
  return BLOCK_TYPE_LABELS[type as BlockType] ?? type;
}

/* ------------------------------------------------------------------ */
/* Reading                                                            */
/* ------------------------------------------------------------------ */

export function getBlockList(
  model: Record<string, unknown>,
  path: BlockListPath,
): BlockRecord[] {
  let list = asBlocks(model.blocks);
  for (const step of path) {
    const block = list[step.blockIndex];
    if (!block) {
      return [];
    }
    list = childListForStep(block, step);
  }
  return list;
}

export function getBlockAt(
  model: Record<string, unknown>,
  location: BlockLocation,
): BlockRecord | undefined {
  return getBlockList(model, location.path)[location.index];
}

/** Counts every block in the model, including nested row/column/container blocks. */
export function countBlocks(model: Record<string, unknown>): number {
  return countList(asBlocks(model.blocks));
}

function countList(list: readonly BlockRecord[]): number {
  let total = 0;
  for (const block of list) {
    total += 1;
    total += countList(asBlocks(block.blocks));
    for (const column of asRecords(block.columns)) {
      total += countList(asBlocks(column.blocks));
    }
  }
  return total;
}

/* ------------------------------------------------------------------ */
/* Immutable updates                                                  */
/* ------------------------------------------------------------------ */

export type BlockPatch = BlockRecord | ((block: BlockRecord) => BlockRecord);

export function updateBlockAt(
  model: Record<string, unknown>,
  location: BlockLocation,
  patch: BlockPatch,
): Record<string, unknown> {
  return updateListAt(model, location.path, (list) =>
    list.map((block, index) => {
      if (index !== location.index) {
        return block;
      }
      return typeof patch === 'function' ? patch(block) : { ...block, ...patch };
    }),
  );
}

export function insertBlockAt(
  model: Record<string, unknown>,
  location: BlockLocation,
  block: BlockRecord,
): Record<string, unknown> {
  return updateListAt(model, location.path, (list) => {
    const at = Math.max(0, Math.min(location.index, list.length));
    const next = [...list];
    next.splice(at, 0, block);
    return next;
  });
}

export function removeBlockAt(
  model: Record<string, unknown>,
  location: BlockLocation,
): Record<string, unknown> {
  return updateListAt(model, location.path, (list) =>
    list.filter((_block, index) => index !== location.index),
  );
}

/**
 * Moves a block between (or within) lists. Same-list moves adjust the target
 * index for the removed source; cross-list moves adjust the target path when
 * the target list is reached through an ancestor list whose indices shifted.
 * Moving a block into its own subtree is a no-op.
 */
export function moveBlockTo(
  model: Record<string, unknown>,
  from: BlockLocation,
  to: BlockLocation,
): Record<string, unknown> {
  if (locationsEqual(from, to) || targetInsideSource(from, to)) {
    return model;
  }
  const block = getBlockAt(model, from);
  if (!block) {
    return model;
  }
  const adjustedTo = adjustLocationForRemove(to, from);
  if (!adjustedTo) {
    return model;
  }
  const without = removeBlockAt(model, from);
  return insertBlockAt(without, adjustedTo, block);
}

/* ------------------------------------------------------------------ */
/* Containment rules                                                  */
/* ------------------------------------------------------------------ */

/**
 * Whether `parentType` may contain `childType`.
 *
 * - `null` (root model.blocks) accepts every block, including the page
 *   header/body/footer sections.
 * - Container child lists (header/body/footer) and column lists (row/column)
 *   accept every block except another header/body/footer section.
 * - Leaf blocks cannot contain children.
 *
 * `depth` is the depth the child would occupy (root children are depth 1);
 * nesting deeper than `MAX_BLOCK_DEPTH` is rejected.
 */
export function canContain(
  parentType: BlockType | null,
  childType: BlockType,
  depth = 1,
): boolean {
  if (!Number.isFinite(depth) || depth < 1 || depth > MAX_BLOCK_DEPTH) {
    return false;
  }
  if (parentType === null) {
    return true;
  }
  if (!CONTAINER_TYPES.has(parentType)) {
    return false;
  }
  if (ROOT_BLOCK_TYPES.has(childType)) {
    return false;
  }
  return true;
}

/* ------------------------------------------------------------------ */
/* Selection helpers                                                  */
/* ------------------------------------------------------------------ */

export function pathsEqual(a: BlockListPath, b: BlockListPath): boolean {
  if (a.length !== b.length) {
    return false;
  }
  for (let index = 0; index < a.length; index += 1) {
    if (!stepsEqual(a[index], b[index])) {
      return false;
    }
  }
  return true;
}

export function locationsEqual(a: BlockLocation, b: BlockLocation): boolean {
  return a.index === b.index && pathsEqual(a.path, b.path);
}

/**
 * Adjusts a selection after inserting a block at `inserted`. Locations in the
 * same list at/after the insertion point shift down by one; a location whose
 * path descends through a shifted block gets its step index corrected.
 */
export function adjustLocationForInsert(
  location: BlockLocation,
  inserted: BlockLocation,
): BlockLocation {
  if (pathsEqual(location.path, inserted.path)) {
    if (location.index >= inserted.index) {
      return { path: location.path, index: location.index + 1 };
    }
    return location;
  }
  const adjustedPath = adjustPathForInsert(location.path, inserted);
  return adjustedPath ? { path: adjustedPath, index: location.index } : location;
}

/**
 * Adjusts a selection after removing the block at `removed`. Returns `null`
 * when the selection *is* the removed block or lives inside its subtree.
 */
export function adjustLocationForRemove(
  location: BlockLocation,
  removed: BlockLocation,
): BlockLocation | null {
  if (targetInsideSource(removed, location)) {
    return null;
  }
  if (pathsEqual(location.path, removed.path)) {
    if (location.index === removed.index) {
      return null;
    }
    if (location.index > removed.index) {
      return { path: location.path, index: location.index - 1 };
    }
    return location;
  }
  const adjustedPath = adjustPathForRemove(location.path, removed);
  return adjustedPath ? { path: adjustedPath, index: location.index } : location;
}

/* ------------------------------------------------------------------ */
/* Drag-and-drop guards                                               */
/* ------------------------------------------------------------------ */

/** True when `target` is the `source` block itself or one of its descendants. */
export function targetInsideSource(
  source: BlockLocation,
  target: BlockLocation,
): boolean {
  const depth = source.path.length;
  if (target.path.length <= depth) {
    return false;
  }
  if (!prefixPathsEqual(target.path, source.path, depth)) {
    return false;
  }
  return target.path[depth].blockIndex === source.index;
}

/* ------------------------------------------------------------------ */
/* Block factories                                                    */
/* ------------------------------------------------------------------ */

const DEFAULT_TABLE_COLUMNS: readonly BlockRecord[] = [
  { field: 'line_no', title: '序号', width: '10%', align: 'center' },
  { field: 'product_name', title: '商品名称', width: '36%' },
  { field: 'quantity', title: '数量', width: '16%', align: 'right' },
  { field: 'unit_name', title: '单位', width: '12%', align: 'center' },
  { field: 'amount', title: '金额', width: '26%', align: 'right' },
];

function textBlock(content = '{{company.name}}'): BlockRecord {
  return { type: 'text', content };
}

/**
 * Builds a server-valid default block for the given type. Defaults match the
 * documented template examples and satisfy `TemplateModel.Validate`.
 */
export function createBlock(type: BlockType): BlockRecord {
  switch (type) {
    case 'header':
    case 'body':
    case 'footer':
      return { type, blocks: [textBlock()] };
    case 'text':
      return textBlock();
    case 'image':
      return { type: 'image', source: 'company.logo' };
    case 'row':
      return {
        type: 'row',
        gap: 4,
        columns: [
          { width: '50%', blocks: [textBlock()] },
          { width: '50%', blocks: [textBlock()] },
        ],
      };
    case 'column':
      return { type: 'column', width: '100%', blocks: [textBlock()] };
    case 'spacer':
      return { type: 'spacer', height: 6 };
    case 'divider':
      return { type: 'divider', color: '#d0d7de', thickness: 0.5 };
    case 'table':
      return {
        type: 'table',
        source: 'document.lines',
        header_repeat: true,
        columns: DEFAULT_TABLE_COLUMNS.map((column) => ({ ...column })),
      };
    case 'signature':
      return {
        type: 'signature',
        left: { label: '制单人' },
        right: { label: '审核人' },
      };
    case 'page_number':
      return { type: 'page_number', format: '第 {{page.current}} / {{page.total}} 页' };
    case 'watermark':
      return { type: 'watermark', text: '{{company.name}}', opacity: 0.1, angle: -30 };
    case 'page_break':
      return { type: 'page_break' };
    case 'barcode':
      return {
        type: 'barcode',
        content: '{{document.no}}',
        barcode_type: 'CODE128',
        show_text: true,
        width: 50,
        height: 15,
      };
    case 'qrcode':
      return {
        type: 'qrcode',
        content: '{{document.no}}',
        width: 25,
        height: 25,
      };
    default:
      return textBlock();
  }
}

/* ------------------------------------------------------------------ */
/* Labels                                                             */
/* ------------------------------------------------------------------ */

/**
 * Human-readable location such as `正文 1 › 文本 2` for menus and breadcrumbs.
 * The final segment is the selected block itself.
 */
export function describeLocation(
  model: Record<string, unknown>,
  location: BlockLocation,
): string {
  const parts: string[] = [];
  let list = asBlocks(model.blocks);
  for (const step of location.path) {
    const block = list[step.blockIndex];
    parts.push(`${blockTypeLabel(blockTypeOf(block))} ${step.blockIndex + 1}`);
    list = block ? childListForStep(block, step) : [];
  }
  const target = list[location.index];
  parts.push(`${blockTypeLabel(blockTypeOf(target))} ${location.index + 1}`);
  return parts.join(' › ');
}

/* ------------------------------------------------------------------ */
/* Internal helpers                                                   */
/* ------------------------------------------------------------------ */

function updateListAt(
  model: Record<string, unknown>,
  path: BlockListPath,
  updater: (list: BlockRecord[]) => BlockRecord[],
): Record<string, unknown> {
  return { ...model, blocks: updateListInList(asBlocks(model.blocks), path, updater) };
}

function updateListInList(
  list: BlockRecord[],
  path: BlockListPath,
  updater: (list: BlockRecord[]) => BlockRecord[],
): BlockRecord[] {
  if (path.length === 0) {
    return updater(list);
  }
  const step = path[0];
  const rest = path.slice(1);
  return list.map((block, index) => {
    if (index !== step.blockIndex) {
      return block;
    }
    const child = childListForStep(block, step);
    const nextChild = updateListInList(child, rest, updater);
    return withChildList(block, step, nextChild);
  });
}

function childListForStep(block: BlockRecord, step: ListStep): BlockRecord[] {
  if (step.via === 'column') {
    const columns = asRecords(block.columns);
    const column = columns[step.columnIndex ?? 0];
    return column ? asBlocks(column.blocks) : [];
  }
  return asBlocks(block.blocks);
}

function withChildList(
  block: BlockRecord,
  step: ListStep,
  child: BlockRecord[],
): BlockRecord {
  if (step.via === 'column') {
    const columnIndex = step.columnIndex ?? 0;
    const columns = asRecords(block.columns).map((column, index) =>
      index === columnIndex ? { ...column, blocks: child } : column,
    );
    return { ...block, columns };
  }
  return { ...block, blocks: child };
}

function adjustPathForInsert(
  path: BlockListPath,
  inserted: BlockLocation,
): BlockListPath | null {
  const depth = inserted.path.length;
  if (path.length <= depth || !prefixPathsEqual(path, inserted.path, depth)) {
    return null;
  }
  const step = path[depth];
  if (step.blockIndex < inserted.index) {
    return null;
  }
  return path.map((current, index) =>
    index === depth ? { ...current, blockIndex: current.blockIndex + 1 } : current,
  );
}

function adjustPathForRemove(
  path: BlockListPath,
  removed: BlockLocation,
): BlockListPath | null {
  const depth = removed.path.length;
  if (path.length <= depth || !prefixPathsEqual(path, removed.path, depth)) {
    return null;
  }
  const step = path[depth];
  if (step.blockIndex <= removed.index) {
    return null;
  }
  return path.map((current, index) =>
    index === depth ? { ...current, blockIndex: current.blockIndex - 1 } : current,
  );
}

function prefixPathsEqual(
  a: BlockListPath,
  b: BlockListPath,
  length: number,
): boolean {
  for (let index = 0; index < length; index += 1) {
    if (!a[index] || !b[index] || !stepsEqual(a[index], b[index])) {
      return false;
    }
  }
  return true;
}

function stepsEqual(a: ListStep, b: ListStep): boolean {
  return (
    a.blockIndex === b.blockIndex &&
    a.via === b.via &&
    (a.columnIndex ?? 0) === (b.columnIndex ?? 0)
  );
}

function blockTypeOf(block: BlockRecord | undefined): string | null {
  if (!block || typeof block.type !== 'string') {
    return null;
  }
  return block.type;
}

function asBlocks(value: unknown): BlockRecord[] {
  return asRecords(value);
}

function asRecords(value: unknown): BlockRecord[] {
  if (!Array.isArray(value)) {
    return [];
  }
  return value.filter(isRecord);
}

function isRecord(value: unknown): value is BlockRecord {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
