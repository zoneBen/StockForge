<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import { Button } from 'ant-design-vue';
import PageHeader from '@/components/PageHeader.vue';
import { errorMessage, getSystemInfo, listDocumentTypes } from '@/api/client';
import { useSessionStore } from '@/stores/session';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate, todayIso, weekdayLabel } from '@/utils/date';
import type { DocumentTypeSummary, SystemInfo } from '@/api/types';

const session = useSessionStore();
const capabilities = useCapabilitiesStore();

const documentTypes = ref<DocumentTypeSummary[]>([]);
const systemInfo = ref<SystemInfo | null>(null);
const loading = ref(true);
const loadError = ref<string | null>(null);

const greeting = computed(() => {
  const hour = new Date().getHours();
  if (hour < 11) {
    return '早上好';
  }
  if (hour < 14) {
    return '中午好';
  }
  if (hour < 18) {
    return '下午好';
  }
  return '晚上好';
});

const policyCount = computed(() =>
  Object.values(capabilities.fieldPolicies).reduce(
    (total, policies) => total + Object.values(policies).length,
    0,
  ),
);
const maskedPolicyCount = computed(() =>
  Object.values(capabilities.fieldPolicies).reduce(
    (total, policies) =>
      total +
      Object.values(policies).filter((policy) => policy !== 'VISIBLE').length,
    0,
  ),
);
const permissionsPreview = computed(() => capabilities.permissions.slice(0, 8));
const visibleDocumentTypes = computed(() => documentTypes.value.slice(0, 5));
const quickActions = computed(() =>
  [
    {
      code: 'DOC',
      title: '打开单据中心',
      detail: '按类型筛选、进入元数据驱动的表头与明细编辑器。',
      to: '/documents',
      permission: '',
    },
    {
      code: 'INV',
      title: '查询库存',
      detail: '库存分布、可用量与成本字段（受字段策略约束）。',
      to: '/inventory',
      permission: 'inventory.stock.view',
    },
    {
      code: 'MST',
      title: '维护主数据',
      detail: '商品、往来单位、仓库与计量单位的基础档案。',
      to: '/masterdata',
      permission: 'masterdata.product.view',
    },
  ].filter((action) => !action.permission || capabilities.can(action.permission)),
);

onMounted(async () => {
  const [typesResult, infoResult] = await Promise.allSettled([
    listDocumentTypes(),
    getSystemInfo(),
  ]);

  if (typesResult.status === 'fulfilled') {
    documentTypes.value = typesResult.value;
  }

  if (infoResult.status === 'fulfilled') {
    systemInfo.value = infoResult.value;
  }

  const failures = [typesResult, infoResult]
    .filter((result): result is PromiseRejectedResult => result.status === 'rejected')
    .map((result) => errorMessage(result.reason));

  if (failures.length > 0) {
    loadError.value = Array.from(new Set(failures)).join('；');
  }
  loading.value = false;
});
</script>

<template>
  <section class="dashboard">
    <PageHeader
      eyebrow="FORGE / OVERVIEW"
      title="工作台"
      :description="`${formatDate(new Date())} ${weekdayLabel()} · 今日工作从一条清晰的数据流开始。`"
    >
      <template #actions>
        <RouterLink to="/documents" class="primary-link">
          浏览单据
          <span aria-hidden="true">→</span>
        </RouterLink>
      </template>
    </PageHeader>

    <div class="hero-grid">
      <article class="hero-card">
        <div class="hero-card__main">
          <p class="hero-card__eyebrow">SHIFT / {{ todayIso() }}</p>
          <h2>{{ greeting }}，{{ session.displayName }}</h2>
          <p class="hero-card__lead">
            这里将汇总待办、库存预警与今日单据。订单、出入库、退货、调拨与盘点
            已接入共享单据状态机，权限、价格屏蔽与库存记账由服务端裁决。
          </p>
        </div>
        <dl class="hero-card__facts">
          <div>
            <dt>角色</dt>
            <dd>{{ session.roleLabel }}</dd>
          </div>
          <div>
            <dt>服务器</dt>
            <dd class="mono">{{ session.serverUrl || '未配置' }}</dd>
          </div>
          <div>
            <dt>运行环境</dt>
            <dd>{{ systemInfo?.tauriVersion ? 'Tauri ' + systemInfo.tauriVersion : '检测中' }}</dd>
          </div>
        </dl>
        <span class="hero-card__stamp">M2-A</span>
      </article>

      <aside class="status-card">
        <div class="status-card__head">
          <p class="eyebrow">SESSION READINESS</p>
          <span
            class="status-pill"
            :class="loadError ? 'status-pill--warn' : 'status-pill--ok'"
          >
            {{ loadError ? '部分接入' : '核心就绪' }}
          </span>
        </div>
        <ul class="readiness">
          <li>
            <span class="readiness__dot readiness__dot--ok" />
            <div>
              <strong>会话已建立</strong>
              <small>访问令牌由 Rust 内存或浏览器调试层持有</small>
            </div>
          </li>
          <li>
            <span
              class="readiness__dot"
              :class="capabilities.loaded ? 'readiness__dot--ok' : 'readiness__dot--wait'"
            />
            <div>
              <strong>能力集 {{ capabilities.loaded ? '已同步' : '待同步' }}</strong>
              <small>权限码、数据范围与字段策略</small>
            </div>
          </li>
          <li>
            <span
              class="readiness__dot"
              :class="documentTypes.length ? 'readiness__dot--ok' : 'readiness__dot--wait'"
            />
            <div>
              <strong>单据元数据</strong>
              <small>{{ loading ? '读取中…' : `${documentTypes.length} 种单据类型可用` }}</small>
            </div>
          </li>
        </ul>
        <p v-if="loadError" class="status-card__error">
          {{ loadError }}
          <Button size="small" @click="$router.go(0)">重新加载</Button>
        </p>
      </aside>
    </div>

    <div class="metric-grid">
      <article class="metric">
        <span class="metric__label">权限码</span>
        <strong>{{ capabilities.permissionCount }}</strong>
        <small>permission version {{ capabilities.permissionVersion || '—' }}</small>
      </article>
      <article class="metric">
        <span class="metric__label">字段策略</span>
        <strong>{{ maskedPolicyCount }}<em>/{{ policyCount }}</em></strong>
        <small>被屏蔽或隐藏的字段</small>
      </article>
      <article class="metric">
        <span class="metric__label">服务端版本</span>
        <strong class="metric__version">{{ capabilities.serverVersion || '—' }}</strong>
        <small>桌面最低 {{ capabilities.minClientVersion?.desktop || '—' }}</small>
      </article>
      <article class="metric">
        <span class="metric__label">数据范围</span>
        <strong>{{ Object.keys(capabilities.dataScopes).length }}</strong>
        <small>已下发 scope 的资源数</small>
      </article>
    </div>

    <div class="lower-grid">
      <section class="panel panel--padded quick-panel">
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

      <section class="panel panel--padded capability-panel">
        <div class="section-head">
          <div>
            <p class="eyebrow">CAPABILITY SNAPSHOT</p>
            <h2>当前能力</h2>
          </div>
          <span class="tag">{{ capabilities.serverVersion || 'M2-A' }}</span>
        </div>

        <div v-if="permissionsPreview.length" class="permission-chips">
          <span v-for="permission in permissionsPreview" :key="permission" class="permission-chip">
            {{ permission }}
          </span>
          <span v-if="capabilities.permissions.length > permissionsPreview.length" class="permission-chip">
            +{{ capabilities.permissions.length - permissionsPreview.length }}
          </span>
        </div>
        <p v-else class="empty-note">
          尚未收到权限码。请检查 `/api/v1/me/capabilities` 是否可用，或重试右上角的同步。
        </p>

        <div v-if="visibleDocumentTypes.length" class="doctype-strip">
          <span class="doctype-strip__label">单据类型</span>
          <span
            v-for="docType in visibleDocumentTypes"
            :key="docType.doc_type"
            class="doctype-pill"
          >
            {{ docType.name }}
          </span>
        </div>
      </section>
    </div>
  </section>
</template>

<style scoped>
.dashboard {
  width: min(1280px, 100%);
}

.primary-link {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  padding: 10px 16px;
  border-radius: var(--radius-md);
  background: var(--forge-orange);
  color: var(--paper);
  font-size: 0.8rem;
  font-weight: 650;
  box-shadow: 0 8px 20px rgba(228, 87, 46, 0.22);
  transition:
    background var(--duration-fast),
    transform var(--duration-fast) var(--ease-out);
}

.primary-link:hover {
  background: var(--forge-orange-deep);
  transform: translateY(-1px);
}

.hero-grid {
  display: grid;
  gap: 16px;
  grid-template-columns: minmax(0, 1.65fr) minmax(280px, 0.95fr);
}

.hero-card {
  position: relative;
  overflow: hidden;
  padding: clamp(28px, 3.2vw, 44px);
  border-radius: var(--radius-xl);
  background:
    radial-gradient(circle at 94% 10%, rgba(228, 87, 46, 0.28), transparent 17rem),
    linear-gradient(135deg, var(--steel) 0%, var(--steel-deep) 100%);
  color: var(--ink-inverse);
  box-shadow: var(--shadow-md);
}

.hero-card::before {
  position: absolute;
  top: 20%;
  right: 10%;
  width: 190px;
  height: 190px;
  border: 1px solid rgba(247, 243, 234, 0.11);
  border-radius: 50%;
  content: '';
}

.hero-card__main {
  position: relative;
  max-width: 54ch;
}

.hero-card__eyebrow {
  margin: 0 0 16px;
  color: var(--forge-orange-soft);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  letter-spacing: 0.16em;
}

.hero-card h2 {
  margin: 0;
  color: var(--ink-inverse);
  font-family: var(--font-editorial);
  font-size: clamp(2rem, 2.4vw + 1rem, 3.2rem);
  font-weight: 500;
  letter-spacing: -0.05em;
  line-height: 1.1;
}

.hero-card__lead {
  max-width: 48ch;
  margin: 18px 0 0;
  color: rgba(247, 243, 234, 0.58);
  font-size: 0.88rem;
  line-height: 1.75;
}

.hero-card__facts {
  position: relative;
  display: grid;
  gap: 8px;
  margin: 32px 0 0;
  padding-top: 20px;
  border-top: 1px solid var(--line-inverse);
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.hero-card__facts dt {
  margin-bottom: 4px;
  color: rgba(247, 243, 234, 0.38);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  letter-spacing: 0.12em;
  text-transform: uppercase;
}

.hero-card__facts dd {
  overflow: hidden;
  margin: 0;
  color: rgba(247, 243, 234, 0.74);
  font-size: 0.71rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.hero-card__stamp {
  position: absolute;
  right: 24px;
  bottom: 18px;
  color: rgba(247, 243, 234, 0.07);
  font-family: var(--font-mono);
  font-size: 5rem;
  font-weight: 800;
  letter-spacing: -0.08em;
  pointer-events: none;
}

.status-card {
  display: flex;
  flex-direction: column;
  padding: 24px;
  border: 1px solid var(--line);
  border-radius: var(--radius-xl);
  background: var(--surface);
}

.status-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
}

.readiness {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 0;
  margin: 22px 0;
  padding: 0;
  border-top: 1px solid var(--line);
  list-style: none;
}

.readiness li {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  padding: 14px 0;
  border-bottom: 1px solid var(--line);
}

.readiness__dot {
  width: 7px;
  height: 7px;
  flex: 0 0 auto;
  margin-top: 5px;
  border-radius: 50%;
  background: var(--ink-faint);
}

.readiness__dot--ok {
  background: var(--success);
  box-shadow: 0 0 0 3px var(--success-wash);
}

.readiness__dot--wait {
  background: var(--warning);
  box-shadow: 0 0 0 3px var(--warning-wash);
}

.readiness strong {
  display: block;
  color: var(--ink-strong);
  font-size: 0.8rem;
  font-weight: 650;
}

.readiness small {
  display: block;
  margin-top: 2px;
  color: var(--ink-faint);
  font-size: 0.68rem;
  line-height: 1.5;
}

.status-card__error {
  display: flex;
  align-items: flex-start;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 10px;
  border-radius: var(--radius-sm);
  background: var(--warning-wash);
  color: var(--warning);
  font-size: 0.7rem;
  line-height: 1.5;
}

.metric-grid {
  display: grid;
  gap: 1px;
  margin-top: 16px;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--line);
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.metric {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 20px 22px;
  background: var(--surface);
}

.metric__label {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  letter-spacing: 0.11em;
  text-transform: uppercase;
}

.metric strong {
  color: var(--ink-strong);
  font-size: 1.65rem;
  font-weight: 680;
  letter-spacing: -0.04em;
}

.metric strong em {
  color: var(--ink-faint);
  font-size: 0.85rem;
  font-style: normal;
  font-weight: 500;
}

.metric__version {
  font-family: var(--font-mono);
  font-size: 1.2rem !important;
}

.metric small {
  color: var(--ink-faint);
  font-size: 0.66rem;
}

.lower-grid {
  display: grid;
  gap: 16px;
  margin-top: 16px;
  grid-template-columns: minmax(0, 1.35fr) minmax(300px, 1fr);
}

.section-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 18px;
}

.section-head h2 {
  margin: 6px 0 0;
  color: var(--ink-strong);
  font-size: 1.12rem;
  font-weight: 680;
  letter-spacing: -0.02em;
}

.quick-list {
  display: flex;
  flex-direction: column;
  border-top: 1px solid var(--line);
}

.quick-item {
  display: grid;
  align-items: center;
  gap: 14px;
  padding: 15px 2px;
  border-bottom: 1px solid var(--line);
  grid-template-columns: 34px minmax(0, 1fr) 20px;
  transition: padding var(--duration-fast) var(--ease-out);
}

.quick-item:hover {
  padding-left: 6px;
}

.quick-item__code {
  color: var(--forge-orange);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  font-weight: 700;
}

.quick-item strong {
  color: var(--ink-strong);
  font-size: 0.84rem;
  font-weight: 650;
}

.quick-item p {
  margin: 3px 0 0;
  color: var(--ink-muted);
  font-size: 0.73rem;
  line-height: 1.45;
}

.quick-item__arrow {
  color: var(--ink-faint);
  font-size: 0.8rem;
}

.capability-panel {
  display: flex;
  flex-direction: column;
}

.permission-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.permission-chip {
  padding: 5px 8px;
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--surface-muted);
  color: var(--ink-muted);
  font-family: var(--font-mono);
  font-size: 0.61rem;
}

.empty-note {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.76rem;
  line-height: 1.65;
}

.doctype-strip {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: auto;
  padding-top: 20px;
}

.doctype-strip__label {
  width: 100%;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  letter-spacing: 0.12em;
  text-transform: uppercase;
}

.doctype-pill {
  padding: 4px 8px;
  border: 1px solid rgba(26, 95, 180, 0.18);
  border-radius: var(--radius-pill);
  background: var(--info-wash);
  color: var(--flow-blue);
  font-size: 0.66rem;
}

@media (max-width: 1100px) {
  .hero-grid,
  .lower-grid {
    grid-template-columns: 1fr;
  }

  .metric-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 620px) {
  .metric-grid {
    grid-template-columns: 1fr;
  }

  .hero-card__facts {
    grid-template-columns: 1fr;
  }
}
</style>
