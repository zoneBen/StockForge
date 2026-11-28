import {
  addQuery,
  paginationQuery,
  requestData,
  requestPage,
} from './client';
import type {
  BomCost,
  BomDetail,
  BomExplosion,
  BomInput,
  BomSummary,
  BomUsage,
  CompletionInput,
  DocumentDetail,
  DocumentSummary,
  MaterialMovementInput,
  PaginatedResult,
  OperationReportInput,
  ShortageRow,
  WorkOrderDetail,
  WorkOrderInput,
  WorkOrderSummary,
  WorkOrderUpdate,
} from './types';

const API_PREFIX = '/api/v1';

/* ------------------------------------------------------------------ */
/* BOM                                                                */
/* ------------------------------------------------------------------ */

export interface BomListParams {
  productId?: string;
  status?: string;
  q?: string;
  componentId?: string;
}

export async function listBoms(params: BomListParams = {}): Promise<BomSummary[]> {
  const query: Record<string, string> = {};
  addQuery(query, 'product_id', params.productId);
  addQuery(query, 'status', params.status);
  addQuery(query, 'q', params.q?.trim());
  addQuery(query, 'component_id', params.componentId);
  return requestData<BomSummary[]>({
    method: 'GET',
    path: `${API_PREFIX}/bom`,
    query,
  });
}

export async function getBom(id: string): Promise<BomDetail> {
  return requestData<BomDetail>({
    method: 'GET',
    path: `${API_PREFIX}/bom/${encodeURIComponent(id)}`,
  });
}

export async function createBom(input: BomInput): Promise<BomDetail> {
  return requestData<BomDetail>({
    method: 'POST',
    path: `${API_PREFIX}/bom`,
    body: input,
  });
}

export async function updateBom(id: string, input: BomInput): Promise<BomDetail> {
  return requestData<BomDetail>({
    method: 'PUT',
    path: `${API_PREFIX}/bom/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function activateBom(
  id: string,
  versionNo: number,
): Promise<BomDetail> {
  return requestData<BomDetail>({
    method: 'POST',
    path: `${API_PREFIX}/bom/${encodeURIComponent(id)}/activate`,
    body: { version_no: versionNo },
  });
}

export async function deactivateBom(
  id: string,
  versionNo: number,
): Promise<BomDetail> {
  return requestData<BomDetail>({
    method: 'POST',
    path: `${API_PREFIX}/bom/${encodeURIComponent(id)}/deactivate`,
    body: { version_no: versionNo },
  });
}

export async function simulateBomCost(
  id: string,
  params: { quantity?: number; basis?: 'AVERAGE' | 'PURCHASE' } = {},
): Promise<BomCost> {
  const query: Record<string, string> = {};
  if (params.quantity && params.quantity > 0) {
    query.quantity = String(params.quantity);
  }
  addQuery(query, 'basis', params.basis);
  return requestData<BomCost>({
    method: 'GET',
    path: `${API_PREFIX}/bom/${encodeURIComponent(id)}/cost`,
    query,
  });
}

export async function explodeBom(
  id: string,
  params: { quantity?: number; maxDepth?: number } = {},
): Promise<BomExplosion> {
  const query: Record<string, string> = {};
  if (params.quantity && params.quantity > 0) {
    query.quantity = String(params.quantity);
  }
  if (params.maxDepth && params.maxDepth > 0) {
    query.max_depth = String(params.maxDepth);
  }
  return requestData<BomExplosion>({
    method: 'GET',
    path: `${API_PREFIX}/bom/${encodeURIComponent(id)}/explode`,
    query,
  });
}

export async function listBomUsage(componentId: string): Promise<BomUsage[]> {
  return requestData<BomUsage[]>({
    method: 'GET',
    path: `${API_PREFIX}/bom/usage`,
    query: { component_id: componentId },
  });
}

/* ------------------------------------------------------------------ */
/* Work orders                                                        */
/* ------------------------------------------------------------------ */

export interface WorkOrderListParams {
  status?: string;
  productId?: string;
  sourceDocId?: string;
  q?: string;
  from?: string;
  to?: string;
}

export async function listWorkOrders(
  params: WorkOrderListParams = {},
): Promise<WorkOrderSummary[]> {
  const query: Record<string, string> = {};
  addQuery(query, 'status', params.status);
  addQuery(query, 'product_id', params.productId);
  addQuery(query, 'source_doc_id', params.sourceDocId);
  addQuery(query, 'q', params.q?.trim());
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  return requestData<WorkOrderSummary[]>({
    method: 'GET',
    path: `${API_PREFIX}/work-orders`,
    query,
  });
}

export async function getWorkOrder(id: string): Promise<WorkOrderDetail> {
  return requestData<WorkOrderDetail>({
    method: 'GET',
    path: `${API_PREFIX}/work-orders/${encodeURIComponent(id)}`,
  });
}

export async function createWorkOrder(
  input: WorkOrderInput,
): Promise<WorkOrderDetail> {
  return requestData<WorkOrderDetail>({
    method: 'POST',
    path: `${API_PREFIX}/work-orders`,
    body: input,
  });
}

export async function updateWorkOrder(
  id: string,
  input: WorkOrderUpdate,
): Promise<WorkOrderDetail> {
  return requestData<WorkOrderDetail>({
    method: 'PUT',
    path: `${API_PREFIX}/work-orders/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function deleteWorkOrder(id: string): Promise<void> {
  await requestData<unknown>({
    method: 'DELETE',
    path: `${API_PREFIX}/work-orders/${encodeURIComponent(id)}`,
  });
}

export type WorkOrderAction = 'release' | 'start' | 'close';

export async function transitionWorkOrder(
  id: string,
  action: WorkOrderAction,
): Promise<WorkOrderDetail> {
  return requestData<WorkOrderDetail>({
    method: 'POST',
    path: `${API_PREFIX}/work-orders/${encodeURIComponent(id)}/${action}`,
  });
}

export async function issueMaterials(
  id: string,
  input: MaterialMovementInput,
): Promise<WorkOrderDetail> {
  return requestData<WorkOrderDetail>({
    method: 'POST',
    path: `${API_PREFIX}/work-orders/${encodeURIComponent(id)}/issue`,
    body: input,
  });
}

export async function returnMaterials(
  id: string,
  input: MaterialMovementInput,
): Promise<WorkOrderDetail> {
  return requestData<WorkOrderDetail>({
    method: 'POST',
    path: `${API_PREFIX}/work-orders/${encodeURIComponent(id)}/return`,
    body: input,
  });
}

export async function reportOperation(
  id: string,
  input: OperationReportInput,
): Promise<WorkOrderDetail> {
  return requestData<WorkOrderDetail>({
    method: 'POST',
    path: `${API_PREFIX}/work-orders/${encodeURIComponent(id)}/report`,
    body: input,
  });
}

export async function completeWorkOrder(
  id: string,
  input: CompletionInput,
): Promise<WorkOrderDetail> {
  return requestData<WorkOrderDetail>({
    method: 'POST',
    path: `${API_PREFIX}/work-orders/${encodeURIComponent(id)}/complete`,
    body: input,
  });
}

export async function listShortage(): Promise<ShortageRow[]> {
  return requestData<ShortageRow[]>({
    method: 'GET',
    path: `${API_PREFIX}/manufacturing/shortage`,
  });
}


/* ------------------------------------------------------------------ */
/* Production documents (document center)                             */
/* ------------------------------------------------------------------ */

export interface ProductionDocumentListParams {
  docType?: string;
  status?: string;
  warehouseId?: string;
  from?: string;
  to?: string;
  q?: string;
  page?: number;
  pageSize?: number;
}

export async function listProductionDocuments(
  params: ProductionDocumentListParams = {},
): Promise<PaginatedResult<DocumentSummary>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'doc_type', params.docType);
  addQuery(query, 'status', params.status);
  addQuery(query, 'warehouse_id', params.warehouseId);
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  addQuery(query, 'q', params.q?.trim());
  return requestPage<DocumentSummary>(
    `${API_PREFIX}/manufacturing/documents`,
    query,
  );
}

export async function getProductionDocument(
  id: string,
  docType: string,
): Promise<DocumentDetail> {
  return requestData<DocumentDetail>({
    method: 'GET',
    path: `${API_PREFIX}/manufacturing/documents/${encodeURIComponent(id)}`,
    query: { doc_type: docType },
  });
}
