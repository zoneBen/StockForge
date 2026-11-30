import { describe, expect, it } from 'vitest';
import { blankTemplateModel } from '../printingModel';
import { createDefaultLayer, serializeLayer } from '../templateLayers';
import { getBlockList } from './templateBlocks';
import { useTemplateDraft } from './useTemplateDraft';

function openDraft() {
  const draft = useTemplateDraft();
  draft.open(blankTemplateModel() as Record<string, unknown>);
  return draft;
}

describe('useTemplateDraft', () => {
  it('opens clean and records block inserts as undoable changes', () => {
    const draft = openDraft();
    const initialCount = getBlockList(draft.model.value, []).length;

    expect(draft.dirty.value).toBe(false);
    expect(draft.canUndo.value).toBe(false);

    draft.insertBlock('text', [], initialCount);

    expect(getBlockList(draft.model.value, [])).toHaveLength(initialCount + 1);
    expect(draft.selection.value).toEqual({ path: [], index: initialCount });
    expect(draft.dirty.value).toBe(true);
    expect(draft.canUndo.value).toBe(true);

    draft.undoEdit();

    expect(getBlockList(draft.model.value, [])).toHaveLength(initialCount);
    expect(draft.dirty.value).toBe(false);
    expect(draft.canRedo.value).toBe(true);

    draft.redoEdit();
    expect(getBlockList(draft.model.value, [])).toHaveLength(initialCount + 1);
  });

  it('coalesces rapid updates sharing a key into one undo step', () => {
    const draft = openDraft();
    const location = { path: [] as const, index: 0 };

    draft.updateBlock(location, { content: 'a' }, 'typing');
    draft.updateBlock(location, { content: 'ab' }, 'typing');

    expect(getBlockList(draft.model.value, [])[0]).toMatchObject({ content: 'ab' });
    expect(draft.canUndo.value).toBe(true);

    draft.undoEdit();
    expect(getBlockList(draft.model.value, [])[0]).toMatchObject({
      content: '{{company.name}}',
    });
  });

  it('moves and deletes blocks while keeping the selection valid', () => {
    const draft = openDraft();
    const count = getBlockList(draft.model.value, []).length;

    draft.moveBlock({ path: [], index: 0 }, [], count);
    expect(getBlockList(draft.model.value, [])[count - 1]).toMatchObject({
      type: 'text',
    });
    expect(draft.selection.value).toEqual({ path: [], index: count - 1 });

    draft.deleteBlock({ path: [], index: 0 });
    expect(getBlockList(draft.model.value, [])).toHaveLength(count - 1);
  });

  it('commits a live layer drag as exactly one undo step', () => {
    const draft = openDraft();
    const layer = createDefaultLayer('barcode');

    draft.replaceLayers([layer]);
    draft.markSaved();
    expect(draft.dirty.value).toBe(false);

    draft.beginLayerEdit(layer.id);
    draft.updateLayerLive({ ...layer, x: 20 });
    draft.updateLayerLive({ ...layer, x: 32 });
    draft.commitLayerEdit();

    expect(draft.layers.value[0].x).toBe(32);
    expect(draft.dirty.value).toBe(true);

    draft.undoEdit();
    expect(draft.layers.value[0].x).toBe(layer.x);
    expect(draft.dirty.value).toBe(false);

    draft.redoEdit();
    expect(draft.layers.value[0].x).toBe(32);
  });

  it('reverts a cancelled layer transaction', () => {
    const draft = openDraft();
    const layer = createDefaultLayer('qrcode');

    draft.replaceLayers([layer]);
    draft.markSaved();

    draft.beginLayerEdit(layer.id);
    draft.updateLayerLive({ ...layer, y: 99 });
    draft.cancelLayerEdit();

    expect(draft.layers.value[0].y).toBe(layer.y);
    expect(draft.dirty.value).toBe(false);
  });

  it('switches visual/JSON modes and blocks invalid JSON conversion', () => {
    const draft = openDraft();

    expect(draft.setMode('json')).toBe(true);
    expect(draft.jsonText.value).toContain('"schema_version": 1');
    expect(draft.jsonError.value).toBeNull();

    draft.jsonText.value = '{';
    expect(draft.jsonError.value).not.toBeNull();
    expect(draft.setMode('visual')).toBe(false);
    expect(draft.mode.value).toBe('json');
    expect(draft.dirty.value).toBe(true);

    draft.jsonText.value = JSON.stringify(blankTemplateModel(), null, 2);
    expect(draft.setMode('visual')).toBe(true);
    expect(draft.mode.value).toBe('visual');
  });

  it('builds a visual save model with layers and rejects invalid layers', () => {
    const draft = openDraft();
    const layer = createDefaultLayer('barcode');
    draft.replaceLayers([layer]);

    const built = draft.buildSaveModel();
    expect(built.error).toBeNull();
    expect(built.model?.layers).toEqual([serializeLayer(layer)]);

    draft.replaceLayers([{ ...layer, x: -5 }]);
    const invalid = draft.buildSaveModel();
    expect(invalid.model).toBeNull();
    expect(invalid.error).toContain('X 坐标');
  });

  it('treats copy-from as an unsaved change against the original baseline', () => {
    const draft = openDraft();
    draft.copyFrom({
      ...blankTemplateModel(),
      blocks: [{ type: 'text', content: 'copied' }],
    } as Record<string, unknown>);

    expect(getBlockList(draft.model.value, [])[0]).toMatchObject({ content: 'copied' });
    expect(draft.dirty.value).toBe(true);
    expect(draft.canUndo.value).toBe(false);

    draft.markSaved();
    expect(draft.dirty.value).toBe(false);
  });
});
