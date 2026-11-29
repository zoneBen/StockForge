import { addQuery, requestData } from './client';
import type {
  DashboardCashAccounts,
  DashboardDocumentPage,
  DashboardReceivablesPage,
  DashboardStockAlertsPage,
  DashboardWorkOrdersPage,
} from './types';

const API_PREFIX = '/api/v1';

export interface DashboardRangeParams {
  from?: string;
  to?: string;
  page?: number;
  pageSize?: number;
  q?: string;
  partnerId?: string;
  warehouseId?: string;
}

function rangeQuery(params: DashboardRangeParams): Record<string, string> {
  const query: Record<string, string> = {
    page: String(params.page ?? 1),
    page_size: String(params.pageSize ?? 20),
  };
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  addQuery(query, 'q', params.q);
  addQuery(query, 'partner_id', params.partnerId);
  addQuery(query, 'warehouse_id', params.warehouseId);
  return query;
}

export async function getDashboardSalesDocuments(
  params: DashboardRangeParams = {},
): Promise<DashboardDocumentPage> {
  return requestData<DashboardDocumentPage>({
    method: 'GET',
    path: `${API_PREFIX}/dashboard/sales-documents`,
    query: rangeQuery(params),
  });
}

export async function getDashboardPurchaseDocuments(
  params: DashboardRangeParams = {},
): Promise<DashboardDocumentPage> {
  return requestData<DashboardDocumentPage>({
    method: 'GET',
    path: `${API_PREFIX}/dashboard/purchase-documents`,
    query: rangeQuery(params),
  });
}

export async function getDashboardReceivables(
  params: DashboardRangeParams = {},
): Promise<DashboardReceivablesPage> {
  return requestData<DashboardReceivablesPage>({
    method: 'GET',
    path: `${API_PREFIX}/dashboard/receivables`,
    query: rangeQuery(params),
  });
}

export async function getDashboardStockAlerts(
  params: DashboardRangeParams = {},
): Promise<DashboardStockAlertsPage> {
  return requestData<DashboardStockAlertsPage>({
    method: 'GET',
    path: `${API_PREFIX}/dashboard/stock-alerts`,
    query: rangeQuery(params),
  });
}

export async function getDashboardWorkOrders(
  params: DashboardRangeParams = {},
): Promise<DashboardWorkOrdersPage> {
  return requestData<DashboardWorkOrdersPage>({
    method: 'GET',
    path: `${API_PREFIX}/dashboard/work-orders`,
    query: rangeQuery(params),
  });
}

export async function getDashboardCashAccounts(): Promise<DashboardCashAccounts> {
  return requestData<DashboardCashAccounts>({
    method: 'GET',
    path: `${API_PREFIX}/dashboard/cash-accounts`,
  });
}
