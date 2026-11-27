<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import ReceiptLinesEditor from './ReceiptLinesEditor.vue';
import { useReceiptEditor } from './useReceiptEditor';
import { useCapabilitiesStore } from '@/stores/capabilities';
import {
  documentStatusLabel,
  documentStatusTone,
} from './documentModel';
import type { DocumentTransition } from '@/api/client';
import type { Partner, Warehouse } from '@/api/types';

const capabilities = useCapabilitiesStore();
const editor = useReceiptEditor();
const {
  form,
  metadata,
  products,
  loading,
  loadError,
  optionsError,
  saving,
  busyAction,
  formError,
  validationErrors,
  fieldErrors,
  notice,
  noticeTone,
  conflict,
  priceMasked,
  editable,
  supplierOptions,
  warehouseOptions,
  title,
  subtitle,
  load,
  setLines,
  saveDraft,
  runTransition,
  reload,
  dismissNotice,
  dismissConflict,
  metaLabel,
} = editor;

const pendingAction = ref<DocumentTransition | null>(null);

const canCreate = computed(() =>
  capabilities.can('purchasing.purchase_receipt.create'),
);
const canEdit = computed(() =>
  capabilities.can('purchasing.purchase_receipt.edit'),
);
const canApprove = computed(() =>
  capabilities.can('purchasing.purchase_receipt.approve'),
);
const canVoid = computed(() =>
  capabilities.can('purchasing.purchase_receipt.void'),
);

const status = computed(() => form.value.status);
const isCreate = computed(() => !form.value.id);
const canSave = computed(() => {
  if (!editable.value) {
    return false;
  }
  return isCreate.value ? canCreate.value : canEdit.value;
});
const showSubmit = computed(
  () => status.value === 'DRAFT' && Boolean(form.value.id) && canEdit.value,
);
const showApprove = computed(
  () => status.value === 'SUBMITTED' && canApprove.value,
);
const showUnapprove = computed(
  () => status.value === 'APPROVED' && canApprove.value,
);
const showVoid = computed(
  () =>
    Boolean(form.value.id) &&
    ['DRAFT', 'SUBMITTED', 'APPROVED'].includes(status.value) &&
    canVoid.value,
);
const busy = computed(() => saving.value || busyAction.value !== null);
const actionInFlight = computed(() => busyAction.value !== null);

const partnerSelectOptions = computed<Partner[]>(() => {
  const options = [...supplierOptions.value];
  if (form.value.partner_id && !options.some((item) => item.id === form.value.partner_id)) {
    options.push({
      id: form.value.partner_id,
      code: '',
      name: '当前供应商',
      partner_type: 'SUPPLIER',
      enabled: true,
      contact: null,
      phone: null,
      address: null,
      tax_no: null,
      bank_name: null,
      bank_account: null,
      credit_limit: '0',
      payment_days: 0,
    });
  }
  return options;
});

const warehouseSelectOptions = computed<Warehouse[]>(() => {
  const options = [...warehouseOptions.value];
  if (
    form.value.warehouse_id &&
    !options.some((item) => item.id === form.value.warehouse_id)
  ) {
    options.push({
      id: form.value.warehouse_id,
      code: '',
      name: '当前仓库',
      address: null,
      is_default: false,
      enabled: true,
    });
  }
  return options;
});

const confirmMessage = computed(() => {
  switch (pendingAction.value) {
    case 'approve':
      return '审核后将写入库存台账，并使单据进入已审核状态。确认审核？';
    case 'unapprove':
      return '反审核将冲销已写入的库存台账，并把单据退回草稿。确认反审核？';
    case 'void':
      return '作废后不可恢复；如果单据已审核，库存会被冲销。确认作废？';
    default:
      return '';
  }
});

onMounted(load);

async function handleSave(): Promise<void> {
  if (!canSave.value) {
    return;
  }
  await saveDraft();
}

function requestAction(action: DocumentTransition): void {
  if (action === 'approve' || action === 'unapprove' || action === 'void') {
    pendingAction.value = action;
    return;
  }
  void runTransition(action);
}

async function confirmAction(): Promise<void> {
  const action = pendingAction.value;
  if (!action) {
    return;
  }
  pendingAction.value = null;
  await runTransition(action);
}

function cancelAction(): void {
  pendingAction.value = null;
}

function fieldError(field: string): string | undefined {
  return fieldErrors.value.find((item) => item.field === field)?.message;
}
</script>

<template>
  <section class="editor-page">
    <PageHeader eyebrow="PURCHASE RECEIPT / DOCUMENT" :title="title" :description="subtitle">
      <template #actions>
        <div class="header-actions">
          <span class="status-pill" :class="documentStatusTone(status)">
            {{ documentStatusLabel(status) }}
          </span>
          <RouterLink to="/documents" class="back-link">← 返回列表</RouterLink>
        </div>
      </template>
    </PageHeader>

    <div v-if="loading" class="state-block">
      <div class="spinner" />
      <strong>正在加载单据</strong>
      <p>读取采购入库明细、供应商、仓库与商品选项。</p>
    </div>

    <div v-else-if="loadError" class="state-block state-block--error">
      <strong>单据加载失败</strong>
      <p>{{ loadError }}</p>
      <div class="state-actions">
        <button type="button" class="ghost-button" @click="load">重新加载</button>
        <RouterLink to="/documents" class="text-link">返回列表</RouterLink>
      </div>
    </div>

    <template v-else>
      <div v-if="optionsError" class="inline-warning">
        <span>部分选项未加载：{{ optionsError }}</span>
        <button type="button" @click="load">重试</button>
      </div>

      <div v-if="formError" class="notice-banner notice-banner--error" role="alert">
        <div>
          <strong>{{ formError }}</strong>
          <ul v-if="validationErrors.length">
            <li v-for="item in validationErrors" :key="item">{{ item }}</li>
          </ul>
          <ul v-else-if="fieldErrors.length">
            <li v-for="item in fieldErrors" :key="`${item.field}-${item.message}`">
              {{ item.field }}：{{ item.message }}
            </li>
          </ul>
        </div>
      </div>

      <div v-if="conflict" class="notice-banner notice-banner--error" role="alert">
        <div>
          <strong>版本冲突 / 状态已变化</strong>
          <span>
            服务端上的单据已被其他操作修改。可以重新加载服务端最新版本，或保留当前本地修改并稍后另存。
          </span>
        </div>
        <div class="conflict-actions">
          <button type="button" @click="reload">重新加载</button>
          <button type="button" @click="dismissConflict">保留本地修改</button>
        </div>
      </div>

      <div
        v-if="notice"
        class="notice-banner"
        :class="{
          'notice-banner--success': noticeTone === 'success',
          'notice-banner--error': noticeTone === 'error',
        }"
        role="status"
      >
        <span>{{ notice }}</span>
        <button type="button" @click="dismissNotice">关闭</button>
      </div>

      <div class="split-layout">
        <div class="editor-main">
          <section class="panel document-sheet">
            <div class="sheet-head">
              <div>
                <p class="eyebrow">HEADER / 表头</p>
                <h2>{{ metadata?.name ?? '采购入库' }}</h2>
              </div>
              <div class="sheet-meta">
                <span class="tag">{{ form.doc_type }}</span>
                <span class="tag">{{ isCreate ? 'NEW' : `v${form.version}` }}</span>
                <span class="mono">{{ form.doc_no || '未编号草稿' }}</span>
              </div>
            </div>

            <div class="form-grid">
              <label class="form-field">
                <span>{{ metaLabel('doc_date', '单据日期') }} <em>*</em></span>
                <input
                  v-model="form.doc_date"
                  type="date"
                  :disabled="!editable"
                />
                <span v-if="fieldError('doc_date')" class="form-error">
                  {{ fieldError('doc_date') }}
                </span>
              </label>

              <label class="form-field">
                <span>{{ metaLabel('partner_id', '供应商') }} <em>*</em></span>
                <select v-model="form.partner_id" :disabled="!editable">
                  <option value="">请选择供应商</option>
                  <option
                    v-for="partner in partnerSelectOptions"
                    :key="partner.id"
                    :value="partner.id"
                  >
                    {{ partner.code ? `${partner.code} · ` : '' }}{{ partner.name }}{{
                      partner.enabled ? '' : '（停用）'
                    }}
                  </option>
                </select>
                <span v-if="fieldError('partner_id')" class="form-error">
                  {{ fieldError('partner_id') }}
                </span>
              </label>

              <label class="form-field">
                <span>{{ metaLabel('warehouse_id', '仓库') }} <em>*</em></span>
                <select v-model="form.warehouse_id" :disabled="!editable">
                  <option value="">请选择仓库</option>
                  <option
                    v-for="warehouse in warehouseSelectOptions"
                    :key="warehouse.id"
                    :value="warehouse.id"
                  >
                    {{ warehouse.code ? `${warehouse.code} · ` : '' }}{{ warehouse.name }}
                  </option>
                </select>
                <span v-if="fieldError('warehouse_id')" class="form-error">
                  {{ fieldError('warehouse_id') }}
                </span>
              </label>

              <label class="form-field form-field--full">
                <span>{{ metaLabel('remark', '备注') }}</span>
                <textarea
                  v-model="form.remark"
                  :disabled="!editable"
                  rows="2"
                  maxlength="1000"
                />
              </label>
            </div>
          </section>

          <section class="panel lines-panel">
            <div class="lines-head">
              <div>
                <p class="eyebrow">LINES / 明细</p>
                <h2>明细行 <span class="mono">{{ form.lines.length }}</span></h2>
              </div>
              <span v-if="priceMasked" class="policy-badge">单价 / 金额已屏蔽</span>
            </div>

            <ReceiptLinesEditor
              :lines="form.lines"
              :products="products"
              :disabled="!editable"
              :price-masked="priceMasked"
              :doc-type="form.doc_type"
              @update:lines="setLines"
            />
          </section>
        </div>

        <aside class="split-side">
          <section class="panel side-card">
            <p class="eyebrow">ACTIONS</p>
            <div class="action-stack">
              <button
                v-if="canSave"
                type="button"
                class="primary-button"
                :disabled="busy"
                @click="handleSave"
              >
                {{ saving ? '保存中…' : '保存草稿' }}
              </button>
              <p v-else-if="editable" class="action-note">当前账号无保存权限。</p>

              <button
                v-if="showSubmit"
                type="button"
                class="ghost-button"
                :disabled="busy"
                @click="requestAction('submit')"
              >
                {{ busyAction === 'submit' ? '提交中…' : '提交审核' }}
              </button>
              <p v-else-if="status === 'DRAFT' && !form.id" class="action-note">
                保存草稿后可提交。
              </p>

              <button
                v-if="showApprove"
                type="button"
                class="primary-button"
                :disabled="busy"
                @click="requestAction('approve')"
              >
                {{ busyAction === 'approve' ? '审核中…' : '审核通过' }}
              </button>
              <button
                v-if="showUnapprove"
                type="button"
                class="ghost-button"
                :disabled="busy"
                @click="requestAction('unapprove')"
              >
                {{ busyAction === 'unapprove' ? '处理中…' : '反审核' }}
              </button>
              <button
                v-if="showVoid"
                type="button"
                class="danger-button"
                :disabled="busy"
                @click="requestAction('void')"
              >
                {{ busyAction === 'void' ? '作废中…' : '作废单据' }}
              </button>

              <p v-if="!editable && !showApprove && !showUnapprove && !showVoid" class="action-note">
                当前状态下没有可执行动作。
              </p>
            </div>
          </section>

          <section class="panel side-card">
            <p class="eyebrow">DOCUMENT</p>
            <dl class="summary-list">
              <div>
                <dt>单据号</dt>
                <dd>{{ form.doc_no || '—' }}</dd>
              </div>
              <div>
                <dt>状态</dt>
                <dd>{{ documentStatusLabel(status) }}</dd>
              </div>
              <div>
                <dt>版本</dt>
                <dd>v{{ form.version }}</dd>
              </div>
              <div>
                <dt>明细行</dt>
                <dd>{{ form.lines.length }}</dd>
              </div>
              <div>
                <dt>库存影响</dt>
                <dd>{{ metadata?.inventory_effect ?? 'IN' }}</dd>
              </div>
            </dl>
          </section>

          <section class="policy-note">
            <span class="policy-note__mark">POLICY</span>
            <p>
              价格、成本与合计始终由服务端投影。被屏蔽的字段不会把明文带到客户端；
              保存与审核仍以服务端校验和库存记账为准。
            </p>
          </section>
        </aside>
      </div>
    </template>

    <div v-if="pendingAction" class="confirm-scrim" role="presentation">
      <div class="confirm-dialog" role="alertdialog" aria-modal="true">
        <p class="eyebrow">CONFIRM</p>
        <h3>{{ confirmMessage }}</h3>
        <div class="confirm-actions">
          <button type="button" class="ghost-button" :disabled="actionInFlight" @click="cancelAction">
            取消
          </button>
          <button
            type="button"
            :class="pendingAction === 'void' ? 'danger-button' : 'primary-button'"
            :disabled="actionInFlight"
            @click="confirmAction"
          >
            确认
          </button>
        </div>
      </div>
    </div>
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

.editor-main {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 16px;
}

.document-sheet {
  padding: clamp(20px, 2.4vw, 28px);
}

.sheet-head,
.lines-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 18px;
  margin-bottom: 20px;
}

.sheet-head h2,
.lines-head h2 {
  margin: 5px 0 0;
  color: var(--ink-strong);
  font-size: 1.12rem;
  font-weight: 680;
}

.lines-head h2 span {
  color: var(--ink-faint);
  font-size: 0.8rem;
  font-weight: 500;
}

.sheet-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
  justify-content: flex-end;
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.lines-panel {
  overflow: hidden;
}

.lines-head {
  margin: 0;
  padding: 18px 20px 14px;
}

.action-stack {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 14px;
}

.action-stack .primary-button,
.action-stack .ghost-button,
.action-stack .danger-button {
  width: 100%;
}

.action-note {
  margin: 4px 0 0;
  color: var(--ink-faint);
  font-size: 0.65rem;
  line-height: 1.5;
}

.conflict-actions {
  display: flex;
  gap: 12px;
  white-space: nowrap;
}

.policy-note {
  padding: 15px;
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
  font-size: 0.67rem;
  line-height: 1.6;
}

.confirm-scrim {
  position: fixed;
  inset: 0;
  z-index: 80;
  display: grid;
  background: rgba(20, 26, 31, 0.42);
  backdrop-filter: blur(2px);
  place-items: center;
}

.confirm-dialog {
  width: min(440px, calc(100vw - 40px));
  padding: 24px;
  border-radius: var(--radius-lg);
  background: var(--surface);
  box-shadow: var(--shadow-lg);
}

.confirm-dialog h3 {
  margin: 8px 0 20px;
  color: var(--ink-strong);
  font-size: 0.95rem;
  font-weight: 620;
  line-height: 1.55;
}

.confirm-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}

@media (max-width: 720px) {
  .sheet-head {
    flex-direction: column;
  }

  .sheet-meta {
    justify-content: flex-start;
  }
}
</style>
