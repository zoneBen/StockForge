/**
 * Reactive drag state shared by the block palette and the canvas.
 *
 * The composable owns only the in-flight drag description and the current drop
 * target. Performing the insert/move is the editor context's job.
 */

import { ref, type Ref } from 'vue';
import type { BlockLocation, BlockListPath, BlockType } from './templateBlocks';

export type BlockDragState =
  | { kind: 'new'; blockType: BlockType }
  | { kind: 'move'; from: BlockLocation; blockType: BlockType };

export interface BlockDropTarget {
  /** List that would receive the block. */
  listPath: BlockListPath;
  /** Insertion index in that list. */
  index: number;
}

export interface BlockDragController {
  /** Current drag, or `null` when idle. */
  drag: Ref<BlockDragState | null>;
  /** Current drop target, or `null` when not over a valid list. */
  target: Ref<BlockDropTarget | null>;
  startNew(blockType: BlockType): void;
  startMove(from: BlockLocation, blockType: BlockType): void;
  end(): void;
  setTarget(target: BlockDropTarget | null): void;
  clearTarget(): void;
}

export function useBlockDrag(): BlockDragController {
  const drag = ref<BlockDragState | null>(null);
  const target = ref<BlockDropTarget | null>(null);

  return {
    drag,
    target,
    startNew(blockType: BlockType): void {
      drag.value = { kind: 'new', blockType };
    },
    startMove(from: BlockLocation, blockType: BlockType): void {
      drag.value = { kind: 'move', from, blockType };
    },
    end(): void {
      drag.value = null;
      target.value = null;
    },
    setTarget(next: BlockDropTarget | null): void {
      target.value = next;
    },
    clearTarget(): void {
      target.value = null;
    },
  };
}
