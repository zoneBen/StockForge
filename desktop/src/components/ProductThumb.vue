<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { absoluteFileUrl } from '@/api/files';

/**
 * Rounded product thumbnail with a neutral placeholder. Missing URLs and load
 * failures both fall back to the bundled placeholder so lists never break.
 */
const props = withDefaults(
  defineProps<{
    url?: string | null;
    size?: number;
    alt?: string;
  }>(),
  {
    url: null,
    size: 36,
    alt: '',
  },
);

const failed = ref(false);

watch(
  () => props.url,
  () => {
    failed.value = false;
  },
);

const src = computed(() => {
  const resolved = failed.value ? '' : absoluteFileUrl(props.url);
  return resolved || '/product-placeholder.svg';
});

function onError(): void {
  failed.value = true;
}
</script>

<template>
  <img
    class="product-thumb"
    :src="src"
    :width="size"
    :height="size"
    :alt="alt || '商品图片'"
    loading="lazy"
    @error="onError"
  />
</template>

<style scoped>
.product-thumb {
  display: block;
  flex: 0 0 auto;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface-muted);
  object-fit: cover;
}
</style>
