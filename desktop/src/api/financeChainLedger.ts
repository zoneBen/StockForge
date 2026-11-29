import { addQuery, paginationQuery, requestData } from './client';

const API_PREFIX = '/api/v1';

/** One visible account shown as a selector chip. */
export interface FinanceChainAccount {
  id: string;
  name: string;
  account_type: string;
  balance: string | null;
}

/** One signed movement in the chronological chain. */
export interface FinanceChainRow {
  id: string;
  /** RFC3339 timestamp; payment rows are stamped at the business date. */
  occurred_at: string;
  partner_name: string;
  reason: string;
  account_id: string;
  account_name: string;
  account_type: string;
  /** Signed decimal string, with an explicit + on inflows. */
  amount: string;
  balance_before: string;
  balance_after: string;
  /** PAYMENT or ADJUSTMENT. */
  source_kind: string;
  /** RECEIPT / PAYMENT / TRANSFER_FUND / ADJUSTMENT. */
  payment_type: string;
  doc_no: string;
}

export interface FinanceChainPagination {
  page: number;
  page_size: number;
  total: number;
}

export interface FinanceChainLedgerResult {
  as_of: string;
  /** "ALL" or the selected account id. */
  scope: string;
  account: FinanceChainAccount | null;
  opening_balance: string;
  closing_balance: string;
  total_balance: string;
  accounts: FinanceChainAccount[] | null;
  rows: FinanceChainRow[] | null;
  pagination: FinanceChainPagination;
}

export interface FinanceChainLedgerParams {
  /** Omit for the all-accounts chain. */
  accountId?: string;
  from?: string;
  to?: string;
  page?: number;
  pageSize?: number;
}

/**
 * Chronological chain ledger: approved receipts/payments/transfers plus
 * account corrections, with running balances across the whole range.
 */
export async function getFinanceChainLedger(
  params: FinanceChainLedgerParams = {},
): Promise<FinanceChainLedgerResult> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'account_id', params.accountId);
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  return requestData<FinanceChainLedgerResult>({
    method: 'GET',
    path: `${API_PREFIX}/finance/ledger`,
    query,
  });
}
