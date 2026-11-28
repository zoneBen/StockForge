import { describe, expect, it } from 'vitest';
import type { PermissionDef, RoleDataScope } from '@/api/types';
import {
  emptyScope,
  groupPermissions,
  normalizeScopes,
  permissionsForGroup,
  resourceKind,
  slugifyCode,
  toggleGroup,
} from '@/features/system/roleAdminModel';

const permissions: PermissionDef[] = [
  { code: 'system.role.view', name: '查看角色', type: 'MENU', sort_no: 21 },
  { code: 'system.role.manage', name: '角色管理', type: 'ACTION', parent_code: 'system.role.view', sort_no: 22 },
  { code: 'sales.sales_order.view', name: '查看销售订单', type: 'MENU', sort_no: 300 },
  { code: 'sales.sales_order.create', name: '新增销售订单', type: 'ACTION', parent_code: 'sales.sales_order.view', sort_no: 301 },
];

describe('roleAdminModel', () => {
  it('groups and sorts permissions', () => {
    const groups = groupPermissions(permissions);
    expect(groups.map((group) => group.prefix)).toEqual(['sales', 'system']);
    expect(groups[1].label).toBe('系统与安全');
    expect(groups[1].items[0].code).toBe('system.role.view');
  });

  it('toggles every permission in a group', () => {
    const group = groupPermissions(permissions)[1];
    const selected = toggleGroup([], group, true);
    expect(selected).toHaveLength(2);
    expect(permissionsForGroup(group, selected)).toEqual([group.items[0].code, group.items[1].code]);
    expect(toggleGroup(selected, group, false)).toEqual([]);
  });

  it('classifies data-scope resources', () => {
    expect(resourceKind('inventory.stock')).toBe('warehouse');
    expect(resourceKind('masterdata.partner')).toBe('partner');
    expect(resourceKind('sales.sales_delivery')).toBe('partner');
    expect(resourceKind('finance.account')).toBe('account');
  });

  it('clears custom ids for ALL scopes', () => {
    const scopes: RoleDataScope[] = [
      { ...emptyScope('inventory.stock'), scope_type: 'CUSTOM', warehouse_ids: ['1'] },
      { ...emptyScope('masterdata.partner'), scope_type: 'ALL', partner_ids: ['2'] },
    ];
    const normalized = normalizeScopes(scopes);
    expect(normalized[0].warehouse_ids).toEqual(['1']);
    expect(normalized[1].partner_ids).toEqual([]);
  });

  it('slugifies role names', () => {
    expect(slugifyCode('Sales Manager')).toBe('sales_manager');
    expect(slugifyCode('销售')).toBe('role');
    expect(slugifyCode('a')).toBe('role');
  });
});
