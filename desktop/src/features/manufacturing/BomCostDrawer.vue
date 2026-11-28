<script setup lang="ts">
import { ref, watch } from 'vue';
import SideDrawer from '@/components/SideDrawer.vue';
import { errorMessage } from '@/api/client';
import { explodeBom, simulateBomCost } from '@/api/manufacturing';
import { costModeLabel } from './manufacturingModel';
import type { BomCost, BomExplosion } from '@/api/types';

const props = defineProps<{
  open: boolean;
  bomId: string | null;
  bomName: string;
}>();

const emit = defineEmits<{
  close: [];
}>();

const quantity = ref(1);
const basis = ref<'AVERAGE' | 'PURCHASE'>('AVERAGE');
const loading = ref(false);
const error = ref<string | null>(null);
const cost = ref<BomCost | null>(null);
const explosion = ref<BomExplosion | null>(null);
const exploding = ref(false);
const explodeError = ref<string | null>(null);

watch(
  () => props.open,
  (open) => {
    if (open) {
      cost.value = null;
      explosion.value = null;
      error.value = null;
      explodeError.value = null;
      void load();
    }
  },
);

async function load(): Promise<void> {
  if (!props.bomId) {
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    cost.value = await simulateBomCost(props.bomId, {
      quantity: quantity.value > 0 ? quantity.value : 1,
      basis: basis.value,
    });
  } catch (loadError: unknown) {
    error.value = errorMessage(loadError);
  } finally {
    loading.value = false;
  }
}

async function explode(): Promise<void> {
  if (!props.bomId || exploding.value) {
    return;
  }
  exploding.value = true;
  explodeError.value = null;
  try {
    explosion.value = await explodeBom(props.bomId, {
      quantity: quantity.value > 0 ? quantity.value : 1,
      maxDepth: 5,
    });
  } catch (loadError: unknown) {
    explodeError.value = errorMessage(loadError);
  } finally {
    exploding.value = false;
  }
}
</script>

<template>
  <SideDrawer
    :open="open"
    title="BOM 成本模拟"
    eyebrow="COST"
    width="min(760px, 96vw)"
    @close="emit('close')"
  >
    <p class="cost-head">{{ bomName }}</p>
    <div class="form-grid form-grid--three">
      <label class="form-field">
        <span>模拟数量</span>
        <input v-model.number="quantity" type="number" min="1" />
      </label>
      <label class="form-field">
        <span>材料成本口径</span>
        <select v-model="basis">
          <option value="AVERAGE">当前库存均价</option>
          <option value="PURCHASE">采购价</option>
        </select>
      </label>
      <div class="form-field">
        <span>&nbsp;</span>
        <div class="form-actions-inline">
          <button type="button" class="primary-button" :disabled="loading" @click="load">
            {{ loading ? '计算中…' : '重新计算' }}
          </button>
          <button type="button" class="ghost-button" :disabled="exploding" @click="explode">
            {{ exploding ? '展开中…' : '多层展开' }}
          </button>
        </div>
      </div>
    </div>

    <p v-if="error" class="notice-banner notice-banner--error">
      <span>{{ error }}</span>
      <button type="button" @click="load">重试</button>
    </p>

    <div v-if="loading" class="table-loading"><span class="spinner" />正在计算…</div>

    <template v-else-if="cost">
      <div class="cost-cards">
        <div class="cost-card">
          <span>材料成本</span>
          <strong>¥{{ cost.material_cost }}</strong>
        </div>
        <div class="cost-card">
          <span>工序成本</span>
          <strong>¥{{ cost.operation_cost }}</strong>
        </div>
        <div class="cost-card cost-card--accent">
          <span>单位成本</span>
          <strong>¥{{ cost.unit_cost }}</strong>
        </div>
      </div>
      <p class="form-hint">
        数量 {{ cost.quantity }} · 产出基数 {{ cost.base_qty }} · 合计 ¥{{ cost.total_cost }} ·
        口径 {{ cost.basis === 'PURCHASE' ? '采购价' : '库存均价' }}
      </p>

      <div v-if="cost.warnings?.length" class="notice-banner">
        <div>
          <strong>成本提示</strong>
          <ul>
            <li v-for="warning in cost.warnings" :key="warning">{{ warning }}</li>
          </ul>
        </div>
      </div>

      <div class="table-scroll cost-table">
        <table class="data-table">
          <thead>
            <tr>
              <th>类型</th>
              <th>名称</th>
              <th class="align-right">数量</th>
              <th class="align-right">单价</th>
              <th class="align-right">金额</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(line, index) in cost.lines" :key="`${line.kind}-${index}`">
              <td>
                <span class="status-pill" :class="line.kind === 'MATERIAL' ? 'status-pill--info' : 'status-pill--warn'">
                  {{ line.kind === 'MATERIAL' ? '材料' : '工序' }}
                </span>
              </td>
              <td>
                {{ line.name }}
                <span v-if="line.code" class="muted-cell">· {{ line.code }}</span>
                <span v-if="line.kind === 'OPERATION'" class="muted-cell">
                  · {{ costModeLabel(line.cost_mode) }}
                </span>
              </td>
              <td class="align-right mono-cell">{{ line.quantity }}</td>
              <td class="align-right mono-cell">{{ line.unit_cost }}</td>
              <td class="align-right mono-cell">{{ line.amount }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p class="form-hint">
        模拟只读，不写库存或成本；实际成本以领料与报工为准。物料无均价时按采购价兜底并给出提示。
      </p>

      <div class="form-section-title">
        <span>MULTI-LEVEL EXPLOSION</span>
        <span v-if="explosion" class="muted-cell">最多 {{ explosion.max_depth }} 层</span>
      </div>
      <p v-if="explodeError" class="form-error">{{ explodeError }}</p>
      <p v-if="!explosion" class="form-hint">
        点击「多层展开」按 ACTIVE 子 BOM 递归展开，得到叶子组件需求；有库存的半成品会被继续展开。
      </p>
      <template v-else>
        <div class="explode-tree">
          <div
            v-for="node in explosion.tree"
            :key="`${node.level}-${node.product_id}-${node.required_qty}`"
            class="explode-node"
            :style="{ paddingLeft: `${(node.level - 1) * 18}px` }"
          >
            <span class="explode-level">{{ node.level }}</span>
            <span class="mono-cell">{{ node.product_code }}</span>
            <span>{{ node.product_name }}</span>
            <span class="muted-cell">× {{ node.required_qty }}</span>
            <span v-if="node.has_bom" class="status-pill status-pill--info">展开 {{ node.bom_version }}</span>
          </div>
        </div>
        <div class="table-scroll cost-table">
          <table class="data-table">
            <thead>
              <tr>
                <th>叶子组件</th>
                <th class="align-right">需求</th>
                <th class="align-right">单价</th>
                <th class="align-right">金额</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in explosion.requirements" :key="`${row.product_id}-${row.sku_id}`">
                <td>
                  <span class="mono-cell">{{ row.product_code }}</span>
                  <span class="muted-cell"> · {{ row.product_name }}</span>
                </td>
                <td class="align-right mono-cell">{{ row.required_qty }} {{ row.unit_name }}</td>
                <td class="align-right mono-cell">{{ row.unit_cost ?? '—' }}</td>
                <td class="align-right mono-cell">{{ row.amount ?? '—' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="explosion.total_material_cost" class="form-hint">
          叶子材料总额（按当前均价/采购价）¥{{ explosion.total_material_cost }}
        </p>
        <div v-if="explosion.warnings?.length" class="notice-banner">
          <div>
            <strong>展开提示</strong>
            <ul>
              <li v-for="warning in explosion.warnings" :key="warning">{{ warning }}</li>
            </ul>
          </div>
        </div>
      </template>
    </template>
  </SideDrawer>
</template>

<style scoped>
.cost-head {
  margin: 0 0 14px;
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 0.8rem;
  font-weight: 650;
}

.cost-cards {
  display: grid;
  gap: 10px;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  margin: 16px 0 10px;
}

.cost-card {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 13px 14px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-raised);
}

.cost-card span {
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.cost-card strong {
  color: var(--ink-strong);
  font-family: var(--font-money);
  font-size: 1rem;
}

.cost-card--accent {
  border-color: rgba(228, 87, 46, 0.3);
  background: var(--forge-orange-wash);
}

.form-actions-inline {
  display: flex;
  gap: 8px;
}

.explode-tree {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-bottom: 12px;
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface-muted);
  font-size: 0.72rem;
}

.explode-node {
  display: flex;
  align-items: center;
  gap: 8px;
}

.explode-level {
  display: inline-flex;
  width: 18px;
  height: 18px;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  background: var(--surface-raised);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.56rem;
}

.cost-table {
  margin-top: 12px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
}

@media (max-width: 720px) {
  .cost-cards {
    grid-template-columns: 1fr;
  }
}
</style>
