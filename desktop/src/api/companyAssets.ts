import { requestData } from './client';

/**
 * Named company images that print templates reference as
 * `company.asset.<code>`. Types are local to this module so the shared
 * `api/types.ts` surface stays untouched.
 */

const API_PREFIX = '/api/v1';

export interface CompanyAsset {
  id: string;
  code: string;
  name: string;
  file_id: string;
  sort_order: number;
  created_at: string;
}

export interface CompanyAssetCreateInput {
  code: string;
  name: string;
  file_id: string;
  sort_order?: number;
}

export interface CompanyAssetUpdateInput {
  name: string;
  file_id?: string;
  sort_order?: number;
}

export async function listCompanyAssets(): Promise<CompanyAsset[]> {
  return requestData<CompanyAsset[]>({
    method: 'GET',
    path: `${API_PREFIX}/company/assets`,
  });
}

export async function createCompanyAsset(
  input: CompanyAssetCreateInput,
): Promise<CompanyAsset> {
  return requestData<CompanyAsset>({
    method: 'POST',
    path: `${API_PREFIX}/company/assets`,
    body: input,
  });
}

export async function updateCompanyAsset(
  id: string,
  input: CompanyAssetUpdateInput,
): Promise<CompanyAsset> {
  return requestData<CompanyAsset>({
    method: 'PUT',
    path: `${API_PREFIX}/company/assets/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function deleteCompanyAsset(id: string): Promise<void> {
  await requestData<unknown>({
    method: 'DELETE',
    path: `${API_PREFIX}/company/assets/${encodeURIComponent(id)}`,
  });
}

/** Mirrors the server normalization: trim, lowercase, safe identifier. */
export function normalizeAssetCode(raw: string): string {
  return raw.trim().toLowerCase();
}

export function isValidAssetCode(code: string): boolean {
  return /^[a-z0-9_]{1,32}$/.test(code);
}
