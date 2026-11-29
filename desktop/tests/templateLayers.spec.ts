import { describe, expect, it } from 'vitest';
import {
  applyLayersToModel,
  createDefaultLayer,
  extractTemplateLayers,
  isMigratableLegacyBlock,
  layerContentLabel,
  layerSizeLabel,
  nextLayerId,
  pageBoundsMm,
  pxToMm,
  readLayers,
  serializeLayer,
  validateLayer,
  validateLayers,
  type PrintLayer,
} from '@/features/printing/templateLayers';

function model(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    schema_version: 1,
    page: { size: 'A4' },
    theme: {},
    blocks: [{ type: 'text', content: '{{company.name}}' }],
    ...overrides,
  };
}

function barcodeLayer(overrides: Partial<PrintLayer> = {}): PrintLayer {
  return {
    ...createDefaultLayer('barcode'),
    ...overrides,
  };
}

describe('layer ids and defaults', () => {
  it('picks the next free numeric id', () => {
    expect(nextLayerId([])).toBe('l1');
    expect(nextLayerId([{ id: 'l1' }, { id: 'l3' }])).toBe('l2');
  });

  it('builds documented defaults for each type', () => {
    expect(createDefaultLayer('barcode')).toMatchObject({
      type: 'barcode',
      page: 'FIRST',
      x: 15,
      y: 10,
      width: 50,
      height: 15,
      barcode_type: 'CODE128',
      show_text: true,
    });
    expect(createDefaultLayer('qrcode')).toMatchObject({ width: 25, height: 25 });
    expect(createDefaultLayer('image')).toMatchObject({
      source: '',
      height: 0,
    });
    expect(createDefaultLayer('seal')).toMatchObject({
      page: 'LAST',
      x: 145,
      y: 228,
      width: 42,
      height: 0,
      opacity: 0.9,
    });
  });
});

describe('legacy migration', () => {
  it('migrates model.seal into a seal layer', () => {
    const layers = extractTemplateLayers(
      model({ seal: { enabled: true, page: 'LAST', x: 140, y: 220, width: 45, opacity: 0.8 } }),
    );
    expect(layers).toHaveLength(1);
    expect(layers[0]).toMatchObject({
      type: 'seal',
      page: 'LAST',
      x: 140,
      y: 220,
      width: 45,
      opacity: 0.8,
      height: 0,
    });
  });

  it('ignores a disabled seal', () => {
    expect(extractTemplateLayers(model({ seal: { enabled: false, x: 1, y: 1 } }))).toHaveLength(0);
  });

  it('migrates only top-level barcode/qrcode/image blocks', () => {
    const layers = extractTemplateLayers(
      model({
        blocks: [
          { type: 'text', content: 'hello' },
          { type: 'barcode', content: '{{document.no}}', width: 40, height: 12 },
          { type: 'qrcode', content: '{{document.no}}', width: 30 },
          { type: 'image', source: 'company.asset.logo', width: 96 },
          {
            type: 'body',
            blocks: [
              { type: 'barcode', content: 'nested' },
              { type: 'image', source: 'company.asset.nested_logo', width: 50 },
            ],
          },
        ],
      }),
    );
    expect(layers.map((layer) => layer.type)).toEqual(['barcode', 'qrcode', 'image']);
    expect(layers[0]).toMatchObject({ page: 'FIRST', x: 15, y: 10, width: 40, height: 12 });
    expect(layers[1]).toMatchObject({ page: 'FIRST', x: 15, y: 10, width: 30, height: 30 });
    expect(layers[2]).toMatchObject({
      page: 'FIRST',
      x: 15,
      y: 10,
      width: pxToMm(96),
      height: 0,
      source: 'company.asset.logo',
    });
  });

  it('keeps explicit layers and appends migrated legacy layers', () => {
    const layers = extractTemplateLayers(
      model({
        layers: [
          { id: 'l1', type: 'qrcode', page: 'LAST', x: 1, y: 2, width: 25, height: 25, content: 'x' },
        ],
        seal: { enabled: true, page: 'LAST', x: 10, y: 20 },
      }),
    );
    expect(layers.map((layer) => layer.id)).toEqual(['l1', 'l2']);
    expect(layers[1].type).toBe('seal');
  });

  it('reads unknown/invalid entries defensively', () => {
    const layers = readLayers([
      null,
      'x',
      { type: 'video' },
      { id: 'l1', type: 'barcode', content: 'A', width: 20, height: 10 },
      { id: 'l1', type: 'qrcode', content: 'B', width: 20, height: 20 },
    ]);
    expect(layers).toHaveLength(2);
    expect(layers[0].id).toBe('l1');
    expect(layers[1].id).toBe('l2');
  });
});

describe('serialization and save model', () => {
  it('serializes only the fields relevant to the type', () => {
    expect(serializeLayer(barcodeLayer())).toEqual({
      id: 'l1',
      type: 'barcode',
      page: 'FIRST',
      x: 15,
      y: 10,
      width: 50,
      height: 15,
      rotation: 0,
      content: '{{document.no}}',
      barcode_type: 'CODE128',
      show_text: true,
      opacity: 1,
    });
    const image = serializeLayer(createDefaultLayer('image'));
    expect(image).not.toHaveProperty('content');
    expect(image.source).toBe('');
  });

  it('sets layers, removes legacy seal and migrated top-level blocks', () => {
    const source = model({
      seal: { enabled: true, x: 1, y: 1 },
      blocks: [
        { type: 'text', content: 'keep' },
        { type: 'barcode', content: 'drop' },
        { type: 'body', blocks: [{ type: 'qrcode', content: 'nested-keep' }] },
        { type: 'image', source: 'company.asset.logo' },
      ],
    });
    const layer = barcodeLayer();
    const saved = applyLayersToModel(source, [layer]);
    expect(saved).not.toHaveProperty('seal');
    expect(saved.blocks).toEqual([
      { type: 'text', content: 'keep' },
      { type: 'body', blocks: [{ type: 'qrcode', content: 'nested-keep' }] },
    ]);
    expect(saved.layers).toEqual([serializeLayer(layer)]);
    // The source model is not mutated.
    expect(source.seal).toBeDefined();
  });

  it('deletes layers when the list is empty', () => {
    const saved = applyLayersToModel(model({ layers: [] }), []);
    expect(saved).not.toHaveProperty('layers');
  });

  it('recognizes only top-level-safe legacy types', () => {
    expect(isMigratableLegacyBlock({ type: 'barcode' })).toBe(true);
    expect(isMigratableLegacyBlock({ type: 'image' })).toBe(true);
    expect(isMigratableLegacyBlock({ type: 'text' })).toBe(false);
    expect(isMigratableLegacyBlock(null)).toBe(false);
  });
});

describe('validation', () => {
  it('accepts the defaults for every type', () => {
    for (const type of ['barcode', 'qrcode', 'image', 'seal'] as const) {
      const layer =
        type === 'image'
          ? { ...createDefaultLayer(type), source: 'company.asset.logo' }
          : createDefaultLayer(type);
      expect(validateLayer(layer).ok).toBe(true);
    }
  });

  it('rejects negative positions, bad opacity and out-of-range sizes', () => {
    const result = validateLayer(
      barcodeLayer({ x: -1, y: 2000, width: 2, height: 250, opacity: 0 }),
    );
    expect(result.ok).toBe(false);
    expect(result.errors.x).toContain('X 坐标');
    expect(result.errors.y).toContain('Y 坐标');
    expect(result.errors.width).toContain('5');
    expect(result.errors.height).toContain('5');
    expect(result.errors.opacity).toContain('不透明度');
  });

  it('requires barcode/qrcode content and valid image sources', () => {
    expect(validateLayer(barcodeLayer({ content: ' ' })).errors.content).toContain('条形码');
    expect(validateLayer({ ...createDefaultLayer('qrcode'), content: '' }).errors.content).toContain(
      '二维码',
    );
    expect(validateLayer(createDefaultLayer('image')).errors.source).toContain('请选择');
    expect(
      validateLayer({ ...createDefaultLayer('image'), source: 'https://example.com/a.png' }).errors
        .source,
    ).toContain('图片');
    expect(
      validateLayer({ ...createDefaultLayer('image'), source: 'company.logo' }).ok,
    ).toBe(true);
    expect(
      validateLayer({ ...createDefaultLayer('image'), source: 'company.asset.wechat' }).ok,
    ).toBe(true);
  });

  it('serializes rotation to two decimals and bounds it to ±180°', () => {
    expect(serializeLayer(barcodeLayer({ rotation: 12.345 })).rotation).toBe(12.35);
    expect(validateLayer(barcodeLayer({ rotation: 0 })).ok).toBe(true);
    expect(validateLayer(barcodeLayer({ rotation: 180 })).ok).toBe(true);
    expect(validateLayer(barcodeLayer({ rotation: -180 })).ok).toBe(true);
    expect(validateLayer(barcodeLayer({ rotation: 180.1 })).errors.rotation).toContain(
      '旋转角度',
    );
    expect(validateLayer(barcodeLayer({ rotation: Number.NaN })).errors.rotation).toContain(
      '旋转角度',
    );
    expect(readLayers([{ type: 'barcode', content: 'x', width: 20, height: 10 }])[0].rotation).toBe(
      0,
    );
  });

  it('allows natural size (0) for image and seal', () => {
    expect(validateLayer({ ...createDefaultLayer('image'), source: 'company.asset.logo', width: 0 }).ok).toBe(true);
    expect(validateLayer({ ...createDefaultLayer('seal'), width: 0, height: 0 }).ok).toBe(true);
  });

  it('returns the first failure with a layer index', () => {
    expect(validateLayers([barcodeLayer()])).toBeNull();
    expect(validateLayers([barcodeLayer(), barcodeLayer({ id: 'l2', content: '' })])).toContain(
      '图层 2',
    );
  });

  it('bounds positions and layer edges to the paper size', () => {
    expect(pageBoundsMm({ size: 'A4', orientation: 'PORTRAIT' })).toEqual({
      width: 210,
      height: 297,
    });
    expect(pageBoundsMm({ size: 'a4', orientation: 'landscape' })).toEqual({
      width: 297,
      height: 210,
    });
    expect(pageBoundsMm({ size: '58MM' })).toEqual({ width: 58, height: 300 });

    const outside = validateLayer(barcodeLayer({ x: 200, y: 10, width: 50 }), {
      width: 210,
      height: 297,
    });
    expect(outside.errors.width).toContain('右边界');
    expect(
      validateLayers([barcodeLayer({ x: 220 })], { size: 'A4', orientation: 'PORTRAIT' }),
    ).toContain('页面宽度');
  });
});

describe('labels', () => {
  it('describes content and sizes', () => {
    expect(layerContentLabel(barcodeLayer())).toBe('{{document.no}}');
    expect(layerContentLabel(createDefaultLayer('seal'))).toBe('公司电子签章');
    expect(layerSizeLabel(barcodeLayer())).toBe('50 mm × 15 mm');
    expect(layerSizeLabel(createDefaultLayer('image'))).toBe('30 mm × 按比例');
  });

  it('converts pixels to millimetres', () => {
    expect(pxToMm(96)).toBe(25.4);
    expect(pxToMm(0)).toBe(0);
    expect(pxToMm(Number.NaN)).toBe(0);
  });
});
