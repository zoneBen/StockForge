/**
 * Hand-written, deliberately minimal M0 contracts.
 *
 * These types mirror the wire format documented in `docs/08-多端工程架构.md`
 * (§5.6, §6.3, §6.4). They will be replaced/augmented by the generated
 * OpenAPI types (`src/api/schema.d.ts`, openapi-typescript) once the Go server
 * publishes `server/api/openapi.json`. Do not grow this file into a second
 * hand-maintained API schema.
 */

export interface ApiMeta {
  page?: number;
  page_size?: number;
  total?: number;
  trace_id?: string;
  [key: string]: unknown;
}

/** Envelope used by every successful API response. */
export interface Envelope<T> {
  data: T;
  meta?: ApiMeta;
}

export interface FieldError {
  field: string;
  message: string;
}

export interface ApiErrorPayload {
  code: string;
  message: string;
  details?: FieldError[];
  trace_id?: string;
}

export interface ApiErrorEnvelope {
  error: ApiErrorPayload;
}

export interface SessionUser {
  id: string;
  displayName: string;
  username?: string;
  roles: string[];
}

/** Normalized login result. The refresh token is never part of this object. */
export interface LoginResult {
  accessToken: string;
  expiresIn: number;
  tokenType: string;
}

export interface RefreshResult {
  accessToken: string;
  expiresIn: number;
  tokenType: string;
}

export interface AuthStatus {
  authenticated: boolean;
  serverUrl: string;
}

export interface MeResult {
  id: string;
  display_name: string;
  username?: string;
  roles?: string[];
  [key: string]: unknown;
}

export type FieldPolicy = 'VISIBLE' | 'MASKED' | 'HIDDEN';

export interface DataScope {
  type: 'ALL' | 'CUSTOM' | 'NONE' | string;
  warehouse_ids?: string[];
  department_ids?: string[];
  [key: string]: unknown;
}

export interface Capabilities {
  user: {
    id: string;
    display_name: string;
    roles: string[];
  };
  permissions: string[];
  data_scopes: Record<string, DataScope>;
  field_policies: Record<string, Record<string, FieldPolicy>>;
  permission_version: number;
  server_version: string;
  min_client_version: {
    desktop: string;
    mobile: string;
  };
}

export interface DocumentTypeSummary {
  doc_type: string;
  name: string;
  inventory_effect?: 'IN' | 'OUT' | 'NONE' | string;
  permissions?: Record<string, string>;
}

export type DocumentFieldValue = string | number | boolean | null;

export interface DocumentFieldOption {
  value: string;
  label: string;
}

export interface DocumentField {
  key: string;
  label: string;
  /** Known values are hints only; unknown server field types must render safely. */
  type: string;
  required?: boolean;
  readonly?: boolean;
  computed?: string;
  field_policy?: string;
  min?: string | number;
  max?: string | number;
  max_length?: number;
  depends_on?: string;
  visible_when?: string;
  partner_type?: string;
  options?: DocumentFieldOption[];
}

export interface DocumentType {
  schema_version: number;
  doc_type: string;
  name: string;
  inventory_effect: string;
  permissions: Record<string, string>;
  header_fields: DocumentField[];
  line_fields: DocumentField[];
  custom_fields: DocumentField[];
  actions: string[];
  defaults: Record<string, DocumentFieldValue>;
  print?: {
    template_doc_type?: string;
  };
}

export interface DocumentSummary {
  id: string;
  doc_no?: string;
  doc_type?: string;
  doc_date?: string;
  status?: string;
  partner_name?: string;
  total_amount?: string;
  updated_at?: string;
  [key: string]: unknown;
}

export interface DocumentListParams {
  docType?: string;
  status?: string;
  q?: string;
  page?: number;
  pageSize?: number;
}

export interface PaginatedResult<T> {
  items: T[];
  total: number;
  page: number;
  pageSize: number;
}

export interface SystemInfo {
  name: string;
  version: string;
  tauriVersion: string;
  os: string;
  arch: string;
  debug: boolean;
}
