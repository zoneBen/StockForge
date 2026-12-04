import { computed, ref } from 'vue';

/**
 * Only real version/state conflicts should replace the editor with the
 * "reload / keep local" panel. Inventory shortages and downstream blockers are
 * ordinary business errors even though they share HTTP 409.
 */
function isDocumentConflict(code: string): boolean {
  return code === 'VERSION_CONFLICT' || code === 'INVALID_STATE';
}
import { useRoute, useRouter } from 'vue-router';
import {
  createDocument,
  getDocument,
  getDocumentType,
  listDocuments,
  listPartners,
  listProducts,
  listUserOptions,
  listWarehouses,
  transitionDocument,
  updateDocument,
  type DocumentTransition,
} from '@/api/client';
import { listFinanceAccounts } from '@/api/finance';
import type {
  DocumentDetail,
  DocumentSummary,
  DocumentType,
  FieldError,
  FinanceAccount,
  Partner,
  Product,
  UserOption,
  Warehouse,
} from '@/api/types';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { todayIso } from '@/utils/date';
import { describeError } from '@/utils/errors';
import {
  documentBehavior,
  documentTypeLabel,
  isSourceUsable,
  partnerMatchesKind,
  permissionForDocType,
  policyResourceForDocType,
} from './documentModel';
import {
  emptyDocumentForm,
  mapDocumentToForm,
  sourceLinesToFormLines,
  toDocumentInput,
  validateDocumentForm,
} from './documentForm';
import type {
  DocumentFormModel,
  DocumentLineModel,
} from './documentForm';

type NoticeTone = 'info' | 'success' | 'error';

const ACTION_LABELS: Record<DocumentTransition, string> = {
  submit: '提交',
  approve: '审核',
  unapprove: '反审核',
  void: '作废',
};

export function useDocumentEditor() {
  const route = useRoute();
  const router = useRouter();
  const capabilities = useCapabilitiesStore();

  const docType = computed(() => {
    const value = route.params.docType;
    return typeof value === 'string' && value
      ? value.toUpperCase()
      : 'PURCHASE_RECEIPT';
  });
  const documentId = computed(() => {
    const value = route.params.documentId;
    return typeof value === 'string' && value ? value : null;
  });
  const isCreate = computed(() => !documentId.value);
  const behavior = computed(() => documentBehavior(docType.value));

  const form = ref<DocumentFormModel>(emptyDocumentForm(docType.value));
  const metadata = ref<DocumentType | null>(null);
  const partners = ref<Partner[]>([]);
  const warehouses = ref<Warehouse[]>([]);
  const products = ref<Product[]>([]);
  const userOptions = ref<UserOption[]>([]);
  const accounts = ref<FinanceAccount[]>([]);

  const sourceDocument = ref<DocumentDetail | null>(null);
  const sourceCandidates = ref<DocumentSummary[]>([]);
  const sourceLoading = ref(false);
  const sourceError = ref<string | null>(null);

  const loading = ref(true);
  const loadError = ref<string | null>(null);
  const optionsError = ref<string | null>(null);

  const saving = ref(false);
  const busyAction = ref<DocumentTransition | null>(null);
  const formError = ref<string | null>(null);
  const validationErrors = ref<string[]>([]);
  const fieldErrors = ref<FieldError[]>([]);
  const warnings = ref<string[]>([]);
  const notice = ref<string | null>(null);
  const noticeTone = ref<NoticeTone>('info');
  const conflict = ref(false);

  const pricePolicyResource = computed(() =>
    policyResourceForDocType(form.value.doc_type || docType.value),
  );
  const priceMasked = computed(
    () =>
      (behavior.value?.priced ?? true) &&
      capabilities.fieldPolicy(pricePolicyResource.value, 'unit_price') !== 'VISIBLE',
  );
  const editable = computed(
    () => isCreate.value || form.value.status === 'DRAFT',
  );
  const canCreate = computed(() =>
    capabilities.can(permissionForDocType(docType.value, 'create')),
  );
  const canEdit = computed(() =>
    capabilities.can(permissionForDocType(docType.value, 'edit')),
  );
  const canApprove = computed(() =>
    capabilities.can(permissionForDocType(docType.value, 'approve')),
  );
  const canVoid = computed(() =>
    capabilities.can(permissionForDocType(docType.value, 'void')),
  );

  const partnerOptions = computed(() => {
    const kind = behavior.value?.partnerKind ?? null;
    if (!kind) {
      return [];
    }
    return partners.value.filter((partner) =>
      partnerMatchesKind(partner.partner_type, kind),
    );
  });
  const warehouseOptions = computed(() =>
    [...warehouses.value].sort((left, right) => {
      if (left.is_default === right.is_default) {
        return left.code.localeCompare(right.code);
      }
      return left.is_default ? -1 : 1;
    }),
  );
  const canViewAccounts = computed(() =>
    capabilities.can('finance.account.view'),
  );
  const accountOptions = computed(() =>
    accounts.value
      .filter((account) => account.enabled)
      .sort((left, right) => left.name.localeCompare(right.name)),
  );
  const sourceOptions = computed(() => {
    const selectedPartner = form.value.partner_id;
    return sourceCandidates.value.filter((candidate) => {
      // Warehouse is copied from the source on selection, so filtering by the
      // current (possibly default) warehouse would hide valid orders.
      if (selectedPartner && candidate.partner?.id !== selectedPartner) {
        return false;
      }
      return true;
    });
  });

  const title = computed(() => {
    const label = metadata.value?.name ?? documentTypeLabel(docType.value);
    if (isCreate.value) {
      return `新建${label}`;
    }
    return form.value.doc_no || label;
  });
  const subtitle = computed(() => {
    if (isCreate.value) {
      return '填写表头与明细后保存草稿。数量、单价与投影金额以服务端校验为准。';
    }
    return `${form.value.doc_no} · 版本 v${form.value.version} · ${statusLabel(form.value.status)}`;
  });
  const sourceLabel = computed(() =>
    documentTypeLabel(behavior.value?.sourceType ?? null),
  );

  async function load(): Promise<void> {
    loading.value = true;
    loadError.value = null;
    optionsError.value = null;
    formError.value = null;
    validationErrors.value = [];
    fieldErrors.value = [];
    warnings.value = [];
    notice.value = null;
    conflict.value = false;
    sourceError.value = null;
    sourceDocument.value = null;

    if (!behavior.value) {
      loadError.value = `不支持的单据类型：${docType.value}`;
      loading.value = false;
      return;
    }

    try {
      const [
        metaResult,
        partnerResult,
        warehouseResult,
        productResult,
        userOptionResult,
      ] = await Promise.allSettled([
        getDocumentType(docType.value),
        listPartners({ page: 1, pageSize: 200 }),
        listWarehouses({ page: 1, pageSize: 200 }),
        listProducts({ enabled: true, page: 1, pageSize: 200 }),
        listUserOptions(),
      ]);

      metadata.value = metaResult.status === 'fulfilled' ? metaResult.value : null;
      // Metadata requires meta.document_type.view; warehouse users fall back to
      // local labels. It is not an error for the editor.
      const optionErrors: string[] = [];
      if (partnerResult.status === 'fulfilled') {
        partners.value = partnerResult.value.items;
      } else if (behavior.value.partnerKind) {
        optionErrors.push(`往来单位：${describeError(partnerResult.reason).message}`);
      }
      if (warehouseResult.status === 'fulfilled') {
        warehouses.value = warehouseResult.value.items;
      } else {
        optionErrors.push(`仓库：${describeError(warehouseResult.reason).message}`);
      }
      if (productResult.status === 'fulfilled') {
        products.value = productResult.value.items;
      } else {
        optionErrors.push(`商品：${describeError(productResult.reason).message}`);
      }
      // People pickers are optional: failure leaves empty lists and does not
      // block the editor, since the server applies its own defaults.
      userOptions.value =
        userOptionResult.status === 'fulfilled' ? userOptionResult.value : [];
      if (behavior.value.retail && canViewAccounts.value) {
        try {
          const accountResult = await listFinanceAccounts({
            enabled: true,
            page: 1,
            pageSize: 200,
          });
          accounts.value = accountResult.items;
        } catch {
          accounts.value = [];
        }
      } else {
        accounts.value = [];
      }
      optionsError.value = optionErrors.length ? optionErrors.join('；') : null;

      if (documentId.value) {
        const detail = await getDocument(documentId.value);
        if (detail.doc_type !== docType.value) {
          throw new Error(`当前单据类型 ${detail.doc_type} 与路由 ${docType.value} 不一致`);
        }
        const source = detail.source_doc_id
          ? await loadSourceDocument(detail.source_doc_id)
          : null;
        form.value = mapDocumentToForm(detail, {
          priceMasked: priceMasked.value,
          products: products.value,
          sourceDocument: source,
        });
      } else {
        form.value = emptyDocumentForm(docType.value, {
          docDate: todayIso(),
          warehouseId: defaultWarehouseId(),
        });
      }

      if (behavior.value.sourceType) {
        await loadSourceCandidates();
        const preselect = route.query.source;
        if (isCreate.value && typeof preselect === 'string' && preselect.trim()) {
          // "生成出库" from an order opens the create editor with ?source=<id>.
          await applySourceDocument(preselect.trim());
        }
      }
    } catch (error: unknown) {
      loadError.value = describeError(error).message;
    } finally {
      loading.value = false;
    }
  }

  function defaultWarehouseId(): string {
    const rawDefault = metadata.value?.defaults?.warehouse_id;
    const defaultFromMetadata =
      typeof rawDefault === 'string' ? rawDefault : '';
    if (
      defaultFromMetadata &&
      warehouses.value.some((warehouse) => warehouse.id === defaultFromMetadata)
    ) {
      return defaultFromMetadata;
    }
    const enabled = warehouses.value.filter((warehouse) => warehouse.enabled);
    return (
      enabled.find((warehouse) => warehouse.is_default)?.id ??
      enabled[0]?.id ??
      warehouses.value[0]?.id ??
      ''
    );
  }

  async function loadSourceDocument(sourceId: string): Promise<DocumentDetail> {
    const source = await getDocument(sourceId);
    sourceDocument.value = source;
    return source;
  }

  async function loadSourceCandidates(): Promise<void> {
    const sourceType = behavior.value?.sourceType;
    if (!sourceType) {
      sourceCandidates.value = [];
      return;
    }
    sourceLoading.value = true;
    sourceError.value = null;
    try {
      const result = await listDocuments({
        docType: sourceType,
        page: 1,
        pageSize: 200,
      });
      sourceCandidates.value = result.items.filter((item) =>
        isSourceUsable(item.status),
      );
    } catch (error: unknown) {
      sourceError.value = describeError(error).message;
      sourceCandidates.value = [];
    } finally {
      sourceLoading.value = false;
    }
  }

  function setLines(lines: DocumentLineModel[]): void {
    form.value = { ...form.value, lines };
  }

  function markChanged(): void {
    notice.value = null;
  }

  async function applySourceDocument(id: string): Promise<void> {
    if (!id) {
      clearSource();
      return;
    }
    sourceLoading.value = true;
    sourceError.value = null;
    try {
      const detail = await getDocument(id);
      const expected = behavior.value?.sourceType;
      if (expected && detail.doc_type !== expected) {
        throw new Error(`源单必须是${documentTypeLabel(expected)}`);
      }
      const lines = sourceLinesToFormLines(detail, form.value.doc_type, {
        products: products.value,
        priceMasked: priceMasked.value,
      });
      if (lines.length === 0) {
        sourceError.value = '该源单没有可用的剩余数量';
        return;
      }
      sourceDocument.value = detail;
      form.value = {
        ...form.value,
        source_doc_id: detail.id,
        source_doc_no: detail.doc_no,
        source_partner_id: detail.partner?.id ?? '',
        source_warehouse_id: detail.warehouse?.id ?? '',
        partner_id: detail.partner?.id ?? form.value.partner_id,
        warehouse_id: detail.warehouse?.id ?? form.value.warehouse_id,
        lines,
      };
      notice.value = `已从 ${detail.doc_no} 带出 ${lines.length} 行剩余数量`;
      noticeTone.value = 'info';
    } catch (error: unknown) {
      sourceError.value = describeError(error).message;
    } finally {
      sourceLoading.value = false;
    }
  }

  function clearSource(): void {
    sourceDocument.value = null;
    sourceError.value = null;
    form.value = {
      ...form.value,
      source_doc_id: '',
      source_doc_no: '',
      source_partner_id: '',
      source_warehouse_id: '',
      lines: form.value.lines.length
        ? form.value.lines.map((line) => ({
            ...line,
            source_line_id: '',
            source_ordered: '',
            source_fulfilled: '',
            source_returned: '',
          }))
        : form.value.lines,
    };
  }

  async function saveDraft(): Promise<boolean> {
    if (saving.value) {
      return false;
    }
    formError.value = null;
    validationErrors.value = validateDocumentForm(form.value);
    fieldErrors.value = [];
    conflict.value = false;
    if (validationErrors.value.length) {
      formError.value = '请先修正校验问题';
      return false;
    }

    saving.value = true;
    try {
      const input = toDocumentInput(form.value);
      let saved: DocumentDetail;
      if (isCreate.value) {
        saved = await createDocument(input);
      } else {
        const id = form.value.id ?? '';
        const updated = await updateDocument(id, input);
        // Re-read so the next save carries the optimistic-lock version the
        // server persisted (the update response can lag a version).
        try {
          saved = await getDocument(id);
        } catch {
          saved = { ...updated, version: form.value.version + 1 };
        }
      }
      const created = isCreate.value;
      await applySaved(saved);
      notice.value = created ? '草稿已创建' : '草稿已保存';
      noticeTone.value = 'success';
      if (created) {
        await router.replace({
          name: 'document-edit',
          params: { docType: saved.doc_type, documentId: saved.id },
        });
      }
      return true;
    } catch (error: unknown) {
      const described = describeError(error);
      formError.value = described.message;
      fieldErrors.value = described.fields;
      conflict.value = isDocumentConflict(described.code);
      return false;
    } finally {
      saving.value = false;
    }
  }

  async function runTransition(action: DocumentTransition): Promise<boolean> {
    if (!form.value.id || busyAction.value) {
      return false;
    }
    busyAction.value = action;
    formError.value = null;
    fieldErrors.value = [];
    warnings.value = [];
    conflict.value = false;
    try {
      const saved = await transitionDocument(form.value.id, action);
      await applySaved(saved);
      notice.value = `${ACTION_LABELS[action]}成功`;
      noticeTone.value = 'success';
      return true;
    } catch (error: unknown) {
      const described = describeError(error);
      formError.value = described.message;
      fieldErrors.value = described.fields;
      conflict.value = isDocumentConflict(described.code);
      return false;
    } finally {
      busyAction.value = null;
    }
  }

  async function reload(): Promise<void> {
    if (!form.value.id) {
      return;
    }
    formError.value = null;
    try {
      const detail = await getDocument(form.value.id);
      await applyServer(detail);
      conflict.value = false;
      notice.value = '已重新加载服务端最新版本';
      noticeTone.value = 'info';
    } catch (error: unknown) {
      formError.value = describeError(error).message;
    }
  }

  /**
   * Applies a write/transition response. Masked roles lose the server-side
   * price on the way back, so keep the values the user just entered instead of
   * forcing a blind re-entry on the next save.
   */
  async function applySaved(detail: DocumentDetail): Promise<void> {
    const localLines = form.value.lines;
    const source = detail.source_doc_id
      ? await loadSourceDocument(detail.source_doc_id).catch(() => null)
      : null;
    const mapped = mapDocumentToForm(detail, {
      priceMasked: priceMasked.value,
      products: products.value,
      sourceDocument: source,
    });
    if (priceMasked.value) {
      mapped.lines = mapped.lines.map((line, index) => {
        const local = localLines[index];
        if (
          local &&
          local.product_id === line.product_id &&
          local.unit_price.trim()
        ) {
          return {
            ...line,
            unit_price: local.unit_price,
            hasMaskedPrice: false,
          };
        }
        return line;
      });
    }
    form.value = mapped;
    warnings.value = detail.warnings ?? [];
    if (source) {
      sourceDocument.value = source;
    }
  }

  /** Explicit reload: discard local input and show the server projection. */
  async function applyServer(detail: DocumentDetail): Promise<void> {
    const source = detail.source_doc_id
      ? await loadSourceDocument(detail.source_doc_id).catch(() => null)
      : null;
    form.value = mapDocumentToForm(detail, {
      priceMasked: priceMasked.value,
      products: products.value,
      sourceDocument: source,
    });
    warnings.value = detail.warnings ?? [];
  }

  function dismissNotice(): void {
    notice.value = null;
  }

  function dismissConflict(): void {
    conflict.value = false;
  }

  function dismissWarnings(): void {
    warnings.value = [];
  }

  function metaLabel(key: string, fallback: string): string {
    const fields = [
      ...(metadata.value?.header_fields ?? []),
      ...(metadata.value?.line_fields ?? []),
      ...(metadata.value?.custom_fields ?? []),
    ];
    return fields.find((field) => field.key === key)?.label ?? fallback;
  }

  return {
    docType,
    documentId,
    isCreate,
    behavior,
    form,
    metadata,
    partners,
    warehouses,
    products,
    userOptions,
    accounts,
    sourceDocument,
    sourceCandidates,
    sourceLoading,
    sourceError,
    loading,
    loadError,
    optionsError,
    saving,
    busyAction,
    formError,
    validationErrors,
    fieldErrors,
    warnings,
    notice,
    noticeTone,
    conflict,
    priceMasked,
    editable,
    canCreate,
    canEdit,
    canApprove,
    canVoid,
    partnerOptions,
    warehouseOptions,
    accountOptions,
    canViewAccounts,
    sourceOptions,
    title,
    subtitle,
    sourceLabel,
    pricePolicyResource,
    load,
    setLines,
    markChanged,
    applySourceDocument,
    clearSource,
    loadSourceCandidates,
    saveDraft,
    runTransition,
    reload,
    dismissNotice,
    dismissConflict,
    dismissWarnings,
    metaLabel,
  };
}

function statusLabel(status: string): string {
  const labels: Record<string, string> = {
    DRAFT: '草稿',
    SUBMITTED: '待审核',
    APPROVED: '已审核',
    VOID: '已作废',
  };
  return labels[status] ?? status;
}
