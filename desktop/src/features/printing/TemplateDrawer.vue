<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage } from '@/api/client';
import {
  createPrintTemplate,
  listPrinters,
  listPrintTerms,
  previewPrintTemplate,
  updatePrintTemplate,
} from '@/api/printing';
import {
  listCompanyAssets,
  type CompanyAsset,
} from '@/api/companyAssets';
import {
  PRINT_DOC_TYPE_OPTIONS,
  TEMPLATE_STATUS_OPTIONS,
  base64ToBytes,
  blankTemplateModel,
  parseTemplateModelJson,
  templateStatusLabel,
} from './printingModel';
import TemplateLayerEditor from './TemplateLayerEditor.vue';
import {
  applyLayersToModel,
  extractTemplateLayers,
  readLayers,
  serializeLayer,
  validateLayers,
  type PrintLayer,
} from './templateLayers';
import type {
  PrintTerms,
  PrintTemplate,
  PrintTemplateModel,
  ServerPrinter,
} from '@/api/types';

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
const termsOptions = ref<PrintTerms[]>([]);
const termsLoading = ref(false);
const TERMS_CONTENT_VAR = '{{terms.content}}';

const printers = ref<ServerPrinter[]>([]);
const printersLoading = ref(false);
const printersError = ref<string | null>(null);
const defaultPrinter = ref('');

const companyAssets = ref<CompanyAsset[]>([]);
const companyAssetsLoading = ref(false);
const companyAssetsError = ref<string | null>(null);

/* ------------------------------------------------------------------ */
/* Layer table state (rendering lives in TemplateLayerEditor.vue)     */
/* ------------------------------------------------------------------ */

const layers = ref<PrintLayer[]>([]);
/** Guards the model text -> layer watcher while we write from the table. */
let syncingModelText = false;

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
    const model = (template?.model ?? blankTemplateModel()) as Record<string, unknown>;
    syncingModelText = true;
    modelText.value = JSON.stringify(model, null, 2);
    layers.value = extractTemplateLayers(model);
    void nextTick(() => {
      syncingModelText = false;
    });
    copyFromId.value = '';
    termsId.value = template?.terms_id ?? '';
    defaultPrinter.value = template?.default_printer ?? '';
    formError.value = null;
    fieldErrors.value = {};
    modelError.value = null;
    previewError.value = null;
    previewBytes.value = null;
    saving.value = false;
    previewing.value = false;
    void loadTerms();
    void loadCompanyAssets();
    void loadPrinters();
  },
  { immediate: true },
);

/**
 * Manual JSON edits to `layers` are reflected in the table. Legacy templates
 * without a `layers` key keep the layers migrated when the drawer opened.
 */
watch(modelText, (text) => {
  if (syncingModelText) {
    return;
  }
  const parsed = parseTemplateModelJson(text);
  if (!parsed.model) {
    return;
  }
  if (Array.isArray(parsed.model.layers)) {
    layers.value = readLayers(parsed.model.layers);
  }
});

/** Writes the table back into the raw JSON without removing legacy blocks. */
function syncLayersToModelText(): void {
  const parsed = parseTemplateModelJson(modelText.value);
  if (!parsed.model) {
    modelError.value = parsed.error;
    return;
  }
  const next = { ...parsed.model };
  if (layers.value.length > 0) {
    next.layers = layers.value.map(serializeLayer);
  } else {
    delete next.layers;
  }
  syncingModelText = true;
  modelText.value = JSON.stringify(next, null, 2);
  void nextTick(() => {
    syncingModelText = false;
  });
}

function updateLayers(next: PrintLayer[]): void {
  layers.value = next;
  syncLayersToModelText();
}

watch(copyFromId, (id) => {
  const source = props.templates.find((item) => item.id === id);
  if (source) {
    const sourceModel = source.model as Record<string, unknown>;
    syncingModelText = true;
    modelText.value = JSON.stringify(sourceModel, null, 2);
    layers.value = extractTemplateLayers(sourceModel);
    void nextTick(() => {
      syncingModelText = false;
    });
    modelError.value = null;
  }
});

async function loadPrinters(): Promise<void> {
  printersLoading.value = true;
  printersError.value = null;
  try {
    printers.value = await listPrinters();
  } catch {
    // The selector is optional; syncing server printer names is not required
    // to edit a template.
    printers.value = [];
    printersError.value = '无法读取服务器打印机列表（需要 printing.print.execute 权限）';
  } finally {
    printersLoading.value = false;
  }
}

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

async function loadCompanyAssets(): Promise<void> {
  companyAssetsLoading.value = true;
  companyAssetsError.value = null;
  try {
    companyAssets.value = await listCompanyAssets();
  } catch {
    // Template editing still works without the optional image list; the
    // section explains why the selector is empty instead of failing the form.
    companyAssets.value = [];
    companyAssetsError.value = '无法读取公司打印图片（需要 system.company.view 权限）';
  } finally {
    companyAssetsLoading.value = false;
  }
}

function parseModel(): PrintTemplateModel | null {
  const parsed = parseTemplateModelJson(modelText.value);
  modelError.value = parsed.error;
  if (!parsed.model) {
    return null;
  }
  const layerIssue = validateLayers(layers.value, parsed.model.page);
  if (layerIssue) {
    modelError.value = layerIssue;
    return null;
  }
  return applyLayersToModel(parsed.model, layers.value) as PrintTemplateModel;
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
        default_printer: defaultPrinter.value.trim(),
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
        default_printer: defaultPrinter.value.trim() || undefined,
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
      <label class="form-field">
        <span>默认打印机</span>
        <select
          v-model="defaultPrinter"
          :disabled="readonly || printersLoading"
        >
          <option value="">服务器默认打印机</option>
          <option
            v-for="printer in printers"
            :key="printer.name"
            :value="printer.name"
          >
            {{ printer.name }}{{ printer.is_default ? ' · 默认' : '' }}
          </option>
        </select>
        <small class="form-hint">
          手机/网页端提交的打印任务默认使用此打印机；留空使用服务器默认打印机。
        </small>
        <small v-if="printersError" class="form-error">{{ printersError }}</small>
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

    <TemplateLayerEditor
      :layers="layers"
      :readonly="readonly"
      :company-assets="companyAssets"
      :company-assets-loading="companyAssetsLoading"
      :company-assets-error="companyAssetsError"
      @update:layers="updateLayers"
    />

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
