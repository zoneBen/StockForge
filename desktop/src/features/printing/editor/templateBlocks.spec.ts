import { describe, expect, it } from 'vitest';
import {
  BLOCK_TYPES,
  MAX_BLOCK_DEPTH,
  adjustLocationForInsert,
  adjustLocationForRemove,
  blockTypeLabel,
  canContain,
  countBlocks,
  createBlock,
  describeLocation,
  getBlockAt,
  getBlockList,
  insertBlockAt,
  locationsEqual,
  moveBlockTo,
  pathsEqual,
  removeBlockAt,
  targetInsideSource,
  updateBlockAt,
  type BlockListPath,
  type BlockLocation,
  type BlockRecord,
  type BlockType,
} from './templateBlocks';

function text(content = 'x'): BlockRecord {
  return { type: 'text', content };
}

function body(children: BlockRecord[] = [text('body-child')]): BlockRecord {
  return { type: 'body', blocks: children };
}

function row(children: BlockRecord[] = [text('cell')]): BlockRecord {
  return { type: 'row', columns: [{ width: '50%', blocks: children }] };
}

function model(blocks: BlockRecord[]): Record<string, unknown> {
  return {
    schema_version: 1,
    page: { size: 'A4' },
    theme: {},
    blocks,
  };
}

const root: BlockListPath = [];
const bodyPath: BlockListPath = [{ blockIndex: 1, via: 'blocks' }];
const rowColumnPath: BlockListPath = [
  { blockIndex: 1, via: 'blocks' },
  { blockIndex: 1, via: 'column', columnIndex: 0 },
];

function sampleModel(): Record<string, unknown> {
  return model([
    text('root-0'),
    body([text('body-0'), row([text('cell-0')])]),
    body([text('body-1')]),
  ]);
}

describe('path addressing', () => {
  it('reads the root list by default', () => {
    const source = sampleModel();
    expect(getBlockList(source, root)).toHaveLength(3);
    expect(getBlockAt(source, { path: root, index: 0 })).toMatchObject({ content: 'root-0' });
  });

  it('reads nested blocks and row column lists', () => {
    const source = sampleModel();
    expect(getBlockList(source, bodyPath)).toHaveLength(2);
    expect(getBlockAt(source, { path: bodyPath, index: 1 })).toMatchObject({ type: 'row' });
    expect(getBlockList(source, rowColumnPath)).toHaveLength(1);
    expect(getBlockAt(source, { path: rowColumnPath, index: 0 })).toMatchObject({
      content: 'cell-0',
    });
  });

  it('returns an empty list for invalid paths', () => {
    const source = sampleModel();
    expect(getBlockList(source, [{ blockIndex: 99, via: 'blocks' }])).toEqual([]);
    expect(getBlockAt(source, { path: root, index: 99 })).toBeUndefined();
  });

  it('updates immutably at every level', () => {
    const source = sampleModel();
    const updated = updateBlockAt(
      source,
      { path: rowColumnPath, index: 0 },
      { content: 'changed' },
    );
    expect(getBlockAt(updated, { path: rowColumnPath, index: 0 })).toMatchObject({
      content: 'changed',
    });
    expect(getBlockAt(source, { path: rowColumnPath, index: 0 })).toMatchObject({
      content: 'cell-0',
    });
  });

  it('supports an updater function', () => {
    const source = model([text('a')]);
    const updated = updateBlockAt(source, { path: root, index: 0 }, (block) => ({
      ...block,
      content: `${String(block.content)}!`,
    }));
    expect(getBlockAt(updated, { path: root, index: 0 })).toMatchObject({ content: 'a!' });
  });

  it('inserts and removes at nested paths', () => {
    const source = sampleModel();
    const inserted = insertBlockAt(source, { path: bodyPath, index: 1 }, text('new'));
    expect(getBlockList(inserted, bodyPath)).toHaveLength(3);
    expect(getBlockAt(inserted, { path: bodyPath, index: 1 })).toMatchObject({
      content: 'new',
    });

    const removed = removeBlockAt(inserted, { path: bodyPath, index: 0 });
    expect(getBlockAt(removed, { path: bodyPath, index: 0 })).toMatchObject({ content: 'new' });
  });
});

describe('moveBlockTo', () => {
  it('moves within one list and adjusts the target index', () => {
    const source = model([text('a'), text('b'), text('c')]);
    const moved = moveBlockTo(source, { path: root, index: 0 }, { path: root, index: 3 });
    expect(getBlockList(moved, root).map((block) => block.content)).toEqual(['b', 'c', 'a']);

    const back = moveBlockTo(moved, { path: root, index: 2 }, { path: root, index: 0 });
    expect(getBlockList(back, root).map((block) => block.content)).toEqual(['a', 'b', 'c']);
  });

  it('moves into a different list', () => {
    const source = model([body([text('b0')]), text('loose')]);
    const moved = moveBlockTo(
      source,
      { path: root, index: 1 },
      { path: [{ blockIndex: 0, via: 'blocks' }], index: 1 },
    );
    expect(getBlockList(moved, root)).toHaveLength(1);
    const bodyList = getBlockList(moved, [{ blockIndex: 0, via: 'blocks' }]);
    expect(bodyList.map((block) => block.content)).toEqual(['b0', 'loose']);
  });

  it('adjusts a target path whose ancestor index shifts after removal', () => {
    const source = model([body([text('a')]), text('loose'), body([text('b')])]);
    const moved = moveBlockTo(
      source,
      { path: root, index: 1 },
      { path: [{ blockIndex: 2, via: 'blocks' }], index: 0 },
    );
    const remaining = getBlockList(moved, root);
    expect(remaining).toHaveLength(2);
    // The loose text landed in the body that used to be at root index 2.
    expect(getBlockList(moved, [{ blockIndex: 1, via: 'blocks' }]).map((b) => b.content)).toEqual([
      'loose',
      'b',
    ]);
  });

  it('rejects moving a block into its own subtree', () => {
    const source = model([body([text('child')]), text('other')]);
    const unchanged = moveBlockTo(
      source,
      { path: root, index: 0 },
      { path: [{ blockIndex: 0, via: 'blocks' }], index: 0 },
    );
    expect(unchanged).toBe(source);
    expect(targetInsideSource(
      { path: root, index: 0 },
      { path: [{ blockIndex: 0, via: 'blocks' }], index: 0 },
    )).toBe(true);
  });

  it('is a no-op when the source does not exist', () => {
    const source = model([text('a')]);
    expect(moveBlockTo(source, { path: root, index: 9 }, { path: root, index: 0 })).toBe(
      source,
    );
  });
});

describe('canContain', () => {
  it('allows every block at the root', () => {
    for (const type of BLOCK_TYPES) {
      expect(canContain(null, type, 1)).toBe(true);
    }
  });

  it('rejects header/body/footer inside containers and columns', () => {
    for (const parent of ['header', 'body', 'footer', 'row', 'column'] as const) {
      expect(canContain(parent, 'text', 1)).toBe(true);
      expect(canContain(parent, 'header', 1)).toBe(false);
      expect(canContain(parent, 'body', 1)).toBe(false);
      expect(canContain(parent, 'footer', 1)).toBe(false);
    }
  });

  it('rejects children of leaf blocks', () => {
    expect(canContain('text', 'text', 1)).toBe(false);
    expect(canContain('image', 'text', 1)).toBe(false);
  });

  it('rejects nesting beyond the depth limit', () => {
    expect(canContain(null, 'text', MAX_BLOCK_DEPTH)).toBe(true);
    expect(canContain(null, 'text', MAX_BLOCK_DEPTH + 1)).toBe(false);
    expect(canContain(null, 'text', 0)).toBe(false);
  });
});

describe('countBlocks', () => {
  it('counts nested row and column children', () => {
    expect(countBlocks(sampleModel())).toBe(7);
  });
});

describe('selection helpers', () => {
  it('compares paths and locations', () => {
    const a: BlockLocation = { path: rowColumnPath, index: 1 };
    const b: BlockLocation = { path: rowColumnPath, index: 1 };
    expect(pathsEqual(rowColumnPath, [...rowColumnPath])).toBe(true);
    expect(pathsEqual(root, rowColumnPath)).toBe(false);
    expect(locationsEqual(a, b)).toBe(true);
    expect(locationsEqual(a, { path: root, index: 1 })).toBe(false);
  });

  it('adjusts a location after insert', () => {
    expect(
      adjustLocationForInsert({ path: root, index: 1 }, { path: root, index: 0 }),
    ).toEqual({ path: root, index: 2 });
    expect(
      adjustLocationForInsert({ path: root, index: 0 }, { path: root, index: 2 }),
    ).toEqual({ path: root, index: 0 });
  });

  it('adjusts a nested path after insert', () => {
    const location: BlockLocation = { path: [{ blockIndex: 0, via: 'blocks' }], index: 0 };
    const adjusted = adjustLocationForInsert(location, { path: root, index: 0 });
    expect(adjusted.path).toEqual([{ blockIndex: 1, via: 'blocks' }]);
  });

  it('adjusts or clears a location after remove', () => {
    expect(
      adjustLocationForRemove({ path: root, index: 2 }, { path: root, index: 0 }),
    ).toEqual({ path: root, index: 1 });
    expect(
      adjustLocationForRemove({ path: root, index: 0 }, { path: root, index: 0 }),
    ).toBeNull();
    expect(
      adjustLocationForRemove(
        { path: [{ blockIndex: 0, via: 'blocks' }], index: 0 },
        { path: root, index: 0 },
      ),
    ).toBeNull();
    expect(
      adjustLocationForRemove(
        { path: [{ blockIndex: 1, via: 'blocks' }], index: 0 },
        { path: root, index: 0 },
      )?.path,
    ).toEqual([{ blockIndex: 0, via: 'blocks' }]);
  });
});

describe('labels', () => {
  it('describes a location through its ancestors', () => {
    const source = sampleModel();
    expect(describeLocation(source, { path: root, index: 0 })).toBe('文本 1');
    expect(describeLocation(source, { path: bodyPath, index: 1 })).toBe('正文 2 › 分栏行 2');
    expect(blockTypeLabel('table')).toBe('明细表');
    expect(blockTypeLabel('mystery')).toBe('mystery');
  });
});

describe('createBlock factories', () => {
  it('creates a block for every known type', () => {
    for (const type of BLOCK_TYPES) {
      const block = createBlock(type);
      expect(block.type).toBe(type);
    }
  });

  it('uses server-valid text and image defaults', () => {
    expect(createBlock('text')).toEqual({ type: 'text', content: '{{company.name}}' });
    expect(createBlock('image')).toEqual({ type: 'image', source: 'company.logo' });
  });

  it('builds a row with two 50% columns each containing text', () => {
    const block = createBlock('row');
    const columns = block.columns as BlockRecord[];
    expect(columns).toHaveLength(2);
    for (const column of columns) {
      expect(column.width).toBe('50%');
      expect((column.blocks as BlockRecord[])[0]).toMatchObject({ type: 'text' });
    }
  });

  it('builds a full-width column', () => {
    expect(createBlock('column')).toMatchObject({ width: '100%' });
  });

  it('builds a document.lines table with default columns', () => {
    const block = createBlock('table');
    expect(block.source).toBe('document.lines');
    const fields = (block.columns as BlockRecord[]).map((column) => column.field);
    expect(fields).toEqual(['line_no', 'product_name', 'quantity', 'unit_name', 'amount']);
  });

  it('builds signature, page number, watermark and divider defaults', () => {
    expect(createBlock('signature')).toMatchObject({
      left: { label: '制单人' },
      right: { label: '审核人' },
    });
    expect(createBlock('page_number')).toMatchObject({
      format: '第 {{page.current}} / {{page.total}} 页',
    });
    expect(createBlock('watermark')).toMatchObject({ text: '{{company.name}}' });
    expect(createBlock('divider')).toMatchObject({ type: 'divider' });
    expect(createBlock('spacer')).toMatchObject({ height: 6 });
    expect(createBlock('page_break')).toEqual({ type: 'page_break' });
  });

  it('uses millimetre sizes for barcode and QR blocks', () => {
    expect(createBlock('barcode')).toMatchObject({
      barcode_type: 'CODE128',
      width: 50,
      height: 15,
    });
    expect(createBlock('qrcode')).toMatchObject({ width: 25, height: 25 });
  });

  it('builds containers with at least one child', () => {
    for (const type of ['header', 'body', 'footer'] as BlockType[]) {
      expect((createBlock(type).blocks as BlockRecord[]).length).toBeGreaterThan(0);
    }
  });
});
