import { describe, expect, it } from 'vitest';
import { createDefaultLayer } from '../../templateLayers';
import {
  moveLayerBy,
  pxPerMmFromSheet,
  rectToLayerPatch,
  resizeLayer,
  resolveOverlayBox,
  rotationDegrees,
} from './layerGeometry';

const bounds = { width: 210, height: 297 };

describe('pxPerMmFromSheet', () => {
  it('derives scale from the measured sheet', () => {
    expect(pxPerMmFromSheet(840, bounds)).toBe(4);
  });

  it('falls back to DPI scaled by zoom', () => {
    expect(pxPerMmFromSheet(0, bounds, 1)).toBeCloseTo(96 / 25.4, 6);
    expect(pxPerMmFromSheet(Number.NaN, bounds, 2)).toBeCloseTo((96 / 25.4) * 2, 6);
  });
});

describe('resolveOverlayBox', () => {
  it('uses server defaults for barcode and QR', () => {
    expect(resolveOverlayBox({ ...createDefaultLayer('barcode'), width: 0, height: 0 })).toEqual({
      width: 50,
      height: 15,
    });
    expect(resolveOverlayBox({ ...createDefaultLayer('qrcode'), width: 0, height: 0 })).toEqual({
      width: 25,
      height: 25,
    });
  });

  it('falls back for an image with no stored or natural size', () => {
    const box = resolveOverlayBox({ ...createDefaultLayer('image'), width: 0, height: 0 });
    expect(box.width).toBe(30);
    expect(box.height).toBe(30);
  });

  it('uses natural aspect when available', () => {
    const box = resolveOverlayBox(
      { ...createDefaultLayer('image'), width: 60, height: 0 },
      { width: 100, height: 50 },
    );
    expect(box).toEqual({ width: 60, height: 30 });
  });

  it('shows the server seal default of 42 mm', () => {
    expect(resolveOverlayBox({ ...createDefaultLayer('seal'), width: 0, height: 0 })).toEqual({
      width: 42,
      height: 42,
    });
  });
});

describe('moveLayerBy', () => {
  const start = { x: 10, y: 20, width: 50, height: 15 };

  it('converts pixel deltas to millimetres', () => {
    expect(moveLayerBy(start, 40, 20, 4, bounds, 'barcode')).toEqual({
      x: 20,
      y: 25,
      width: 50,
      height: 15,
    });
  });

  it('clamps to the page bounds', () => {
    expect(moveLayerBy(start, -400, -400, 4, bounds, 'barcode')).toMatchObject({ x: 0, y: 0 });
    expect(moveLayerBy(start, 4000, 4000, 4, bounds, 'barcode')).toMatchObject({
      x: 160,
      y: 282,
    });
  });

  it('keeps natural 0 sizes for image/seal', () => {
    const moved = moveLayerBy({ x: 0, y: 0, width: 0, height: 0 }, 40, 40, 4, bounds, 'seal');
    expect(moved).toEqual({ x: 10, y: 10, width: 0, height: 0 });
  });
});

describe('resizeLayer', () => {
  it('resizes barcode/QR from the south-east corner', () => {
    expect(
      resizeLayer('se', { x: 10, y: 10, width: 50, height: 15 }, 40, 20, 4, bounds, 'barcode'),
    ).toEqual({ x: 10, y: 10, width: 60, height: 20 });
  });

  it('anchors the opposite corner when resizing from the north-west', () => {
    expect(
      resizeLayer('nw', { x: 30, y: 30, width: 50, height: 15 }, -40, -20, 4, bounds, 'barcode'),
    ).toEqual({ x: 20, y: 25, width: 60, height: 20 });
  });

  it('enforces the 5 mm minimum for barcode/QR', () => {
    expect(
      resizeLayer('se', { x: 10, y: 10, width: 50, height: 15 }, -400, -400, 4, bounds, 'barcode'),
    ).toEqual({ x: 10, y: 10, width: 5, height: 5 });
  });

  it('drives image width and keeps height natural', () => {
    expect(
      resizeLayer('se', { x: 10, y: 10, width: 30, height: 20 }, 40, 80, 4, bounds, 'image'),
    ).toEqual({ x: 10, y: 10, width: 40, height: 0 });
  });

  it('keeps the right edge fixed for a left-corner image resize', () => {
    expect(
      resizeLayer('sw', { x: 100, y: 10, width: 30, height: 0 }, -40, 0, 4, bounds, 'seal'),
    ).toEqual({ x: 90, y: 10, width: 40, height: 0 });
  });

  it('clamps resized boxes inside the page', () => {
    const resized = resizeLayer(
      'se',
      { x: 180, y: 280, width: 25, height: 15 },
      400,
      400,
      4,
      bounds,
      'qrcode',
    );
    expect(resized.x + resized.width).toBeLessThanOrEqual(bounds.width);
    expect(resized.y + resized.height).toBeLessThanOrEqual(bounds.height);
  });
});

describe('rotationDegrees', () => {
  it('is 0 when the handle points up and 90 when it points right', () => {
    expect(rotationDegrees(100, 100, 100, 0)).toBe(0);
    expect(rotationDegrees(100, 100, 200, 100)).toBe(90);
    expect(rotationDegrees(100, 100, 0, 100)).toBe(-90);
    expect(rotationDegrees(100, 100, 100, 200)).toBe(-180);
  });

  it('snaps to 15 degree steps', () => {
    expect(rotationDegrees(100, 100, 100, 0, true)).toBe(0);
    expect(rotationDegrees(100, 100, 130, 20, true)).toBe(15);
    expect(rotationDegrees(100, 100, 60, 20, true)).toBe(-30);
  });
});

describe('rectToLayerPatch', () => {
  it('rounds to two decimals and avoids negative zero', () => {
    expect(rectToLayerPatch({ x: 1.2345, y: -0.0001, width: 9.876, height: 0 })).toEqual({
      x: 1.23,
      y: 0,
      width: 9.88,
      height: 0,
    });
  });
});
