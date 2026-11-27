<script setup lang="ts">
import PlaceholderPage from '@/components/PlaceholderPage.vue';

const items = [
  {
    title: '商品与 SKU',
    detail: '商品主档、SKU、条码、单位换算、批次与序列号追踪。列表将复用服务端分页与数据范围。',
    tag: 'catalog',
  },
  {
    title: '往来单位',
    detail: '客户、供应商、联系人、结算方式与客户专属价。价格字段按字段策略投影。',
    tag: 'partners',
  },
  {
    title: '仓库与库位',
    detail: '仓库、库位、默认收发仓。库存查询与调拨将直接消费这里的范围配置。',
    tag: 'warehouse',
  },
  {
    title: '计量单位与分类',
    detail: '单位组、换算比例、商品分类树。单位切换时的数量换算由服务端规则裁决。',
    tag: 'uom',
  },
];
</script>

<template>
  <PlaceholderPage
    eyebrow="MASTER DATA / FOUNDATION"
    title="主数据"
    description="商品、往来单位、仓库与单位是所有单据的基础。M0 先落页面入口、权限边界与交互骨架。"
    :items="items"
  >
    <div class="master-note">
      <span class="tag">API</span>
      <p>
        计划端点：<code>/api/v1/products</code>、<code>/partners</code>、
        <code>/warehouses</code>、<code>/units</code>。
        当前页面不发送伪造数据，接入后由领域列表组件替换。
      </p>
    </div>
  </PlaceholderPage>
</template>

<style scoped>
.master-note {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  margin-top: 18px;
  padding: 15px 18px;
  border-left: 2px solid var(--flow-blue);
  background: var(--info-wash);
}

.master-note p {
  margin: 0;
  color: var(--ink-muted);
  font-size: 0.72rem;
  line-height: 1.65;
}

code {
  padding: 1px 5px;
  border-radius: 3px;
  background: rgba(26, 95, 180, 0.08);
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.68rem;
}
</style>
