<script setup lang="ts">
import PageHeader from './PageHeader.vue';

interface PlaceholderItem {
  title: string;
  detail: string;
  tag?: string;
}

interface Props {
  eyebrow?: string;
  title: string;
  description: string;
  items: PlaceholderItem[];
}

withDefaults(defineProps<Props>(), {
  eyebrow: 'M0 SKELETON',
});
</script>

<template>
  <section class="placeholder-page">
    <PageHeader :eyebrow="eyebrow" :title="title" :description="description">
      <template #actions>
        <slot name="actions" />
      </template>
    </PageHeader>

    <div class="placeholder-grid">
      <article
        v-for="(item, index) in items"
        :key="item.title"
        class="placeholder-card"
      >
        <span class="placeholder-card__index">{{ String(index + 1).padStart(2, '0') }}</span>
        <div>
          <div class="placeholder-card__title-row">
            <h2>{{ item.title }}</h2>
            <span v-if="item.tag" class="placeholder-card__tag">{{ item.tag }}</span>
          </div>
          <p>{{ item.detail }}</p>
        </div>
      </article>
    </div>

    <slot />
  </section>
</template>

<style scoped>
.placeholder-page {
  width: min(1160px, 100%);
}

.placeholder-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1px;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--line);
}

.placeholder-card {
  display: flex;
  gap: 18px;
  padding: 26px;
  background: var(--surface);
}

.placeholder-card__index {
  color: var(--forge-orange);
  font-family: var(--font-mono);
  font-size: 0.75rem;
  font-weight: 700;
}

.placeholder-card__title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.placeholder-card h2 {
  margin: 0;
  color: var(--ink-strong);
  font-size: 1rem;
  font-weight: 680;
}

.placeholder-card p {
  margin: 8px 0 0;
  color: var(--ink-muted);
  font-size: 0.85rem;
  line-height: 1.6;
}

.placeholder-card__tag {
  padding: 3px 8px;
  border: 1px solid var(--line);
  border-radius: 999px;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

@media (max-width: 820px) {
  .placeholder-grid {
    grid-template-columns: 1fr;
  }
}
</style>
