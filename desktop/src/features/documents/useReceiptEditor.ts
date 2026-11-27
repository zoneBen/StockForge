import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import {
  createDocument,
  getDocument,
  getDocumentType,
  listPartners,
  listProducts,
  listWarehouses,
  transitionDocument,
  updateDocument,
  type DocumentTransition,
} from '@/api/client';
import type {
  DocumentDetail,
  DocumentType,
  FieldError,
  Partner,
  Product,
  Warehouse,
} from '@/api/types';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { todayIso } from '@/utils/date';
import { describeError } from '@/utils/errors';
import {
  PURCHASE_RECEIPT,
  emptyReceiptForm,
  mapDocumentToForm,
  policyResourceForDocType,
  toDocumentInput,
  validateReceiptForm,
} from './documentModel';
import type { ReceiptFormModel, ReceiptLineModel } from './documentModel';

type NoticeTone = 'info' | 'success' | 'error';

const ACTION_LABELS: Record<DocumentTransition, string> = {
  submit: '提交',
  approve: '审核',
  unapprove: '反审核',
  void: '作废',
};

export function useReceiptEditor() {
  const route = useRoute();
  const router = useRouter();
  const capabilities = useCapabilitiesStore();

  const docType = computed(() => {
    const value = route.params.docType;
    return typeof value === 'string' && value
      ? value.toUpperCase()
      : PURCHASE_RECEIPT;
  });
  const documentId = computed(() => {
    const value = route.params.documentId;
    return typeof value === 'string' && value ? value : null;
  });
  const isCreate = computed(() => !documentId.value);

  const form = ref<ReceiptFormModel>(emptyReceiptForm(docType.value));
  const metadata = ref<DocumentType | null>(null);
  const partners = ref<Partner[]>([]);
  const warehouses = ref<Warehouse[]>([]);
  const products = ref<Product[]>([]);

  const loading = ref(true);
  const loadError = ref<string | null>(null);
  const optionsError = ref<string | null>(null);

  const saving = ref(false);
  const busyAction = ref<DocumentTransition | null>(null);
  const formError = ref<string | null>(null);
  const validationErrors = ref<string[]>([]);
  const fieldErrors = ref<FieldError[]>([]);
  const notice = ref<string | null>(null);
  const noticeTone = ref<NoticeTone>('info');
  const conflict = ref(false);

  const pricePolicyResource = computed(() =>
    policyResourceForDocType(form.value.doc_type || docType.value),
  );
  const priceMasked = computed(
    () =>
      capabilities.fieldPolicy(pricePolicyResource.value, 'unit_price') !== 'VISIBLE',
  );
  const editable = computed(
    () => isCreate.value || form.value.status === 'DRAFT',
  );
  const supplierOptions = computed(() =>
    partners.value.filter(
      (partner) =>
        partner.enabled &&
        (partner.partner_type === 'SUPPLIER' || partner.partner_type === 'BOTH'),
    ),
  );
  const warehouseOptions = computed(() =>
    [...warehouses.value].sort((left, right) => {
      if (left.is_default === right.is_default) {
        return left.code.localeCompare(right.code);
      }
      return left.is_default ? -1 : 1;
    }),
  );
  const title = computed(() => {
    if (isCreate.value) {
      return metadata.value?.name ? `新建${metadata.value.name}` : '新建采购入库';
    }
    return form.value.doc_no || '采购入库';
  });
  const subtitle = computed(() => {
    if (isCreate.value) {
      return '填写表头与明细后保存草稿。单价和金额由服务端最终计算与投影。';
    }
    return `${form.value.doc_no} · 版本 v${form.value.version} · ${statusLabel(form.value.status)}`;
  });

  async function load(): Promise<void> {
    loading.value = true;
    loadError.value = null;
    optionsError.value = null;
    formError.value = null;
    validationErrors.value = [];
    fieldErrors.value = [];
    notice.value = null;
    conflict.value = false;

    if (docType.value !== PURCHASE_RECEIPT) {
      loadError.value = 'M1 仅支持采购入库（PURCHASE_RECEIPT）单据。';
      loading.value = false;
      return;
    }

    try {
      const [metaResult, partnerResult, warehouseResult, productResult] =
        await Promise.allSettled([
          getDocumentType(PURCHASE_RECEIPT),
          listPartners({ page: 1, pageSize: 200 }),
          listWarehouses({ page: 1, pageSize: 200 }),
          listProducts({ enabled: true, page: 1, pageSize: 200 }),
        ]);

      metadata.value = metaResult.status === 'fulfilled' ? metaResult.value : null;
      // Metadata requires meta.document_type.view; warehouse users fall back to
      // local labels. It is not an error for the editor.
      const optionErrors: string[] = [];
      if (partnerResult.status === 'fulfilled') {
        partners.value = partnerResult.value.items;
      } else {
        optionErrors.push(`供应商：${describeError(partnerResult.reason).message}`);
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
      optionsError.value = optionErrors.length ? optionErrors.join('；') : null;

      if (documentId.value) {
        const detail = await getDocument(documentId.value);
        if (detail.doc_type !== PURCHASE_RECEIPT) {
          throw new Error('当前单据不是采购入库');
        }
        form.value = mapDocumentToForm(detail, {
          priceMasked: priceMasked.value,
          products: products.value,
        });
      } else {
        form.value = emptyReceiptForm(PURCHASE_RECEIPT, {
          docDate: todayIso(),
          warehouseId: defaultWarehouseId(),
        });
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

  function setLines(lines: ReceiptLineModel[]): void {
    form.value = { ...form.value, lines };
  }

  function markChanged(): void {
    notice.value = null;
  }

  async function saveDraft(): Promise<boolean> {
    if (saving.value) {
      return false;
    }
    formError.value = null;
    validationErrors.value = validateReceiptForm(form.value);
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
        // The M1 update endpoint bumps the DB version but returns the old one.
        // Re-read so the next save carries the correct optimistic-lock version.
        try {
          saved = await getDocument(id);
        } catch {
          saved = { ...updated, version: form.value.version + 1 };
        }
      }
      applySaved(saved);
      notice.value = isCreate.value ? '草稿已创建' : '草稿已保存';
      noticeTone.value = 'success';
      if (isCreate.value) {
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
      conflict.value = described.status === 409;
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
    conflict.value = false;
    try {
      const saved = await transitionDocument(form.value.id, action);
      applySaved(saved);
      notice.value = `${ACTION_LABELS[action]}成功`;
      noticeTone.value = 'success';
      return true;
    } catch (error: unknown) {
      const described = describeError(error);
      formError.value = described.message;
      conflict.value = described.status === 409;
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
      applyServer(detail);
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
  function applySaved(detail: DocumentDetail): void {
    const localLines = form.value.lines;
    const mapped = mapDocumentToForm(detail, {
      priceMasked: priceMasked.value,
      products: products.value,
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
  }

  /** Explicit reload: discard local input and show the server projection. */
  function applyServer(detail: DocumentDetail): void {
    form.value = mapDocumentToForm(detail, {
      priceMasked: priceMasked.value,
      products: products.value,
    });
  }

  function dismissNotice(): void {
    notice.value = null;
  }

  function dismissConflict(): void {
    conflict.value = false;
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
    form,
    metadata,
    partners,
    warehouses,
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
    pricePolicyResource,
    load,
    setLines,
    markChanged,
    saveDraft,
    runTransition,
    reload,
    dismissNotice,
    dismissConflict,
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
