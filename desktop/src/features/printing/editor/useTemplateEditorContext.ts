/**
 * Dependency-injection contract between the visual template editor shell and
 * the canvas/inspector/palette panels.
 *
 * The shell owns state and history; panels call the actions below. Only types
 * are imported from `templateBlocks`/`templateLayers` so this module stays free
 * of runtime cycles.
 */

import { inject, provide, type InjectionKey, type Ref } from 'vue';
import type { PrintLayer } from '../templateLayers';
import type {
  BlockLocation,
  BlockListPath,
  BlockRecord,
  BlockType,
} from './templateBlocks';
import type { BlockDragState, BlockDropTarget } from './useBlockDrag';

export interface TemplateEditorContext {
  /** When true the editor only previews and actions are ignored by the shell. */
  readonly: Readonly<Ref<boolean>>;
  /** Selected block, or `null`. */
  selection: Ref<BlockLocation | null>;
  /** List currently focused for inserts (usually the selected block's list). */
  activeList: Ref<BlockListPath>;
  /** In-flight drag description. */
  drag: Ref<BlockDragState | null>;
  /** Current drop target. */
  target: Ref<BlockDropTarget | null>;
  /** Full template model (read-only reference). */
  model: Readonly<Ref<Record<string, unknown>>>;
  /** Overlay layers (read-only reference). */
  layers: Readonly<Ref<readonly PrintLayer[]>>;

  /** Non-reactive getters for imperative code. */
  getModel(): Record<string, unknown>;
  getLayers(): readonly PrintLayer[];

  select(selection: BlockLocation | null): void;
  setActiveList(path: BlockListPath): void;

  insertBlock(type: BlockType, path: BlockListPath, index: number): void;
  moveBlock(from: BlockLocation, path: BlockListPath, index: number): void;
  updateBlock(
    location: BlockLocation,
    patch: BlockRecord,
    coalesceKey?: string,
  ): void;
  deleteBlock(location: BlockLocation): void;

  /** Applies a layer edit for live preview without committing history. */
  updateLayerLive(layer: PrintLayer): void;
  /** Starts a coalesced layer-edit transaction (e.g. on drag start). */
  beginLayerEdit(layerId?: string): void;
  /** Commits the current layer-edit transaction to history. */
  commitLayerEdit(): void;
  /** Reverts the current layer-edit transaction. */
  cancelLayerEdit(): void;
  /** Replaces the whole layer list (e.g. after loading a template). */
  replaceLayers(layers: readonly PrintLayer[]): void;
}

export const TEMPLATE_EDITOR_CONTEXT: InjectionKey<TemplateEditorContext> =
  Symbol('template-editor-context');

export function provideTemplateEditorContext(context: TemplateEditorContext): void {
  provide(TEMPLATE_EDITOR_CONTEXT, context);
}

/** Resolves the editor context; throws outside an editor provider. */
export function useTemplateEditorContext(): TemplateEditorContext {
  const context = inject(TEMPLATE_EDITOR_CONTEXT, null);
  if (!context) {
    throw new Error(
      'useTemplateEditorContext 必须在模板编辑器上下文中调用（provideTemplateEditorContext）',
    );
  }
  return context;
}
