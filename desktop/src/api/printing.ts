import {
  addQuery,
  paginationQuery,
  requestData,
  requestPage,
} from './client';
import type {
  PaginatedResult,
  PrintBinding,
  PrintBatchResult,
  PrintBindingInput,
  PrintJob,
  PrintJobInput,
  PrintLabelPayload,
  PrintLabelResult,
  PrintLog,
  PrintLogParams,
  PrintPreviewResult,
  PrintRenderPayload,
  PrintRenderResult,
  PrintTemplate,
  PrintTemplateInput,
  PrintTemplateUpdate,
  PrintTerms,
  PrintTermsInput,
  ServerPaperForm,
  ServerPrinter,
} from './types';

const API_PREFIX = '/api/v1';

/* ------------------------------------------------------------------ */
/* Templates                                                          */
/* ------------------------------------------------------------------ */

export async function listPrintTemplates(
  docType?: string,
): Promise<PrintTemplate[]> {
  const query: Record<string, string> = {};
  addQuery(query, 'doc_type', docType);
  return requestData<PrintTemplate[]>({
    method: 'GET',
    path: `${API_PREFIX}/print/templates`,
    query,
  });
}

export async function getPrintTemplate(id: string): Promise<PrintTemplate> {
  return requestData<PrintTemplate>({
    method: 'GET',
    path: `${API_PREFIX}/print/templates/${encodeURIComponent(id)}`,
  });
}

export async function createPrintTemplate(
  input: PrintTemplateInput,
): Promise<PrintTemplate> {
  return requestData<PrintTemplate>({
    method: 'POST',
    path: `${API_PREFIX}/print/templates`,
    body: input,
  });
}

export async function updatePrintTemplate(
  id: string,
  input: PrintTemplateUpdate,
): Promise<PrintTemplate> {
  return requestData<PrintTemplate>({
    method: 'PUT',
    path: `${API_PREFIX}/print/templates/${encodeURIComponent(id)}`,
    body: input,
  });
}

/* ------------------------------------------------------------------ */
/* Terms / clauses                                                    */
/* ------------------------------------------------------------------ */

export async function listPrintTerms(): Promise<PrintTerms[]> {
  return requestData<PrintTerms[]>({
    method: 'GET',
    path: `${API_PREFIX}/print/terms`,
  });
}

export async function createPrintTerms(
  input: PrintTermsInput,
): Promise<PrintTerms> {
  return requestData<PrintTerms>({
    method: 'POST',
    path: `${API_PREFIX}/print/terms`,
    body: input,
  });
}

export async function updatePrintTerms(
  id: string,
  input: Partial<PrintTermsInput>,
): Promise<PrintTerms> {
  return requestData<PrintTerms>({
    method: 'PUT',
    path: `${API_PREFIX}/print/terms/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function deletePrintTerms(id: string): Promise<void> {
  await requestData<unknown>({
    method: 'DELETE',
    path: `${API_PREFIX}/print/terms/${encodeURIComponent(id)}`,
  });
}

export async function previewPrintTemplate(
  id: string,
  options: { docId?: string; format?: 'html' | 'pdf' } = {},
): Promise<PrintPreviewResult> {
  const body: Record<string, string> = {};
  if (options.docId) {
    body.doc_id = options.docId;
  }
  if (options.format) {
    body.format = options.format;
  }
  return requestData<PrintPreviewResult>({
    method: 'POST',
    path: `${API_PREFIX}/print/templates/${encodeURIComponent(id)}/preview`,
    body,
  });
}

/* ------------------------------------------------------------------ */
/* Bindings                                                           */
/* ------------------------------------------------------------------ */

export async function listPrintBindings(
  docType?: string,
): Promise<PrintBinding[]> {
  const query: Record<string, string> = {};
  addQuery(query, 'doc_type', docType);
  return requestData<PrintBinding[]>({
    method: 'GET',
    path: `${API_PREFIX}/print/bindings`,
    query,
  });
}

export async function createPrintBinding(
  input: PrintBindingInput,
): Promise<PrintBinding> {
  return requestData<PrintBinding>({
    method: 'POST',
    path: `${API_PREFIX}/print/bindings`,
    body: input,
  });
}

export async function updatePrintBinding(
  id: string,
  input: PrintBindingInput,
): Promise<PrintBinding> {
  return requestData<PrintBinding>({
    method: 'PUT',
    path: `${API_PREFIX}/print/bindings/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function deletePrintBinding(id: string): Promise<void> {
  await requestData<unknown>({
    method: 'DELETE',
    path: `${API_PREFIX}/print/bindings/${encodeURIComponent(id)}`,
  });
}

/* ------------------------------------------------------------------ */
/* Render and logs                                                    */
/* ------------------------------------------------------------------ */

export async function renderPrintDocument(
  payload: PrintRenderPayload,
): Promise<PrintRenderResult> {
  return requestData<PrintRenderResult>({
    method: 'POST',
    path: `${API_PREFIX}/print/render`,
    body: payload,
  });
}

export async function renderPrintBatch(payload: {
  docType: string;
  docIds: string[];
  templateId?: string;
}): Promise<PrintBatchResult> {
  return requestData<PrintBatchResult>({
    method: 'POST',
    path: `${API_PREFIX}/print/render-batch`,
    body: {
      doc_type: payload.docType,
      doc_ids: payload.docIds,
      template_id: payload.templateId,
    },
  });
}

export async function listPrintLogs(
  params: PrintLogParams = {},
): Promise<PaginatedResult<PrintLog>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'doc_type', params.docType);
  addQuery(query, 'doc_id', params.docId);
  return requestPage<PrintLog>(`${API_PREFIX}/print/logs`, query);
}

/** Loads the archived PDF copy recorded by a print log row. */
export async function getPrintLogFile(
  id: string,
): Promise<PrintRenderResult> {
  return requestData<PrintRenderResult>({
    method: 'GET',
    path: `${API_PREFIX}/print/logs/${encodeURIComponent(id)}/file`,
  });
}

/* ------------------------------------------------------------------ */
/* Server print queue                                                 */
/* ------------------------------------------------------------------ */

/** Printers installed on the server host (name + system default flag). */
export async function renderPrintLabels(
  payload: PrintLabelPayload,
): Promise<PrintLabelResult> {
  return requestData<PrintLabelResult>({
    method: 'POST',
    path: `${API_PREFIX}/print/labels/render`,
    body: payload,
  });
}

export async function listPrinters(): Promise<ServerPrinter[]> {
  return requestData<ServerPrinter[]>({
    method: 'GET',
    path: `${API_PREFIX}/print/printers`,
  });
}

/** Windows printer forms currently available on the server host. */
export async function listPrintPapers(): Promise<ServerPaperForm[]> {
  return requestData<ServerPaperForm[]>({
    method: 'GET',
    path: `${API_PREFIX}/print/papers`,
  });
}

/** Queues a document on the server; the server renders and dispatches it. */
export async function createPrintJob(input: PrintJobInput): Promise<PrintJob> {
  return requestData<PrintJob>({
    method: 'POST',
    path: `${API_PREFIX}/print/jobs`,
    body: {
      doc_type: input.doc_type,
      doc_id: input.doc_id,
      ...(input.template_id ? { template_id: input.template_id } : {}),
      ...(input.copies ? { copies: input.copies } : {}),
      ...(input.printer_name ? { printer_name: input.printer_name } : {}),
      ...(input.paper_name !== undefined ? { paper_name: input.paper_name } : {}),
    },
  });
}

/** Polls a queued print job; status is PENDING/PRINTING/SUCCESS/FAILED/CANCELED. */
export async function getPrintJob(id: string): Promise<PrintJob> {
  return requestData<PrintJob>({
    method: 'GET',
    path: `${API_PREFIX}/print/jobs/${encodeURIComponent(id)}`,
  });
}
