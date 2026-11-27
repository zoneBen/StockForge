<script setup lang="ts">
interface Props {
  eyebrow?: string;
  title: string;
  description?: string;
}

withDefaults(defineProps<Props>(), {
  eyebrow: 'STOCKFORGE',
  description: '',
});
</script>

<template>
  <header class="page-header">
    <div class="page-header__copy">
      <p class="page-header__eyebrow">{{ eyebrow }}</p>
      <h1>{{ title }}</h1>
      <p v-if="description" class="page-header__description">{{ description }}</p>
    </div>
    <div v-if="$slots.actions" class="page-header__actions">
      <slot name="actions" />
    </div>
  </header>
</template>

<style scoped>
.page-header {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 24px;
  margin-bottom: 28px;
}

.page-header__copy {
  min-width: 0;
}

.page-header__eyebrow {
  margin: 0 0 8px;
  color: var(--forge-orange);
  font-family: var(--font-mono);
  font-size: 0.68rem;
  font-weight: 700;
  letter-spacing: 0.18em;
}

h1 {
  margin: 0;
  color: var(--ink-strong);
  font-size: clamp(1.7rem, 1.35rem + 1vw, 2.35rem);
  font-weight: 720;
  letter-spacing: -0.035em;
  line-height: 1.05;
}

.page-header__description {
  max-width: 62ch;
  margin: 10px 0 0;
  color: var(--ink-muted);
  font-size: 0.92rem;
  line-height: 1.6;
}

.page-header__actions {
  display: flex;
  flex: 0 0 auto;
  gap: 10px;
}

@media (max-width: 720px) {
  .page-header {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
