<script setup lang="ts">
import { computed } from 'vue';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatMoney } from '@/utils/money';
import type { FieldPolicy } from '@/api/types';

interface Props {
  value: string | number | null | undefined;
  /** Capability resource key, for example `inventory.stock`. */
  resource?: string;
  /** Field key inside the resource policy map. */
  field?: string;
  /** Explicit policy wins over the capability lookup (useful in previews). */
  policy?: FieldPolicy;
  currency?: string;
  locale?: string;
  strong?: boolean;
}

const props = withDefaults(defineProps<Props>(), {
  resource: undefined,
  field: undefined,
  policy: undefined,
  currency: 'CNY',
  locale: 'zh-CN',
  strong: false,
});

const capabilities = useCapabilitiesStore();

const effectivePolicy = computed<FieldPolicy>(() => {
  if (props.policy) {
    return props.policy;
  }
  if (props.resource && props.field) {
    return capabilities.fieldPolicy(props.resource, props.field);
  }
  return 'VISIBLE';
});

const display = computed(() => {
  if (effectivePolicy.value === 'HIDDEN') {
    return '—';
  }
  if (effectivePolicy.value === 'MASKED') {
    return '••••';
  }
  return formatMoney(props.value, {
    currency: props.currency,
    locale: props.locale,
  });
});

const label = computed(() => {
  if (effectivePolicy.value === 'HIDDEN') {
    return '无权查看该金额';
  }
  if (effectivePolicy.value === 'MASKED') {
    return '金额已按字段策略屏蔽';
  }
  return display.value;
});
</script>

<template>
  <span
    class="money-text"
    :class="[
      `money-text--${effectivePolicy.toLowerCase()}`,
      { 'money-text--strong': strong },
    ]"
    :aria-label="label"
  >
    {{ display }}
  </span>
</template>

<style scoped>
.money-text {
  font-family: var(--font-money);
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.01em;
  white-space: nowrap;
}

.money-text--strong {
  font-weight: 680;
  color: var(--ink-strong);
}

.money-text--masked {
  color: var(--ink-muted);
  letter-spacing: 0.08em;
}

.money-text--hidden {
  color: var(--ink-faint);
}
</style>
