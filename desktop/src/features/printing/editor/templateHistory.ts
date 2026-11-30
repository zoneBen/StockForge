/**
 * Snapshot-based undo/redo for the visual template editor.
 *
 * A snapshot pairs the full `model` JSON with the overlay `layers`, so undo
 * restores both flow edits and overlay edits together. The history is a plain
 * immutable value; drive it from a Vue ref/computed.
 */

import type { PrintLayer } from '../templateLayers';
import { readLayers } from '../templateLayers';

export interface EditorSnapshot {
  model: Record<string, unknown>;
  layers: readonly PrintLayer[];
}

export interface HistoryState {
  past: readonly EditorSnapshot[];
  present: EditorSnapshot;
  future: readonly EditorSnapshot[];
  /** Key of the last edit, used to coalesce rapid updates. */
  lastKey: string | null;
  /** Timestamp of the last edit (ms since epoch). */
  lastAt: number;
}

export interface RecordOptions {
  /** Rapid edits sharing this key merge into one undo step. */
  coalesceKey?: string;
  /** Injectable clock for deterministic tests. Defaults to `Date.now()`. */
  now?: number;
  /** Maximum retained undo entries. Defaults to `HISTORY_LIMIT`. */
  limit?: number;
}

export const HISTORY_LIMIT = 60;
export const COALESCE_MS = 600;

export function snapshotOf(
  model: Record<string, unknown>,
  layers: readonly PrintLayer[],
): EditorSnapshot {
  return { model, layers: [...layers] };
}

/** Defensively parses a persisted snapshot; returns `null` when malformed. */
export function parseSnapshot(raw: unknown): EditorSnapshot | null {
  if (!isRecord(raw)) {
    return null;
  }
  const model = raw.model;
  if (!isRecord(model) || !Array.isArray(raw.layers)) {
    return null;
  }
  return { model, layers: readLayers(raw.layers) };
}

export function createHistory(initial: EditorSnapshot): HistoryState {
  return {
    past: [],
    present: initial,
    future: [],
    lastKey: null,
    lastAt: 0,
  };
}

/**
 * Records a new present. Returns the same history object when the snapshot is
 * unchanged. Edits sharing `coalesceKey` within `COALESCE_MS` replace the
 * present without pushing a new undo entry. A non-coalesced edit clears redo.
 */
export function record(
  history: HistoryState,
  present: EditorSnapshot,
  options: RecordOptions = {},
): HistoryState {
  if (snapshotsEqual(history.present, present)) {
    return history;
  }

  const now = Number.isFinite(options.now) ? (options.now as number) : Date.now();
  const limit = normalizeLimit(options.limit);
  const key = options.coalesceKey ?? null;

  if (
    key !== null &&
    history.lastKey === key &&
    now - history.lastAt <= COALESCE_MS
  ) {
    return { ...history, present, lastAt: now };
  }

  const past = [...history.past, history.present].slice(-limit);
  return {
    past,
    present,
    future: [],
    lastKey: key,
    lastAt: now,
  };
}

export function undo(history: HistoryState): HistoryState {
  if (history.past.length === 0) {
    return history;
  }
  const present = history.past[history.past.length - 1];
  return {
    past: history.past.slice(0, -1),
    present,
    future: [history.present, ...history.future].slice(0, HISTORY_LIMIT),
    lastKey: null,
    lastAt: 0,
  };
}

export function redo(history: HistoryState): HistoryState {
  if (history.future.length === 0) {
    return history;
  }
  const [present, ...future] = history.future;
  return {
    past: [...history.past, history.present].slice(-HISTORY_LIMIT),
    present,
    future,
    lastKey: null,
    lastAt: 0,
  };
}

/** Replaces the present without creating an undo step (e.g. server refresh). */
export function replacePresent(
  history: HistoryState,
  present: EditorSnapshot,
): HistoryState {
  if (snapshotsEqual(history.present, present)) {
    return history;
  }
  return { ...history, present, lastKey: null, lastAt: 0 };
}

/* ------------------------------------------------------------------ */
/* Internal helpers                                                   */
/* ------------------------------------------------------------------ */

function snapshotsEqual(a: EditorSnapshot, b: EditorSnapshot): boolean {
  return deepEqual(a.model, b.model) && deepEqual(a.layers, b.layers);
}

function normalizeLimit(limit: number | undefined): number {
  if (limit === undefined || !Number.isFinite(limit)) {
    return HISTORY_LIMIT;
  }
  return Math.max(1, Math.floor(limit));
}

function deepEqual(a: unknown, b: unknown): boolean {
  if (Object.is(a, b)) {
    return true;
  }
  if (typeof a !== 'object' || a === null || typeof b !== 'object' || b === null) {
    return false;
  }
  if (Array.isArray(a) || Array.isArray(b)) {
    if (!Array.isArray(a) || !Array.isArray(b) || a.length !== b.length) {
      return false;
    }
    return a.every((value, index) => deepEqual(value, b[index]));
  }
  const recordA = a as Record<string, unknown>;
  const recordB = b as Record<string, unknown>;
  const keysA = Object.keys(recordA);
  const keysB = Object.keys(recordB);
  if (keysA.length !== keysB.length) {
    return false;
  }
  return keysA.every(
    (key) =>
      Object.prototype.hasOwnProperty.call(recordB, key) &&
      deepEqual(recordA[key], recordB[key]),
  );
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
