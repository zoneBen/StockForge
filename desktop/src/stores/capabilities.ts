import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import { errorMessage, getCapabilities } from '@/api/client';
import type { Capabilities, DataScope, FieldPolicy } from '@/api/types';

const VISIBLE: FieldPolicy = 'VISIBLE';

export const useCapabilitiesStore = defineStore('capabilities', () => {
  const user = ref<Capabilities['user'] | null>(null);
  const permissions = ref<string[]>([]);
  const dataScopes = ref<Record<string, DataScope>>({});
  const fieldPolicies = ref<Record<string, Record<string, FieldPolicy>>>({});
  const permissionVersion = ref(0);
  const serverVersion = ref('');
  const minClientVersion = ref<Capabilities['min_client_version'] | null>(null);
  const loaded = ref(false);
  const loading = ref(false);
  const error = ref<string | null>(null);

  const permissionCount = computed(() => permissions.value.length);

  function can(permission: string): boolean {
    const required = permission.trim();
    if (!required) {
      return true;
    }
    return permissions.value.some((granted) => {
      if (granted === '*' || granted === required) {
        return true;
      }
      return (
        granted.endsWith('.*') &&
        required.startsWith(granted.slice(0, granted.length - 1))
      );
    });
  }

  function canAny(required: readonly string[]): boolean {
    return required.some((permission) => can(permission));
  }

  function fieldPolicy(resource: string, field: string): FieldPolicy {
    const raw = fieldPolicies.value[resource]?.[field];
    if (typeof raw !== 'string') {
      return VISIBLE;
    }
    const normalized = raw.toUpperCase();
    return normalized === 'MASKED' || normalized === 'HIDDEN'
      ? normalized
      : VISIBLE;
  }

  function dataScope(resource: string): DataScope | null {
    return dataScopes.value[resource] ?? null;
  }

  function hydrate(data: Capabilities): void {
    user.value = data.user ?? null;
    permissions.value = Array.isArray(data.permissions) ? data.permissions : [];
    dataScopes.value = data.data_scopes ?? {};
    fieldPolicies.value = data.field_policies ?? {};
    permissionVersion.value = data.permission_version ?? 0;
    serverVersion.value = data.server_version ?? '';
    minClientVersion.value = data.min_client_version ?? null;
    loaded.value = true;
  }

  async function load(): Promise<void> {
    if (loading.value) {
      return;
    }
    loading.value = true;
    error.value = null;
    try {
      const data = await getCapabilities();
      hydrate(data);
    } catch (loadError: unknown) {
      error.value = errorMessage(loadError);
      throw loadError;
    } finally {
      loading.value = false;
    }
  }

  function reset(): void {
    user.value = null;
    permissions.value = [];
    dataScopes.value = {};
    fieldPolicies.value = {};
    permissionVersion.value = 0;
    serverVersion.value = '';
    minClientVersion.value = null;
    loaded.value = false;
    loading.value = false;
    error.value = null;
  }

  return {
    user,
    permissions,
    dataScopes,
    fieldPolicies,
    permissionVersion,
    serverVersion,
    minClientVersion,
    loaded,
    loading,
    error,
    permissionCount,
    can,
    canAny,
    fieldPolicy,
    dataScope,
    hydrate,
    load,
    reset,
  };
});
