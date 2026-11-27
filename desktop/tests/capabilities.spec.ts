import { beforeEach, describe, expect, it } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import { useCapabilitiesStore } from '../src/stores/capabilities';
import type { Capabilities } from '../src/api/types';

const fixture: Capabilities = {
  user: {
    id: '1001',
    display_name: '张三',
    roles: ['仓库管理员'],
  },
  permissions: ['inventory.stock.view', 'inventory.transfer.*'],
  data_scopes: {
    'inventory.stock': { type: 'CUSTOM', warehouse_ids: ['1', '2'] },
  },
  field_policies: {
    'inventory.stock': {
      purchase_price: 'MASKED',
      stock_amount: 'HIDDEN',
    },
  },
  permission_version: 42,
  server_version: '1.0.0',
  min_client_version: { desktop: '1.0.0', mobile: '1.0.0' },
};

describe('capabilities store', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('checks exact and wildcard permissions', () => {
    const store = useCapabilitiesStore();
    store.hydrate(fixture);

    expect(store.can('inventory.stock.view')).toBe(true);
    expect(store.can('inventory.transfer.create')).toBe(true);
    expect(store.can('finance.payment.create')).toBe(false);
  });

  it('resolves data scopes and field policies', () => {
    const store = useCapabilitiesStore();
    store.hydrate(fixture);

    expect(store.dataScope('inventory.stock')?.warehouse_ids).toEqual(['1', '2']);
    expect(store.fieldPolicy('inventory.stock', 'purchase_price')).toBe('MASKED');
    expect(store.fieldPolicy('inventory.stock', 'stock_amount')).toBe('HIDDEN');
    expect(store.fieldPolicy('inventory.stock', 'quantity')).toBe('VISIBLE');
  });
});
