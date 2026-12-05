<script setup lang="ts">
import { computed, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import ProductsTab from './ProductsTab.vue';
import PartnersTab from './PartnersTab.vue';
import WarehousesTab from './WarehousesTab.vue';
import CouriersTab from './CouriersTab.vue';
import UnitsCategoriesTab from './UnitsCategoriesTab.vue';
import { useCapabilitiesStore } from '@/stores/capabilities';

type TabKey = 'products' | 'partners' | 'warehouses' | 'couriers' | 'foundation';

interface TabDef {
  key: TabKey;
  label: string;
  code: string;
  permissions: string[];
}

const tabs: TabDef[] = [
  {
    key: 'products',
    label: '商品',
    code: 'P',
    permissions: ['masterdata.product.view'],
  },
  {
    key: 'partners',
    label: '客户供应商',
    code: 'C',
    permissions: ['masterdata.partner.view'],
  },
  {
    key: 'warehouses',
    label: '仓库',
    code: 'W',
    permissions: ['masterdata.warehouse.view'],
  },
  {
    key: 'couriers',
    label: '快递公司',
    code: 'E',
    permissions: ['masterdata.partner.view'],
  },
  {
    key: 'foundation',
    label: '单位与分类',
    code: 'U',
    permissions: ['masterdata.unit.view', 'masterdata.category.view'],
  },
];

const route = useRoute();
const router = useRouter();
const capabilities = useCapabilitiesStore();

const visibleTabs = computed(() =>
  tabs.filter((tab) => capabilities.canAny(tab.permissions)),
);

const activeTab = computed<TabKey>(() => {
  const requested = typeof route.query.tab === 'string' ? route.query.tab : '';
  const match = visibleTabs.value.find((tab) => tab.key === requested);
  return match?.key ?? visibleTabs.value[0]?.key ?? 'products';
});

const activeDefinition = computed(
  () => tabs.find((tab) => tab.key === activeTab.value) ?? tabs[0],
);

watch(
  () => [route.query.tab, visibleTabs.value.length] as const,
  () => {
    const requested = typeof route.query.tab === 'string' ? route.query.tab : '';
    if (!requested) {
      return;
    }
    const allowed = visibleTabs.value.some((tab) => tab.key === requested);
    if (!allowed && visibleTabs.value.length > 0) {
      void router.replace({ query: { tab: visibleTabs.value[0].key } });
    }
  },
  { immediate: true },
);

function selectTab(key: TabKey): void {
  if (key === activeTab.value) {
    return;
  }
  void router.replace({ query: { tab: key } });
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="MASTER DATA / FOUNDATION"
      title="主数据"
      description="商品、客户供应商、仓库与单位分类是所有单据的基础。价格字段按服务端字段策略投影。"
    >
      <template #actions>
        <span class="status-pill status-pill--info">
          {{ activeDefinition?.label ?? '—' }}
        </span>
      </template>
    </PageHeader>

    <div v-if="visibleTabs.length === 0" class="state-block state-block--error">
      <strong>没有主数据查看权限</strong>
      <p>当前账号缺少商品、往来单位、仓库或单位分类的查看权限，请联系管理员。</p>
    </div>

    <template v-else>
      <nav class="workspace-tabs" aria-label="主数据分组">
        <button
          v-for="tab in visibleTabs"
          :key="tab.key"
          type="button"
          class="workspace-tab"
          :class="{ 'is-active': tab.key === activeTab }"
          @click="selectTab(tab.key)"
        >
          {{ tab.label }}
        </button>
      </nav>

      <ProductsTab v-if="activeTab === 'products'" />
      <PartnersTab v-else-if="activeTab === 'partners'" />
      <WarehousesTab v-else-if="activeTab === 'warehouses'" />
      <CouriersTab v-else-if="activeTab === 'couriers'" />
      <UnitsCategoriesTab v-else-if="activeTab === 'foundation'" />
    </template>
  </section>
</template>
