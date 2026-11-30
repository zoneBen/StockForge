<script setup lang="ts">
/**
 * Block palette grouped by content/layout/format/misc. Items can be clicked to
 * append to the active list or dragged onto a specific drop position.
 */

import { computed } from 'vue';
import { useTemplateEditorContext } from './useTemplateEditorContext';
import type { BlockDragController } from './useBlockDrag';
import {
  blockTypeLabel,
  getBlockList,
  type BlockType,
} from './templateBlocks';

const props = defineProps<{
  dragController?: BlockDragController;
}>();

const context = useTemplateEditorContext();
const readonly = context.readonly;

interface PaletteGroup {
  key: string;
  label: string;
  types: readonly BlockType[];
}

const GROUPS: readonly PaletteGroup[] = [
  {
    key: 'content',
    label: '内容',
    types: ['text', 'image', 'table', 'signature', 'barcode', 'qrcode'],
  },
  {
    key: 'layout',
    label: '布局',
    types: ['header', 'body', 'footer', 'row', 'column'],
  },
  {
    key: 'format',
    label: '版式',
    types: ['divider', 'spacer', 'page_number', 'page_break'],
  },
  {
    key: 'misc',
    label: '其他',
    types: ['watermark'],
  },
];

const ICONS: Readonly<Record<BlockType, string>> = {
  header: 'H',
  body: 'B',
  footer: 'F',
  text: 'T',
  image: 'IMG',
  row: '▥',
  column: '▯',
  spacer: '↕',
  divider: '—',
  table: '▦',
  signature: '✎',
  page_number: '#',
  watermark: 'W',
  page_break: '⇤',
  barcode: '|||',
  qrcode: '▣',
};

const groups = computed(() =>
  GROUPS.map((group) => ({
    key: group.key,
    label: group.label,
    items: group.types.map((type) => ({
      type,
      label: blockTypeLabel(type),
      icon: ICONS[type],
    })),
  })),
);

let lastDragAt = 0;

function insert(type: BlockType): void {
  if (readonly.value) {
    return;
  }
  const path = [...context.activeList.value];
  const index = getBlockList(context.getModel(), path).length;
  context.insertBlock(type, path, index);
}

function onItemClick(type: BlockType): void {
  if (Date.now() - lastDragAt < 250) {
    return;
  }
  insert(type);
}

function onDragStart(event: DragEvent, type: BlockType): void {
  if (readonly.value) {
    event.preventDefault();
    return;
  }
  lastDragAt = Date.now();
  if (props.dragController) {
    props.dragController.startNew(type);
  } else {
    context.drag.value = { kind: 'new', blockType: type };
    context.target.value = null;
  }
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'copy';
    event.dataTransfer.setData('text/plain', `new:${type}`);
  }
}

function onDragEnd(): void {
  if (props.dragController) {
    props.dragController.end();
  } else {
    context.drag.value = null;
    context.target.value = null;
  }
}
</script>

<template>
  <div class="block-palette">
    <p v-if="readonly" class="palette-readonly">只读模式：无法添加区块。</p>
    <section v-for="group in groups" :key="group.key" class="palette-group">
      <h4 class="palette-title">{{ group.label }}</h4>
      <div class="palette-grid">
        <button
          v-for="item in group.items"
          :key="item.type"
          type="button"
          class="palette-item"
          :class="{ 'is-disabled': readonly }"
          :draggable="!readonly"
          :disabled="readonly"
          :title="`点击插入${item.label}，或拖到画布`"
          @click="onItemClick(item.type)"
          @dragstart="onDragStart($event, item.type)"
          @dragend="onDragEnd"
        >
          <span class="palette-icon">{{ item.icon }}</span>
          <span class="palette-label">{{ item.label }}</span>
        </button>
      </div>
    </section>
    <p class="palette-hint">
      点击插入到当前列表末尾；拖动可放到指定位置或容器内部。
    </p>
  </div>
</template>

<style scoped>
.block-palette {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 10px 12px 16px;
}

.palette-readonly {
  margin: 0;
  padding: 6px 8px;
  border-radius: 4px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-size: 0.62rem;
}

.palette-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.palette-title {
  margin: 0;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.55rem;
  font-weight: 650;
  letter-spacing: 0.12em;
  text-transform: uppercase;
}

.palette-grid {
  display: grid;
  gap: 5px;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.palette-item {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  padding: 5px 6px;
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--surface-raised);
  color: var(--ink-muted);
  cursor: grab;
  font-size: 0.66rem;
  text-align: left;
  transition:
    border-color var(--duration-fast) var(--ease-out),
    background var(--duration-fast) var(--ease-out);
}

.palette-item:hover:not(:disabled) {
  border-color: var(--forge-orange);
  background: var(--forge-orange-wash);
  color: var(--forge-orange-deep);
}

.palette-item:active:not(:disabled) {
  cursor: grabbing;
}

.palette-item.is-disabled {
  cursor: default;
  opacity: 0.55;
}

.palette-icon {
  display: inline-flex;
  width: 20px;
  height: 20px;
  flex: 0 0 20px;
  align-items: center;
  justify-content: center;
  border-radius: 4px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  font-weight: 700;
}

.palette-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.palette-hint {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.56rem;
  line-height: 1.5;
}
</style>
