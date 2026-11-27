<script setup lang="ts">
import { onUnmounted, watch } from 'vue';

interface Props {
  open: boolean;
  title: string;
  eyebrow?: string;
  width?: string;
}

const props = withDefaults(defineProps<Props>(), {
  eyebrow: 'EDIT',
  width: '',
});

const emit = defineEmits<{
  close: [];
}>();

function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    emit('close');
  }
}

watch(
  () => props.open,
  (open) => {
    if (typeof window === 'undefined') {
      return;
    }
    if (open) {
      window.addEventListener('keydown', onKeydown);
    } else {
      window.removeEventListener('keydown', onKeydown);
    }
  },
);

onUnmounted(() => {
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', onKeydown);
  }
});
</script>

<template>
  <Teleport to="body">
    <button
      v-if="open"
      class="drawer-scrim"
      type="button"
      aria-label="关闭抽屉"
      @click="emit('close')"
    />
    <aside
      v-if="open"
      class="drawer"
      :style="width ? { width } : undefined"
      role="dialog"
      aria-modal="true"
      :aria-label="title"
    >
      <header class="drawer-head">
        <div>
          <p class="eyebrow">{{ eyebrow }}</p>
          <h2>{{ title }}</h2>
        </div>
        <button
          class="drawer-close"
          type="button"
          aria-label="关闭"
          @click="emit('close')"
        >
          ×
        </button>
      </header>

      <div class="drawer-body">
        <slot />
      </div>

      <footer v-if="$slots.footer" class="drawer-foot">
        <slot name="footer" />
      </footer>
    </aside>
  </Teleport>
</template>
