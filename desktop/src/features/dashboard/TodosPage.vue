<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import { errorMessage, getDashboardTodos } from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDateTime } from '@/utils/date';
import { formatMoney } from '@/utils/money';
import { severityTone } from './dashboardModel';
import type { DashboardTodos } from '@/api/types';

const capabilities = useCapabilitiesStore();
const todos = ref<DashboardTodos | null>(null);
const loading = ref(true);
const loadError = ref<string | null>(null);
const showClear = ref(false);

const canView = computed(() => capabilities.can('reporting.dashboard.view'));
const items = computed(() => todos.value?.items ?? []);
const visibleItems = computed(() =>
  showClear.value ? items.value : items.value.filter((item) => item.count > 0),
);
const openCategories = computed(() => items.value.filter((item) => item.count > 0).length);
const totalCount = computed(() =>
  items.value.reduce((total, item) => total + item.count, 0),
);

async function load(): Promise<void> {
  if (!canView.value) {
    loading.value = false;
    return;
  }
  loading.value = true;
  loadError.value = null;
  try {
    todos.value = await getDashboardTodos();
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
  } finally {
    loading.value = false;
  }
}

onMounted(load);
</script>

<template>
  <section class="todos-page">
    <PageHeader
      eyebrow="FORGE / TODO CENTER"
      title="待办中心"
      description="待审核、草稿、库存预警、逾期应收应付与工作单交期。每个分类都按当前账号的权限与数据范围计算。"
    >
      <template #actions>
        <button class="refresh" type="button" :disabled="loading" @click="load">
          {{ loading ? '刷新中…' : '刷新' }}
        </button>
      </template>
    </PageHeader>

    <div v-if="!canView" class="empty">
      <p class="eyebrow">NO ACCESS</p>
      <h2>当前账号没有待办中心权限</h2>
      <p>需要 <code>reporting.dashboard.view</code>。请联系管理员授权。</p>
    </div>

    <template v-else>
      <p v-if="loadError" class="load-error">
        {{ loadError }}
        <button type="button" @click="load">重试</button>
      </p>

      <div class="summary-strip">
        <div>
          <span>待处理分类</span>
          <strong>{{ openCategories }}</strong>
        </div>
        <div>
          <span>事项合计</span>
          <strong>{{ totalCount }}</strong>
        </div>
        <div>
          <span>数据时间</span>
          <strong class="mono">
            {{ todos ? formatDateTime(todos.generated_at) : '—' }}
          </strong>
        </div>
        <label class="toggle">
          <input v-model="showClear" type="checkbox" />
          <span>显示已清零分类</span>
        </label>
      </div>

      <div v-if="visibleItems.length" class="todo-grid">
        <article
          v-for="item in visibleItems"
          :key="item.code"
          class="todo-card"
          :class="`todo-card--${severityTone(item.severity)}`"
        >
          <header>
            <span class="todo-card__code">{{ item.code }}</span>
            <span class="todo-card__severity">{{ severityTone(item.severity) }}</span>
          </header>
          <h2>{{ item.title }}</h2>
          <p>{{ item.detail }}</p>
          <div class="todo-card__metric">
            <strong>{{ item.count }}</strong>
            <span v-if="item.amount">{{ formatMoney(item.amount) }}</span>
          </div>
          <RouterLink :to="item.link" class="todo-card__link">
            去处理 <span aria-hidden="true">→</span>
          </RouterLink>
        </article>
      </div>
      <div v-else class="empty empty--calm">
        <p class="eyebrow">ALL CLEAR</p>
        <h2>当前没有需要处理的事项</h2>
        <p>勾选“显示已清零分类”可以查看全部授权分类。</p>
      </div>
    </template>
  </section>
</template>

<style scoped>
.todos-page {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.refresh {
  padding: 9px 16px;
  border: 1px solid var(--line);
  border-radius: 999px;
  background: var(--surface);
  color: var(--ink-strong);
  font-size: 0.76rem;
  font-weight: 700;
  cursor: pointer;
}

.refresh:disabled {
  opacity: 0.5;
  cursor: default;
}

.eyebrow {
  margin: 0;
  color: var(--forge-orange);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  font-weight: 700;
  letter-spacing: 0.16em;
}

.summary-strip {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 30px;
  padding: 16px 20px;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface);
}

.summary-strip div {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.summary-strip span {
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.summary-strip strong {
  color: var(--ink-strong);
  font-family: var(--font-editorial);
  font-size: 1.35rem;
  font-weight: 600;
}

.summary-strip strong.mono {
  font-family: var(--font-mono);
  font-size: 0.78rem;
  font-weight: 500;
}

.toggle {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-left: auto;
  color: var(--ink-muted);
  font-size: 0.72rem;
  cursor: pointer;
}

.todo-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
}

.todo-card {
  position: relative;
  display: flex;
  flex-direction: column;
  min-height: 210px;
  padding: 20px;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: var(--radius-xl);
  background: var(--surface);
  box-shadow: var(--shadow-sm);
}

.todo-card::before {
  position: absolute;
  inset: 0 0 auto 0;
  height: 3px;
  background: var(--todo-accent, var(--line-strong));
  content: '';
}

.todo-card--danger {
  --todo-accent: #b43728;
}
.todo-card--warning {
  --todo-accent: #c9861a;
}
.todo-card--info {
  --todo-accent: #3c6e91;
}

.todo-card header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.todo-card__code {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.6rem;
  letter-spacing: 0.12em;
}

.todo-card__severity {
  color: var(--todo-accent);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  text-transform: uppercase;
  letter-spacing: 0.12em;
}

.todo-card h2 {
  margin: 14px 0 0;
  color: var(--ink-strong);
  font-size: 1.02rem;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.todo-card p {
  margin: 6px 0 0;
  color: var(--ink-faint);
  font-size: 0.72rem;
  line-height: 1.5;
}

.todo-card__metric {
  display: flex;
  align-items: baseline;
  gap: 10px;
  margin-top: auto;
  padding-top: 18px;
}

.todo-card__metric strong {
  color: var(--ink-strong);
  font-family: var(--font-editorial);
  font-size: 2rem;
  font-weight: 600;
  line-height: 1;
}

.todo-card__metric span {
  color: var(--ink-muted);
  font-family: var(--font-mono);
  font-size: 0.72rem;
}

.todo-card__link {
  align-self: flex-start;
  margin-top: 12px;
  color: var(--forge-orange-deep);
  font-size: 0.7rem;
  font-weight: 700;
  text-decoration: none;
}

.todo-card__link:hover {
  text-decoration: underline;
}

.empty {
  padding: 46px;
  border: 1px dashed var(--line-strong);
  border-radius: var(--radius-xl);
  background: var(--surface);
}

.empty h2 {
  margin: 8px 0 10px;
  color: var(--ink-strong);
}

.empty p {
  max-width: 70ch;
  margin: 0;
  color: var(--ink-muted);
  line-height: 1.7;
}

.empty code {
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--forge-orange-wash);
  color: var(--forge-orange-deep);
  font-family: var(--font-mono);
  font-size: 0.75rem;
}

.empty--calm {
  border-style: solid;
  border-color: var(--line);
}

.load-error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin: 0;
  padding: 11px 14px;
  border: 1px solid rgba(180, 55, 40, 0.3);
  border-radius: var(--radius-sm);
  background: rgba(180, 55, 40, 0.07);
  color: #8d2d20;
  font-size: 0.82rem;
}

.load-error button {
  border: 0;
  background: transparent;
  color: inherit;
  font-weight: 700;
  text-decoration: underline;
  cursor: pointer;
}

@media (max-width: 1080px) {
  .todo-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 720px) {
  .todo-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .toggle {
    margin-left: 0;
  }
}
</style>
