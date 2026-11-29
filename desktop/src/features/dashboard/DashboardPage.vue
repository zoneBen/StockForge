<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { RouterLink, useRouter } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import {
  errorMessage,
  getDashboardSummary,
  getDashboardTodos,
  getDashboardTrends,
} from '@/api/client';
import { listShortage } from '@/api/manufacturing';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { useSessionStore } from '@/stores/session';
import { formatDate, todayIso, weekdayLabel } from '@/utils/date';
import { formatMoney } from '@/utils/money';
import {
  CHART_GEOMETRY,
  SERIES_STYLES,
  buildKpis,
  buildSeriesPath,
  chartAxis,
  chartPointX,
  chartPointY,
  chartXLabels,
  formatCompactMoney,
  isoDaysAgo,
  seriesMax,
  severityTone,
} from './dashboardModel';
import type {
  DashboardSummary,
  DashboardTodos,
  DashboardTrends,
  ShortageRow,
} from '@/api/types';

const session = useSessionStore();
const capabilities = useCapabilitiesStore();
const router = useRouter();

const KPI_DETAIL: Record<string, string> = {
  SALE: 'sales',
  BUY: 'purchases',
  AR: 'receivables',
  STK: 'stock-alerts',
  WO: 'work-orders',
  CASH: 'cash',
};

const ranges = [
  { days: 7, label: '近 7 天' },
  { days: 14, label: '近 14 天' },
  { days: 30, label: '近 30 天' },
  { days: 0, label: '本月' },
] as const;

const rangeDays = ref(14);
const summary = ref<DashboardSummary | null>(null);
const trends = ref<DashboardTrends | null>(null);
const todos = ref<DashboardTodos | null>(null);
const shortageCount = ref<number | null>(null);
const loading = ref(true);
const loadError = ref<string | null>(null);

const canView = computed(() => capabilities.can('reporting.dashboard.view'));
const canViewShortage = computed(() =>
  capabilities.can('manufacturing.work_order.view'),
);
const activeDays = computed(() => {
  if (rangeDays.value !== 0) {
    return rangeDays.value;
  }
  return Math.max(1, new Date().getDate());
});
const periodLabel = computed(() => {
  if (summary.value) {
    return `${formatDate(summary.value.period.from)} — ${formatDate(summary.value.period.to)}`;
  }
  return '读取中…';
});
const kpis = computed(() =>
  summary.value
    ? buildKpis(summary.value, { shortageCount: shortageCount.value })
    : [],
);
const series = computed(() => trends.value?.series ?? []);
const chartMax = computed(() => seriesMax(series.value) || 1);
const yTicks = computed(() => chartAxis(chartMax.value));
const xLabels = computed(() => chartXLabels(series.value));
const chartPaths = computed(() =>
  series.value.map((item) => ({
    series: item,
    style: SERIES_STYLES[item.code] ?? { color: '#8a949c' },
    path: buildSeriesPath(item, chartMax.value),
  })),
);
const todoItems = computed(() => todos.value?.items ?? []);
const openTodoCount = computed(() =>
  todoItems.value.reduce((total, item) => total + (item.count > 0 ? 1 : 0), 0),
);
const quickActions = computed(() =>
  [
    {
      code: 'DOC',
      title: '单据中心',
      detail: '按类型筛选、进入元数据驱动的表头与明细编辑器。',
      to: '/documents',
      permission: '',
    },
    {
      code: 'POS',
      title: '零售收银',
      detail: '扫码开单、收款方式、小票与日结。',
      to: '/retail',
      permission: 'sales.retail_sale.view',
    },
    {
      code: 'INV',
      title: '库存查询',
      detail: '库存分布、可用量与成本字段（受字段策略约束）。',
      to: '/inventory',
      permission: 'inventory.stock.view',
    },
    {
      code: 'MFG',
      title: '工作单',
      detail: '下达、领料、报工与完工。',
      to: '/manufacturing/work-orders',
      permission: 'manufacturing.work_order.view',
    },
  ].filter((action) => !action.permission || capabilities.can(action.permission)),
);
const greeting = computed(() => {
  const hour = new Date().getHours();
  if (hour < 11) return '早上好';
  if (hour < 14) return '中午好';
  if (hour < 18) return '下午好';
  return '晚上好';
});

async function load(): Promise<void> {
  if (!canView.value) {
    loading.value = false;
    return;
  }
  loading.value = true;
  loadError.value = null;
  shortageCount.value = null;
  const to = todayIso();
  const from = isoDaysAgo(activeDays.value - 1);

  const shortageTask = canViewShortage.value
    ? listShortage()
    : Promise.resolve<ShortageRow[]>([]);
  const [summaryResult, trendsResult, todosResult, shortageResult] =
    await Promise.allSettled([
      getDashboardSummary({ from, to }),
      getDashboardTrends({ days: activeDays.value, to }),
      getDashboardTodos(),
      shortageTask,
    ]);
  if (summaryResult.status === 'fulfilled') {
    summary.value = summaryResult.value;
  }
  if (trendsResult.status === 'fulfilled') {
    trends.value = trendsResult.value;
  }
  if (todosResult.status === 'fulfilled') {
    todos.value = todosResult.value;
  }
  if (canViewShortage.value && shortageResult.status === 'fulfilled') {
    shortageCount.value = shortageResult.value.length;
  }
  const failures = [summaryResult, trendsResult, todosResult]
    .filter((result): result is PromiseRejectedResult => result.status === 'rejected')
    .map((result) => errorMessage(result.reason));
  loadError.value = failures.length > 0 ? Array.from(new Set(failures)).join('；') : null;
  loading.value = false;
}

function selectRange(days: number): void {
  rangeDays.value = days;
}

function openKpi(kpi: { code: string; muted: boolean }): void {
  const kind = KPI_DETAIL[kpi.code];
  if (!kind || kpi.muted) {
    return;
  }
  const query: Record<string, string> = {};
  if (kind === 'sales' || kind === 'purchases') {
    query.from = isoDaysAgo(activeDays.value - 1);
    query.to = todayIso();
  }
  void router.push({ path: `/dashboard/${kind}`, query });
}

function seriesColor(code: string): string {
  return SERIES_STYLES[code]?.color ?? '#8a949c';
}

watch(rangeDays, () => {
  void load();
});

onMounted(async () => {
  if (!capabilities.loaded) {
    await capabilities.load().catch(() => undefined);
  }
  await load();
});
</script>

<template>
  <section class="dashboard">
    <PageHeader
      eyebrow="FORGE / CONTROL ROOM"
      title="经营看板"
      :description="`${formatDate(new Date())} ${weekdayLabel()} · ${greeting}，${session.displayName}。销售、采购、资金与车间的当日脉搏。`"
    >
      <template #actions>
        <div class="range-switch" role="group" aria-label="统计区间">
          <button
            v-for="range in ranges"
            :key="range.days"
            type="button"
            :class="{ 'is-active': rangeDays === range.days }"
            @click="selectRange(range.days)"
          >
            {{ range.label }}
          </button>
        </div>
      </template>
    </PageHeader>

    <div v-if="!canView" class="permission-empty">
      <p class="eyebrow">NO ACCESS</p>
      <h2>当前账号没有经营看板权限</h2>
      <p>
        需要 <code>reporting.dashboard.view</code>。仓库角色默认拥有库存预警、工作单与单据待办；
        销售/采购/资金区块由 <code>reporting.sales.view</code>、
        <code>reporting.purchase.view</code>、<code>finance.ar_ap.view</code> 控制。
      </p>
    </div>

    <template v-else>
      <p v-if="loadError" class="load-error">
        {{ loadError }}
        <button type="button" @click="load">重新加载</button>
      </p>

      <div class="kpi-grid" :class="{ 'is-loading': loading }">
        <article
          v-for="kpi in kpis"
          :key="kpi.code"
          class="kpi"
          :class="[
            `kpi--${kpi.tone}`,
            { 'is-muted': kpi.muted, 'is-clickable': !kpi.muted },
          ]"
          :role="kpi.muted ? undefined : 'link'"
          :tabindex="kpi.muted ? undefined : 0"
          @click="openKpi(kpi)"
          @keydown.enter="openKpi(kpi)"
          @keydown.space.prevent="openKpi(kpi)"
        >
          <header class="kpi__head">
            <span class="kpi__code">{{ kpi.code }}</span>
            <span class="kpi__label">{{ kpi.label }}</span>
            <span v-if="!kpi.muted" class="kpi__go" aria-hidden="true">→</span>
          </header>
          <strong class="kpi__value">{{ kpi.value }}</strong>
          <small class="kpi__detail">{{ kpi.detail }}</small>
        </article>
      </div>

      <div class="board-grid">
        <section class="chart-panel">
          <header class="chart-panel__head">
            <div>
              <p class="eyebrow eyebrow--light">FLOW / DAILY</p>
              <h2>经营趋势</h2>
            </div>
            <span class="chart-panel__period">{{ periodLabel }}</span>
          </header>

          <div v-if="series.length" class="chart">
            <svg
              :viewBox="`0 0 ${CHART_GEOMETRY.width} ${CHART_GEOMETRY.height}`"
              role="img"
              aria-label="销售额、零售额与采购额趋势"
            >
              <g>
                <line
                  v-for="tick in yTicks"
                  :key="tick.y"
                  class="grid-line"
                  :x1="CHART_GEOMETRY.left"
                  :x2="CHART_GEOMETRY.width - CHART_GEOMETRY.right"
                  :y1="tick.y"
                  :y2="tick.y"
                />
                <text
                  v-for="tick in yTicks"
                  :key="`label-${tick.y}`"
                  class="axis-label"
                  :x="CHART_GEOMETRY.left - 10"
                  :y="tick.y + 4"
                  text-anchor="end"
                >
                  {{ tick.label }}
                </text>
              </g>

              <g v-for="(entry, index) in chartPaths" :key="entry.series.code">
                <path
                  v-if="index === 0"
                  :d="entry.path.area"
                  :fill="entry.style.color"
                  opacity="0.1"
                />
                <path
                  :d="entry.path.line"
                  fill="none"
                  :stroke="entry.style.color"
                  :stroke-dasharray="entry.style.dash"
                  stroke-width="2.2"
                  stroke-linejoin="round"
                  stroke-linecap="round"
                />
                <circle
                  v-for="(point, pointIndex) in entry.series.points"
                  :key="`${entry.series.code}-${point.date}`"
                  class="point"
                  :cx="chartPointX(entry.series, pointIndex)"
                  :cy="chartPointY(point.value, chartMax)"
                  r="7"
                  :fill="entry.style.color"
                  fill-opacity="0"
                  pointer-events="all"
                >
                  <title>{{ point.date }} · {{ formatMoney(point.value) }}</title>
                </circle>
              </g>

              <g>
                <text
                  v-for="label in xLabels"
                  :key="label.label"
                  class="axis-label"
                  :x="label.x"
                  :y="CHART_GEOMETRY.height - 8"
                  text-anchor="middle"
                >
                  {{ label.label }}
                </text>
              </g>
            </svg>
          </div>
          <div v-else class="chart-empty">
            当前账号没有销售/采购报表权限，趋势图暂不可用。
          </div>

          <footer v-if="series.length" class="chart-legend">
            <div v-for="item in series" :key="item.code" class="legend-item">
              <span class="legend-line" :style="{ background: seriesColor(item.code) }" />
              <span class="legend-label">{{ item.label }}</span>
              <strong>{{ formatCompactMoney(item.total) }}</strong>
            </div>
          </footer>
        </section>

        <section class="todo-panel">
          <header class="todo-panel__head">
            <div>
              <p class="eyebrow">NEXT / ACTION</p>
              <h2>待办中心</h2>
            </div>
            <RouterLink to="/todos" class="todo-panel__all">
              全部<span aria-hidden="true">→</span>
            </RouterLink>
          </header>
          <p class="todo-panel__summary">
            {{ openTodoCount }} 类事项需要处理
          </p>

          <ul v-if="todoItems.length" class="todo-list">
            <li v-for="item in todoItems" :key="item.code">
              <RouterLink :to="item.link" class="todo-row">
                <span class="todo-dot" :class="`todo-dot--${severityTone(item.severity)}`" />
                <span class="todo-copy">
                  <strong>{{ item.title }}</strong>
                  <small>{{ item.detail }}</small>
                </span>
                <span class="todo-metric">
                  <strong :class="{ 'is-zero': item.count === 0 }">{{ item.count }}</strong>
                  <small v-if="item.amount">{{ formatMoney(item.amount) }}</small>
                </span>
              </RouterLink>
            </li>
          </ul>
          <p v-else class="todo-empty">暂无待办分类。</p>
        </section>
      </div>

      <div class="side-grid">
        <section class="panel quick-panel">
          <div class="section-head">
            <div>
              <p class="eyebrow">NEXT MOVE</p>
              <h2>从这里继续</h2>
            </div>
          </div>
          <div class="quick-list">
            <RouterLink
              v-for="action in quickActions"
              :key="action.code"
              :to="action.to"
              class="quick-item"
            >
              <span class="quick-item__code">{{ action.code }}</span>
              <div>
                <strong>{{ action.title }}</strong>
                <p>{{ action.detail }}</p>
              </div>
              <span class="quick-item__arrow" aria-hidden="true">↗</span>
            </RouterLink>
          </div>
        </section>

        <section class="panel session-panel">
          <p class="eyebrow">SESSION</p>
          <dl>
            <div>
              <dt>角色</dt>
              <dd>{{ session.roleLabel }}</dd>
            </div>
            <div>
              <dt>服务端</dt>
              <dd>{{ capabilities.serverVersion || '—' }}</dd>
            </div>
            <div>
              <dt>数据范围</dt>
              <dd>{{ Object.keys(capabilities.dataScopes).length }} 项资源</dd>
            </div>
            <div>
              <dt>看板权限</dt>
              <dd>{{ canView ? '已授权' : '未授权' }}</dd>
            </div>
          </dl>
          <RouterLink to="/todos" class="session-link">打开待办中心 →</RouterLink>
        </section>
      </div>
    </template>
  </section>
</template>

<style scoped src="./dashboard.css"></style>
