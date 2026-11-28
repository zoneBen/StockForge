<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import { errorMessage, getRetailDailyClose, listWarehouses } from '@/api/client';
import { paymentMethodLabel } from '@/features/documents/documentModel';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { todayIso } from '@/utils/date';
import type { RetailDailyClose, Warehouse } from '@/api/types';

const capabilities = useCapabilitiesStore();
const canView = computed(() => capabilities.can('sales.retail_sale.view'));

const businessDate = ref(todayIso());
const warehouseId = ref('');
const warehouses = ref<Warehouse[]>([]);
const optionsError = ref<string | null>(null);

const report = ref<RetailDailyClose | null>(null);
const loading = ref(false);
const loadError = ref<string | null>(null);

const methods = computed(() => report.value?.methods ?? []);
const totals = computed(() => report.value?.totals ?? null);
const warehouseOptions = computed(() =>
  [...warehouses.value].sort((left, right) => {
    if (left.is_default === right.is_default) {
      return left.code.localeCompare(right.code);
    }
    return left.is_default ? -1 : 1;
  }),
);

onMounted(async () => {
  await loadWarehouses();
  if (canView.value) {
    await load();
  }
});

watch(
  () => capabilities.loaded,
  (loaded) => {
    if (loaded && canView.value && !report.value && !loading.value) {
      void load();
    }
  },
);

async function loadWarehouses(): Promise<void> {
  try {
    const result = await listWarehouses({ page: 1, pageSize: 200 });
    warehouses.value = result.items;
  } catch (error: unknown) {
    warehouses.value = [];
    optionsError.value = errorMessage(error);
  }
}

async function load(): Promise<void> {
  if (!canView.value) {
    return;
  }
  if (!businessDate.value) {
    loadError.value = '请选择营业日期';
    return;
  }
  loading.value = true;
  loadError.value = null;
  try {
    report.value = await getRetailDailyClose(
      businessDate.value,
      warehouseId.value || undefined,
    );
  } catch (error: unknown) {
    report.value = null;
    loadError.value = errorMessage(error);
  } finally {
    loading.value = false;
  }
}

function resetFilters(): void {
  businessDate.value = todayIso();
  warehouseId.value = '';
  void load();
}
</script>

<template>
  <section class="workspace-page daily-close-page">
    <PageHeader
      eyebrow="RETAIL / DAILY CLOSE"
      title="零售日结"
      description="按营业日期汇总已审核零售出库与退货，按收款方式核对销售、退款与净额。现金应缴 = 现金销售 − 现金退款，用于收银抽屉对账。"
    >
      <template #actions>
        <span class="data-count">{{ report?.date ?? businessDate }}</span>
      </template>
    </PageHeader>

    <div v-if="!canView" class="notice-banner notice-banner--error">
      <span>当前账号无零售出库查看权限（sales.retail_sale.view）。</span>
    </div>

    <template v-else>
      <div v-if="optionsError" class="inline-warning">
        <span>仓库：{{ optionsError }}</span>
        <button type="button" @click="loadWarehouses">重试</button>
      </div>

      <form class="filter-bar" @submit.prevent="load">
        <label class="filter-field">
          <span>营业日期</span>
          <input v-model="businessDate" type="date" required />
        </label>
        <label class="filter-field filter-field--wide">
          <span>仓库</span>
          <select v-model="warehouseId">
            <option value="">全部仓库（数据权限内）</option>
            <option
              v-for="warehouse in warehouseOptions"
              :key="warehouse.id"
              :value="warehouse.id"
            >
              {{ warehouse.code }} · {{ warehouse.name }}
            </option>
          </select>
        </label>
        <div class="filter-actions">
          <button type="submit" class="primary-button" :disabled="loading">
            {{ loading ? '汇总中…' : '查询日结' }}
          </button>
          <button type="button" class="ghost-button" @click="resetFilters">
            今天
          </button>
        </div>
      </form>

      <div v-if="loadError" class="notice-banner notice-banner--error">
        <div>
          <strong>日结数据加载失败</strong>
          <span>{{ loadError }}</span>
        </div>
        <button type="button" @click="load">重新加载</button>
      </div>

      <div v-else-if="loading" class="state-block">
        <div class="spinner" />
        <strong>正在汇总零售日结</strong>
        <p>统计 {{ businessDate }} 已审核的零售出库与退货。</p>
      </div>

      <template v-else>
        <section class="close-cards">
          <article class="close-card">
            <p class="eyebrow">SALES / 销售额</p>
            <strong>
              <MoneyText
                :value="totals?.sales_amount ?? '0'"
                resource="sales.retail_sale"
                field="total_amount"
                strong
              />
            </strong>
            <span>{{ totals?.sale_count ?? 0 }} 笔零售出库</span>
          </article>
          <article class="close-card">
            <p class="eyebrow">RETURNS / 退款额</p>
            <strong>
              <MoneyText
                :value="totals?.return_amount ?? '0'"
                resource="sales.retail_sale"
                field="total_amount"
                strong
              />
            </strong>
            <span>{{ totals?.return_count ?? 0 }} 笔零售退货</span>
          </article>
          <article class="close-card close-card--accent">
            <p class="eyebrow">NET / 净额</p>
            <strong>
              <MoneyText
                :value="totals?.net_amount ?? '0'"
                resource="sales.retail_sale"
                field="total_amount"
                strong
              />
            </strong>
            <span>销售额 − 退款额</span>
          </article>
          <article class="close-card close-card--cash">
            <p class="eyebrow">CASH / 现金应缴</p>
            <strong>
              <MoneyText
                :value="totals?.cash_expected ?? '0'"
                resource="sales.retail_sale"
                field="total_amount"
                strong
              />
            </strong>
            <span>现金销售 − 现金退款</span>
          </article>
        </section>

        <section class="data-panel">
          <div class="data-head">
            <div>
              <p class="eyebrow">BY PAYMENT METHOD</p>
              <h2>收款方式明细</h2>
            </div>
            <span class="data-count">{{ methods.length }} methods</span>
          </div>

          <div class="table-scroll">
            <table class="data-table">
              <thead>
                <tr>
                  <th>收款方式</th>
                  <th class="align-right">销售笔数</th>
                  <th class="align-right">销售额</th>
                  <th class="align-right">退货笔数</th>
                  <th class="align-right">退款额</th>
                  <th class="align-right">净额</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="method in methods" :key="method.payment_method">
                  <td>
                    <span class="method-chip">
                      {{ paymentMethodLabel(method.payment_method) }}
                    </span>
                  </td>
                  <td class="align-right mono-cell">{{ method.sale_count }}</td>
                  <td class="align-right">
                    <MoneyText
                      :value="method.sales_amount"
                      resource="sales.retail_sale"
                      field="total_amount"
                    />
                  </td>
                  <td class="align-right mono-cell">{{ method.return_count }}</td>
                  <td class="align-right">
                    <MoneyText
                      :value="method.return_amount"
                      resource="sales.retail_sale"
                      field="total_amount"
                    />
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="method.net_amount"
                      resource="sales.retail_sale"
                      field="total_amount"
                      strong
                    />
                  </td>
                </tr>
                <tr v-if="methods.length === 0">
                  <td colspan="6" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">∅</span>
                      <strong>该营业日没有已审核的零售单据</strong>
                      <p>换一个日期或仓库再查询。</p>
                    </div>
                  </td>
                </tr>
              </tbody>
              <tfoot v-if="methods.length > 0 && totals">
                <tr>
                  <th>合计</th>
                  <th class="align-right">{{ totals.sale_count }}</th>
                  <th class="align-right">
                    <MoneyText
                      :value="totals.sales_amount"
                      resource="sales.retail_sale"
                      field="total_amount"
                    />
                  </th>
                  <th class="align-right">{{ totals.return_count }}</th>
                  <th class="align-right">
                    <MoneyText
                      :value="totals.return_amount"
                      resource="sales.retail_sale"
                      field="total_amount"
                    />
                  </th>
                  <th class="align-right">
                    <MoneyText
                      :value="totals.net_amount"
                      resource="sales.retail_sale"
                      field="total_amount"
                    />
                  </th>
                </tr>
              </tfoot>
            </table>
          </div>
        </section>
      </template>
    </template>
  </section>
</template>

<style scoped>
.daily-close-page {
  width: min(1340px, 100%);
}

.close-cards {
  display: grid;
  gap: 12px;
  margin-bottom: 16px;
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.close-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 16px 18px;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface);
  box-shadow: var(--shadow-sm);
}

.close-card strong {
  color: var(--ink-strong);
  font-family: var(--font-money);
  font-size: 1.36rem;
  font-weight: 720;
  letter-spacing: -0.02em;
}

.close-card > span {
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.close-card--accent {
  border-color: rgba(26, 95, 180, 0.24);
  background:
    linear-gradient(140deg, rgba(26, 95, 180, 0.08), transparent 62%),
    var(--surface);
}

.close-card--cash {
  border-color: rgba(228, 87, 46, 0.26);
  background:
    linear-gradient(140deg, rgba(228, 87, 46, 0.1), transparent 62%),
    var(--surface);
}

.method-chip {
  display: inline-flex;
  padding: 3px 9px;
  border-radius: var(--radius-pill);
  background: var(--surface-muted);
  color: var(--ink-strong);
  font-size: 0.7rem;
  font-weight: 650;
}

.data-table tfoot th {
  padding: 10px 13px;
  border-top: 1px solid var(--line-strong);
  background: var(--surface-muted);
  color: var(--ink-muted);
  font-family: var(--font-mono);
  font-size: 0.62rem;
  font-weight: 700;
}

@media (max-width: 980px) {
  .close-cards {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 560px) {
  .close-cards {
    grid-template-columns: 1fr;
  }
}
</style>
