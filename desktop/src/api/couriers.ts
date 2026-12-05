import { addQuery, requestData } from './client';
import type { Courier, CourierInput } from './types';

const API_PREFIX = '/api/v1';

export async function listCouriers(enabled = true): Promise<Courier[]> {
  const query: Record<string, string> = {};
  addQuery(query, 'enabled', enabled ? 'true' : undefined);
  addQuery(query, 'page_size', '200');
  return requestData<Courier[]>({
    method: 'GET',
    path: `${API_PREFIX}/couriers`,
    query,
  });
}

export async function createCourier(input: CourierInput): Promise<Courier> {
  return requestData<Courier>({
    method: 'POST',
    path: `${API_PREFIX}/couriers`,
    body: input,
  });
}

export async function updateCourier(
  id: string,
  input: CourierInput,
): Promise<Courier> {
  return requestData<Courier>({
    method: 'PUT',
    path: `${API_PREFIX}/couriers/${encodeURIComponent(id)}`,
    body: input,
  });
}

export async function deleteCourier(id: string): Promise<void> {
  await requestData<unknown>({
    method: 'DELETE',
    path: `${API_PREFIX}/couriers/${encodeURIComponent(id)}`,
  });
}
