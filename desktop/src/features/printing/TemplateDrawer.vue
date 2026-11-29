<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage } from '@/api/client';
import {
  createPrintTemplate,
  listPrintTerms,
  previewPrintTemplate,
  updatePrintTemplate,
} from '@/api/printing';
import {
  PRINT_DOC_TYPE_OPTIONS,
  TEMPLATE_STATUS_OPTIONS,
  base64ToBytes,
  blankTemplateModel,
  parseTemplateModelJson,
  templateStatusLabel,
} from './printingModel';
import type { PrintSealSpec, PrintTerms, PrintTemplate, PrintTemplateModel } from '@/api/types';

/** pdf.js is only fetched once a preview is actually requested. */
const PdfPreview = defineAsyncComponent(() => import('./PdfPreview.vue'));

const props = defineProps<{
  open: boolean;
  template: PrintTemplate | null;
  templates: PrintTemplate[];
  defaultDocType?: string;
  readonly?: boolean;
}>();

const emit = defineEmits<{
  close: [];
  saved: [template: PrintTemplate];
}>();

const isEdit = computed(() => Boolean(props.template?.id));

const code = ref('');
const name = ref('');
const docType = ref('');
const status = ref('ACTIVE');
const isDefault = ref(false);
const changeNote = ref('');
const modelText = ref('');
const copyFromId = ref('');
const termsId = ref('');
const sealEnabled = ref(false);
const sealPage = ref<'FIRST' | 'LAST' | 'ALL'>('LAST');
const sealX = ref(145);
const sealY = ref(228);
const sealWidth = ref(42);
const sealOpacity = ref(0.9);
const termsOptions = ref<PrintTerms[]>([]);
const termsLoading = ref(false);
const TERMS_CONTENT_VAR = '{{terms.content}}';

const saving = ref(false);
const formError = ref<string | null>(null);
const fieldErrors = ref<Record<string, string>>({});
const modelError = ref<string | null>(null);

const previewing = ref(false);
const previewError = ref<string | null>(null);
const previewBytes = ref<Uint8Array | null>(null);

const copyCandidates = computed(() =>
  props.templates.filter(
    (item) => item.id !== props.template?.id && item.doc_type === docType.value,
  ),
);

watch(
  () => props.open,
  (open) => {
    if (!open) {
      return;
    }
    const template = props.template;
    code.value = template?.code ?? '';
    name.value = template?.name ?? '';
    docType.value = template?.doc_type ?? props.defaultDocType ?? '';
    status.value = template?.status ?? 'ACTIVE';
    isDefault.value = template?.is_default ?? false;
    changeNote.value = '';
    modelText.value = JSON.stringify(
      template?.model ?? blankTemplateModel(),
      null,
      2,
    );
    copyFromId.value = '';
    termsId.value = template?.terms_id ?? '';
    const seal = (template?.model as PrintTemplateModel | undefined)?.seal;
    sealEnabled.value = seal?.enabled ?? false;
    sealPage.value = seal?.page ?? 'LAST';
    sealX.value = seal?.x ?? 145;
    sealY.value = seal?.y ?? 228;
    sealWidth.value = seal?.width ?? 42;
    sealOpacity.value = seal?.opacity ?? 0.9;
    formError.value = null;
    fieldErrors.value = {};
    modelError.value = null;
    previewError.value = null;
    previewBytes.value = null;
    saving.value = false;
    previewing.value = false;
    void loadTerms();
  },
  { immediate: true },
);

async function loadTerms(): Promise<void> {
  termsLoading.value = true;
  try {
    termsOptions.value = await listPrintTerms();
  } catch {
    // The selector is optional; templates without terms still save fine.
    termsOptions.value = [];
  } finally {
    termsLoading.value = false;
  }
}

watch(copyFromId, (id) => {
  const source = props.templates.find((item) => item.id === id);
  if (source) {
    modelText.value = JSON.stringify(source.model, null, 2);
    modelError.value = null;
  }
});

function parseModel(): PrintTemplateModel | null {
  const parsed = parseTemplateModelJson(modelText.value);
  modelError.value = parsed.error;
  if (!parsed.model) {
    return null;
  }
  const seal: PrintSealSpec | undefined = sealEnabled.value
    ? {
        enabled: true,
        page: sealPage.value,
        x: Number(sealX.value) || 0,
        y: Number(sealY.value) || 0,
        width: Number(sealWidth.value) || 40,
        opacity: Number(sealOpacity.value) || 0.9,
      }
    : undefined;
  const model = { ...parsed.model };
  if (seal) {
    model.seal = seal;
  } else {
    delete model.seal;
  }
  return model;
}

async function save(): Promise<void> {
  if (saving.value) {
    return;
  }
  formError.value = null;
  fieldErrors.value = {};

  if (!name.value.trim()) {
    fieldErrors.value.name = '请填写模板名称';
  }
  if (!isEdit.value && !code.value.trim()) {
    fieldErrors.value.code = '请填写模板代码';
  }
  if (!docType.value) {
    fieldErrors.value.docType = '请选择单据类型';
  }
  const model = parseModel();
  if (!model) {
    return;
  }
  if (Object.keys(fieldErrors.value).length > 0) {
    return;
  }

  saving.value = true;
  try {
    let saved: PrintTemplate;
    if (props.template?.id) {
      saved = await updatePrintTemplate(props.template.id, {
        name: name.value.trim(),
        status: status.value,
        is_default: isDefault.value,
        model: model as PrintTemplate['model'],
        terms_id: termsId.value,
        change_note: changeNote.value.trim() || undefined,
      });
    } else {
      saved = await createPrintTemplate({
        code: code.value.trim(),
        name: name.value.trim(),
        doc_type: docType.value,
        status: status.value,
        is_default: isDefault.value,
        model: model as PrintTemplate['model'],
        terms_id: termsId.value || undefined,
        change_note: changeNote.value.trim() || undefined,
      });
    }
    emit('saved', saved);
  } catch (error: unknown) {
    formError.value = errorMessage(error);
  } finally {
    saving.value = false;
  }
}

async function preview(): Promise<void> {
  if (!props.template?.id || previewing.value) {
    return;
  }
  const model = parseModel();
  if (!model) {
    return;
  }
  previewing.value = true;
  previewError.value = null;
  previewBytes.value = null;
  try {
    const output = await previewPrintTemplate(props.template.id, {
      format: 'pdf',
    });
    if (!output.pdf_base64) {
      previewError.value = '服务端未返回 PDF';
      return;
    }
    previewBytes.value = base64ToBytes(output.pdf_base64);
  } catch (error: unknown) {
    previewError.value = errorMessage(error);
  } finally {
    previewing.value = false;
  }
}
</script>

<template>
  <SideDrawer
    :open="open"
    :title="readonly ? '查看打印模板' : isEdit ? '编辑打印模板' : '新建打印模板'"
    eyebrow="TEMPLATE"
    width="min(760px, 96vw)"
    @close="emit('close')"
  >
    <p v-if="formError" class="notice-banner notice-banner--error" role="alert">
      <span>{{ formError }}</span>
      <button type="button" @click="formError = null">关闭</button>
    </p>

    <div class="form-grid">
      <label class="form-field">
        <span>模板代码 <em>*</em></span>
        <input
          v-model="code"
          :disabled="isEdit || readonly"
          maxlength="64"
          placeholder="如 SALES_ORDER"
        />
        <small v-if="fieldErrors.code" class="form-error">{{ fieldErrors.code }}</small>
      </label>
      <label class="form-field">
        <span>模板名称 <em>*</em></span>
        <input
          v-model="name"
          :disabled="readonly"
          maxlength="128"
          placeholder="如 销售订单（标准）"
        />
        <small v-if="fieldErrors.name" class="form-error">{{ fieldErrors.name }}</small>
      </label>
      <label class="form-field">
        <span>单据类型 <em>*</em></span>
        <select v-model="docType" :disabled="isEdit || readonly">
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
        <select v-model="status" :disabled="readonly">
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
        <select v-model="termsId" :disabled="readonly || termsLoading">
          <option value="">不绑定条款</option>
          <option v-for="terms in termsOptions" :key="terms.id" :value="terms.id">
            {{ terms.name }}（{{ terms.code }}）
          </option>
        </select>
        <small class="form-hint">
          模板 JSON 可用 {{ TERMS_CONTENT_VAR }} 输出条款文本。
        </small>
      </label>
      <label class="form-check form-field--full">
        <input v-model="isDefault" type="checkbox" :disabled="readonly" />
        设为该单据类型的默认模板（仅启用状态生效）
      </label>
      <label v-if="!readonly" class="form-field form-field--full">
        <span>变更说明</span>
        <input v-model="changeNote" maxlength="200" placeholder="可选，写入版本快照" />
      </label>
    </div>

    <div class="form-section-title">
      <span>TEMPLATE MODEL · schema_version 1</span>
      <select
        v-if="!isEdit && !readonly && copyCandidates.length > 0"
        v-model="copyFromId"
        class="copy-select"
      >
        <option value="">从现有模板复制…</option>
        <option v-for="item in copyCandidates" :key="item.id" :value="item.id">
          {{ item.name }} · v{{ item.current_version }}
        </option>
      </select>
    </div>

    <label class="form-field">
      <span>模型 JSON</span>
      <textarea
        v-model="modelText"
        class="model-editor"
        spellcheck="false"
        :readonly="readonly"
        placeholder="粘贴 TemplateModel JSON"
      />
      <small v-if="modelError" class="form-error">{{ modelError }}</small>
      <small class="form-hint">
        模型由服务端做完整校验（区块、变量、过滤器、纸张与颜色）。保存后生成新版本快照。
      </small>
    </label>

    <div class="seal-config">
      <div class="form-section-title">
        <span>电子签章</span>
      </div>
      <label class="form-check">
        <input v-model="sealEnabled" type="checkbox" :disabled="readonly" />
        启用电子签章（使用“公司信息”中上传的签章图片）
      </label>
      <div v-if="sealEnabled" class="form-grid seal-grid">
        <label class="form-field">
          <span>盖章页面</span>
          <select v-model="sealPage" :disabled="readonly">
            <option value="LAST">最后一页</option>
            <option value="FIRST">第一页</option>
            <option value="ALL">所有页</option>
          </select>
        </label>
        <label class="form-field">
          <span>水平位置 X（mm）</span>
          <input v-model.number="sealX" type="number" min="0" max="300" step="1" :disabled="readonly" />
        </label>
        <label class="form-field">
          <span>垂直位置 Y（mm）</span>
          <input v-model.number="sealY" type="number" min="0" max="420" step="1" :disabled="readonly" />
        </label>
        <label class="form-field">
          <span>签章宽度（mm）</span>
          <input v-model.number="sealWidth" type="number" min="5" max="120" step="1" :disabled="readonly" />
        </label>
        <label class="form-field">
          <span>不透明度</span>
          <input v-model.number="sealOpacity" type="number" min="0.1" max="1" step="0.05" :disabled="readonly" />
        </label>
      </div>
      <p class="form-hint">
        坐标从纸张左上角计算（含页边距），导出 PDF 与直接打印时由服务端盖到指定页面；A4 纵向常用位置为 X 145 / Y 228 / 宽度 42mm。
      </p>
    </div>

    <div v-if="isEdit" class="template-preview">
      <div class="form-section-title">
        <span>示例预览</span>
        <button
          type="button"
          class="ghost-button small-button"
          :disabled="previewing"
          @click="preview"
        >
          {{ previewing ? '生成中…' : '用样例数据预览' }}
        </button>
      </div>
      <p v-if="previewError" class="form-error">{{ previewError }}</p>
      <p class="form-hint">
        预览使用已保存的模板版本与样例单据上下文；修改模型后请先保存再预览。
      </p>
      <PdfPreview :bytes="previewBytes" />
    </div>

    <template #footer>
      <span class="drawer-foot-note">
        {{ isEdit ? `当前 v${template?.current_version} · ${templateStatusLabel(template?.status)}` : '新建后自动生成 v1' }}
      </span>
      <button type="button" class="ghost-button" :disabled="saving" @click="emit('close')">
        {{ readonly ? '关闭' : '取消' }}
      </button>
      <button
        v-if="!readonly"
        type="button"
        class="primary-button"
        :disabled="saving"
        @click="save"
      >
        {{ saving ? '保存中…' : '保存模板' }}
      </button>
    </template>
  </SideDrawer>
</template>

<style scoped>
.model-editor {
  min-height: 300px;
  font-family: var(--font-mono);
  font-size: 0.7rem;
  line-height: 1.55;
  tab-size: 2;
}

.copy-select {
  height: 28px;
  max-width: 220px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  background: var(--surface-raised);
  color: var(--ink-muted);
  font-family: var(--font-sans);
  font-size: 0.68rem;
}

.template-preview {
  margin-top: 8px;
}

.drawer-foot-note {
  margin-right: auto;
  color: var(--ink-faint);
  font-size: 0.65rem;
}
</style>
