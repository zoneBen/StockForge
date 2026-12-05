<!-- Small inline line-icon set for the sidebar. -->
<script setup lang="ts">
import { computed } from 'vue';
import { NAV_ICON_PATHS, type NavIconName } from './navIconModel';

const props = withDefaults(defineProps<{ name: NavIconName; size?: number }>(), {
  size: 16,
});

const iconPaths = computed(() => NAV_ICON_PATHS[props.name] ?? NAV_ICON_PATHS.dot);
</script>

<template>
  <svg
    class="nav-icon"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.7"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path v-for="(path, index) in iconPaths" :key="index" :d="path" />
  </svg>
</template>

<style scoped>
.nav-icon {
  display: block;
  flex: 0 0 auto;
}
</style>
