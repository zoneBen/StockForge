<script setup lang="ts">
/**
 * Template editor orchestrator. It keeps the original public props/emits,
 * owns metadata and server calls (create/update, terms, printers, company
 * assets) and hands visual editing to the full-screen `TemplateEditorShell`.
 */

import { computed, reactive, ref, watch } from 'vue';
import { errorMessage } from '@/api/client';
import {
  createPrintTemplate,
  listPrinters,
  listPrintTerms,
  updatePrintTemplate,
} from '@/api/printing';
import {
  listCompanyAssets,
  type CompanyAsset,
} from '@/api/companyAssets';
import { blankTemplateModel } from './printingModel';
import TemplateEditorShell from './editor/TemplateEditorShell.vue';
import {
  useTemplateDraft,
  type TemplateMeta,
} from './editor/useTemplateDraft';
import type {
  PrintTerms,
  PrintTemplate,
  ServerPrinter,
} from '@/api/types';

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
const metaBaseline = ref('');

const draft = useTemplateDraft();
const meta = reactive<TemplateMeta>({
  code: '',
  name: '',
  docType: '',
  status: 'ACTIVE',
  isDefault: false,
  changeNote: '',
  termsId: '',
  defaultPrinter: '',
  copyFromId: '',
});

const termsOptions = ref<PrintTerms[]>([]);
const termsLoading = ref(false);

const printers = ref<ServerPrinter[]>([]);
const printersLoading = ref(false);
const printersError = ref<string | null>(null);

const companyAssets = ref<CompanyAsset[]>([]);
const companyAssetsLoading = ref(false);
const companyAssetsError = ref<string | null>(null);

const saving = ref(false);
const formError = ref<string | null>(null);
const fieldErrors = ref<Record<string, string>>({});
const modelError = ref<string | null>(null);

const copyCandidates = computed(() =>
  props.templates.filter(
    (item) => item.id !== props.template?.id && item.doc_type === meta.docType,
  ),
);

watch(
  () => props.open,
  (open) => {
    if (!open) {
      return;
    }
    const template = props.template;
    meta.code = template?.code ?? '';
    meta.name = template?.name ?? '';
    meta.docType = template?.doc_type ?? props.defaultDocType ?? '';
    meta.status = template?.status ?? 'ACTIVE';
    meta.isDefault = template?.is_default ?? false;
    meta.changeNote = '';
    meta.copyFromId = '';
    meta.termsId = template?.terms_id ?? '';
    meta.defaultPrinter = template?.default_printer ?? '';
    metaBaseline.value = persistedMeta();

    draft.open(
      (template?.model ?? blankTemplateModel()) as Record<string, unknown>,
    );

    formError.value = null;
    fieldErrors.value = {};
    modelError.value = null;
    saving.value = false;

    void loadTerms();
    void loadCompanyAssets();
    void loadPrinters();
  },
  { immediate: true },
);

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

function persistedMeta(): string {
  const { copyFromId: _copyFromId, ...rest } = meta;
  return JSON.stringify(rest);
}

const metaDirty = computed(() => metaBaseline.value !== '' && persistedMeta() !== metaBaseline.value);

function applyMetaPatch(patch: Partial<TemplateMeta>): void {
  Object.assign(meta, patch);
}

function handleCopyFrom(id: string): void {
  meta.copyFromId = id;
  const source = props.templates.find((item) => item.id === id);
  if (!source) {
    return;
  }
  draft.copyFrom(source.model as Record<string, unknown>);
  modelError.value = null;
}

function clearErrors(): void {
  formError.value = null;
  modelError.value = null;
}

async function save(): Promise<void> {
  if (saving.value || props.readonly) {
    return;
  }
  formError.value = null;
  fieldErrors.value = {};

  if (!meta.name.trim()) {
    fieldErrors.value.name = '请填写模板名称';
  }
  if (!isEdit.value && !meta.code.trim()) {
    fieldErrors.value.code = '请填写模板代码';
  }
  if (!meta.docType) {
    fieldErrors.value.docType = '请选择单据类型';
  }

  const built = draft.buildSaveModel();
  modelError.value = built.error;
  if (!built.model) {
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
        name: meta.name.trim(),
        status: meta.status,
        is_default: meta.isDefault,
        model: built.model as PrintTemplate['model'],
        terms_id: meta.termsId,
        default_printer: meta.defaultPrinter.trim(),
        change_note: meta.changeNote.trim() || undefined,
      });
    } else {
      saved = await createPrintTemplate({
        code: meta.code.trim(),
        name: meta.name.trim(),
        doc_type: meta.docType,
        status: meta.status,
        is_default: meta.isDefault,
        model: built.model as PrintTemplate['model'],
        terms_id: meta.termsId || undefined,
        default_printer: meta.defaultPrinter.trim() || undefined,
        change_note: meta.changeNote.trim() || undefined,
      });
    }
    draft.markSaved(saved.model as Record<string, unknown>);
    metaBaseline.value = persistedMeta();
    emit('saved', saved);
  } catch (error: unknown) {
    formError.value = errorMessage(error);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <Teleport to="body">
    <TemplateEditorShell
      v-if="open"
      :open="open"
      :draft="draft"
      :meta="meta"
      :readonly="Boolean(readonly)"
      :is-edit="isEdit"
      :template="template"
      :field-errors="fieldErrors"
      :form-error="formError"
      :model-error="modelError"
      :saving="saving"
      :meta-dirty="metaDirty"
      :terms-options="termsOptions"
      :terms-loading="termsLoading"
      :printers="printers"
      :printers-loading="printersLoading"
      :printers-error="printersError"
      :company-assets="companyAssets"
      :company-assets-loading="companyAssetsLoading"
      :company-assets-error="companyAssetsError"
      :copy-candidates="copyCandidates"
      @close="emit('close')"
      @save="save"
      @dismiss-error="clearErrors"
      @update-meta="applyMetaPatch"
      @copy-from="handleCopyFrom"
    />
  </Teleport>
</template>
