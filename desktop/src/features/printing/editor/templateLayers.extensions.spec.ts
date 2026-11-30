import { describe, expect, it } from 'vitest';
import {
  applyLayersToModel,
  clampLayerRect,
  createDefaultLayer,
  effectiveLayerBoxMm,
  mmToPx,
  normalizeTemplateForVisualEditing,
  pxToMm,
  serializeLayer,
  type PrintLayer,
} from '../templateLayers';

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
  return { ...createDefaultLayer('barcode'), ...overrides };
}

describe('millimetre / pixel conversion', () => {
  it('round-trips 96 CSS-DPI pixels', () => {
    expect(mmToPx(pxToMm(96))).toBe(96);
    expect(pxToMm(mmToPx(25.4))).toBe(25.4);
    expect(mmToPx(0)).toBe(0);
    expect(mmToPx(Number.NaN)).toBe(0);
  });
});

describe('clampLayerRect', () => {
  const bounds = { width: 210, height: 297 };

  it('clamps barcode/QR to the page and the 5–200 mm size limits', () => {
    expect(
      clampLayerRect({ x: -5, y: -5, width: 2, height: 300 }, bounds, 'barcode'),
    ).toEqual({ x: 0, y: 0, width: 5, height: 200 });
    expect(
      clampLayerRect({ x: 200, y: 290, width: 50, height: 15 }, bounds, 'qrcode'),
    ).toEqual({ x: 160, y: 282, width: 50, height: 15 });
  });

  it('keeps 0 as natural size for image/seal', () => {
    expect(
      clampLayerRect({ x: 500, y: 500, width: 0, height: 0 }, bounds, 'image'),
    ).toEqual({ x: 210, y: 297, width: 0, height: 0 });
    expect(
      clampLayerRect({ x: 0, y: 0, width: 0, height: 0 }, bounds, 'seal'),
    ).toEqual({ x: 0, y: 0, width: 0, height: 0 });
  });

  it('raises a too-small positive image size to the minimum', () => {
    expect(
      clampLayerRect({ x: 0, y: 0, width: 2, height: 2 }, bounds, 'image'),
    ).toEqual({ x: 0, y: 0, width: 5, height: 5 });
  });

  it('falls back to safe values for non-finite input', () => {
    expect(
      clampLayerRect(
        { x: Number.NaN, y: Number.NaN, width: Number.NaN, height: Number.NaN },
        bounds,
        'barcode',
      ),
    ).toEqual({ x: 0, y: 0, width: 5, height: 5 });
  });
});

describe('effectiveLayerBoxMm', () => {
  it('uses server defaults for barcode and QR', () => {
    expect(
      effectiveLayerBoxMm({ ...createDefaultLayer('barcode'), width: 0, height: 0 }),
    ).toEqual({ width: 50, height: 15 });
    expect(
      effectiveLayerBoxMm({ ...createDefaultLayer('qrcode'), width: 0, height: 0 }),
    ).toEqual({ width: 25, height: 25 });
    expect(
      effectiveLayerBoxMm({ ...createDefaultLayer('qrcode'), width: 30, height: 0 }),
    ).toEqual({ width: 30, height: 30 });
  });

  it('derives image size from the natural size and aspect ratio', () => {
    const natural = { width: 30, height: 20 };
    expect(
      effectiveLayerBoxMm({ ...createDefaultLayer('image'), width: 0, height: 0 }, natural),
    ).toEqual({ width: 30, height: 20 });
    expect(
      effectiveLayerBoxMm({ ...createDefaultLayer('image'), width: 60, height: 0 }, natural),
    ).toEqual({ width: 60, height: 40 });
    expect(
      effectiveLayerBoxMm({ ...createDefaultLayer('image'), width: 0, height: 0 }),
    ).toEqual({ width: 0, height: 0 });
  });

  it('defaults the seal width and keeps its aspect when known', () => {
    expect(
      effectiveLayerBoxMm({ ...createDefaultLayer('seal'), width: 0, height: 0 }),
    ).toEqual({ width: 42, height: 42 });
    expect(
      effectiveLayerBoxMm(
        { ...createDefaultLayer('seal'), width: 0, height: 0 },
        { width: 100, height: 80 },
      ),
    ).toEqual({ width: 42, height: 33.6 });
  });
});

describe('normalizeTemplateForVisualEditing', () => {
  it('migrates legacy seal and blocks, removing them from the model', () => {
    const source = model({
      seal: { enabled: true, page: 'LAST', x: 140, y: 220, width: 45 },
      blocks: [
        { type: 'text', content: 'keep' },
        { type: 'barcode', content: '{{document.no}}', width: 40, height: 12 },
        { type: 'body', blocks: [{ type: 'qrcode', content: 'nested' }] },
      ],
    });
    const result = normalizeTemplateForVisualEditing(source);

    expect(result.layers.map((layer) => layer.type)).toEqual(['seal', 'barcode']);
    expect(result.model).not.toHaveProperty('seal');
    expect(result.model.blocks).toEqual([
      { type: 'text', content: 'keep' },
      { type: 'body', blocks: [{ type: 'qrcode', content: 'nested' }] },
    ]);
    expect(result.model.layers).toEqual(result.layers.map(serializeLayer));
  });

  it('is idempotent on a second call', () => {
    const source = model({
      seal: { enabled: true, x: 10, y: 20 },
      blocks: [{ type: 'image', source: 'company.logo', width: 96 }],
    });
    const first = normalizeTemplateForVisualEditing(source);
    const second = normalizeTemplateForVisualEditing(first.model);
    expect(second).toEqual(first);
  });

  it('lets explicit layers take precedence over legacy migration', () => {
    const source = model({
      layers: [
        { id: 'l1', type: 'qrcode', page: 'LAST', x: 1, y: 2, width: 25, height: 25, content: 'x' },
      ],
      seal: { enabled: true, x: 1, y: 1 },
      blocks: [{ type: 'barcode', content: 'legacy' }],
    });
    const result = normalizeTemplateForVisualEditing(source);
    expect(result.layers.map((layer) => layer.type)).toEqual(['qrcode']);
    expect(result.model).not.toHaveProperty('seal');
    expect(result.model.blocks).toEqual([]);
  });

  it('treats an explicit empty layer list as authoritative', () => {
    const result = normalizeTemplateForVisualEditing(
      model({
        layers: [],
        seal: { enabled: true, x: 1, y: 1 },
        blocks: [{ type: 'barcode', content: 'legacy' }],
      }),
    );
    expect(result.layers).toEqual([]);
    expect(result.model).not.toHaveProperty('layers');
    expect(result.model.blocks).toEqual([]);
  });

  it('does not mutate the input model', () => {
    const source = model({
      seal: { enabled: true, x: 1, y: 1 },
      blocks: [{ type: 'barcode', content: 'legacy' }],
    });
    normalizeTemplateForVisualEditing(source);
    expect(source.seal).toBeDefined();
    expect(source.blocks).toHaveLength(1);
  });

  it('returns an empty result for a missing model', () => {
    expect(normalizeTemplateForVisualEditing(null)).toEqual({ model: {}, layers: [] });
  });
});

describe('applyLayersToModel keepLegacyBlocks', () => {
  it('keeps the legacy seal and blocks when asked', () => {
    const source = model({
      seal: { enabled: true, x: 1, y: 1 },
      blocks: [
        { type: 'text', content: 'keep' },
        { type: 'barcode', content: 'legacy' },
      ],
    });
    const layer = barcodeLayer();
    const saved = applyLayersToModel(source, [layer], { keepLegacyBlocks: true });

    expect(saved.seal).toEqual({ enabled: true, x: 1, y: 1 });
    expect(saved.blocks).toEqual([
      { type: 'text', content: 'keep' },
      { type: 'barcode', content: 'legacy' },
    ]);
    expect(saved.layers).toEqual([serializeLayer(layer)]);
  });

  it('still deletes layers when the list is empty and legacy is kept', () => {
    const saved = applyLayersToModel(
      model({ seal: { enabled: true, x: 1, y: 1 } }),
      [],
      { keepLegacyBlocks: true },
    );
    expect(saved).toHaveProperty('seal');
    expect(saved).not.toHaveProperty('layers');
  });
});
