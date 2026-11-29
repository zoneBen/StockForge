import {
  addQuery,
  idempotencyKey,
  numberValue,
  paginationQuery,
  requestData,
  requestEnvelope,
  requestPage,
  unwrapEnvelope,
} from './client';
import type {
  AccountLedgerParams,
  AccountLedgerRow,
  AccountListParams,
  AgingParams,
  AgingResult,
  ArApListParams,
  ArApPage,
  ArApResult,
  FinanceAccount,
  FinanceAccountInput,
  GeneralLedgerParams,
  GeneralLedgerResult,
  PaginatedResult,
  PaymentDetail,
  PaymentInput,
  PaymentListParams,
  PaymentSummary,
} from './types';

const API_PREFIX = '/api/v1';

/* ------------------------------------------------------------------ */
/* Finance accounts                                                   */
/* ------------------------------------------------------------------ */

export async function listFinanceAccounts(
  params: AccountListParams = {},
): Promise<PaginatedResult<FinanceAccount>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'q', params.q?.trim());
  addQuery(query, 'account_type', params.accountType);
  if (params.enabled !== undefined) {
    query.enabled = String(params.enabled);
  }
  return requestPage<FinanceAccount>(`${API_PREFIX}/accounts`, query);
}

export async function getFinanceAccount(id: string): Promise<FinanceAccount> {
  return requestData<FinanceAccount>({
    method: 'GET',
    path: `${API_PREFIX}/accounts/${encodeURIComponent(id)}`,
  });
}

export async function createFinanceAccount(
  input: FinanceAccountInput,
): Promise<FinanceAccount> {
  return requestData<FinanceAccount>({
    method: 'POST',
    path: `${API_PREFIX}/accounts`,
    body: input,
  });
}

export async function updateFinanceAccount(
  id: string,
  input: FinanceAccountInput,
): Promise<FinanceAccount> {
  return requestData<FinanceAccount>({
    method: 'PUT',
    path: `${API_PREFIX}/accounts/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function listAccountLedger(
  accountId: string,
  params: AccountLedgerParams = {},
): Promise<PaginatedResult<AccountLedgerRow>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  return requestPage<AccountLedgerRow>(
    `${API_PREFIX}/accounts/${encodeURIComponent(accountId)}/ledger`,
    query,
  );
}

/* ------------------------------------------------------------------ */
/* Receipts, payments and fund transfers                              */
/* ------------------------------------------------------------------ */

export async function listPayments(
  params: PaymentListParams = {},
): Promise<PaginatedResult<PaymentSummary>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'payment_type', params.paymentType);
  addQuery(query, 'partner_id', params.partnerId);
  addQuery(query, 'status', params.status);
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  addQuery(query, 'q', params.q?.trim());
  return requestPage<PaymentSummary>(`${API_PREFIX}/payments`, query);
}

export async function getPayment(id: string): Promise<PaymentDetail> {
  return requestData<PaymentDetail>({
    method: 'GET',
    path: `${API_PREFIX}/payments/${encodeURIComponent(id)}`,
  });
}

export async function createPayment(input: PaymentInput): Promise<PaymentDetail> {
  return requestData<PaymentDetail>({
    method: 'POST',
    path: `${API_PREFIX}/payments`,
    body: input,
    idempotencyKey: idempotencyKey('payment-create'),
  });
}

export async function updatePayment(
  id: string,
  input: PaymentInput,
): Promise<PaymentDetail> {
  return requestData<PaymentDetail>({
    method: 'PUT',
    path: `${API_PREFIX}/payments/${encodeURIComponent(id)}`,
    body: input,
  });
}

export type PaymentTransition = 'submit' | 'approve' | 'unapprove' | 'void';

export async function transitionPayment(
  id: string,
  action: PaymentTransition,
): Promise<PaymentDetail> {
  return requestData<PaymentDetail>({
    method: 'POST',
    path: `${API_PREFIX}/payments/${encodeURIComponent(id)}/${action}`,
    idempotencyKey: idempotencyKey(`payment-${action}`),
  });
}

/* ------------------------------------------------------------------ */
/* AR/AP and aging                                                    */
/* ------------------------------------------------------------------ */

export async function listArAp(params: ArApListParams): Promise<ArApResult> {
  const query = paginationQuery(params.page, params.pageSize);
  query.type = params.type;
  addQuery(query, 'partner_id', params.partnerId);
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);

  const envelope = await requestEnvelope<ArApPage>({
    method: 'GET',
    path: `${API_PREFIX}/ar-ap`,
    query,
  });
  const data = unwrapEnvelope<ArApPage>(envelope);
  const rows = Array.isArray(data?.rows) ? data.rows : [];
  return {
    rows,
    totals: data?.totals ?? {
      total_amount: '0',
      paid_amount: '0',
      open_debt: '0',
    },
    total: numberValue(envelope.meta?.total) ?? rows.length,
    page: numberValue(envelope.meta?.page) ?? 1,
    pageSize: numberValue(envelope.meta?.page_size) ?? (rows.length || 20),
  };
}

export async function getArApAging(params: AgingParams): Promise<AgingResult> {
  const query: Record<string, string> = { type: params.type };
  addQuery(query, 'as_of', params.asOf);
  addQuery(query, 'partner_id', params.partnerId);
  return requestData<AgingResult>({
    method: 'GET',
    path: `${API_PREFIX}/ar-ap/aging`,
    query,
  });
}

/** Finance general ledger: enabled account balances, open AR/AP and movements. */
export async function getGeneralLedger(
  params: GeneralLedgerParams = {},
): Promise<GeneralLedgerResult> {
  const query: Record<string, string> = {};
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  return requestData<GeneralLedgerResult>({
    method: 'GET',
    path: `${API_PREFIX}/finance/general-ledger`,
    query,
  });
}
