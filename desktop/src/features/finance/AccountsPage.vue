<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import AccountDrawer from './AccountDrawer.vue';
import AccountLedgerDrawer from './AccountLedgerDrawer.vue';
import AccountAdjustmentModal from './AccountAdjustmentModal.vue';
import { errorMessage } from '@/api/client';
import { listFinanceAccounts } from '@/api/finance';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { ACCOUNT_TYPE_OPTIONS, accountTypeLabel, accountTypeTone } from './financeModel';
import type { FinanceAccount } from '@/api/types';

const PAGE_SIZE = 20;

const capabilities = useCapabilitiesStore();

const canView = computed(() => capabilities.can('finance.account.view'));
const canCreate = computed(() => capabilities.can('finance.account.create'));
const canEdit = computed(() => capabilities.can('finance.account.edit'));
const canAdjust = computed(() => capabilities.can('finance.account.adjust'));
const balanceMasked = computed(
  () => capabilities.fieldPolicy('finance.account', 'balance') !== 'VISIBLE',
);

const keyword = ref('');
const accountType = ref('');
const enabled = ref('');
const page = ref(1);
const items = ref<FinanceAccount[]>([]);
const total = ref(0);
const loading = ref(false);
const loadError = ref<string | null>(null);

const drawerOpen = ref(false);
const editing = ref<FinanceAccount | null>(null);
const ledgerOpen = ref(false);
const ledgerAccount = ref<FinanceAccount | null>(null);
const adjustOpen = ref(false);
const adjustingAccount = ref<FinanceAccount | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

onMounted(() => {
  if (canView.value) {
    void loadAccounts();
  }
});

watch(
  () => capabilities.loaded,
  (loaded) => {
    if (loaded && canView.value && items.value.length === 0 && !loading.value) {
      void loadAccounts();
    }
  },
);

async function loadAccounts(): Promise<void> {
  if (!canView.value) {
    return;
  }
  loading.value = true;
  loadError.value = null;
  try {
    const result = await listFinanceAccounts({
      q: keyword.value.trim() || undefined,
      accountType: accountType.value || undefined,
      enabled: enabled.value === '' ? undefined : enabled.value === 'true',
      page: page.value,
      pageSize: PAGE_SIZE,
    });
    items.value = result.items;
    total.value = result.total;
  } catch (error: unknown) {
    loadError.value = errorMessage(error);
    items.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

async function applyFilters(): Promise<void> {
  page.value = 1;
  await loadAccounts();
}

async function resetFilters(): Promise<void> {
  keyword.value = '';
  accountType.value = '';
  enabled.value = '';
  page.value = 1;
  await loadAccounts();
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await loadAccounts();
}

function openCreate(): void {
  editing.value = null;
  drawerOpen.value = true;
}

function openEdit(account: FinanceAccount): void {
  editing.value = account;
  drawerOpen.value = true;
}

function openLedger(account: FinanceAccount): void {
  ledgerAccount.value = account;
  ledgerOpen.value = true;
}

function openAdjust(account: FinanceAccount): void {
  adjustingAccount.value = account;
  adjustOpen.value = true;
}

async function onSaved(_saved: FinanceAccount): Promise<void> {
  await loadAccounts();
}

async function onAdjusted(): Promise<void> {
  await loadAccounts();
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="FINANCE / ACCOUNTS"
      title="资金账户"
      description="现金、银行与第三方支付账户。余额只由已审核的收付款与转账改变，期初金额创建后冻结；金额按字段策略显示。"
    >
      <template #actions>
        <template v-if="canView">
          <span v-if="balanceMasked" class="status-pill status-pill--warn">余额已屏蔽</span>
          <span v-else class="status-pill status-pill--info">余额可见</span>
        </template>
      </template>
    </PageHeader>

    <div v-if="!canView" class="state-block state-block--error">
      <strong>没有资金账户查看权限</strong>
      <p>当前账号缺少 finance.account.view，无法查看账户余额与流水。</p>
    </div>

    <template v-else>
      <form class="filter-bar" @submit.prevent="applyFilters">
        <label class="filter-field filter-field--wide">
          <span>搜索</span>
          <input
            v-model="keyword"
            type="search"
            placeholder="账户名称"
            autocomplete="off"
          />
        </label>
        <label class="filter-field">
          <span>账户类型</span>
          <select v-model="accountType">
            <option value="">全部类型</option>
            <option
              v-for="option in ACCOUNT_TYPE_OPTIONS"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </option>
          </select>
        </label>
        <label class="filter-field">
          <span>状态</span>
          <select v-model="enabled">
            <option value="">全部</option>
            <option value="true">启用</option>
            <option value="false">停用</option>
          </select>
        </label>
        <div class="filter-actions">
          <button type="submit" class="primary-button">查询</button>
          <button type="button" class="ghost-button" @click="resetFilters">清除</button>
          <button v-if="canCreate" type="button" class="primary-button" @click="openCreate">
            + 新建账户
          </button>
        </div>
      </form>

      <div v-if="loadError" class="notice-banner notice-banner--error">
        <div>
          <strong>资金账户加载失败</strong>
          <span>{{ loadError }}</span>
        </div>
        <button type="button" @click="loadAccounts">重新加载</button>
      </div>

      <section v-else class="data-panel">
        <div class="data-head">
          <div>
            <p class="eyebrow">CASH &amp; BANK</p>
            <h2>账户余额</h2>
          </div>
          <span class="data-count">{{ total }} accounts</span>
        </div>

        <div class="table-scroll">
          <table class="data-table">
            <thead>
              <tr>
                <th>账户名称</th>
                <th>类型</th>
                <th class="align-right">期初金额</th>
                <th class="align-right">当前余额</th>
                <th>状态</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loading">
                <td colspan="6" class="table-empty">
                  <span class="table-loading"><span class="spinner" />正在读取账户…</span>
                </td>
              </tr>
              <template v-else>
                <tr v-for="account in items" :key="account.id">
                  <td><strong>{{ account.name }}</strong></td>
                  <td>
                    <span class="status-pill" :class="`status-pill--${accountTypeTone(account.account_type)}`">
                      {{ accountTypeLabel(account.account_type) }}
                    </span>
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="account.initial_amount"
                      resource="finance.account"
                      field="initial_amount"
                    />
                  </td>
                  <td class="align-right">
                    <MoneyText
                      :value="account.balance"
                      resource="finance.account"
                      field="balance"
                      strong
                    />
                  </td>
                  <td>
                    <span
                      class="status-pill"
                      :class="account.enabled ? 'status-pill--ok' : 'status-pill--danger'"
                    >
                      {{ account.enabled ? '启用' : '停用' }}
                    </span>
                  </td>
                  <td>
                    <div class="row-actions">
                      <button
                        type="button"
                        class="row-link"
                        @click="openLedger(account)"
                      >
                        流水
                      </button>
                      <button
                        v-if="canAdjust"
                        type="button"
                        class="row-link row-link--accent"
                        @click="openAdjust(account)"
                      >
                        修正余额
                      </button>
                      <button
                        v-if="canEdit"
                        type="button"
                        class="row-link row-link--accent"
                        @click="openEdit(account)"
                      >
                        编辑
                      </button>
                    </div>
                  </td>
                </tr>
              </template>
              <tr v-if="!loading && items.length === 0">
                <td colspan="6" class="table-empty">
                  <div class="empty-copy">
                    <span class="empty-copy__mark">∅</span>
                    <strong>没有资金账户</strong>
                    <p>
                      {{
                        canCreate
                          ? '点击右上角“新建账户”建立第一个现金或银行账户。'
                          : '当前账号没有创建账户的权限。'
                      }}
                    </p>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <footer class="data-foot">
          <span>第 {{ page }} / {{ totalPages }} 页 · 每页 {{ PAGE_SIZE }} 条</span>
          <div class="pager">
            <button type="button" :disabled="page <= 1 || loading" @click="goToPage(page - 1)">
              上一页
            </button>
            <button
              type="button"
              :disabled="page >= totalPages || loading"
              @click="goToPage(page + 1)"
            >
              下一页
            </button>
          </div>
        </footer>
      </section>
    </template>

    <AccountDrawer
      :open="drawerOpen"
      :account="editing"
      @close="drawerOpen = false"
      @saved="onSaved"
    />
    <AccountLedgerDrawer
      :open="ledgerOpen"
      :account="ledgerAccount"
      @close="ledgerOpen = false"
    />
    <AccountAdjustmentModal
      :open="adjustOpen"
      :account="adjustingAccount"
      @close="adjustOpen = false"
      @saved="onAdjusted"
    />
  </section>
</template>

<style scoped>
.row-actions {
  display: flex;
  gap: 12px;
}

.row-link {
  border: 0;
  background: transparent;
  color: var(--ink-muted);
  font-size: 0.71rem;
  font-weight: 620;
  cursor: pointer;
}

.row-link:hover {
  color: var(--ink-strong);
}

.row-link--accent {
  color: var(--forge-orange);
}
</style>
