import type { PermissionDef, RoleDataScope, RoleFieldPolicy } from '@/api/types';

export interface PermissionGroup {
  prefix: string;
  label: string;
  items: PermissionDef[];
}

const GROUP_LABELS: Record<string, string> = {
  meta: '元数据',
  system: '系统与安全',
  masterdata: '主数据',
  purchasing: '采购',
  sales: '销售与零售',
  inventory: '库存',
  manufacturing: '生产',
  finance: '财务',
  contract: '合同',
  printing: '打印',
  reporting: '报表与看板',
};

export function groupPermissions(permissions: PermissionDef[]): PermissionGroup[] {
  const groups = new Map<string, PermissionGroup>();
  for (const permission of permissions) {
    const prefix = permission.code.split('.')[0] ?? permission.code;
    let group = groups.get(prefix);
    if (!group) {
      group = { prefix, label: GROUP_LABELS[prefix] ?? prefix, items: [] };
      groups.set(prefix, group);
    }
    group.items.push(permission);
  }
  return Array.from(groups.values())
    .sort((a, b) => a.prefix.localeCompare(b.prefix))
    .map((group) => ({
      ...group,
      items: [...group.items].sort(
        (a, b) => (a.sort_no ?? 0) - (b.sort_no ?? 0) || a.code.localeCompare(b.code),
      ),
    }));
}

export function permissionGroupLabel(prefix: string): string {
  return GROUP_LABELS[prefix] ?? prefix;
}

/** Which reference list a data-scope row should offer. */
export function resourceKind(resource: string): 'warehouse' | 'partner' | 'account' {
  if (resource === 'finance.account' || resource === 'finance.payment') {
    return 'account';
  }
  if (
    resource === 'masterdata.partner' ||
    resource === 'finance.ar_ap' ||
    resource.startsWith('sales.') ||
    resource.startsWith('purchasing.')
  ) {
    return 'partner';
  }
  return 'warehouse';
}

export function emptyScope(resource: string): RoleDataScope {
  return {
    resource,
    scope_type: 'ALL',
    warehouse_ids: [],
    partner_ids: [],
    account_ids: [],
  };
}

export function emptyPolicy(resource: string, fieldKey = ''): RoleFieldPolicy {
  return { resource, field_key: fieldKey, access: 'MASKED' };
}

export function normalizeScopes(scopes: RoleDataScope[]): RoleDataScope[] {
  return scopes.map((scope) =>
    scope.scope_type === 'ALL'
      ? { ...scope, warehouse_ids: [], partner_ids: [], account_ids: [] }
      : scope,
  );
}

export function permissionsForGroup(group: PermissionGroup, selected: string[]): string[] {
  return group.items
    .filter((permission) => selected.includes(permission.code))
    .map((permission) => permission.code);
}

export function toggleGroup(
  selected: string[],
  group: PermissionGroup,
  checked: boolean,
): string[] {
  const codes = new Set(selected);
  for (const permission of group.items) {
    if (checked) {
      codes.add(permission.code);
    } else {
      codes.delete(permission.code);
    }
  }
  return Array.from(codes);
}

export function policyKey(policy: RoleFieldPolicy): string {
  return `${policy.resource}.${policy.field_key}`;
}

export function slugifyCode(name: string, fallback = 'role'): string {
  const ascii = name
    .toLowerCase()
    .replace(/[^a-z0-9_]+/g, '_')
    .replace(/^_+|_+$/g, '');
  const base = ascii.length >= 2 ? ascii : fallback;
  return base.slice(0, 64);
}
