<script setup lang="ts">
/**
 * Compact template metadata form shown in the editor's left pane. It owns no
 * state: every change is emitted to `TemplateDrawer.vue` through `update-meta`,
 * preserving the drawer's existing validation and save behavior.
 */

import {
  PRINT_DOC_TYPE_OPTIONS,
  TEMPLATE_STATUS_OPTIONS,
  printerDisplayName,
} from '../printingModel';
import type { TemplateMeta } from './useTemplateDraft';
import type { PrintTemplate, PrintTerms, ServerPrinter } from '@/api/types';

const props = defineProps<{
  meta: TemplateMeta;
  readonly: boolean;
  isEdit: boolean;
  fieldErrors: Record<string, string>;
  termsOptions: PrintTerms[];
  termsLoading: boolean;
  printers: ServerPrinter[];
  printersLoading: boolean;
  printersError: string | null;
  copyCandidates: PrintTemplate[];
}>();

const emit = defineEmits<{
  'update-meta': [patch: Partial<TemplateMeta>];
  'copy-from': [id: string];
}>();

const TERMS_CONTENT_VAR = '{{terms.content}}';

type TextKey = 'code' | 'name' | 'changeNote';
type ChoiceKey = 'docType' | 'status' | 'termsId' | 'defaultPrinter';

function onText(key: TextKey, event: Event): void {
  emit('update-meta', {
    [key]: (event.target as HTMLInputElement).value,
  } as Partial<TemplateMeta>);
}

function onChoice(key: ChoiceKey, event: Event): void {
  emit('update-meta', {
    [key]: (event.target as HTMLSelectElement).value,
  } as Partial<TemplateMeta>);
}

function onDefault(event: Event): void {
  emit('update-meta', {
    isDefault: (event.target as HTMLInputElement).checked,
  });
}

function onCopyFrom(event: Event): void {
  const id = (event.target as HTMLSelectElement).value;
  emit('update-meta', { copyFromId: id });
  if (id) {
    emit('copy-from', id);
  }
}
</script>

<template>
  <div class="info-panel">
    <p v-if="readonly" class="info-readonly">只读模式：仅可查看与预览。</p>

    <div class="info-fields">
      <label class="form-field">
        <span>模板代码 <em>*</em></span>
        <input
          :value="meta.code"
          :disabled="isEdit || readonly"
          maxlength="64"
          placeholder="如 SALES_ORDER"
          @input="onText('code', $event)"
        />
        <small v-if="fieldErrors.code" class="form-error">{{ fieldErrors.code }}</small>
      </label>

      <label class="form-field">
        <span>模板名称 <em>*</em></span>
        <input
          :value="meta.name"
          :disabled="readonly"
          maxlength="128"
          placeholder="如 销售订单（标准）"
          @input="onText('name', $event)"
        />
        <small v-if="fieldErrors.name" class="form-error">{{ fieldErrors.name }}</small>
      </label>

      <label class="form-field">
        <span>单据类型 <em>*</em></span>
        <select
          :value="meta.docType"
          :disabled="isEdit || readonly"
          @change="onChoice('docType', $event)"
        >
          <option value="">请选择</option>
          <option
            v-for="option in PRINT_DOC_TYPE_OPTIONS"
            :key="option.value"
            :value="option.value"
          >
            {{ option.label }}
          </option>
        </select>
        <small v-if="fieldErrors.docType" class="form-error">
          {{ fieldErrors.docType }}
        </small>
      </label>

      <label class="form-field">
        <span>状态</span>
        <select
          :value="meta.status"
          :disabled="readonly"
          @change="onChoice('status', $event)"
        >
          <option
            v-for="option in TEMPLATE_STATUS_OPTIONS"
            :key="option.value"
            :value="option.value"
          >
            {{ option.label }}
          </option>
        </select>
      </label>

      <label class="form-field">
        <span>条款模板</span>
        <select
          :value="meta.termsId"
          :disabled="readonly || termsLoading"
          @change="onChoice('termsId', $event)"
        >
          <option value="">不绑定条款</option>
          <option v-for="terms in termsOptions" :key="terms.id" :value="terms.id">
            {{ terms.name }}（{{ terms.code }}）
          </option>
        </select>
        <small class="form-hint">
          文本区块可用 <code>{{ TERMS_CONTENT_VAR }}</code> 输出条款内容。
        </small>
      </label>

      <label class="form-field">
        <span>默认打印机</span>
        <select
          :value="meta.defaultPrinter"
          :disabled="readonly || printersLoading"
          @change="onChoice('defaultPrinter', $event)"
        >
          <option value="">服务器默认打印机</option>
          <option v-for="printer in printers" :key="printer.name" :value="printer.name">
            {{ printerDisplayName(printer.name) }}{{ printer.is_default ? ' · 默认' : '' }}
          </option>
        </select>
        <small class="form-hint">
          提交打印任务未指定打印机时使用此打印机；留空使用服务器默认。
        </small>
        <small v-if="printersError" class="form-error">{{ printersError }}</small>
      </label>

      <label class="form-check">
        <input
          :checked="meta.isDefault"
          type="checkbox"
          :disabled="readonly"
          @change="onDefault"
        />
        设为该单据类型的默认模板（仅启用状态生效）
      </label>

      <label v-if="!readonly" class="form-field">
        <span>变更说明</span>
        <input
          :value="meta.changeNote"
          maxlength="200"
          placeholder="可选，写入版本快照"
          @input="onText('changeNote', $event)"
        />
      </label>

      <label
        v-if="!isEdit && !readonly && copyCandidates.length > 0"
        class="form-field"
      >
        <span>从现有模板复制</span>
        <select :value="meta.copyFromId" @change="onCopyFrom">
          <option value="">不复制</option>
          <option v-for="item in copyCandidates" :key="item.id" :value="item.id">
            {{ item.name }} · v{{ item.current_version }}
          </option>
        </select>
        <small class="form-hint">复制会重置当前草稿的模型与图层，元数据保持不变。</small>
      </label>
    </div>
  </div>
</template>

<style scoped>
.info-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px 14px 20px;
}

.info-readonly {
  margin: 0;
  padding: 6px 8px;
  border-radius: 4px;
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-size: 0.62rem;
}

.info-fields {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.info-fields code {
  padding: 0 3px;
  border-radius: 3px;
  background: var(--surface-muted);
  font-family: var(--font-mono);
  font-size: 0.58rem;
}

.info-fields :deep(.form-field input),
.info-fields :deep(.form-field select) {
  height: 32px;
  font-size: 0.74rem;
}

.info-fields :deep(.form-field > span) {
  font-size: 0.66rem;
}
</style>
