import { describe, expect, it } from 'vitest';
import {
  COALESCE_MS,
  HISTORY_LIMIT,
  createHistory,
  parseSnapshot,
  record,
  redo,
  replacePresent,
  snapshotOf,
  undo,
  type EditorSnapshot,
} from './templateHistory';

function snap(value: number): EditorSnapshot {
  return { model: { schema_version: 1, blocks: [{ type: 'text', content: String(value) }] }, layers: [] };
}

describe('history', () => {
  it('pushes, undoes and redoes', () => {
    const first = snap(1);
    let history = createHistory(first);
    history = record(history, snap(2), { now: 1000 });

    expect(history.present).toEqual(snap(2));
    expect(history.past).toEqual([first]);

    history = undo(history);
    expect(history.present).toEqual(first);
    expect(history.future).toEqual([snap(2)]);

    history = redo(history);
    expect(history.present).toEqual(snap(2));
    expect(history.past).toEqual([first]);
  });

  it('is a no-op at the ends', () => {
    const history = createHistory(snap(1));
    expect(undo(history)).toBe(history);
    expect(redo(history)).toBe(history);
  });

  it('ignores an unchanged present (deep equality)', () => {
    const history = createHistory(snap(1));
    const sameContent = snap(1);
    expect(record(history, sameContent, { now: 1000 })).toBe(history);
  });

  it('coalesces rapid edits sharing a key', () => {
    let history = createHistory(snap(1));
    history = record(history, snap(2), { coalesceKey: 'typing', now: 1000 });
    expect(history.past).toHaveLength(1);

    history = record(history, snap(3), { coalesceKey: 'typing', now: 1000 + 200 });
    expect(history.present).toEqual(snap(3));
    expect(history.past).toEqual([snap(1)]);

    history = record(history, snap(4), {
      coalesceKey: 'typing',
      now: 1000 + 200 + COALESCE_MS + 1,
    });
    expect(history.past).toEqual([snap(1), snap(3)]);
  });

  it('does not coalesce different keys', () => {
    let history = createHistory(snap(1));
    history = record(history, snap(2), { coalesceKey: 'a', now: 1000 });
    history = record(history, snap(3), { coalesceKey: 'b', now: 1010 });
    expect(history.past).toEqual([snap(1), snap(2)]);
  });

  it('evicts the oldest entries past the limit', () => {
    let history = createHistory(snap(0));
    for (let value = 1; value <= 4; value += 1) {
      history = record(history, snap(value), { now: value, limit: 2 });
    }
    expect(history.past).toHaveLength(2);
    expect(history.past).toEqual([snap(2), snap(3)]);
    expect(history.present).toEqual(snap(4));
  });

  it('uses a 60-entry default limit', () => {
    let history = createHistory(snap(0));
    for (let value = 1; value <= HISTORY_LIMIT + 5; value += 1) {
      history = record(history, snap(value), { now: value });
    }
    expect(history.past).toHaveLength(HISTORY_LIMIT);
    expect(history.past[0]).toEqual(snap(5));
  });

  it('clears the redo stack on a new edit', () => {
    let history = createHistory(snap(1));
    history = record(history, snap(2), { now: 1000 });
    history = undo(history);
    expect(history.future).toHaveLength(1);
    history = record(history, snap(3), { now: 2000 });
    expect(history.future).toEqual([]);
    expect(history.present).toEqual(snap(3));
  });

  it('replaces the present without an undo step', () => {
    let history = createHistory(snap(1));
    history = record(history, snap(2), { now: 1000 });
    const replaced = replacePresent(history, snap(9));
    expect(replaced.present).toEqual(snap(9));
    expect(replaced.past).toEqual([snap(1)]);
    expect(replaced.future).toEqual([]);

    const back = undo(replaced);
    expect(back.present).toEqual(snap(1));
  });

  it('replaces the same present as a no-op', () => {
    const history = createHistory(snap(1));
    expect(replacePresent(history, snap(1))).toBe(history);
  });

  it('returns unchanged history for an unchanged record even after coalescing', () => {
    let history = createHistory(snap(1));
    history = record(history, snap(2), { coalesceKey: 'k', now: 1000 });
    expect(record(history, snap(2), { coalesceKey: 'k', now: 1100 })).toBe(history);
  });
});

describe('snapshotOf / parseSnapshot', () => {
  it('copies the layer list', () => {
    const layers = [
      { id: 'l1', type: 'barcode' as const, page: 'FIRST' as const, x: 1, y: 2, width: 20, height: 10, opacity: 1, rotation: 0, content: 'x' },
    ];
    const snapshot = snapshotOf({ blocks: [] }, layers);
    expect(snapshot.layers).toEqual(layers);
    expect(snapshot.layers).not.toBe(layers);
  });

  it('parses a persisted snapshot defensively', () => {
    const parsed = parseSnapshot({
      model: { schema_version: 1 },
      layers: [{ id: 'l1', type: 'qrcode', content: 'x', width: 25, height: 25 }],
    });
    expect(parsed?.model).toEqual({ schema_version: 1 });
    expect(parsed?.layers[0]).toMatchObject({ id: 'l1', type: 'qrcode' });

    expect(parseSnapshot(null)).toBeNull();
    expect(parseSnapshot({})).toBeNull();
    expect(parseSnapshot({ model: {}, layers: 'nope' })).toBeNull();
  });
});
