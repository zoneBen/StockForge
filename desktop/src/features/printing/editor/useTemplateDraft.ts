/**
 * Editor draft state: model + overlay layers + JSON mode + selection + history.
 *
 * The visual canvas and inspector mutate the immutable helpers in
 * `templateBlocks.ts`; this composable records each result as a history
 * snapshot and derives dirty/undo/redo state. The orchestration in
 * `TemplateDrawer.vue` owns metadata and server calls, while
 * `TemplateEditorShell.vue` provides the draft to the canvas via
 * `provideTemplateEditorContext`.
 */

import { computed, ref, shallowRef } from 'vue';
import { blankTemplateModel, parseTemplateModelJson } from '../printingModel';
import {
  adjustLocationForRemove,
  createBlock,
  getBlockAt,
  getBlockList,
  insertBlockAt,
  moveBlockTo,
  removeBlockAt,
  updateBlockAt,
  type BlockListPath,
  type BlockLocation,
  type BlockRecord,
  type BlockType,
} from './templateBlocks';
import {
  applyLayersToModel,
  normalizeTemplateForVisualEditing,
  readLayers,
  validateLayers,
  type PrintLayer,
} from '../templateLayers';
import {
  createHistory,
  record,
  redo,
  replacePresent,
  snapshotOf,
  undo,
  type EditorSnapshot,
  type HistoryState,
} from './templateHistory';

export type TemplateEditorMode = 'visual' | 'json';

/** Metadata owned by `TemplateDrawer.vue` and shown in the info panel. */
export interface TemplateMeta {
  code: string;
  name: string;
  docType: string;
  status: string;
  isDefault: boolean;
  changeNote: string;
  termsId: string;
  defaultPrinter: string;
  copyFromId: string;
}

export interface TemplateSaveModel {
  model: Record<string, unknown> | null;
  error: string | null;
}

interface LayerTransaction {
  base: HistoryState;
  key: string | null;
}

function serializeVisual(model: Record<string, unknown>, layers: readonly PrintLayer[]): string {
  return JSON.stringify(
    applyLayersToModel(model, layers, { keepLegacyBlocks: true }),
    null,
    2,
  );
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

function snapshotsEqual(a: EditorSnapshot, b: EditorSnapshot): boolean {
  return deepEqual(a.model, b.model) && deepEqual(a.layers, b.layers);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function useTemplateDraft() {
  const empty = snapshotOf({}, []);
  const history = shallowRef<HistoryState>(createHistory(empty));
  const baseline = shallowRef<EditorSnapshot>(empty);

  const mode = ref<TemplateEditorMode>('visual');
  const jsonText = ref('');
  const selection = ref<BlockLocation | null>(null);
  const selectedLayerId = ref<string | null>(null);
  const activeList = ref<BlockListPath>([]);
  const layerTransaction = shallowRef<LayerTransaction | null>(null);

  const model = computed<Record<string, unknown>>(() => history.value.present.model);
  const layers = computed<readonly PrintLayer[]>(() => history.value.present.layers);

  const jsonError = computed<string | null>(() => {
    if (mode.value !== 'json') {
      return null;
    }
    return parseTemplateModelJson(jsonText.value).error;
  });

  const visualDirty = computed(
    () => !snapshotsEqual(history.value.present, baseline.value),
  );

  /**
   * JSON mode is the future model, so compare its parsed form with the saved
   * baseline instead of the (possibly stale) visual history.
   */
  const jsonDirty = computed<boolean>(() => {
    if (mode.value !== 'json') {
      return false;
    }
    const parsed = parseTemplateModelJson(jsonText.value);
    if (!parsed.model) {
      return true;
    }
    const normalized = normalizeTemplateForVisualEditing(parsed.model);
    return !snapshotsEqual(
      snapshotOf(normalized.model, normalized.layers),
      baseline.value,
    );
  });

  const dirty = computed(() =>
    mode.value === 'json' ? jsonDirty.value : visualDirty.value,
  );

  const canUndo = computed(
    () => mode.value === 'visual' && history.value.past.length > 0,
  );
  const canRedo = computed(
    () => mode.value === 'visual' && history.value.future.length > 0,
  );

  function visualJson(): string {
    return serializeVisual(history.value.present.model, history.value.present.layers);
  }

  function applySnapshot(next: EditorSnapshot, coalesceKey?: string): void {
    history.value = record(history.value, next, { coalesceKey });
  }

  function afterHistoryChange(): void {
    if (selection.value && !getBlockAt(model.value, selection.value)) {
      selection.value = null;
    }
    if (
      selectedLayerId.value &&
      !layers.value.some((layer) => layer.id === selectedLayerId.value)
    ) {
      selectedLayerId.value = null;
    }
    if (mode.value === 'json') {
      jsonText.value = visualJson();
    }
  }

  /* ------------------------------------------------------------------ */
  /* Loading                                                            */
  /* ------------------------------------------------------------------ */

  function load(raw: Record<string, unknown> | null | undefined, resetBaseline: boolean): void {
    const normalized = normalizeTemplateForVisualEditing(raw ?? blankTemplateModel());
    const snapshot = snapshotOf(normalized.model, normalized.layers);
    history.value = createHistory(snapshot);
    if (resetBaseline) {
      baseline.value = snapshot;
    }
    mode.value = 'visual';
    jsonText.value = JSON.stringify(snapshot.model, null, 2);
    selection.value = null;
    selectedLayerId.value = null;
    activeList.value = [];
    layerTransaction.value = null;
  }

  /** Opens a stored template (or the blank model) and resets the baseline. */
  function open(raw?: Record<string, unknown> | null): void {
    load(raw, true);
  }

  /**
   * Replaces the draft with another template's model. History restarts and the
   * baseline stays on the original so the copy counts as an unsaved change.
   */
  function copyFrom(raw: Record<string, unknown> | null | undefined): void {
    load(raw, false);
  }

  /** Called after a successful save; the current model becomes the baseline. */
  function markSaved(saved?: Record<string, unknown> | null): void {
    if (saved) {
      const normalized = normalizeTemplateForVisualEditing(saved);
      const snapshot = snapshotOf(normalized.model, normalized.layers);
      history.value = createHistory(snapshot);
      baseline.value = snapshot;
      if (mode.value === 'json') {
        jsonText.value = serializeVisual(snapshot.model, snapshot.layers);
      }
      layerTransaction.value = null;
      return;
    }
    baseline.value = history.value.present;
  }

  /* ------------------------------------------------------------------ */
  /* Mode switching                                                     */
  /* ------------------------------------------------------------------ */

  /** Returns false when the JSON cannot be converted back to a visual model. */
  function setMode(next: TemplateEditorMode): boolean {
    if (next === mode.value) {
      return true;
    }
    if (next === 'json') {
      jsonText.value = visualJson();
      mode.value = 'json';
      return true;
    }
    const parsed = parseTemplateModelJson(jsonText.value);
    if (!parsed.model) {
      return false;
    }
    const normalized = normalizeTemplateForVisualEditing(parsed.model);
    history.value = record(
      history.value,
      snapshotOf(normalized.model, normalized.layers),
    );
    mode.value = 'visual';
    afterHistoryChange();
    return true;
  }

  /** Pretty-prints the JSON textarea; returns false on a JSON syntax error. */
  function formatJson(): boolean {
    try {
      const parsed: unknown = JSON.parse(jsonText.value);
      jsonText.value = JSON.stringify(parsed, null, 2);
      return true;
    } catch {
      return false;
    }
  }

  /* ------------------------------------------------------------------ */
  /* Selection                                                          */
  /* ------------------------------------------------------------------ */

  function select(next: BlockLocation | null): void {
    selection.value = next;
    selectedLayerId.value = null;
    if (next) {
      activeList.value = next.path;
    }
  }

  function selectLayer(id: string | null): void {
    selectedLayerId.value = id;
    selection.value = null;
  }

  function setActiveList(path: BlockListPath): void {
    activeList.value = path;
  }

  /* ------------------------------------------------------------------ */
  /* Block mutations                                                    */
  /* ------------------------------------------------------------------ */

  function insertBlock(type: BlockType, path: BlockListPath, index: number): void {
    const block = createBlock(type);
    const next = insertBlockAt(model.value, { path, index }, block);
    applySnapshot(snapshotOf(next, layers.value));
    selection.value = { path, index };
    selectedLayerId.value = null;
    activeList.value = path;
  }

  function moveBlock(from: BlockLocation, path: BlockListPath, index: number): void {
    const next = moveBlockTo(model.value, from, { path, index });
    if (next === model.value) {
      return;
    }
    const adjusted = adjustLocationForRemove({ path, index }, from);
    applySnapshot(snapshotOf(next, layers.value));
    selection.value = adjusted;
    selectedLayerId.value = null;
    activeList.value = adjusted?.path ?? path;
  }

  function updateBlock(
    location: BlockLocation,
    patch: BlockRecord,
    coalesceKey?: string,
  ): void {
    const next = updateBlockAt(model.value, location, patch);
    applySnapshot(snapshotOf(next, layers.value), coalesceKey);
  }

  function replaceBlock(location: BlockLocation, block: BlockRecord): void {
    const next = updateBlockAt(model.value, location, () => block);
    applySnapshot(snapshotOf(next, layers.value));
  }

  function deleteBlock(location: BlockLocation): void {
    const next = removeBlockAt(model.value, location);
    applySnapshot(snapshotOf(next, layers.value));
    if (selection.value) {
      selection.value = adjustLocationForRemove(selection.value, location);
    }
  }

  /** Moves the selected block up/down inside its own list. */
  function shiftBlock(location: BlockLocation, delta: number): void {
    const list = getBlockList(model.value, location.path);
    const target = location.index + delta;
    if (target < 0 || target >= list.length) {
      return;
    }
    moveBlock(location, location.path, target);
  }

  /* ------------------------------------------------------------------ */
  /* Layer mutations                                                    */
  /* ------------------------------------------------------------------ */

  function replaceLayers(next: readonly PrintLayer[]): void {
    applySnapshot(snapshotOf(model.value, next));
    if (
      selectedLayerId.value &&
      !next.some((layer) => layer.id === selectedLayerId.value)
    ) {
      selectedLayerId.value = null;
    }
  }

  function updateLayer(
    id: string,
    patch: Partial<PrintLayer>,
    coalesceKey?: string,
  ): void {
    const next = layers.value.map((layer) =>
      layer.id === id ? { ...layer, ...patch } : layer,
    );
    applySnapshot(snapshotOf(model.value, next), coalesceKey);
  }

  function removeLayer(id: string): void {
    replaceLayers(layers.value.filter((layer) => layer.id !== id));
  }

  /** Live preview while dragging: replaces the present without history. */
  function updateLayerLive(layer: PrintLayer): void {
    if (!layers.value.some((item) => item.id === layer.id)) {
      return;
    }
    const next = layers.value.map((item) => (item.id === layer.id ? layer : item));
    history.value = replacePresent(
      history.value,
      snapshotOf(history.value.present.model, next),
    );
  }

  function beginLayerEdit(layerId?: string): void {
    layerTransaction.value = {
      base: history.value,
      key: layerId ? `layer:${layerId}` : 'layer',
    };
  }

  function commitLayerEdit(): void {
    const transaction = layerTransaction.value;
    if (!transaction) {
      return;
    }
    layerTransaction.value = null;
    history.value = record(transaction.base, history.value.present, {
      coalesceKey: transaction.key ?? undefined,
    });
  }

  function cancelLayerEdit(): void {
    const transaction = layerTransaction.value;
    if (!transaction) {
      return;
    }
    layerTransaction.value = null;
    history.value = replacePresent(history.value, transaction.base.present);
  }

  /* ------------------------------------------------------------------ */
  /* Page / theme                                                       */
  /* ------------------------------------------------------------------ */

  function updatePage(patch: Record<string, unknown>): void {
    const page = isRecord(model.value.page) ? model.value.page : {};
    const next = { ...model.value, page: { ...page, ...patch } };
    applySnapshot(snapshotOf(next, layers.value), 'page');
  }

  function updateTheme(patch: Record<string, unknown>): void {
    const theme = isRecord(model.value.theme) ? model.value.theme : {};
    const next = { ...model.value, theme: { ...theme, ...patch } };
    applySnapshot(snapshotOf(next, layers.value), 'theme');
  }

  /* ------------------------------------------------------------------ */
  /* History                                                            */
  /* ------------------------------------------------------------------ */

  function undoEdit(): void {
    if (mode.value !== 'visual') {
      return;
    }
    history.value = undo(history.value);
    afterHistoryChange();
  }

  function redoEdit(): void {
    if (mode.value !== 'visual') {
      return;
    }
    history.value = redo(history.value);
    afterHistoryChange();
  }

  /* ------------------------------------------------------------------ */
  /* Saving                                                             */
  /* ------------------------------------------------------------------ */

  function buildSaveModel(): TemplateSaveModel {
    if (mode.value === 'json') {
      const parsed = parseTemplateModelJson(jsonText.value);
      if (!parsed.model) {
        return { model: null, error: parsed.error };
      }
      // An explicit layers array in the JSON is authoritative; when the JSON
      // does not mention layers (common for hand-written models) keep the
      // layers edited in the visual table.
      const saveLayers = Array.isArray(parsed.model.layers)
        ? readLayers(parsed.model.layers)
        : history.value.present.layers;
      const issue = validateLayers(saveLayers, parsed.model.page);
      if (issue) {
        return { model: null, error: issue };
      }
      return {
        model: applyLayersToModel(parsed.model, saveLayers),
        error: null,
      };
    }
    const present = history.value.present;
    const issue = validateLayers(present.layers, present.model.page);
    if (issue) {
      return { model: null, error: issue };
    }
    return {
      model: applyLayersToModel(present.model, present.layers, {
        keepLegacyBlocks: true,
      }),
      error: null,
    };
  }

  return {
    model,
    layers,
    mode,
    jsonText,
    jsonError,
    selection,
    selectedLayerId,
    activeList,
    dirty,
    canUndo,
    canRedo,
    open,
    markSaved,
    copyFrom,
    setMode,
    formatJson,
    select,
    selectLayer,
    setActiveList,
    insertBlock,
    moveBlock,
    updateBlock,
    replaceBlock,
    deleteBlock,
    shiftBlock,
    replaceLayers,
    updateLayer,
    removeLayer,
    updateLayerLive,
    beginLayerEdit,
    commitLayerEdit,
    cancelLayerEdit,
    updatePage,
    updateTheme,
    undoEdit,
    redoEdit,
    buildSaveModel,
  };
}

export type TemplateDraft = ReturnType<typeof useTemplateDraft>;
