import {
  addQuery,
  numberValue,
  paginationQuery,
  requestData,
  requestEnvelope,
  requestPage,
  unwrapEnvelope,
} from './client';
import type { PaginatedResult } from './types';

const API_PREFIX = '/api/v1';

/* ------------------------------------------------------------------ */
/* Partner ledger                                                     */
/* ------------------------------------------------------------------ */

export interface PartnerStatementPartner {
  id: string;
  code: string;
  name: string;
  partner_type: string;
}

export interface PartnerLedgerPeriod {
  /** Inclusive lower bound; empty means unbounded. */
  from: string;
  /** Inclusive upper bound; empty means unbounded. */
  to: string;
}

export interface PartnerLedgerRow {
  date: string;
  doc_no: string;
  /** Document type for DOCUMENT rows, payment type for PAYMENT rows. */
  type: string;
  doc_type?: string;
  payment_type?: string;
  /** DOCUMENT / PAYMENT. */
  source_kind: string;
  summary: string;
  increase: string;
  decrease: string;
  balance: string;
  source_id: string;
}

export interface PartnerLedgerResult {
  partner: PartnerStatementPartner;
  period: PartnerLedgerPeriod;
  opening_balance: string;
  increase_total: string;
  decrease_total: string;
  closing_balance: string;
  rows: PartnerLedgerRow[];
}

export interface PartnerLedgerPage extends PartnerLedgerResult {
  total: number;
  page: number;
  pageSize: number;
}

export interface PartnerLedgerParams {
  from?: string;
  to?: string;
  page?: number;
  pageSize?: number;
}

/** Partner ledger with opening/closing balance and paged running rows. */
export async function getPartnerLedger(
  partnerId: string,
  params: PartnerLedgerParams = {},
): Promise<PartnerLedgerPage> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);

  const envelope = await requestEnvelope<PartnerLedgerResult>({
    method: 'GET',
    path: `${API_PREFIX}/finance/partners/${encodeURIComponent(partnerId)}/ledger`,
    query,
  });
  const data = unwrapEnvelope<PartnerLedgerResult>(envelope);
  const rows = Array.isArray(data.rows) ? data.rows : [];
  return {
    ...data,
    rows,
    total: numberValue(envelope.meta?.total) ?? rows.length,
    page: numberValue(envelope.meta?.page) ?? 1,
    pageSize: numberValue(envelope.meta?.page_size) ?? (rows.length || 20),
  };
}

/* ------------------------------------------------------------------ */
/* Monthly partner statements                                         */
/* ------------------------------------------------------------------ */

export type PartnerStatementStatus = 'PENDING' | 'APPROVED' | string;

export interface PartnerStatementSummary {
  id: string;
  partner: PartnerStatementPartner;
  /** YYYY-MM */
  period: string;
  period_start: string;
  period_end: string;
  opening_balance: string;
  increase_total: string;
  decrease_total: string;
  closing_balance: string;
  line_count: number;
  status: PartnerStatementStatus;
  generated_at: string;
  approved_by: string | null;
  approved_at: string | null;
}

export interface PartnerStatementLine {
  date: string;
  doc_no: string;
  type: string;
  summary: string;
  increase: string;
  decrease: string;
  balance: string;
}

export interface PartnerStatementDetail extends PartnerStatementSummary {
  lines: PartnerStatementLine[];
}

export interface PartnerStatementListParams {
  partnerId?: string;
  /** YYYY-MM */
  period?: string;
  status?: string;
  page?: number;
  pageSize?: number;
}

export interface EnsurePartnerStatementsResult {
  generated_count: number;
  partner_count: number;
  through_period: string;
}

/**
 * Backfills every missing monthly statement through the previous month.
 * Idempotent: existing PENDING/APPROVED snapshots are never rewritten.
 */
export async function ensurePartnerStatements(): Promise<EnsurePartnerStatementsResult> {
  return requestData<EnsurePartnerStatementsResult>({
    method: 'POST',
    path: `${API_PREFIX}/finance/partner-statements/ensure`,
  });
}

export async function listPartnerStatements(
  params: PartnerStatementListParams = {},
): Promise<PaginatedResult<PartnerStatementSummary>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'partner_id', params.partnerId);
  addQuery(query, 'period', params.period);
  addQuery(query, 'status', params.status);
  return requestPage<PartnerStatementSummary>(
    `${API_PREFIX}/finance/partner-statements`,
    query,
  );
}

export async function getPartnerStatement(
  id: string,
): Promise<PartnerStatementDetail> {
  return requestData<PartnerStatementDetail>({
    method: 'GET',
    path: `${API_PREFIX}/finance/partner-statements/${encodeURIComponent(id)}`,
  });
}

/** Approves a PENDING statement; the snapshot lines stay immutable. */
export async function approvePartnerStatement(
  id: string,
): Promise<PartnerStatementDetail> {
  return requestData<PartnerStatementDetail>({
    method: 'POST',
    path: `${API_PREFIX}/finance/partner-statements/${encodeURIComponent(id)}/approve`,
  });
}

/* ------------------------------------------------------------------ */
/* Account balance corrections                                        */
/* ------------------------------------------------------------------ */

export type AccountAdjustmentDirection = 'IN' | 'OUT' | string;

export interface AccountAdjustment {
  id: string;
  doc_no: string;
  account_id: string;
  account_name: string;
  /** Absolute amount; the sign lives in `direction`. */
  amount: string;
  direction: AccountAdjustmentDirection;
  balance_before: string;
  balance_after: string;
  reason: string;
  /** APPROVED / REVERSED */
  status: string;
  reverses_id?: string;
  reversed_by?: string;
  created_by: string;
  created_at: string;
}

export interface AccountAdjustmentInput {
  /** Signed decimal string; positive increases the balance. */
  amount: string;
  reason: string;
}

/** Account ledger row including the correction-aware columns. */
export interface AccountLedgerRowDetail {
  id: string;
  doc_no: string;
  payment_type: string;
  /** PAYMENT / ADJUSTMENT */
  source_kind: string;
  doc_date: string;
  partner: { id: string; name: string } | null;
  direction: 'IN' | 'OUT' | string;
  amount: string | null;
  signed_amount: string | null;
  balance_before: string;
  balance_after: string;
  remark: string;
}

export interface AccountAdjustmentListParams {
  page?: number;
  pageSize?: number;
}

/** Account ledger with source kind and before/after balances. */
export async function listAccountLedgerDetail(
  accountId: string,
  params: { from?: string; to?: string; page?: number; pageSize?: number } = {},
): Promise<PaginatedResult<AccountLedgerRowDetail>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  return requestPage<AccountLedgerRowDetail>(
    `${API_PREFIX}/accounts/${encodeURIComponent(accountId)}/ledger`,
    query,
  );
}

/** Appends a signed correction; requires finance.account.adjust server-side. */
export async function adjustAccount(
  accountId: string,
  input: AccountAdjustmentInput,
): Promise<AccountAdjustment> {
  return requestData<AccountAdjustment>({
    method: 'POST',
    path: `${API_PREFIX}/accounts/${encodeURIComponent(accountId)}/adjustments`,
    body: input,
  });
}

export async function listAccountAdjustments(
  accountId: string,
  params: AccountAdjustmentListParams = {},
): Promise<PaginatedResult<AccountAdjustment>> {
  return requestPage<AccountAdjustment>(
    `${API_PREFIX}/accounts/${encodeURIComponent(accountId)}/adjustments`,
    paginationQuery(params.page, params.pageSize),
  );
}

/** Reverses a correction by appending the opposite entry. */
export async function reverseAccountAdjustment(
  id: string,
  reason: string,
): Promise<AccountAdjustment> {
  return requestData<AccountAdjustment>({
    method: 'POST',
    path: `${API_PREFIX}/account-adjustments/${encodeURIComponent(id)}/reverse`,
    body: { reason },
  });
}
