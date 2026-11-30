<script setup lang="ts">
/**
 * Recursive block-list host. It owns the native HTML5 drag/drop affordances
 * for one list (root, container body, column children or row column), renders
 * the per-block tool wrapper and delegates the block body to `BlockView`.
 *
 * Drop handling stops propagation so the innermost list always wins, and it
 * rejects moves into the dragged block's own subtree.
 */

import { computed, ref } from 'vue';
import type { CompanyAsset } from '@/api/companyAssets';
import BlockView from './BlockView.vue';
import { useTemplateEditorContext } from '../useTemplateEditorContext';
import {
  blockTypeLabel,
  canContain,
  describeLocation,
  getBlockList,
  locationsEqual,
  targetInsideSource,
  type BlockListPath,
  type BlockLocation,
  type BlockRecord,
  type BlockType,
} from '../templateBlocks';

const props = defineProps<{
  path: BlockListPath;
  parentType: BlockType | null;
  depth: number;
  companyAssets?: CompanyAsset[];
  companyAssetsLoading?: boolean;
  emptyHint?: string;
}>();

const context = useTemplateEditorContext();
const readonly = context.readonly;
const selection = context.selection;

const listRef = ref<HTMLElement | null>(null);
const dropIndex = ref<number | null>(null);

const list = computed<BlockRecord[]>(() => getBlockList(context.model.value, props.path));

function blockTypeOf(block: BlockRecord | undefined): BlockType {
  const raw = block && typeof block.type === 'string' ? block.type : 'text';
  return raw as BlockType;
}

function typeLabel(block: BlockRecord): string {
  return blockTypeLabel(blockTypeOf(block));
}

function locationLabel(index: number): string {
  return describeLocation(context.model.value, { path: props.path, index });
}

function location(index: number): BlockLocation {
  return { path: props.path, index };
}

function isSelected(index: number): boolean {
  const current = selection.value;
  return current !== null && locationsEqual(current, location(index));
}

function isDragSource(index: number): boolean {
  const drag = context.drag.value;
  return drag?.kind === 'move' && locationsEqual(drag.from, location(index));
}

function canAccept(): boolean {
  const drag = context.drag.value;
  if (!drag || readonly.value) {
    return false;
  }
  if (!canContain(props.parentType, drag.blockType, props.depth)) {
    return false;
  }
  if (
    drag.kind === 'move' &&
    targetInsideSource(drag.from, { path: props.path, index: 0 })
  ) {
    return false;
  }
  return true;
}

function computeDropIndex(event: DragEvent): number {
  const host = listRef.value;
  if (!host) {
    return list.value.length;
  }
  const children = Array.from(
    host.querySelectorAll<HTMLElement>(':scope > [data-block-index]'),
  );
  for (let index = 0; index < children.length; index += 1) {
    const rect = children[index].getBoundingClientRect();
    if (event.clientY < rect.top + rect.height / 2) {
      return index;
    }
  }
  return children.length;
}

function onDragOver(event: DragEvent): void {
  if (!canAccept()) {
    return;
  }
  event.preventDefault();
  event.stopPropagation();
  const index = computeDropIndex(event);
  dropIndex.value = index;
  context.target.value = { listPath: props.path, index };
  if (event.dataTransfer) {
    event.dataTransfer.dropEffect =
      context.drag.value?.kind === 'move' ? 'move' : 'copy';
  }
}

function onDragLeave(event: DragEvent): void {
  const host = listRef.value;
  if (!host) {
    return;
  }
  const related = event.relatedTarget as Node | null;
  if (related && host.contains(related)) {
    return;
  }
  dropIndex.value = null;
  if (context.target.value && context.target.value.listPath === props.path) {
    context.target.value = null;
  }
}

function endDrag(): void {
  dropIndex.value = null;
  context.target.value = null;
  context.drag.value = null;
}

function onDrop(event: DragEvent): void {
  const drag = context.drag.value;
  if (!drag || !canAccept()) {
    return;
  }
  event.preventDefault();
  event.stopPropagation();
  const index = dropIndex.value ?? computeDropIndex(event);
  if (drag.kind === 'new') {
    context.insertBlock(drag.blockType, props.path, index);
  } else {
    context.moveBlock(drag.from, props.path, index);
  }
  endDrag();
}

function onBlockDragStart(event: DragEvent, index: number, block: BlockRecord): void {
  if (readonly.value) {
    event.preventDefault();
    return;
  }
  const type = blockTypeOf(block);
  context.drag.value = {
    kind: 'move',
    from: { path: [...props.path], index },
    blockType: type,
  };
  context.target.value = null;
  dropIndex.value = null;
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move';
    event.dataTransfer.setData('text/plain', `move:${type}`);
  }
}

function moveBy(index: number, delta: number): void {
  if (readonly.value) {
    return;
  }
  const target = index + delta;
  if (target < 0 || target >= list.value.length) {
    return;
  }
  context.moveBlock(location(index), props.path, target);
}

function removeAt(index: number): void {
  if (readonly.value) {
    return;
  }
  context.deleteBlock(location(index));
}
</script>

<template>
  <div
    ref="listRef"
    class="block-list"
    :class="{ 'is-empty': list.length === 0 }"
    @dragover="onDragOver"
    @dragleave="onDragLeave"
    @drop="onDrop"
  >
    <div
      v-if="list.length === 0"
      class="list-empty"
      :class="{ 'is-target': dropIndex === 0 && context.drag.value !== null }"
    >
      <span class="empty-drop">拖拽区块到此列表</span>
      <span class="empty-hint">{{ emptyHint || '从左侧区块面板选择或拖入内容' }}</span>
    </div>

    <template v-for="(block, index) in list" :key="index">
      <div v-if="dropIndex === index" class="drop-line" aria-hidden="true" />
      <div
        class="block-wrapper"
        :class="{
          'is-selected': isSelected(index),
          'is-source': isDragSource(index),
        }"
        data-block-index
        @click.stop="context.select(location(index))"
      >
        <div class="block-tools">
          <span class="block-breadcrumb">{{ locationLabel(index) }}</span>
          <span class="block-type">{{ typeLabel(block) }}</span>
          <span class="tool-spacer" />
          <span
            class="block-grip"
            draggable="true"
            title="拖动移动区块"
            @dragstart="onBlockDragStart($event, index, block)"
            @dragend="endDrag"
            @click.stop
          >
            ⋮⋮
          </span>
          <button
            type="button"
            class="tool-button"
            title="上移"
            :disabled="readonly || index === 0"
            @click.stop="moveBy(index, -1)"
          >
            ↑
          </button>
          <button
            type="button"
            class="tool-button"
            title="下移"
            :disabled="readonly || index === list.length - 1"
            @click.stop="moveBy(index, 1)"
          >
            ↓
          </button>
          <button
            type="button"
            class="tool-button tool-button--danger"
            title="删除区块"
            :disabled="readonly"
            @click.stop="removeAt(index)"
          >
            ×
          </button>
        </div>
        <BlockView
          :location="location(index)"
          :depth="depth"
          :company-assets="companyAssets"
          :company-assets-loading="companyAssetsLoading"
        />
      </div>
    </template>

    <div
      v-if="dropIndex === list.length && list.length > 0"
      class="drop-line"
      aria-hidden="true"
    />
  </div>
</template>

<style scoped>
.block-list {
  position: relative;
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 2px;
  min-height: 16px;
}

.block-list.is-empty {
  min-height: 34px;
}

.list-empty {
  display: flex;
  min-height: 40px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  padding: 8px;
  border: 1px dashed var(--line-strong);
  border-radius: 5px;
  color: var(--ink-faint);
  text-align: center;
}

.list-empty.is-target {
  border-color: var(--forge-orange);
  background: var(--forge-orange-wash);
}

.empty-drop {
  font-size: 0.62rem;
}

.empty-hint {
  font-size: 0.54rem;
  opacity: 0.8;
}

.block-wrapper {
  position: relative;
  min-width: 0;
  border: 1px solid transparent;
  border-radius: 4px;
  transition:
    border-color var(--duration-fast) var(--ease-out),
    background var(--duration-fast) var(--ease-out);
}

.block-wrapper:hover {
  border-color: var(--line-strong);
  background: rgba(43, 90, 156, 0.015);
}

.block-wrapper.is-selected {
  border-color: var(--forge-orange);
  background: var(--forge-orange-wash);
  box-shadow: 0 0 0 1px var(--forge-orange) inset;
}

.block-wrapper.is-source {
  opacity: 0.45;
}

.block-tools {
  display: flex;
  align-items: center;
  gap: 3px;
  height: 20px;
  padding: 0 3px;
  border-bottom: 1px solid transparent;
  opacity: 0;
  transition: opacity var(--duration-fast) var(--ease-out);
}

.block-wrapper:hover .block-tools,
.block-wrapper.is-selected .block-tools {
  border-bottom-color: var(--line);
  opacity: 1;
}

.block-breadcrumb {
  overflow: hidden;
  max-width: 190px;
  color: var(--ink-muted);
  font-family: var(--font-mono);
  font-size: 0.52rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.block-type {
  padding: 0 4px;
  border-radius: 999px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-size: 0.5rem;
}

.tool-spacer {
  flex: 1;
}

.block-grip {
  padding: 0 3px;
  color: var(--ink-faint);
  cursor: grab;
  font-size: 0.62rem;
  letter-spacing: -2px;
  user-select: none;
}

.block-grip:active {
  cursor: grabbing;
}

.tool-button {
  display: inline-flex;
  width: 18px;
  height: 18px;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 3px;
  background: var(--surface-raised);
  color: var(--ink-muted);
  cursor: pointer;
  font-size: 0.62rem;
  line-height: 1;
}

.tool-button:hover:not(:disabled) {
  border-color: var(--forge-orange);
  color: var(--forge-orange);
}

.tool-button:disabled {
  cursor: default;
  opacity: 0.35;
}

.tool-button--danger:hover:not(:disabled) {
  border-color: var(--danger);
  color: var(--danger);
}

.drop-line {
  position: relative;
  height: 0;
  border-top: 2px solid var(--forge-orange);
  border-radius: 2px;
}

.drop-line::after {
  position: absolute;
  top: -4px;
  left: 0;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--forge-orange);
  content: '';
}
</style>
