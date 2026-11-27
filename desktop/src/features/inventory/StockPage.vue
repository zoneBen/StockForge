<script setup lang="ts">
import { computed, ref } from 'vue';
import PageHeader from '@/components/PageHeader.vue';
import { useCapabilitiesStore } from '@/stores/capabilities';

const capabilities = useCapabilitiesStore();

const keyword = ref('');
const warehouse = ref('');
const policyNote = ref<string | null>(null);

const allowed = computed(() => capabilities.can('inventory.stock.view'));
const costPolicy = computed(() =>
  capabilities.fieldPolicy('inventory.stock', 'cost_price'),
);
const stockScope = computed(() => capabilities.dataScope('inventory.stock'));

const scopeLabel = computed(() => {
  const scope = stockScope.value;
  if (!scope) {
    return '未下发范围';
  }
  if (scope.type === 'ALL') {
    return '全部仓库';
  }
  if (scope.type === 'CUSTOM') {
    return `${scope.warehouse_ids?.length ?? 0} 个指定仓库`;
  }
  return scope.type;
});

function showPlaceholder(): void {
  policyNote.value =
    '库存查询接口（GET /api/v1/inventory/stock）将在 M1 接入。当前页仅验证路由、权限与筛选布局。';
}
</script>

<template>
  <section class="stock-page">
    <PageHeader
      eyebrow="INVENTORY / STOCK ON HAND"
      title="库存查询"
      description="按商品、仓库、批次与序列号查询库存分布。成本与金额字段受字段策略裁剪。"
    >
      <template #actions>
        <span class="status-pill status-pill--info">{{ scopeLabel }}</span>
      </template>
    </PageHeader>

    <div v-if="!allowed" class="state-block state-block--error">
      <strong>没有库存查询权限</strong>
      <p>
        当前账号缺少 <code>inventory.stock.view</code>。如果你认为这是配置错误，
        请联系管理员刷新能力集。
      </p>
    </div>

    <template v-else>
      <section class="filter-strip panel">
        <label>
          <span>商品 / 条码</span>
          <input
            v-model="keyword"
            type="search"
            placeholder="输入商品名称或条码"
            autocomplete="off"
          />
        </label>
        <label>
          <span>仓库</span>
          <input
            v-model="warehouse"
            type="text"
            placeholder="全部仓库"
            autocomplete="off"
          />
        </label>
        <label>
          <span>批次 / 序列号</span>
          <input type="text" placeholder="可选" autocomplete="off" />
        </label>
        <button type="button" class="query-button" @click="showPlaceholder">
          查询库存
        </button>
      </section>

      <div class="stock-grid">
        <section class="panel stock-panel">
          <div class="stock-panel__head">
            <div>
              <p class="eyebrow">STOCK BALANCE</p>
              <h2>库存余额</h2>
            </div>
            <span class="schema-note mono">M0 / NOT WIRED</span>
          </div>

          <div class="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>商品</th>
                  <th>SKU</th>
                  <th>仓库</th>
                  <th>批次</th>
                  <th class="align-right">在库量</th>
                  <th class="align-right">可用量</th>
                  <th class="align-right">占用量</th>
                  <th class="align-right">成本</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <td colspan="8">
                    <div class="stock-empty">
                      <span class="stock-empty__mark">▦</span>
                      <strong>库存查询接口尚未接入</strong>
                      <p>
                        保留完整的筛选与列结构；接入后按服务端数据范围注入仓库条件，
                        并对成本列应用字段策略。
                      </p>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <aside class="stock-side">
          <section class="panel side-block">
            <p class="eyebrow">FIELD POLICY</p>
            <div class="policy-row">
              <span>cost_price</span>
              <strong :class="`policy policy--${costPolicy.toLowerCase()}`">
                {{ costPolicy }}
              </strong>
            </div>
            <div class="policy-row">
              <span>purchase_price</span>
              <strong
                :class="`policy policy--${capabilities
                  .fieldPolicy('inventory.stock', 'purchase_price')
                  .toLowerCase()}`"
              >
                {{ capabilities.fieldPolicy('inventory.stock', 'purchase_price') }}
              </strong>
            </div>
            <p class="side-copy">
              客户端只做显示脱敏。服务端在投影阶段仍是价格的唯一出口。
            </p>
          </section>

          <section class="panel side-block">
            <p class="eyebrow">DATA SCOPE</p>
            <dl class="scope-list">
              <div>
                <dt>类型</dt>
                <dd>{{ stockScope?.type ?? '—' }}</dd>
              </div>
              <div>
                <dt>仓库</dt>
                <dd>{{ stockScope?.warehouse_ids?.join(', ') || '继承全部' }}</dd>
              </div>
            </dl>
            <p class="side-copy">
              数据范围会在列表、详情、导出与打印路径全部生效。
            </p>
          </section>
        </aside>
      </div>

      <div v-if="policyNote" class="notice" role="status">
        <span>{{ policyNote }}</span>
        <button type="button" @click="policyNote = null">关闭</button>
      </div>
    </template>
  </section>
</template>

<style scoped>
.stock-page {
  width: min(1320px, 100%);
}

.filter-strip {
  display: flex;
  align-items: flex-end;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 16px;
  padding: 16px;
}

.filter-strip label {
  display: flex;
  min-width: 170px;
  flex: 1;
  flex-direction: column;
  gap: 5px;
}

.filter-strip label span {
  color: var(--ink-faint);
  font-size: 0.63rem;
  font-weight: 650;
}

.filter-strip input {
  height: 36px;
  padding: 0 10px;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background: var(--surface-raised);
  color: var(--ink);
  font-size: 0.78rem;
}

.filter-strip input:focus {
  border-color: var(--forge-orange);
  outline: none;
  box-shadow: 0 0 0 3px rgba(228, 87, 46, 0.1);
}

.query-button {
  height: 36px;
  padding: 0 18px;
  border: 1px solid var(--steel);
  border-radius: 6px;
  background: var(--steel);
  color: var(--paper);
  font-size: 0.75rem;
  font-weight: 650;
  cursor: pointer;
}

.query-button:hover {
  background: var(--steel-deep);
}

.stock-grid {
  display: grid;
  align-items: start;
  gap: 16px;
  grid-template-columns: minmax(0, 1fr) 280px;
}

.stock-panel {
  overflow: hidden;
}

.stock-panel__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 20px 22px 16px;
}

.stock-panel__head h2 {
  margin: 5px 0 0;
  color: var(--ink-strong);
  font-size: 1.06rem;
  font-weight: 680;
}

.schema-note {
  color: var(--ink-faint);
  font-size: 0.58rem;
}

.table-scroll {
  overflow-x: auto;
  border-top: 1px solid var(--line);
}

table {
  width: 100%;
  min-width: 850px;
  border-collapse: collapse;
}

th {
  padding: 10px 12px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  font-weight: 650;
  letter-spacing: 0.07em;
  text-align: left;
  text-transform: uppercase;
}

td {
  padding: 0;
  border-bottom: 0;
}

.align-right {
  text-align: right;
}

.stock-empty {
  display: flex;
  min-height: 310px;
  align-items: center;
  flex-direction: column;
  justify-content: center;
  gap: 8px;
  padding: 36px;
  text-align: center;
}

.stock-empty__mark {
  color: var(--line-strong);
  font-size: 2.2rem;
}

.stock-empty strong {
  color: var(--ink-strong);
  font-size: 0.9rem;
}

.stock-empty p {
  max-width: 56ch;
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.74rem;
  line-height: 1.65;
}

.stock-side {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.side-block {
  padding: 20px;
}

.policy-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--line);
  font-family: var(--font-mono);
  font-size: 0.65rem;
}

.policy-row span {
  color: var(--ink-muted);
}

.policy {
  padding: 2px 6px;
  border-radius: 4px;
  font-size: 0.58rem;
  font-weight: 700;
}

.policy--visible {
  background: var(--success-wash);
  color: var(--success);
}

.policy--masked {
  background: var(--warning-wash);
  color: var(--warning);
}

.policy--hidden {
  background: var(--danger-wash);
  color: var(--danger);
}

.scope-list {
  margin: 12px 0 0;
}

.scope-list > div {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 0;
  border-bottom: 1px solid var(--line);
}

.scope-list dt {
  color: var(--ink-faint);
  font-size: 0.68rem;
}

.scope-list dd {
  margin: 0;
  color: var(--ink);
  font-family: var(--font-mono);
  font-size: 0.65rem;
}

.side-copy {
  margin: 14px 0 0;
  color: var(--ink-faint);
  font-size: 0.66rem;
  line-height: 1.6;
}

.notice {
  position: fixed;
  right: 24px;
  bottom: 24px;
  z-index: 30;
  display: flex;
  max-width: min(560px, calc(100vw - 48px));
  align-items: center;
  gap: 14px;
  padding: 12px 14px;
  border: 1px solid rgba(26, 95, 180, 0.2);
  border-radius: var(--radius-md);
  background: var(--info-wash);
  color: var(--ink-muted);
  box-shadow: var(--shadow-md);
  font-size: 0.74rem;
}

.notice button {
  border: 0;
  background: transparent;
  color: var(--flow-blue);
  font-size: 0.7rem;
  font-weight: 650;
  cursor: pointer;
}

@media (max-width: 1080px) {
  .stock-grid {
    grid-template-columns: 1fr;
  }

  .stock-side {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 700px) {
  .stock-side {
    grid-template-columns: 1fr;
  }
}
</style>
