<script setup lang="ts">
/**
 * Full-screen visual template editor. The shell owns layout, the editor
 * context provider, shortcuts, zoom, dirty-close confirmation and pane
 * toggles; `TemplateDrawer.vue` still owns metadata and all server calls.
 */

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import type { CompanyAsset } from '@/api/companyAssets';
import type { PrintTemplate, PrintTerms, ServerPrinter } from '@/api/types';
import type { PrintLayer } from '../templateLayers';
import {
  printDocTypeLabel,
  templateStatusLabel,
  templateStatusTone,
} from '../printingModel';
import {
  canContain,
  countBlocks,
  describeLocation,
  getBlockAt,
  getBlockList,
  type BlockListPath,
  type BlockLocation,
  type BlockRecord,
  type BlockType,
} from './templateBlocks';
import { useBlockDrag } from './useBlockDrag';
import {
  provideTemplateEditorContext,
  type TemplateEditorContext,
} from './useTemplateEditorContext';
import type { TemplateDraft, TemplateMeta } from './useTemplateDraft';
import TemplateInfoPanel from './TemplateInfoPanel.vue';
import BlockPalette from './BlockPalette.vue';
import LayersPanel from './LayersPanel.vue';
import TemplateCanvas from './TemplateCanvas.vue';
import TemplateJsonEditor from './TemplateJsonEditor.vue';
import TemplateInspector from './TemplateInspector.vue';
import TemplatePreviewDialog from './TemplatePreviewDialog.vue';

const props = defineProps<{
  open: boolean;
  draft: TemplateDraft;
  meta: TemplateMeta;
  readonly: boolean;
  isEdit: boolean;
  template: PrintTemplate | null;
  fieldErrors: Record<string, string>;
  formError: string | null;
  modelError: string | null;
  saving: boolean;
  metaDirty?: boolean;
  termsOptions: PrintTerms[];
  termsLoading: boolean;
  printers: ServerPrinter[];
  printersLoading: boolean;
  printersError: string | null;
  companyAssets: CompanyAsset[];
  companyAssetsLoading: boolean;
  companyAssetsError: string | null;
  copyCandidates: PrintTemplate[];
}>();

const emit = defineEmits<{
  close: [];
  save: [];
  'dismiss-error': [];
  'update-meta': [patch: Partial<TemplateMeta>];
  'copy-from': [id: string];
}>();

const TOOLBAR_ZOOM = [0.5, 1, 1.5] as const;

type LeftTab = 'info' | 'blocks' | 'layers';

type InspectorSelection =
  | { kind: 'block'; location: BlockLocation; blockType: string }
  | { kind: 'layer'; id: string }
  | null;

const draft = props.draft;
const { model, layers, selection, activeList, mode, jsonText, jsonError, dirty, canUndo, canRedo, selectedLayerId } =
  draft;

const isReadonly = computed(() => props.readonly);
const isDirty = computed(() => dirty.value || Boolean(props.metaDirty));
const dragController = useBlockDrag();

const leftTab = ref<LeftTab>('info');
const leftOpen = ref(false);
const rightOpen = ref(false);
const zoom = ref<number | 'fit'>('fit');
watch(mode, (next) => {
  if (next === 'json' && leftTab.value !== 'info') {
    leftTab.value = 'info';
  }
});

const previewOpen = ref(false);
const closeConfirm = ref(false);

const editorTitle = computed(() =>
  isReadonly.value ? '查看打印模板' : props.isEdit ? '编辑打印模板' : '新建打印模板',
);

const docTypeLabel = computed(() => printDocTypeLabel(props.meta.docType));
const statusLabel = computed(() => templateStatusLabel(props.meta.status));
const statusTone = computed(() => templateStatusTone(props.meta.status));

const inspectorSelection = computed<InspectorSelection>(() => {
  if (selectedLayerId.value) {
    return { kind: 'layer', id: selectedLayerId.value };
  }
  const location = selection.value;
  if (!location) {
    return null;
  }
  const block = getBlockAt(model.value, location);
  if (!block) {
    return null;
  }
  return {
    kind: 'block',
    location,
    blockType: typeof block.type === 'string' ? block.type : 'text',
  };
});

const selectionLabel = computed(() => {
  if (selectedLayerId.value) {
    return `图层 ${selectedLayerId.value}`;
  }
  const location = selection.value;
  if (!location) {
    return '未选择区块';
  }
  return describeLocation(model.value, location);
});

const blockCount = computed(() => countBlocks(model.value));

/* ------------------------------------------------------------------ */
/* Editor context                                                     */
/* ------------------------------------------------------------------ */

const context: TemplateEditorContext = {
  readonly: isReadonly,
  selection,
  activeList,
  drag: dragController.drag,
  target: dragController.target,
  model,
  layers,
  getModel: () => model.value,
  getLayers: () => layers.value,
  select: (next) => {
    draft.select(next);
  },
  setActiveList: (path) => {
    draft.setActiveList(path);
  },
  insertBlock: (type, path, index) => {
    if (!isReadonly.value) {
      draft.insertBlock(type, path, index);
    }
  },
  moveBlock: (from, path, index) => {
    if (!isReadonly.value) {
      draft.moveBlock(from, path, index);
    }
  },
  updateBlock: (location, patch, coalesceKey) => {
    if (!isReadonly.value) {
      draft.updateBlock(location, patch, coalesceKey);
    }
  },
  deleteBlock: (location) => {
    if (!isReadonly.value) {
      draft.deleteBlock(location);
    }
  },
  updateLayerLive: (layer) => {
    if (!isReadonly.value) {
      draft.updateLayerLive(layer);
    }
  },
  beginLayerEdit: (layerId) => {
    if (!isReadonly.value) {
      draft.beginLayerEdit(layerId);
    }
  },
  commitLayerEdit: () => {
    if (!isReadonly.value) {
      draft.commitLayerEdit();
    }
  },
  cancelLayerEdit: () => {
    if (!isReadonly.value) {
      draft.cancelLayerEdit();
    }
  },
  replaceLayers: (next) => {
    if (!isReadonly.value) {
      draft.replaceLayers(next);
    }
  },
};

provideTemplateEditorContext(context);

/* ------------------------------------------------------------------ */
/* Inspector bridge                                                   */
/* ------------------------------------------------------------------ */

function onUpdateBlock(
  location: BlockLocation,
  patch: BlockRecord,
  coalesceKey?: string,
): void {
  draft.updateBlock(location, patch, coalesceKey);
}

function onDeleteBlock(location: BlockLocation): void {
  draft.deleteBlock(location);
}

function onMoveBlock(location: BlockLocation, delta: number): void {
  const list = getBlockList(model.value, location.path);
  const target = location.index + delta;
  if (target < 0 || target >= list.length) {
    return;
  }
  draft.moveBlock(location, location.path, target);
}

function onSelectList(path: BlockListPath): void {
  draft.setActiveList(path);
}

function onReplaceBlock(location: BlockLocation, block: BlockRecord): void {
  draft.replaceBlock(location, block);
}

function onUpdateLayer(id: string, patch: Partial<PrintLayer>): void {
  draft.updateLayer(id, patch, `layer:${id}`);
}

function onDeleteLayer(id: string): void {
  draft.removeLayer(id);
}

function onUpdatePage(patch: Record<string, unknown>): void {
  draft.updatePage(patch);
}

function onUpdateTheme(patch: Record<string, unknown>): void {
  draft.updateTheme(patch);
}

function onSelectLayer(id: string): void {
  draft.selectLayer(id);
}

/* ------------------------------------------------------------------ */
/* Toolbar actions                                                    */
/* ------------------------------------------------------------------ */

function setMode(next: 'visual' | 'json'): void {
  if (mode.value === next) {
    return;
  }
  draft.setMode(next);
}

function requestSave(): void {
  if (isReadonly.value || props.saving) {
    return;
  }
  emit('save');
}

function requestClose(): void {
  if (isDirty.value) {
    closeConfirm.value = true;
    return;
  }
  emit('close');
}

function discardAndClose(): void {
  closeConfirm.value = false;
  emit('close');
}

/* ------------------------------------------------------------------ */
/* Shortcuts                                                          */
/* ------------------------------------------------------------------ */

function isTypingTarget(target: EventTarget | null): boolean {
  const element = target as HTMLElement | null;
  if (!element) {
    return false;
  }
  const tag = element.tagName;
  return (
    tag === 'INPUT' ||
    tag === 'TEXTAREA' ||
    tag === 'SELECT' ||
    element.isContentEditable
  );
}

function blockTypeOf(block: BlockRecord | undefined): BlockType | null {
  if (!block || typeof block.type !== 'string') {
    return null;
  }
  return block.type as BlockType;
}

function parentTypeOfList(listPath: BlockListPath): BlockType | null {
  if (listPath.length === 0) {
    return null;
  }
  const last = listPath[listPath.length - 1];
  const container = getBlockAt(model.value, {
    path: listPath.slice(0, -1),
    index: last.blockIndex,
  });
  return blockTypeOf(container);
}

function moveSelection(key: string): void {
  if (isReadonly.value) {
    return;
  }
  const location = selection.value;
  if (!location) {
    return;
  }
  const type = blockTypeOf(getBlockAt(model.value, location));
  if (!type) {
    return;
  }
  const list = getBlockList(model.value, location.path);

  if (key === 'ArrowUp') {
    if (location.index > 0) {
      draft.moveBlock(location, location.path, location.index - 1);
    }
    return;
  }
  if (key === 'ArrowDown') {
    if (location.index < list.length - 1) {
      draft.moveBlock(location, location.path, location.index + 1);
    }
    return;
  }
  if (key === 'ArrowLeft') {
    if (location.path.length === 0) {
      return;
    }
    const last = location.path[location.path.length - 1];
    const targetPath = location.path.slice(0, -1);
    if (!canContain(parentTypeOfList(targetPath), type, targetPath.length + 1)) {
      return;
    }
    draft.moveBlock(location, targetPath, last.blockIndex + 1);
    return;
  }
  if (key === 'ArrowRight') {
    if (location.index === 0) {
      return;
    }
    const previous = blockTypeOf(list[location.index - 1]);
    if (!previous) {
      return;
    }
    if (previous === 'row') {
      const childPath: BlockListPath = [
        ...location.path,
        { blockIndex: location.index - 1, via: 'column', columnIndex: 0 },
      ];
      if (!canContain('row', type, location.path.length + 2)) {
        return;
      }
      draft.moveBlock(location, childPath, getBlockList(model.value, childPath).length);
      return;
    }
    if (
      previous === 'header' ||
      previous === 'body' ||
      previous === 'footer' ||
      previous === 'column'
    ) {
      const childPath: BlockListPath = [
        ...location.path,
        { blockIndex: location.index - 1, via: 'blocks' },
      ];
      if (!canContain(previous, type, location.path.length + 2)) {
        return;
      }
      draft.moveBlock(location, childPath, getBlockList(model.value, childPath).length);
    }
  }
}

function handleDelete(): boolean {
  if (isReadonly.value) {
    return false;
  }
  if (selectedLayerId.value) {
    draft.removeLayer(selectedLayerId.value);
    return true;
  }
  if (selection.value) {
    draft.deleteBlock(selection.value);
    return true;
  }
  return false;
}

function onKeydown(event: KeyboardEvent): void {
  if (isTypingTarget(event.target)) {
    return;
  }
  const mod = event.ctrlKey || event.metaKey;

  if (event.key === 'Escape') {
    event.preventDefault();
    if (previewOpen.value) {
      previewOpen.value = false;
    } else if (closeConfirm.value) {
      closeConfirm.value = false;
    } else {
      requestClose();
    }
    return;
  }

  if (mod && !event.altKey && event.key.toLowerCase() === 's') {
    event.preventDefault();
    requestSave();
    return;
  }
  if (mod && !event.altKey && event.key.toLowerCase() === 'z') {
    event.preventDefault();
    if (event.shiftKey) {
      draft.redoEdit();
    } else {
      draft.undoEdit();
    }
    return;
  }
  if (mod && !event.altKey && event.key.toLowerCase() === 'y') {
    event.preventDefault();
    draft.redoEdit();
    return;
  }

  if (
    !mod &&
    !event.altKey &&
    (event.key === 'Delete' || event.key === 'Backspace')
  ) {
    if (handleDelete()) {
      event.preventDefault();
    }
    return;
  }

  if (
    event.altKey &&
    (event.key === 'ArrowUp' ||
      event.key === 'ArrowDown' ||
      event.key === 'ArrowLeft' ||
      event.key === 'ArrowRight')
  ) {
    event.preventDefault();
    moveSelection(event.key);
  }
}

let previousOverflow = '';

onMounted(() => {
  if (typeof document !== 'undefined') {
    previousOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
  }
  if (typeof window !== 'undefined') {
    window.addEventListener('keydown', onKeydown);
  }
});

onBeforeUnmount(() => {
  if (typeof document !== 'undefined') {
    document.body.style.overflow = previousOverflow;
  }
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', onKeydown);
  }
});
</script>

<template>
  <div class="template-editor-shell" role="dialog" aria-modal="true" aria-label="打印模板编辑器">
    <header class="editor-toolbar">
      <div class="toolbar-identity">
        <button
          type="button"
          class="pane-toggle"
          :aria-expanded="leftOpen"
          @click="leftOpen = !leftOpen"
        >
          面板
        </button>
        <div class="toolbar-title">
          <h1>{{ editorTitle }}</h1>
          <p class="toolbar-sub">
            <span v-if="meta.code" class="code">{{ meta.code }}</span>
            <span>{{ docTypeLabel }}</span>
            <span class="status-pill" :class="`status-pill--${statusTone}`">
              {{ statusLabel }}
            </span>
            <span v-if="template" class="version">v{{ template.current_version }}</span>
            <span v-if="isDirty" class="dirty-flag">未保存</span>
          </p>
        </div>
      </div>

      <div class="toolbar-modes" role="tablist" aria-label="编辑模式">
        <button
          type="button"
          role="tab"
          :aria-selected="mode === 'visual'"
          :class="{ 'is-active': mode === 'visual' }"
          @click="setMode('visual')"
        >
          可视化
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="mode === 'json'"
          :class="{ 'is-active': mode === 'json' }"
          @click="setMode('json')"
        >
          JSON
        </button>
      </div>

      <div class="toolbar-actions">
        <div class="toolbar-group">
          <button
            type="button"
            class="icon-button"
            title="撤销（Ctrl/⌘+Z）"
            :disabled="!canUndo || isReadonly"
            @click="draft.undoEdit()"
          >
            撤销
          </button>
          <button
            type="button"
            class="icon-button"
            title="重做（Ctrl/⌘+Shift+Z）"
            :disabled="!canRedo || isReadonly"
            @click="draft.redoEdit()"
          >
            重做
          </button>
        </div>

        <div v-if="mode === 'visual'" class="toolbar-group zoom-group">
          <button
            v-for="option in TOOLBAR_ZOOM"
            :key="option"
            type="button"
            class="icon-button"
            :class="{ 'is-active': zoom === option }"
            @click="zoom = option"
          >
            {{ Math.round(option * 100) }}%
          </button>
          <button
            type="button"
            class="icon-button"
            :class="{ 'is-active': zoom === 'fit' }"
            @click="zoom = 'fit'"
          >
            适应
          </button>
        </div>

        <button type="button" class="ghost-button small-button" @click="previewOpen = true">
          预览
        </button>
        <button
          v-if="!isReadonly"
          type="button"
          class="primary-button small-button"
          :disabled="saving"
          @click="requestSave"
        >
          {{ saving ? '保存中…' : '保存模板' }}
        </button>
        <button type="button" class="ghost-button small-button" @click="requestClose">
          关闭
        </button>
        <button
          type="button"
          class="pane-toggle"
          :aria-expanded="rightOpen"
          @click="rightOpen = !rightOpen"
        >
          属性
        </button>
      </div>
    </header>

    <p v-if="formError || modelError" class="editor-alert" role="alert">
      <span>{{ formError || modelError }}</span>
      <button type="button" class="alert-close" aria-label="关闭提示" @click="emit('dismiss-error')">
        ×
      </button>
    </p>

    <div class="editor-body">
      <aside class="editor-pane editor-pane--left" :class="{ 'is-open': leftOpen }">
        <div class="pane-tabs" role="tablist" aria-label="左侧面板">
          <button
            type="button"
            role="tab"
            :aria-selected="leftTab === 'info'"
            :class="{ 'is-active': leftTab === 'info' }"
            @click="leftTab = 'info'"
          >
            模板信息
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="leftTab === 'blocks'"
            :class="{ 'is-active': leftTab === 'blocks' }"
            :disabled="mode === 'json'"
            @click="leftTab = 'blocks'"
          >
            区块
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="leftTab === 'layers'"
            :class="{ 'is-active': leftTab === 'layers' }"
            :disabled="mode === 'json'"
            @click="leftTab = 'layers'"
          >
            图层
          </button>
        </div>
        <div class="pane-scroll">
          <TemplateInfoPanel
            v-if="leftTab === 'info'"
            :meta="meta"
            :readonly="isReadonly"
            :is-edit="isEdit"
            :field-errors="fieldErrors"
            :terms-options="termsOptions"
            :terms-loading="termsLoading"
            :printers="printers"
            :printers-loading="printersLoading"
            :printers-error="printersError"
            :copy-candidates="copyCandidates"
            @update-meta="emit('update-meta', $event)"
            @copy-from="emit('copy-from', $event)"
          />
          <BlockPalette
            v-else-if="leftTab === 'blocks'"
            :drag-controller="dragController"
          />
          <LayersPanel
            v-else
            :layers="[...layers]"
            :readonly="isReadonly"
            :company-assets="companyAssets"
            :company-assets-loading="companyAssetsLoading"
            :company-assets-error="companyAssetsError"
            :selected-id="selectedLayerId"
            :page="model.page"
            @update:layers="draft.replaceLayers($event)"
            @select="draft.selectLayer($event)"
          />
        </div>
      </aside>

      <main class="editor-canvas">
        <TemplateCanvas
          v-if="mode === 'visual'"
          :zoom="zoom"
          :readonly="isReadonly"
          :selected-layer-id="selectedLayerId"
          :company-assets="companyAssets"
          :company-assets-loading="companyAssetsLoading"
          :show-zoom-controls="false"
          @update:zoom="zoom = $event"
          @select-layer="draft.selectLayer($event)"
        />
        <TemplateJsonEditor
          v-else
          :model-value="jsonText"
          :error="jsonError"
          :readonly="isReadonly"
          @update:model-value="jsonText = $event"
          @format="draft.formatJson()"
        />
      </main>

      <aside class="editor-pane editor-pane--right" :class="{ 'is-open': rightOpen }">
        <div class="pane-heading">
          <span>属性</span>
          <span class="pane-subheading">{{ inspectorSelection ? '已选择' : '未选择' }}</span>
        </div>
        <div class="pane-scroll">
          <TemplateInspector
            v-if="mode === 'visual'"
            :model="model"
            :selection="inspectorSelection"
            :layers="[...layers]"
            :readonly="isReadonly"
            :company-assets="companyAssets"
            @update-block="onUpdateBlock"
            @delete-block="onDeleteBlock"
            @move-block="onMoveBlock"
            @select-list="onSelectList"
            @replace-block="onReplaceBlock"
            @update-layer="onUpdateLayer"
            @delete-layer="onDeleteLayer"
            @update-page="onUpdatePage"
            @update-theme="onUpdateTheme"
            @select-layer="onSelectLayer"
          />
          <div v-else class="json-mode-hint">
            <strong>JSON 高级模式</strong>
            <p>请直接在画布区域的模板 JSON 中编辑；切回“可视化”后可使用区块库与属性面板。</p>
            <p class="json-mode-hint__note">JSON 中的 <code>layers</code> 优先；未写 layers 时保留当前图层表。</p>
          </div>
        </div>
      </aside>
    </div>

    <footer class="editor-status">
      <span class="status-selection">{{ selectionLabel }}</span>
      <span>{{ blockCount }} 区块</span>
      <span>{{ layers.length }} 图层</span>
      <span class="status-dirty" :class="{ 'is-dirty': isDirty }">
        {{ isDirty ? '有未保存的更改' : '已保存' }}
      </span>
      <span class="status-hint">
        Ctrl/⌘+S 保存 · Ctrl/⌘+Z 撤销 · Alt+方向键 移动 · Delete 删除
      </span>
    </footer>

    <TemplatePreviewDialog
      :open="previewOpen"
      :template="template"
      @close="previewOpen = false"
    />

    <div v-if="closeConfirm" class="confirm-mask" @click.self="closeConfirm = false">
      <div class="confirm-card" role="dialog" aria-modal="true" aria-label="确认关闭">
        <h3>放弃未保存的更改？</h3>
        <p>当前模板有尚未保存的修改，关闭后这些修改将丢失。</p>
        <div class="confirm-actions">
          <button type="button" class="ghost-button" @click="closeConfirm = false">
            继续编辑
          </button>
          <button type="button" class="danger-button" @click="discardAndClose">
            放弃并关闭
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.template-editor-shell {
  position: fixed;
  inset: 0;
  z-index: 2600;
  display: flex;
  height: 100dvh;
  flex-direction: column;
  background: var(--paper);
  color: var(--ink);
}

.editor-toolbar {
  display: flex;
  min-height: 58px;
  align-items: center;
  gap: 14px;
  padding: 6px 14px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-raised);
  box-shadow: 0 1px 0 rgba(15, 23, 42, 0.02);
}

.toolbar-identity {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 8px;
}

.toolbar-title {
  min-width: 0;
}

.toolbar-title h1 {
  margin: 0;
  color: var(--ink-strong);
  font-size: 0.94rem;
  font-weight: 680;
  white-space: nowrap;
}

.toolbar-sub {
  display: flex;
  align-items: center;
  gap: 7px;
  margin: 2px 0 0;
  color: var(--ink-faint);
  font-size: 0.58rem;
}

.toolbar-sub .code {
  color: var(--ink-muted);
  font-family: var(--font-mono);
}

.status-pill {
  padding: 0 6px;
  border-radius: 999px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-size: 0.54rem;
}

.status-pill--ok {
  background: var(--success-wash);
  color: var(--success);
}

.status-pill--warn {
  background: var(--warning-wash);
  color: var(--warning);
}

.version {
  font-family: var(--font-mono);
}

.dirty-flag {
  padding: 0 6px;
  border-radius: 999px;
  background: var(--warning-wash);
  color: var(--warning);
  font-size: 0.54rem;
  font-weight: 650;
}

.toolbar-modes {
  display: flex;
  gap: 2px;
  padding: 2px;
  border: 1px solid var(--line);
  border-radius: 7px;
  background: var(--surface-muted);
}

.toolbar-modes button {
  padding: 4px 12px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--ink-muted);
  cursor: pointer;
  font-size: 0.68rem;
  font-weight: 600;
}

.toolbar-modes button.is-active {
  background: var(--surface-raised);
  color: var(--forge-orange-deep);
  box-shadow: var(--shadow-sm);
}

.toolbar-actions {
  display: flex;
  margin-left: auto;
  align-items: center;
  gap: 8px;
}

.toolbar-group {
  display: flex;
  gap: 2px;
  padding: 2px;
  border: 1px solid var(--line);
  border-radius: 6px;
}

.icon-button {
  padding: 3px 7px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--ink-muted);
  cursor: pointer;
  font-size: 0.6rem;
}

.icon-button:hover:not(:disabled) {
  background: var(--surface-muted);
  color: var(--forge-orange-deep);
}

.icon-button.is-active {
  background: var(--forge-orange);
  color: var(--ink-inverse);
}

.icon-button:disabled {
  cursor: default;
  opacity: 0.4;
}

.pane-toggle {
  display: none;
  padding: 4px 9px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  background: var(--surface-raised);
  color: var(--ink-muted);
  cursor: pointer;
  font-size: 0.64rem;
}

.editor-alert {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 6px 14px;
  border-bottom: 1px solid rgba(194, 75, 75, 0.24);
  background: var(--danger-wash);
  color: var(--danger);
  font-size: 0.68rem;
}

.alert-close {
  margin-left: auto;
  border: 0;
  background: transparent;
  color: var(--danger);
  cursor: pointer;
  font-size: 0.9rem;
}

.editor-body {
  position: relative;
  display: grid;
  min-height: 0;
  flex: 1;
  grid-template-columns: 316px minmax(0, 1fr) 336px;
}

.editor-pane {
  display: flex;
  min-height: 0;
  flex-direction: column;
  border-right: 1px solid var(--line);
  background: var(--surface-raised);
}

.editor-pane--right {
  border-right: 0;
  border-left: 1px solid var(--line);
}

.pane-tabs {
  display: flex;
  gap: 1px;
  padding: 6px 6px 0;
  border-bottom: 1px solid var(--line);
}

.pane-tabs button {
  flex: 1;
  padding: 6px 4px 7px;
  border: 0;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--ink-faint);
  cursor: pointer;
  font-size: 0.64rem;
  font-weight: 600;
}

.pane-tabs button.is-active {
  border-bottom-color: var(--forge-orange);
  color: var(--forge-orange-deep);
}

.pane-heading {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  padding: 10px 14px;
  border-bottom: 1px solid var(--line);
  color: var(--ink-strong);
  font-size: 0.7rem;
  font-weight: 650;
}

.pane-subheading {
  color: var(--ink-faint);
  font-size: 0.56rem;
  font-weight: 400;
}

.pane-scroll {
  min-height: 0;
  flex: 1;
  overflow-y: auto;
}

.editor-canvas {
  position: relative;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}

.editor-canvas :deep(.json-editor) {
  height: 100%;
}

.editor-status {
  display: flex;
  align-items: center;
  gap: 14px;
  min-height: 26px;
  padding: 0 14px;
  border-top: 1px solid var(--line);
  background: var(--surface-raised);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.54rem;
  letter-spacing: 0.03em;
}

.status-selection {
  overflow: hidden;
  max-width: 320px;
  color: var(--ink-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.status-dirty {
  color: var(--success);
}

.status-dirty.is-dirty {
  color: var(--warning);
}

.status-hint {
  margin-left: auto;
  white-space: nowrap;
}

.confirm-mask {
  position: fixed;
  inset: 0;
  z-index: 2900;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(15, 23, 42, 0.42);
}

.confirm-card {
  width: min(420px, 92vw);
  padding: 22px;
  border-radius: 10px;
  background: var(--surface-raised);
  box-shadow: var(--shadow-lg);
}

.confirm-card h3 {
  margin: 0 0 8px;
  color: var(--ink-strong);
  font-size: 0.96rem;
}

.confirm-card p {
  margin: 0;
  color: var(--ink-muted);
  font-size: 0.72rem;
  line-height: 1.6;
}

.confirm-actions {
  display: flex;
  justify-content: flex-end;
  gap: 9px;
  margin-top: 18px;
}

@media (max-width: 1180px) {
  .editor-body {
    grid-template-columns: minmax(0, 1fr);
  }

  .editor-pane {
    position: absolute;
    top: 0;
    bottom: 0;
    z-index: 30;
    width: min(330px, 88vw);
    border: 1px solid var(--line);
    box-shadow: var(--shadow-lg);
    transition: transform var(--duration-normal) var(--ease-out);
  }

  .editor-pane--left {
    left: 0;
    transform: translateX(-104%);
  }

  .editor-pane--left.is-open {
    transform: translateX(0);
  }

  .editor-pane--right {
    right: 0;
    transform: translateX(104%);
  }

  .editor-pane--right.is-open {
    transform: translateX(0);
  }

  .pane-toggle {
    display: inline-flex;
  }

  .status-hint {
    display: none;
  }
}

@media (max-width: 760px) {
  .editor-toolbar {
    flex-wrap: wrap;
    gap: 6px;
  }

  .toolbar-actions {
    width: 100%;
    margin-left: 0;
    overflow-x: auto;
  }

  .zoom-group {
    display: none;
  }
}
.json-mode-hint {
  padding: 16px;
  color: var(--ink-muted);
  font-size: 0.7rem;
  line-height: 1.7;
}

.json-mode-hint strong {
  color: var(--ink-strong);
}

.json-mode-hint__note {
  color: var(--ink-faint);
  font-size: 0.64rem;
}

</style>
