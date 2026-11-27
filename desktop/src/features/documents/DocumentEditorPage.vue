<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import { Button } from 'ant-design-vue';
import PageHeader from '@/components/PageHeader.vue';
import MetadataField from './MetadataField.vue';
import { errorMessage, getDocumentType } from '@/api/client';
import type {
  DocumentField,
  DocumentFieldValue,
  DocumentType,
} from '@/api/types';

const route = useRoute();

const metadata = ref<DocumentType | null>(null);
const headerValues = ref<Record<string, DocumentFieldValue>>({});
const lineValues = ref<Record<string, DocumentFieldValue>[]>([]);
const loading = ref(true);
const loadError = ref<string | null>(null);
const dirty = ref(false);
const actionNotice = ref<string | null>(null);

const docType = computed(() => {
  const value = route.params.docType;
  return typeof value === 'string' ? value : '';
});
const documentId = computed(() => {
  const value = route.params.documentId;
  return typeof value === 'string' ? value : null;
});
const isCreate = computed(() => !documentId.value);
const title = computed(() => metadata.value?.name ?? '单据编辑器');
const headerFields = computed<DocumentField[]>(() => metadata.value?.header_fields ?? []);
const customFields = computed<DocumentField[]>(() => metadata.value?.custom_fields ?? []);
const lineFields = computed<DocumentField[]>(() => metadata.value?.line_fields ?? []);
const lineTableWidth = computed(() =>
  `${Math.max(760, lineFields.value.length * 190 + 90)}px`,
);
const subtitle = computed(() => {
  if (!metadata.value) {
    return '正在读取 document-type 元数据。';
  }
  return `模板 v${metadata.value.schema_version} · 库存影响 ${metadata.value.inventory_effect} · ${
    isCreate.value ? '新建草稿' : `单据 ${documentId.value}`
  }`;
});

const ACTION_LABELS: Record<string, string> = {
  save_draft: '保存草稿',
  submit: '提交',
  approve: '审核',
  unapprove: '反审核',
  void: '作废',
  print: '打印 / 预览',
};

onMounted(load);

async function load(): Promise<void> {
  loading.value = true;
  loadError.value = null;
  actionNotice.value = null;
  if (!docType.value) {
    loadError.value = '路由缺少单据类型（docType）';
    loading.value = false;
    return;
  }

  try {
    const definition = await getDocumentType(docType.value);
    metadata.value = definition;

    const nextHeader: Record<string, DocumentFieldValue> = { ...definition.defaults };
    for (const field of [...definition.header_fields, ...definition.custom_fields]) {
      if (!Object.prototype.hasOwnProperty.call(nextHeader, field.key)) {
        nextHeader[field.key] = null;
      }
    }
    headerValues.value = nextHeader;
    lineValues.value = [emptyLine(definition.line_fields)];
    dirty.value = false;
  } catch (loadFailure: unknown) {
    loadError.value = errorMessage(loadFailure);
  } finally {
    loading.value = false;
  }
}

function emptyLine(fields: DocumentField[]): Record<string, DocumentFieldValue> {
  const line: Record<string, DocumentFieldValue> = {};
  for (const field of fields) {
    line[field.key] = null;
  }
  return line;
}

function updateHeader(key: string, value: DocumentFieldValue): void {
  headerValues.value = { ...headerValues.value, [key]: value };
  markDirty();
}

function updateLine(index: number, key: string, value: DocumentFieldValue): void {
  lineValues.value = lineValues.value.map((line, lineIndex) =>
    lineIndex === index ? { ...line, [key]: value } : line,
  );
  markDirty();
}

function addLine(): void {
  lineValues.value = [...lineValues.value, emptyLine(lineFields.value)];
  markDirty();
}

function removeLine(index: number): void {
  if (lineValues.value.length <= 1) {
    lineValues.value = [emptyLine(lineFields.value)];
  } else {
    lineValues.value = lineValues.value.filter((_, lineIndex) => lineIndex !== index);
  }
  markDirty();
}

function markDirty(): void {
  dirty.value = true;
  actionNotice.value = null;
}

function actionLabel(action: string): string {
  return ACTION_LABELS[action] ?? action;
}

function handleAction(action: string): void {
  actionNotice.value = `${actionLabel(action)}：M0 占位动作。写接口、校验与状态迁移将在服务端契约就绪后接入。`;
}
</script>

<template>
  <section class="editor-page">
    <PageHeader eyebrow="DOCUMENT / METADATA DRIVEN" :title="title" :description="subtitle">
      <template #actions>
        <div class="header-actions">
          <span v-if="dirty" class="status-pill status-pill--warn">未保存</span>
          <RouterLink to="/documents" class="back-link">← 返回单据中心</RouterLink>
        </div>
      </template>
    </PageHeader>

    <div v-if="loading" class="state-block">
      <div class="spinner" />
      <strong>正在读取单据定义</strong>
      <p>从 /api/v1/meta/document-types 获取表头、明细与动作。</p>
    </div>

    <div v-else-if="loadError" class="state-block state-block--error">
      <strong>单据元数据加载失败</strong>
      <p>{{ loadError }}</p>
      <div class="state-actions">
        <Button @click="load">重新加载</Button>
        <RouterLink to="/documents" class="text-link">返回列表</RouterLink>
      </div>
    </div>

    <template v-else-if="metadata">
      <div class="editor-layout">
        <div class="editor-main">
          <section class="panel document-sheet">
            <div class="sheet-head">
              <div>
                <p class="eyebrow">HEADER / 表头</p>
                <h2>{{ metadata.name }}</h2>
              </div>
              <div class="sheet-head__meta">
                <span class="tag">{{ metadata.doc_type }}</span>
                <span class="tag">{{ isCreate ? 'NEW' : 'EDIT' }}</span>
                <span class="mono">{{ isCreate ? '未编号草稿' : documentId }}</span>
              </div>
            </div>

            <div v-if="headerFields.length" class="header-grid">
              <MetadataField
                v-for="field in headerFields"
                :key="field.key"
                :field="field"
                :model-value="headerValues[field.key] ?? null"
                :resource="metadata.doc_type"
                @update:model-value="(value) => updateHeader(field.key, value)"
              />
            </div>
            <p v-else class="inline-empty">该单据没有表头字段。</p>

            <div v-if="customFields.length" class="custom-fields">
              <div class="subhead">
                <span>CUSTOM FIELDS</span>
                <span>{{ customFields.length }}</span>
              </div>
              <div class="header-grid">
                <MetadataField
                  v-for="field in customFields"
                  :key="field.key"
                  :field="field"
                  :model-value="headerValues[field.key] ?? null"
                  :resource="metadata.doc_type"
                  @update:model-value="(value) => updateHeader(field.key, value)"
                />
              </div>
            </div>
          </section>

          <section class="panel lines-panel">
            <div class="lines-head">
              <div>
                <p class="eyebrow">LINES / 明细</p>
                <h2>明细行 <span class="mono">{{ lineValues.length }}</span></h2>
              </div>
              <Button size="small" @click="addLine">+ 新增明细</Button>
            </div>

            <div v-if="lineFields.length" class="line-scroll">
              <div class="line-table" :style="{ minWidth: lineTableWidth }">
                <div class="line-row line-row--head">
                  <span class="line-cell line-cell--index">#</span>
                  <span
                    v-for="field in lineFields"
                    :key="field.key"
                    class="line-cell line-cell--head"
                  >
                    {{ field.label }}
                    <em v-if="field.required">*</em>
                  </span>
                  <span class="line-cell line-cell--action">操作</span>
                </div>

                <div
                  v-for="(line, lineIndex) in lineValues"
                  :key="lineIndex"
                  class="line-row"
                >
                  <span class="line-cell line-cell--index">{{ lineIndex + 1 }}</span>
                  <span
                    v-for="field in lineFields"
                    :key="field.key"
                    class="line-cell"
                  >
                    <MetadataField
                      :field="field"
                      compact
                      :model-value="line[field.key] ?? null"
                      :resource="metadata.doc_type"
                      @update:model-value="(value) => updateLine(lineIndex, field.key, value)"
                    />
                  </span>
                  <span class="line-cell line-cell--action">
                    <button
                      type="button"
                      class="remove-line"
                      :aria-label="`删除第 ${lineIndex + 1} 行`"
                      @click="removeLine(lineIndex)"
                    >
                      移除
                    </button>
                  </span>
                </div>
              </div>
            </div>
            <p v-else class="inline-empty">该单据没有明细字段。</p>

            <div class="lines-foot">
              <span>Enter / Tab 键盘流、商品拾取、扫码与合计校验将在 M1 接入。</span>
              <span class="mono">{{ lineFields.length }} fields / row</span>
            </div>
          </section>
        </div>

        <aside class="editor-side">
          <section class="panel side-card">
            <p class="eyebrow">SCHEMA</p>
            <dl class="meta-list">
              <div>
                <dt>版本</dt>
                <dd>v{{ metadata.schema_version }}</dd>
              </div>
              <div>
                <dt>库存影响</dt>
                <dd>{{ metadata.inventory_effect }}</dd>
              </div>
              <div>
                <dt>字段</dt>
                <dd>{{ headerFields.length }} 表头 / {{ lineFields.length }} 明细</dd>
              </div>
              <div>
                <dt>打印模板</dt>
                <dd>{{ metadata.print?.template_doc_type ?? '—' }}</dd>
              </div>
            </dl>
          </section>

          <section class="panel side-card side-card--actions">
            <p class="eyebrow">ACTIONS</p>
            <div class="action-stack">
              <Button
                v-for="action in metadata.actions"
                :key="action"
                :type="action === 'save_draft' ? 'primary' : 'default'"
                block
                @click="handleAction(action)"
              >
                {{ actionLabel(action) }}
              </Button>
            </div>
            <p class="action-note">
              M0 仅渲染元数据动作，不发送写请求，避免产生伪数据。
            </p>
          </section>

          <section class="policy-note">
            <span class="policy-note__mark">POLICY</span>
            <p>
              价格与成本字段由元数据和服务端字段策略共同裁剪。客户端不会把已屏蔽的
              明文金额用于展示或计算。
            </p>
          </section>
        </aside>
      </div>

      <div v-if="actionNotice" class="action-banner" role="status">
        <span class="action-banner__dot" />
        <span>{{ actionNotice }}</span>
        <button type="button" @click="actionNotice = null">知道了</button>
      </div>
    </template>
  </section>
</template>

<style scoped>
.editor-page {
  width: min(1380px, 100%);
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.back-link {
  color: var(--ink-muted);
  font-size: 0.76rem;
  font-weight: 620;
}

.back-link:hover {
  color: var(--ink-strong);
}

.state-actions {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 14px;
}

.editor-layout {
  display: grid;
  align-items: start;
  gap: 16px;
  grid-template-columns: minmax(0, 1fr) 280px;
}

.editor-main {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 16px;
}

.document-sheet {
  padding: clamp(20px, 2.5vw, 30px);
}

.sheet-head,
.lines-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 20px;
  margin-bottom: 22px;
}

.sheet-head h2,
.lines-head h2 {
  margin: 5px 0 0;
  color: var(--ink-strong);
  font-size: 1.15rem;
  font-weight: 680;
  letter-spacing: -0.02em;
}

.lines-head h2 span {
  color: var(--ink-faint);
  font-size: 0.8rem;
  font-weight: 500;
}

.sheet-head__meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  justify-content: flex-end;
  color: var(--ink-faint);
  font-size: 0.65rem;
}

.header-grid {
  display: grid;
  gap: 18px 16px;
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.custom-fields {
  margin-top: 26px;
  padding-top: 20px;
  border-top: 1px solid var(--line);
}

.subhead {
  display: flex;
  justify-content: space-between;
  margin-bottom: 14px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  letter-spacing: 0.12em;
}

.lines-panel {
  overflow: hidden;
}

.lines-head {
  margin: 0;
  padding: 20px 22px 16px;
}

.line-scroll {
  overflow-x: auto;
  border-top: 1px solid var(--line);
  border-bottom: 1px solid var(--line);
}

.line-table {
  display: flex;
  flex-direction: column;
}

.line-row {
  display: grid;
  grid-auto-columns: minmax(160px, 1fr);
  grid-auto-flow: column;
  border-bottom: 1px solid var(--line);
}

.line-row:last-child {
  border-bottom: 0;
}

.line-row--head {
  background: var(--surface-muted);
}

.line-cell {
  display: flex;
  min-width: 0;
  align-items: center;
  padding: 4px 6px;
  border-right: 1px solid var(--line);
}

.line-cell:last-child {
  border-right: 0;
}

.line-cell--index {
  min-width: 44px;
  max-width: 44px;
  justify-content: center;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
}

.line-cell--head {
  min-height: 38px;
  color: var(--ink-muted);
  font-size: 0.68rem;
  font-weight: 620;
}

.line-cell--head em {
  margin-left: 3px;
  color: var(--forge-orange);
  font-style: normal;
}

.line-cell--action {
  min-width: 68px;
  max-width: 68px;
  justify-content: center;
}

.remove-line {
  border: 0;
  background: transparent;
  color: var(--ink-faint);
  font-size: 0.68rem;
  cursor: pointer;
}

.remove-line:hover {
  color: var(--danger);
}

.lines-foot {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 22px;
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.editor-side {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.side-card {
  padding: 20px;
}

.meta-list {
  display: flex;
  flex-direction: column;
  gap: 0;
  margin: 14px 0 0;
}

.meta-list > div {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  padding: 9px 0;
  border-bottom: 1px solid var(--line);
}

.meta-list > div:last-child {
  border-bottom: 0;
}

.meta-list dt {
  color: var(--ink-faint);
  font-size: 0.68rem;
}

.meta-list dd {
  margin: 0;
  color: var(--ink);
  font-family: var(--font-mono);
  font-size: 0.66rem;
  text-align: right;
}

.action-stack {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 14px;
}

.action-note {
  margin: 13px 0 0;
  color: var(--ink-faint);
  font-size: 0.63rem;
  line-height: 1.5;
}

.policy-note {
  padding: 16px;
  border-left: 2px solid var(--flow-blue);
  border-radius: 0 var(--radius-md) var(--radius-md) 0;
  background: var(--info-wash);
}

.policy-note__mark {
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  font-weight: 700;
  letter-spacing: 0.14em;
}

.policy-note p {
  margin: 7px 0 0;
  color: var(--ink-muted);
  font-size: 0.68rem;
  line-height: 1.6;
}

.inline-empty {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.76rem;
}

.action-banner {
  position: fixed;
  right: 24px;
  bottom: 24px;
  z-index: 30;
  display: flex;
  max-width: min(520px, calc(100vw - 48px));
  align-items: center;
  gap: 10px;
  padding: 12px 14px;
  border: 1px solid rgba(26, 95, 180, 0.2);
  border-radius: var(--radius-md);
  background: var(--info-wash);
  color: var(--ink-muted);
  box-shadow: var(--shadow-md);
  font-size: 0.74rem;
}

.action-banner__dot {
  width: 6px;
  height: 6px;
  flex: 0 0 auto;
  border-radius: 50%;
  background: var(--flow-blue);
}

.action-banner button {
  margin-left: 8px;
  border: 0;
  background: transparent;
  color: var(--flow-blue);
  font-size: 0.7rem;
  font-weight: 650;
  cursor: pointer;
  white-space: nowrap;
}

@media (max-width: 1180px) {
  .editor-layout {
    grid-template-columns: 1fr;
  }

  .editor-side {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .policy-note {
    grid-column: 1 / -1;
  }
}

@media (max-width: 860px) {
  .header-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 620px) {
  .header-grid,
  .editor-side {
    grid-template-columns: 1fr;
  }

  .sheet-head {
    flex-direction: column;
  }

  .sheet-head__meta {
    justify-content: flex-start;
  }
}
</style>
