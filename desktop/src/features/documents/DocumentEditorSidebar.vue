<script setup lang="ts">
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import MoneyText from '@/components/MoneyText.vue';
import {
  documentStatusLabel,
  documentTypeLabel,
  fulfillmentStatusLabel,
  policyResourceForDocType,
} from './documentModel';
import { documentTotals } from './documentForm';
import { formatDate } from '@/utils/date';
import type { DocumentTransition } from '@/api/client';
import type { DocumentDetail, DocumentType } from '@/api/types';
import type { DocumentBehavior } from './documentModel';
import type { DocumentFormModel } from './documentForm';

interface Props {
  form: DocumentFormModel;
  behavior: DocumentBehavior | null;
  metadata: DocumentType | null;
  sourceDocument: DocumentDetail | null;
  inventoryEffect: string;
  canSave: boolean;
  editable: boolean;
  showSubmit: boolean;
  showApprove: boolean;
  showUnapprove: boolean;
  showVoid: boolean;
  busy: boolean;
  saving: boolean;
  busyAction: DocumentTransition | null;
  canPrint?: boolean;
}

const props = defineProps<Props>();

const emit = defineEmits<{
  save: [];
  action: [action: DocumentTransition];
  print: [templateCode?: string];
}>();

const status = computed(() => props.form.status);
const totals = computed(() =>
  documentTotals(props.form.lines, { docType: props.form.doc_type }),
);
const priceResource = computed(() =>
  policyResourceForDocType(props.form.doc_type),
);
const sourceLink = computed(() => {
  const sourceType = props.behavior?.sourceType;
  if (!sourceType || !props.form.source_doc_id) {
    return null;
  }
  return {
    name: 'document-edit',
    params: { docType: sourceType, documentId: props.form.source_doc_id },
  };
});
</script>

<template>
  <aside class="split-side">
    <section class="panel side-card">
      <p class="eyebrow">ACTIONS</p>
      <div class="action-stack">
        <button
          v-if="canSave"
          type="button"
          class="primary-button"
          :disabled="busy"
          @click="emit('save')"
        >
          {{ saving ? '保存中…' : '保存草稿' }}
        </button>
        <p v-else-if="editable" class="action-note">当前账号无保存权限。</p>

        <button
          v-if="showSubmit"
          type="button"
          class="ghost-button"
          :disabled="busy"
          @click="emit('action', 'submit')"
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
          @click="emit('action', 'approve')"
        >
          {{ busyAction === 'approve' ? '审核中…' : '审核通过' }}
        </button>
        <button
          v-if="showUnapprove"
          type="button"
          class="ghost-button"
          :disabled="busy"
          @click="emit('action', 'unapprove')"
        >
          {{ busyAction === 'unapprove' ? '处理中…' : '反审核' }}
        </button>
        <button
          v-if="showVoid"
          type="button"
          class="danger-button"
          :disabled="busy"
          @click="emit('action', 'void')"
        >
          {{ busyAction === 'void' ? '作废中…' : '作废单据' }}
        </button>

        <p
          v-if="!editable && !showApprove && !showUnapprove && !showVoid"
          class="action-note"
        >
          当前状态下没有可执行动作。
        </p>

        <button
          v-if="canPrint"
          type="button"
          class="ghost-button"
          :disabled="busy"
          @click="emit('print')"
        >
          打印 / 预览 PDF
        </button>
        <button
          v-if="canPrint && form.id && form.doc_type === 'SALES_ORDER' && status !== 'VOID'"
          type="button"
          class="ghost-button"
          :disabled="busy"
          @click="emit('print', 'BUILTIN_SALES_CONTRACT')"
        >
          生成销售合同
        </button>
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
          <dt>单据类型</dt>
          <dd>{{ metadata?.name ?? documentTypeLabel(form.doc_type) }}</dd>
        </div>
        <div>
          <dt>状态</dt>
          <dd>{{ documentStatusLabel(status) }}</dd>
        </div>
        <div>
          <dt>操作人</dt>
          <dd>{{ form.creator_name || '—' }}</dd>
        </div>
        <div>
          <dt>审核人</dt>
          <dd>{{ form.approver_name || '—' }}</dd>
        </div>
        <div>
          <dt>销售人员</dt>
          <dd>{{ form.salesperson_name || '—' }}</dd>
        </div>
        <div>
          <dt>出库人员</dt>
          <dd>{{ form.handler_name || '—' }}</dd>
        </div>
        <div v-if="behavior?.retail">
          <dt>收款账户</dt>
          <dd>{{ form.account_name || '自动匹配' }}</dd>
        </div>
        <div v-if="form.fulfillment_status">
          <dt>履约状态</dt>
          <dd>{{ fulfillmentStatusLabel(form.fulfillment_status) }}</dd>
        </div>
        <div v-if="behavior?.sourceType">
          <dt>源单</dt>
          <dd>
            <RouterLink v-if="sourceLink" :to="sourceLink" class="source-link">
              {{ form.source_doc_no || form.source_doc_id }}
            </RouterLink>
            <span v-else>—</span>
          </dd>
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
          <dd>{{ inventoryEffect }}</dd>
        </div>
        <div>
          <dt>数量合计</dt>
          <dd class="mono">{{ totals.totalQty }}</dd>
        </div>
        <div v-if="behavior?.priced">
          <dt>金额合计</dt>
          <dd>
            <MoneyText
              :value="form.id ? form.total_amount : totals.totalAmount"
              :resource="priceResource"
              field="total_amount"
            />
          </dd>
        </div>
        <div v-if="behavior?.partnerKind">
          <dt>往来金额</dt>
          <dd>
            <MoneyText
              :value="form.debt_amount ?? '0'"
              :resource="priceResource"
              field="debt_amount"
            />
          </dd>
        </div>
      </dl>
    </section>

    <section v-if="sourceDocument" class="panel side-card">
      <p class="eyebrow">SOURCE</p>
      <dl class="summary-list">
        <div>
          <dt>源单号</dt>
          <dd class="mono">{{ sourceDocument.doc_no }}</dd>
        </div>
        <div>
          <dt>源单日期</dt>
          <dd>{{ formatDate(sourceDocument.doc_date) }}</dd>
        </div>
        <div>
          <dt>源单状态</dt>
          <dd>{{ documentStatusLabel(sourceDocument.status) }}</dd>
        </div>
        <div>
          <dt>源单履约</dt>
          <dd>{{ fulfillmentStatusLabel(sourceDocument.fulfillment_status) }}</dd>
        </div>
      </dl>
    </section>

    <section class="policy-note">
      <span class="policy-note__mark">字段策略</span>
      <p>
        价格、成本与合计始终由服务端投影。被屏蔽的字段不会把明文带到客户端；
        保存与审核仍以服务端校验和库存记账为准。
      </p>
    </section>
  </aside>
</template>

<style scoped>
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

.source-link {
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.68rem;
  font-weight: 620;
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
</style>
