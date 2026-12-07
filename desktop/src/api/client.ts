import {
  TransportError,
  clearTokens,
  getAccessToken,
  getBrowserRefreshToken,
  invokeAuthLogin,
  invokeAuthLogout,
  invokeAuthRefresh,
  invokeAuthStatus,
  invokeSystemInfo,
  isTauriRuntime,
  sendRequest,
  setAccessToken,
  setBrowserRefreshToken,
  setServerUrl,
} from './transport';
import type { HttpMethod, TransportRequest } from './transport';
import type {
  AccessCatalog,
  ApiErrorPayload,
  AuthStatus,
  Capabilities,
  Category,
  CompanyProfile,
  CompanyProfileInput,
  CreateCategoryInput,
  DashboardSummary,
  DashboardTodos,
  DashboardTrends,
  CreateUnitInput,
  DocumentDetail,
  DocumentRelations,
  DocumentInput,
  DocumentListParams,
  DocumentSummary,
  DocumentTrace,
  DocumentType,
  DocumentTypeSummary,
  Envelope,
  FieldError,
  LedgerListParams,
  LedgerRow,
  LicenseClient,
  LicenseClientList,
  LicenseExport,
  LicenseFileExport,
  LicenseMachineInfo,
  LicenseStatus,
  LoginResult,
  MeResult,
  PaginatedResult,
  Partner,
  PartnerInput,
  PartnerPrice,
  PartnerPriceInput,
  PartnerPriceResolution,
  PartnerListParams,
  Product,
  ProductDetail,
  ProductImageRef,
  ProductInput,
  ProductListParams,
  RefreshResult,
  RetailDailyClose,
  RoleDataScope,
  RoleDetail,
  RoleFieldPolicy,
  RoleSummary,
  StockListParams,
  StockRow,
  SystemInfo,
  Unit,
  UserAdmin,
  UserOption,
  Warehouse,
  WarehouseInput,
} from './types';

const API_PREFIX = '/api/v1';

export interface ApiErrorInit {
  code: string;
  status?: number;
  traceId?: string;
  retryable?: boolean;
  details?: FieldError[];
}

export class ApiError extends Error {
  readonly code: string;
  readonly status: number;
  readonly traceId?: string;
  readonly retryable: boolean;
  readonly details: FieldError[];

  constructor(message: string, init: ApiErrorInit) {
    super(message);
    this.name = 'ApiError';
    this.code = init.code;
    this.status = init.status ?? 0;
    this.traceId = init.traceId;
    this.retryable = init.retryable ?? false;
    this.details = init.details ?? [];
  }
}

export interface LoginCredentials {
  serverUrl: string;
  username: string;
  password: string;
}

interface LoginWire {
  access_token?: unknown;
  refresh_token?: unknown;
  expires_in?: unknown;
  token_type?: unknown;
}

interface RefreshWire {
  access_token?: unknown;
  refresh_token?: unknown;
  expires_in?: unknown;
  token_type?: unknown;
}

export async function login(credentials: LoginCredentials): Promise<LoginResult> {
  const baseUrl = setServerUrl(credentials.serverUrl);
  if (!baseUrl) {
    throw new ApiError('请填写服务器地址', {
      code: 'VALIDATION_FAILED',
      status: 400,
    });
  }

  if (isTauriRuntime()) {
    setAccessToken(null);
    const result = await invokeAuthLogin(
      baseUrl,
      credentials.username.trim(),
      credentials.password,
    );
    setAccessToken(result.accessToken);
    return result;
  }

  const envelope = await sendRequest<LoginWire>({
    method: 'POST',
    path: `${API_PREFIX}/auth/login`,
    body: {
      login_name: credentials.username.trim(),
      password: credentials.password,
    },
  });
  const wire = unwrapEnvelope<LoginWire>(envelope);
  const accessToken = stringValue(wire.access_token);
  if (!accessToken) {
    throw invalidResponse('登录响应缺少 access_token');
  }

  const refreshToken = stringValue(wire.refresh_token);
  setBrowserRefreshToken(refreshToken ?? null);
  setAccessToken(accessToken);

  return {
    accessToken,
    expiresIn: numberValue(wire.expires_in) ?? 0,
    tokenType: stringValue(wire.token_type) ?? 'Bearer',
  };
}

export async function logout(): Promise<void> {
  let remoteError: unknown = null;
  try {
    if (isTauriRuntime()) {
      await invokeAuthLogout();
    } else {
      const refreshToken = getBrowserRefreshToken();
      if (refreshToken) {
        await sendRequest({
          method: 'POST',
          path: `${API_PREFIX}/auth/logout`,
          body: { refresh_token: refreshToken },
        });
      }
    }
  } catch (error: unknown) {
    remoteError = error;
  } finally {
    clearTokens();
  }

  if (remoteError) {
    throw toApiError(remoteError);
  }
}

export async function getAuthStatus(serverUrl: string): Promise<AuthStatus> {
  const baseUrl = setServerUrl(serverUrl);
  if (!baseUrl) {
    return { authenticated: false, serverUrl: '' };
  }

  if (isTauriRuntime()) {
    const status = await invokeAuthStatus(baseUrl);
    if (status.serverUrl) {
      setServerUrl(status.serverUrl);
    }
    return status;
  }

  // Browser fallback has no persistent refresh token, so a reload is logged out.
  return {
    authenticated: getAccessToken() !== null || getBrowserRefreshToken() !== null,
    serverUrl: baseUrl,
  };
}

export async function refresh(): Promise<RefreshResult> {
  if (isTauriRuntime()) {
    const result = await invokeAuthRefresh();
    setAccessToken(result.accessToken);
    return result;
  }

  const refreshToken = getBrowserRefreshToken();
  if (!refreshToken) {
    throw new ApiError('登录状态已失效，请重新登录', {
      code: 'UNAUTHORIZED',
      status: 401,
    });
  }

  const envelope = await sendRequest<RefreshWire>({
    method: 'POST',
    path: `${API_PREFIX}/auth/refresh`,
    body: { refresh_token: refreshToken },
  });
  const wire = unwrapEnvelope<RefreshWire>(envelope);
  const accessToken = stringValue(wire.access_token);
  if (!accessToken) {
    throw invalidResponse('刷新响应缺少 access_token');
  }

  setBrowserRefreshToken(stringValue(wire.refresh_token) ?? refreshToken);
  setAccessToken(accessToken);

  return {
    accessToken,
    expiresIn: numberValue(wire.expires_in) ?? 0,
    tokenType: stringValue(wire.token_type) ?? 'Bearer',
  };
}

export async function getMe(): Promise<MeResult> {
  return requestData<MeResult>({
    method: 'GET',
    path: `${API_PREFIX}/me`,
  });
}

export async function getCapabilities(): Promise<Capabilities> {
  return requestData<Capabilities>({
    method: 'GET',
    path: `${API_PREFIX}/me/capabilities`,
  });
}

export async function listDocumentTypes(): Promise<DocumentTypeSummary[]> {
  const envelope = await requestEnvelope<unknown>({
    method: 'GET',
    path: `${API_PREFIX}/meta/document-types`,
  });
  const collection = extractCollection(envelope.data);
  return collection.filter(isDocumentTypeSummary);
}

export async function getDocumentType(docType: string): Promise<DocumentType> {
  return requestData<DocumentType>({
    method: 'GET',
    path: `${API_PREFIX}/meta/document-types/${encodeURIComponent(docType)}`,
  });
}

/* ------------------------------------------------------------------ */
/* Documents (shared M2-A document lifecycle)                         */
/* ------------------------------------------------------------------ */

/** Enabled tenant users for people pickers (login required). */
export async function listUserOptions(q?: string): Promise<UserOption[]> {
  const query = paginationQuery(1, 200);
  addQuery(query, 'q', q?.trim());
  const result = await requestPage<UserOption>(`${API_PREFIX}/user-options`, query);
  return result.items;
}

export async function listDocuments(
  params: DocumentListParams,
): Promise<PaginatedResult<DocumentSummary>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'doc_type', params.docType);
  addQuery(query, 'status', params.status);
  addQuery(query, 'partner_id', params.partnerId);
  addQuery(query, 'warehouse_id', params.warehouseId);
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  addQuery(query, 'q', params.q?.trim());

  return requestPage<DocumentSummary>(`${API_PREFIX}/documents`, query);
}

export async function getDocument(id: string): Promise<DocumentDetail> {
  return requestData<DocumentDetail>({
    method: 'GET',
    path: `${API_PREFIX}/documents/${encodeURIComponent(id)}`,
  });
}

/** Cross-document relations and per-line fulfillment detail. */
export async function getDocumentRelations(
  documentId: string,
): Promise<DocumentRelations> {
  return requestData<DocumentRelations>({
    method: 'GET',
    path: `${API_PREFIX}/documents/${encodeURIComponent(documentId)}/relations`,
  });
}

/** Source / consumer lineage for an inventory-affecting document. */
export async function getDocumentTrace(
  documentId: string,
  depth = 3,
): Promise<DocumentTrace> {
  return requestData<DocumentTrace>({
    method: 'GET',
    path: `${API_PREFIX}/inventory/documents/${encodeURIComponent(documentId)}/trace`,
    query: {
      depth: String(depth),
      max_nodes: '200',
    },
  });
}

export async function createDocument(input: DocumentInput): Promise<DocumentDetail> {
  return requestData<DocumentDetail>({
    method: 'POST',
    path: `${API_PREFIX}/documents`,
    body: input,
    idempotencyKey: idempotencyKey('doc-create'),
  });
}

export async function updateDocument(
  id: string,
  input: DocumentInput,
): Promise<DocumentDetail> {
  return requestData<DocumentDetail>({
    method: 'PUT',
    path: `${API_PREFIX}/documents/${encodeURIComponent(id)}`,
    body: input,
  });
}

export type DocumentTransition = 'submit' | 'approve' | 'unapprove' | 'void';

export async function transitionDocument(
  id: string,
  action: DocumentTransition,
): Promise<DocumentDetail> {
  return requestData<DocumentDetail>({
    method: 'POST',
    path: `${API_PREFIX}/documents/${encodeURIComponent(id)}/${action}`,
    idempotencyKey: idempotencyKey(`doc-${action}`),
  });
}

/* ------------------------------------------------------------------ */
/* Retail (M4-A counter)                                              */
/* ------------------------------------------------------------------ */

export async function getRetailDailyClose(
  date: string,
  warehouseId?: string,
): Promise<RetailDailyClose> {
  const query: Record<string, string> = { date };
  addQuery(query, 'warehouse_id', warehouseId);
  return requestData<RetailDailyClose>({
    method: 'GET',
    path: `${API_PREFIX}/retail/daily-close`,
    query,
  });
}

/* ------------------------------------------------------------------ */
/* Master data                                                        */
/* ------------------------------------------------------------------ */

export async function listUnits(
  params: { page?: number; pageSize?: number } = {},
): Promise<PaginatedResult<Unit>> {
  return requestPage<Unit>(
    `${API_PREFIX}/units`,
    paginationQuery(params.page, params.pageSize),
  );
}

export async function createUnit(input: CreateUnitInput): Promise<Unit> {
  return requestData<Unit>({
    method: 'POST',
    path: `${API_PREFIX}/units`,
    body: input,
  });
}

export async function updateUnit(id: string, input: CreateUnitInput): Promise<Unit> {
  return requestData<Unit>({
    method: 'PUT',
    path: `${API_PREFIX}/units/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function listCategories(
  params: { page?: number; pageSize?: number } = {},
): Promise<PaginatedResult<Category>> {
  return requestPage<Category>(
    `${API_PREFIX}/categories`,
    paginationQuery(params.page, params.pageSize),
  );
}

export async function createCategory(
  input: CreateCategoryInput,
): Promise<Category> {
  return requestData<Category>({
    method: 'POST',
    path: `${API_PREFIX}/categories`,
    body: input,
  });
}

export async function updateCategory(
  id: string,
  input: CreateCategoryInput,
): Promise<Category> {
  return requestData<Category>({
    method: 'PUT',
    path: `${API_PREFIX}/categories/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function listWarehouses(
  params: { page?: number; pageSize?: number } = {},
): Promise<PaginatedResult<Warehouse>> {
  return requestPage<Warehouse>(
    `${API_PREFIX}/warehouses`,
    paginationQuery(params.page, params.pageSize),
  );
}

export async function createWarehouse(input: WarehouseInput): Promise<Warehouse> {
  return requestData<Warehouse>({
    method: 'POST',
    path: `${API_PREFIX}/warehouses`,
    body: input,
  });
}

export async function updateWarehouse(
  id: string,
  input: WarehouseInput,
): Promise<Warehouse> {
  return requestData<Warehouse>({
    method: 'PUT',
    path: `${API_PREFIX}/warehouses/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function listPartners(
  params: PartnerListParams = {},
): Promise<PaginatedResult<Partner>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'partner_type', params.partnerType);
  addQuery(query, 'q', params.q?.trim());
  if (params.enabled !== undefined) {
    query.enabled = String(params.enabled);
  }
  return requestPage<Partner>(`${API_PREFIX}/partners`, query);
}

export async function createPartner(input: PartnerInput): Promise<Partner> {
  return requestData<Partner>({
    method: 'POST',
    path: `${API_PREFIX}/partners`,
    body: input,
  });
}

export async function updatePartner(
  id: string,
  input: PartnerInput,
): Promise<Partner> {
  return requestData<Partner>({
    method: 'PUT',
    path: `${API_PREFIX}/partners/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function listProducts(
  params: ProductListParams = {},
): Promise<PaginatedResult<Product>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'q', params.q?.trim());
  addQuery(query, 'category_id', params.categoryId);
  if (params.enabled !== undefined) {
    query.enabled = String(params.enabled);
  }
  return requestPage<Product>(`${API_PREFIX}/products`, query);
}

export async function getProduct(id: string): Promise<Product> {
  return requestData<Product>({
    method: 'GET',
    path: `${API_PREFIX}/products/${encodeURIComponent(id)}`,
  });
}

export async function getProductDetail(id: string): Promise<ProductDetail> {
  return requestData<ProductDetail>({
    method: 'GET',
    path: `${API_PREFIX}/products/${encodeURIComponent(id)}/detail`,
  });
}

export async function createProduct(input: ProductInput): Promise<Product> {
  return requestData<Product>({
    method: 'POST',
    path: `${API_PREFIX}/products`,
    body: input,
  });
}

export async function updateProduct(
  id: string,
  input: ProductInput,
): Promise<Product> {
  return requestData<Product>({
    method: 'PUT',
    path: `${API_PREFIX}/products/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function searchProducts(params: {
  q?: string;
  barcode?: string;
}): Promise<Product[]> {
  const query: Record<string, string> = {};
  addQuery(query, 'q', params.q?.trim());
  addQuery(query, 'barcode', params.barcode?.trim());
  const envelope = await requestEnvelope<unknown>({
    method: 'GET',
    path: `${API_PREFIX}/products/search`,
    query,
  });
  return extractCollection(envelope.data) as Product[];
}

/** Keeps each primary-images query URL within a sane length. */
const PRODUCT_IMAGE_CHUNK_SIZE = 200;

/**
 * Resolves signed primary-image URLs for a batch of products. Returns only
 * products that have a main image; missing/unavailable images are omitted so
 * callers can fall back to a placeholder. Fetch failures propagate to the
 * caller, which decides whether to ignore them.
 */
export async function listProductImages(
  productIds: readonly string[],
): Promise<ProductImageRef[]> {
  const unique = Array.from(
    new Set(
      productIds
        .map((id) => (typeof id === 'string' ? id.trim() : ''))
        .filter((id) => id !== ''),
    ),
  );
  if (unique.length === 0) {
    return [];
  }

  const images: ProductImageRef[] = [];
  for (let index = 0; index < unique.length; index += PRODUCT_IMAGE_CHUNK_SIZE) {
    const chunk = unique.slice(index, index + PRODUCT_IMAGE_CHUNK_SIZE);
    const envelope = await requestEnvelope<unknown>({
      method: 'GET',
      path: `${API_PREFIX}/products/primary-images`,
      query: { product_ids: chunk.join(',') },
    });
    for (const row of extractCollection(envelope.data)) {
      if (
        isRecord(row) &&
        typeof row.product_id === 'string' &&
        typeof row.url === 'string' &&
        row.url.trim() !== ''
      ) {
        images.push({ product_id: row.product_id, url: row.url });
      }
    }
  }
  return images;
}

/* ------------------------------------------------------------------ */
/* Inventory                                                          */
/* ------------------------------------------------------------------ */

export async function listRoles(q?: string): Promise<RoleSummary[]> {
  const query: Record<string, string> = {};
  addQuery(query, 'q', q?.trim());
  return requestData<RoleSummary[]>({
    method: 'GET',
    path: `${API_PREFIX}/roles`,
    query,
  });
}

export async function getRole(id: string): Promise<RoleDetail> {
  return requestData<RoleDetail>({
    method: 'GET',
    path: `${API_PREFIX}/roles/${encodeURIComponent(id)}`,
  });
}

export async function createRole(input: {
  code: string;
  name: string;
  description?: string;
}): Promise<RoleDetail> {
  return requestData<RoleDetail>({
    method: 'POST',
    path: `${API_PREFIX}/roles`,
    body: input,
  });
}

export async function updateRole(
  id: string,
  input: { name: string; description?: string },
): Promise<RoleDetail> {
  return requestData<RoleDetail>({
    method: 'PUT',
    path: `${API_PREFIX}/roles/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function deleteRole(id: string): Promise<void> {
  await requestData<unknown>({
    method: 'DELETE',
    path: `${API_PREFIX}/roles/${encodeURIComponent(id)}`,
  });
}

export async function setRolePermissions(
  id: string,
  permissions: string[],
): Promise<RoleDetail> {
  return requestData<RoleDetail>({
    method: 'PUT',
    path: `${API_PREFIX}/roles/${encodeURIComponent(id)}/permissions`,
    body: { permissions },
  });
}

export async function setRoleDataScopes(
  id: string,
  scopes: RoleDataScope[],
): Promise<RoleDetail> {
  return requestData<RoleDetail>({
    method: 'PUT',
    path: `${API_PREFIX}/roles/${encodeURIComponent(id)}/data-scopes`,
    body: { scopes },
  });
}

export async function setRoleFieldPolicies(
  id: string,
  policies: RoleFieldPolicy[],
): Promise<RoleDetail> {
  return requestData<RoleDetail>({
    method: 'PUT',
    path: `${API_PREFIX}/roles/${encodeURIComponent(id)}/field-policies`,
    body: { policies },
  });
}

export async function getAccessCatalog(): Promise<AccessCatalog> {
  return requestData<AccessCatalog>({
    method: 'GET',
    path: `${API_PREFIX}/meta/access-catalog`,
  });
}

export async function listUsers(
  params: { q?: string; page?: number; pageSize?: number } = {},
): Promise<PaginatedResult<UserAdmin>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'q', params.q?.trim());
  return requestPage<UserAdmin>(`${API_PREFIX}/users`, query);
}

export async function createUser(input: {
  login_name: string;
  password: string;
  display_name: string;
  role_ids: string[];
  status?: number;
}): Promise<UserAdmin> {
  return requestData<UserAdmin>({
    method: 'POST',
    path: `${API_PREFIX}/users`,
    body: input,
  });
}

export async function updateUser(
  id: string,
  input: { display_name: string; status: number },
): Promise<void> {
  await requestData<unknown>({
    method: 'PUT',
    path: `${API_PREFIX}/users/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function setUserRoles(id: string, roleIds: string[]): Promise<void> {
  await requestData<unknown>({
    method: 'PUT',
    path: `${API_PREFIX}/users/${encodeURIComponent(id)}/roles`,
    body: { role_ids: roleIds },
  });
}

export async function resetUserPassword(id: string, password: string): Promise<void> {
  await requestData<unknown>({
    method: 'PUT',
    path: `${API_PREFIX}/users/${encodeURIComponent(id)}/password`,
    body: { password },
  });
}

export interface DashboardQuery {
  from?: string;
  to?: string;
}

export async function getDashboardSummary(
  params: DashboardQuery = {},
): Promise<DashboardSummary> {
  const query: Record<string, string> = {};
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  return requestData<DashboardSummary>({
    method: 'GET',
    path: `${API_PREFIX}/dashboard/summary`,
    query,
  });
}

export async function getDashboardTrends(
  params: { days?: number; to?: string } = {},
): Promise<DashboardTrends> {
  const query: Record<string, string> = {};
  if (params.days !== undefined) {
    query.days = String(params.days);
  }
  addQuery(query, 'to', params.to);
  return requestData<DashboardTrends>({
    method: 'GET',
    path: `${API_PREFIX}/dashboard/trends`,
    query,
  });
}

export async function getDashboardTodos(): Promise<DashboardTodos> {
  return requestData<DashboardTodos>({
    method: 'GET',
    path: `${API_PREFIX}/dashboard/todos`,
  });
}

export async function listPartnerPrices(
  params: { partnerId?: string; productId?: string; q?: string; page?: number; pageSize?: number } = {},
): Promise<PaginatedResult<PartnerPrice>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'partner_id', params.partnerId);
  addQuery(query, 'product_id', params.productId);
  addQuery(query, 'q', params.q?.trim());
  return requestPage<PartnerPrice>(`${API_PREFIX}/partner-prices`, query);
}

export async function createPartnerPrice(input: PartnerPriceInput): Promise<PartnerPrice> {
  return requestData<PartnerPrice>({
    method: 'POST',
    path: `${API_PREFIX}/partner-prices`,
    body: input,
  });
}

export async function updatePartnerPrice(
  id: string,
  input: PartnerPriceInput,
): Promise<PartnerPrice> {
  return requestData<PartnerPrice>({
    method: 'PUT',
    path: `${API_PREFIX}/partner-prices/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function deletePartnerPrice(id: string): Promise<void> {
  await requestData<unknown>({
    method: 'DELETE',
    path: `${API_PREFIX}/partner-prices/${encodeURIComponent(id)}`,
  });
}

export async function resolvePartnerPrice(params: {
  partnerId: string;
  productId: string;
  skuId?: string;
  quantity: string;
  date?: string;
}): Promise<PartnerPriceResolution> {
  const query: Record<string, string> = {
    partner_id: params.partnerId,
    product_id: params.productId,
    quantity: params.quantity,
  };
  addQuery(query, 'sku_id', params.skuId);
  addQuery(query, 'date', params.date);
  return requestData<PartnerPriceResolution>({
    method: 'GET',
    path: `${API_PREFIX}/partner-prices/resolve`,
    query,
  });
}

export async function listStock(
  params: StockListParams = {},
): Promise<PaginatedResult<StockRow>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'product_id', params.productId);
  addQuery(query, 'warehouse_id', params.warehouseId);
  addQuery(query, 'q', params.q?.trim());
  return requestPage<StockRow>(`${API_PREFIX}/inventory/stock`, query);
}

export async function listLedger(
  params: LedgerListParams = {},
): Promise<PaginatedResult<LedgerRow>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'product_id', params.productId);
  addQuery(query, 'warehouse_id', params.warehouseId);
  addQuery(query, 'from', params.from);
  addQuery(query, 'to', params.to);
  addQuery(query, 'doc_type', params.docType);
  addQuery(
    query,
    'direction',
    params.direction !== undefined ? String(params.direction) : undefined,
  );
  addQuery(query, 'q', params.q?.trim());
  return requestPage<LedgerRow>(`${API_PREFIX}/inventory/ledger`, query);
}

/* ------------------------------------------------------------------ */
/* Shared request helpers                                             */
/* ------------------------------------------------------------------ */

export async function requestPage<T>(
  path: string,
  query: Record<string, string>,
): Promise<PaginatedResult<T>> {
  const envelope = await requestEnvelope<unknown>({
    method: 'GET',
    path,
    query,
  });
  const items = Array.isArray(envelope.data)
    ? (envelope.data as T[])
    : (extractCollection(envelope.data) as T[]);
  return {
    items,
    total: numberValue(envelope.meta?.total) ?? items.length,
    page: numberValue(envelope.meta?.page) ?? 1,
    pageSize: numberValue(envelope.meta?.page_size) ?? (items.length || 20),
  };
}

export function paginationQuery(page?: number, pageSize?: number): Record<string, string> {
  return {
    page: String(page && page > 0 ? page : 1),
    page_size: String(pageSize && pageSize > 0 ? pageSize : 20),
  };
}

export function addQuery(
  query: Record<string, string>,
  key: string,
  value: string | undefined,
): void {
  if (value !== undefined && value !== '') {
    query[key] = value;
  }
}

export function idempotencyKey(prefix: string): string {
  const random =
    typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
      ? crypto.randomUUID()
      : `${Date.now()}-${Math.random().toString(16).slice(2)}`;
  return `${prefix}-${random}`;
}

/* ------------------------------------------------------------------ */
/* Company profile                                                    */
/* ------------------------------------------------------------------ */

export async function getCompany(): Promise<CompanyProfile> {
  return requestData<CompanyProfile>({
    method: 'GET',
    path: `${API_PREFIX}/company`,
  });
}

export async function updateCompany(
  input: CompanyProfileInput,
): Promise<CompanyProfile> {
  return requestData<CompanyProfile>({
    method: 'PUT',
    path: `${API_PREFIX}/company`,
    body: input,
  });
}

export async function getSystemInfo(): Promise<SystemInfo> {
  if (isTauriRuntime()) {
    return invokeSystemInfo();
  }
  return {
    name: 'StockForge',
    version: '0.1.0',
    tauriVersion: 'browser-fallback',
    os: typeof navigator === 'undefined' ? 'unknown' : navigator.platform,
    arch: 'web',
    debug: import.meta.env.DEV,
  };
}

export async function requestData<T>(request: TransportRequest): Promise<T> {
  const envelope = await requestEnvelope<T>(request);
  return unwrapEnvelope<T>(envelope);
}

export async function requestEnvelope<T>(
  request: TransportRequest,
  allowRefresh = true,
): Promise<Envelope<T>> {
  try {
    return await sendRequest<T>(request);
  } catch (error: unknown) {
    const apiError = toApiError(error);
    const isRefreshCall = request.path.endsWith('/auth/refresh');
    if (
      !isTauriRuntime() &&
      allowRefresh &&
      !isRefreshCall &&
      apiError.status === 401
    ) {
      await refresh();
      try {
        return await sendRequest<T>(request);
      } catch (retryError: unknown) {
        throw toApiError(retryError);
      }
    }
    throw apiError;
  }
}

export function unwrapEnvelope<T>(payload: unknown): T {
  if (!isRecord(payload) || !('data' in payload)) {
    throw invalidResponse('服务器响应不符合统一信封格式');
  }
  return payload.data as T;
}

export function toApiError(error: unknown): ApiError {
  if (error instanceof ApiError) {
    return error;
  }

  if (error instanceof TransportError) {
    return fromTransportError(error);
  }

  if (isRecord(error)) {
    const code = stringValue(error.code) ?? 'CLIENT_ERROR';
    const message = localizedMessage(
      stringValue(error.message_zh),
      stringValue(error.message),
      numberValue(error.status) ?? 0,
      code,
    );
    return new ApiError(message, {
      code,
      status: numberValue(error.status) ?? undefined,
      traceId: stringValue(error.traceId) ?? stringValue(error.trace_id),
      retryable: booleanValue(error.retryable) ?? false,
      details: parseDetails(error.details),
    });
  }

  if (error instanceof Error) {
    return new ApiError(error.message, { code: 'CLIENT_ERROR' });
  }

  return new ApiError('发生未知错误，请稍后重试', { code: 'UNKNOWN' });
}

export function errorMessage(error: unknown): string {
  return toApiError(error).message;
}

function hasChinese(value: string): boolean {
  return /[㐀-鿿]/.test(value);
}

/** Last-resort Chinese text for framework/network errors without message_zh. */
function fallbackErrorMessage(status: number, code: string): string {
  if (status === 0) return '无法连接服务器，请检查地址与网络';
  if (status === 400) return '请求参数有误，请检查填写内容';
  if (status === 401 || code === 'UNAUTHORIZED') return '登录已过期，请重新登录';
  if (status === 403) return '没有执行该操作的权限';
  if (status === 404) return '未找到相关数据';
  if (status === 409) return '操作冲突，请刷新后重试';
  if (status === 422) return '当前单据状态不允许此操作，请刷新后重试';
  if (status === 429) return '操作过于频繁，请稍后再试';
  if (status >= 500) return '服务器处理失败，请稍后重试';
  if (code === 'NETWORK_ERROR') return '无法连接服务器，请检查地址与网络';
  return '操作失败，请稍后重试';
}

function localizedMessage(zh: string | undefined, raw: string | undefined, status: number, code: string): string {
  if (zh?.trim()) return zh.trim();
  if (raw?.trim() && hasChinese(raw)) return raw;
  return fallbackErrorMessage(status, code);
}

function fromTransportError(error: TransportError): ApiError {
  const payload = isRecord(error.payload) ? error.payload : null;
  const errorRecord = isRecord(payload?.error) ? payload.error : payload;
  const apiPayload = errorRecord as ApiErrorPayload | null;

  const code =
    stringValue(apiPayload?.code) ??
    (error.status === 401 ? 'UNAUTHORIZED' : 'NETWORK_ERROR');
  const message = localizedMessage(
    stringValue(apiPayload?.message_zh),
    stringValue(apiPayload?.message),
    error.status,
    code,
  );

  return new ApiError(message, {
    code,
    status: error.status,
    traceId: stringValue(apiPayload?.trace_id),
    retryable: error.status === 0 || error.status === 429 || error.status >= 500,
    details: parseDetails(apiPayload?.details),
  });
}

function invalidResponse(message: string): ApiError {
  return new ApiError(message, {
    code: 'INVALID_RESPONSE',
    status: 502,
  });
}

function extractCollection(data: unknown): unknown[] {
  if (Array.isArray(data)) {
    return data;
  }
  if (isRecord(data)) {
    const items = data.items ?? data.list ?? data.results;
    if (Array.isArray(items)) {
      return items;
    }
  }
  return [];
}

function isDocumentTypeSummary(value: unknown): value is DocumentTypeSummary {
  return (
    isRecord(value) &&
    typeof value.doc_type === 'string' &&
    typeof value.name === 'string'
  );
}

function parseDetails(value: unknown): FieldError[] {
  if (!Array.isArray(value)) {
    return [];
  }
  return value
    .filter(
      (item): item is FieldError =>
        isRecord(item) &&
        typeof item.field === 'string' &&
        typeof item.message === 'string',
    )
    .map((item) => ({
      ...item,
      message: item.message_zh?.trim() || item.message,
    }));
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function stringValue(value: unknown): string | undefined {
  return typeof value === 'string' ? value : undefined;
}

export function numberValue(value: unknown): number | undefined {
  if (typeof value === 'number' && Number.isFinite(value)) {
    return value;
  }
  if (typeof value === 'string' && value.trim() !== '') {
    const parsed = Number(value);
    return Number.isFinite(parsed) ? parsed : undefined;
  }
  return undefined;
}

function booleanValue(value: unknown): boolean | undefined {
  return typeof value === 'boolean' ? value : undefined;
}

/** Kept for callers that want to issue a typed non-envelope request. */
export async function rawRequest<T>(
  method: HttpMethod,
  path: string,
  body?: unknown,
): Promise<Envelope<T>> {
  return requestEnvelope<T>({ method, path, body });
}

/* ------------------------------------------------------------------ */
/* Software license                                                   */
/* ------------------------------------------------------------------ */

export async function getLicenseStatus(): Promise<LicenseStatus> {
  return requestData<LicenseStatus>({
    method: 'GET',
    path: `${API_PREFIX}/system/license`,
  });
}

export async function getLicenseMachine(): Promise<LicenseMachineInfo> {
  return requestData<LicenseMachineInfo>({
    method: 'GET',
    path: `${API_PREFIX}/system/license/machine`,
  });
}

export async function exportMachineFile(): Promise<LicenseFileExport> {
  return requestData<LicenseFileExport>({
    method: 'GET',
    path: `${API_PREFIX}/system/license/machine-file`,
  });
}

export async function exportLicense(): Promise<LicenseExport> {
  return requestData<LicenseExport>({
    method: 'GET',
    path: `${API_PREFIX}/system/license/export`,
  });
}

export async function importLicense(
  licenseBase64: string,
): Promise<LicenseStatus> {
  return requestData<LicenseStatus>({
    method: 'POST',
    path: `${API_PREFIX}/system/license/import`,
    body: { license_base64: licenseBase64 },
  });
}

export async function refreshLicense(): Promise<LicenseStatus> {
  return requestData<LicenseStatus>({
    method: 'POST',
    path: `${API_PREFIX}/system/license/refresh`,
  });
}

export async function listLicenseClients(params: {
  status?: string;
  type?: string;
} = {}): Promise<LicenseClientList> {
  const query: Record<string, string> = {};
  addQuery(query, 'status', params.status);
  addQuery(query, 'type', params.type);
  return requestData<LicenseClientList>({
    method: 'GET',
    path: `${API_PREFIX}/system/license/clients`,
    query,
  });
}

export async function approveLicenseClient(
  id: string,
): Promise<LicenseClient> {
  return requestData<LicenseClient>({
    method: 'POST',
    path: `${API_PREFIX}/system/license/clients/${id}/approve`,
  });
}

export async function blockLicenseClient(id: string): Promise<LicenseClient> {
  return requestData<LicenseClient>({
    method: 'POST',
    path: `${API_PREFIX}/system/license/clients/${id}/block`,
  });
}

export async function restoreLicenseClient(id: string): Promise<LicenseClient> {
  return requestData<LicenseClient>({
    method: 'POST',
    path: `${API_PREFIX}/system/license/clients/${id}/restore`,
  });
}
