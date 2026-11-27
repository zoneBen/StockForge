import type { Directive } from 'vue';
import { useCapabilitiesStore } from '@/stores/capabilities';

export type PermissionValue = string | string[];

type PermissionElement = HTMLElement & {
  __sfPermissionDisplay?: string;
  __sfPermissionStop?: () => void;
};

/**
 * v-perm directive. An array means "any of these permissions"; an empty value
 * is allowed. The server remains authoritative, this only shapes the UI.
 *
 *   <a-button v-perm="'inventory.transfer.create'">调拨</a-button>
 *   <a-button v-perm="['a.view', 'a.manage']">查看</a-button>
 */
export const permissionDirective: Directive<PermissionElement, PermissionValue> = {
  mounted(element, binding) {
    const store = useCapabilitiesStore();
    element.__sfPermissionDisplay = element.style.display;
    applyPermission(element, binding.value);
    element.__sfPermissionStop = store.$subscribe(
      () => {
        applyPermission(element, binding.value);
      },
      { detached: true },
    );
  },
  updated(element, binding) {
    applyPermission(element, binding.value);
  },
  unmounted(element) {
    element.__sfPermissionStop?.();
    delete element.__sfPermissionStop;
    delete element.__sfPermissionDisplay;
  },
};

function applyPermission(
  element: PermissionElement,
  value: PermissionValue | undefined,
): void {
  const store = useCapabilitiesStore();
  const required = normalize(value);
  const allowed = required.length === 0 || store.canAny(required);

  if (allowed) {
    element.style.display = element.__sfPermissionDisplay ?? '';
    element.removeAttribute('aria-hidden');
    return;
  }

  element.style.display = 'none';
  element.setAttribute('aria-hidden', 'true');
}

function normalize(value: PermissionValue | undefined): string[] {
  if (!value) {
    return [];
  }
  return Array.isArray(value) ? value : [value];
}
