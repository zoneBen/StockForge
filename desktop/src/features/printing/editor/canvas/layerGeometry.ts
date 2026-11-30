/**
 * Pure geometry for the direct-manipulation layer overlay.
 *
 * The overlay converts pointer pixels to millimetres using the measured paper
 * sheet, then reuses `clampLayerRect` so dragging and resizing can never push a
 * layer outside the page or below the server's minimum size.
 */

import {
  clampLayerRect,
  effectiveLayerBoxMm,
  type LayerBoxMm,
  type LayerRectMm,
  type PageBoundsMm,
  type PrintLayer,
  type PrintLayerType,
} from '../../templateLayers';

/** 96 CSS-DPI pixels per inch. */
const CSS_DPI = 96;
const MM_PER_INCH = 25.4;
const MIN_SIZE_MM = 5;
const MAX_SIZE_MM = 200;

export type ResizeCorner = 'nw' | 'ne' | 'sw' | 'se';

export const RESIZE_CORNERS: readonly ResizeCorner[] = ['nw', 'ne', 'sw', 'se'];

export function pxPerMmFromSheet(
  sheetWidthPx: number,
  bounds: PageBoundsMm,
  zoom = 1,
): number {
  if (
    Number.isFinite(sheetWidthPx) &&
    sheetWidthPx > 0 &&
    Number.isFinite(bounds.width) &&
    bounds.width > 0
  ) {
    return sheetWidthPx / bounds.width;
  }
  const safeZoom = Number.isFinite(zoom) && zoom > 0 ? zoom : 1;
  return (CSS_DPI / MM_PER_INCH) * safeZoom;
}

/**
 * Box drawn by the overlay. Barcode/QR use server defaults; image/seal fall
 * back to a usable preview size when the stored size is `0` (natural size),
 * and a known `naturalMm` drives the aspect ratio.
 */
export function resolveOverlayBox(layer: PrintLayer, naturalMm?: LayerBoxMm): LayerBoxMm {
  const box = effectiveLayerBoxMm(layer, naturalMm);
  const natural =
    naturalMm && naturalMm.width > 0 && naturalMm.height > 0 ? naturalMm : undefined;

  if (layer.type === 'seal') {
    const width = box.width > 0 ? box.width : 42;
    const height =
      box.height > 0
        ? box.height
        : natural
          ? (width * natural.height) / natural.width
          : width;
    return { width: round2(width), height: round2(Math.max(height, 1)) };
  }

  if (layer.type === 'image') {
    const width = box.width > 0 ? box.width : natural ? natural.width : 30;
    const height =
      box.height > 0
        ? box.height
        : natural
          ? (width * natural.height) / natural.width
          : width;
    return { width: round2(Math.max(width, 1)), height: round2(Math.max(height, 1)) };
  }

  return {
    width: Math.max(box.width, MIN_SIZE_MM),
    height: Math.max(box.height, MIN_SIZE_MM),
  };
}

/** Moves `start` by a pointer delta, clamped to the page. */
export function moveLayerBy(
  start: LayerRectMm,
  dxPx: number,
  dyPx: number,
  pxPerMm: number,
  bounds: PageBoundsMm,
  type: PrintLayerType,
): LayerRectMm {
  const scale = safeScale(pxPerMm);
  return clampLayerRect(
    {
      x: start.x + finite(dxPx) / scale,
      y: start.y + finite(dyPx) / scale,
      width: start.width,
      height: start.height,
    },
    bounds,
    type,
  );
}

/**
 * Resizes from one corner. Barcode/QR change both axes; image/seal only change
 * width and reset height to `0` so the server keeps the natural aspect.
 */
export function resizeLayer(
  corner: ResizeCorner,
  start: LayerRectMm,
  dxPx: number,
  dyPx: number,
  pxPerMm: number,
  bounds: PageBoundsMm,
  type: PrintLayerType,
): LayerRectMm {
  const scale = safeScale(pxPerMm);
  const dx = finite(dxPx) / scale;
  const dy = finite(dyPx) / scale;
  const fromLeft = corner === 'nw' || corner === 'sw';
  const fromTop = corner === 'nw' || corner === 'ne';

  if (type === 'image' || type === 'seal') {
    const rawWidth = fromLeft ? start.width - dx : start.width + dx;
    const width = Math.min(MAX_SIZE_MM, Math.max(MIN_SIZE_MM, rawWidth));
    return clampLayerRect(
      {
        x: fromLeft ? start.x + start.width - width : start.x,
        y: start.y,
        width,
        height: 0,
      },
      bounds,
      type,
    );
  }

  const width = Math.min(
    MAX_SIZE_MM,
    Math.max(MIN_SIZE_MM, fromLeft ? start.width - dx : start.width + dx),
  );
  const height = Math.min(
    MAX_SIZE_MM,
    Math.max(MIN_SIZE_MM, fromTop ? start.height - dy : start.height + dy),
  );
  return clampLayerRect(
    {
      x: fromLeft ? start.x + start.width - width : start.x,
      y: fromTop ? start.y + start.height - height : start.y,
      width,
      height,
    },
    bounds,
    type,
  );
}

/**
 * Angle of the rotate handle in degrees. `0` is upright (handle above the
 * box); `snap` rounds to 15° increments.
 */
export function rotationDegrees(
  centerX: number,
  centerY: number,
  pointerX: number,
  pointerY: number,
  snap = false,
): number {
  const dx = finite(pointerX) - finite(centerX);
  const dy = finite(pointerY) - finite(centerY);
  if (dx === 0 && dy === 0) {
    return 0;
  }
  let degrees = (Math.atan2(dy, dx) * 180) / Math.PI + 90;
  degrees = (((degrees + 180) % 360) + 360) % 360 - 180;
  if (snap) {
    degrees = Math.round(degrees / 15) * 15;
  }
  return round2(degrees);
}

/** Rounds a rect into the layer JSON shape (x/y/width/height). */
export function rectToLayerPatch(
  rect: LayerRectMm,
): Pick<PrintLayer, 'x' | 'y' | 'width' | 'height'> {
  return {
    x: round2(rect.x),
    y: round2(rect.y),
    width: round2(rect.width),
    height: round2(rect.height),
  };
}

function safeScale(pxPerMm: number): number {
  return Number.isFinite(pxPerMm) && pxPerMm > 0 ? pxPerMm : CSS_DPI / MM_PER_INCH;
}

function finite(value: number): number {
  return Number.isFinite(value) ? value : 0;
}

function round2(value: number): number {
  if (!Number.isFinite(value)) {
    return 0;
  }
  const rounded = Math.round(value * 100) / 100;
  return Object.is(rounded, -0) ? 0 : rounded;
}
