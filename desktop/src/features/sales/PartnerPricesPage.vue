<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { Button, Checkbox, Input, Select, message } from 'ant-design-vue';
import PageHeader from '@/components/PageHeader.vue';
import {
  createPartnerPrice,
  deletePartnerPrice,
  errorMessage,
  listPartnerPrices,
  listPartners,
  resolvePartnerPrice,
  searchProducts,
  updatePartnerPrice,
} from '@/api/client';
import { formatMoney, formatQuantity } from '@/utils/money';
import { formatDate } from '@/utils/date';
import type {
  Partner,
  PartnerPrice,
  PartnerPriceInput,
  PartnerPriceResolution,
  Product,
} from '@/api/types';

const PAGE_SIZE = 20;
const rows = ref<PartnerPrice[]>([]);
const total = ref(0);
const page = ref(1);
const partnerFilter = ref<string | undefined>();
const query = ref('');
const loading = ref(false);
const error = ref<string | null>(null);
const partners = ref<Partner[]>([]);

const editorOpen = ref(false);
const editing = ref<PartnerPrice | null>(null);
const saving = ref(false);
const form = ref<{
  partner_id: string | undefined;
  product_id: string | undefined;
  sku_id: string;
  min_qty: string;
  price: string;
  valid_from: string;
  valid_to: string;
  enabled: boolean;
}>({
  partner_id: undefined,
  product_id: undefined,
  sku_id: '',
  min_qty: '0',
  price: '',
  valid_from: '',
  valid_to: '',
  enabled: true,
});
const productOptions = ref<Product[]>([]);

const trialPartner = ref<string | undefined>();
const trialProduct = ref<string | undefined>();
const trialQty = ref('1');
const trialResult = ref<PartnerPriceResolution | null>(null);
const trialProductOptions = ref<Product[]>([]);
const trialRunning = ref(false);

const partnerOptions = computed(() =>
  partners.value.map((partner) => ({
    value: partner.id,
    label: `${partner.code} ${partner.name}`,
  })),
);
const productSelectOptions = computed(() =>
  productOptions.value.map((product) => ({
    value: product.id,
    label: `${product.code} ${product.name}${product.spec ? ` · ${product.spec}` : ''}`,
  })),
);
const trialProductSelectOptions = computed(() =>
  trialProductOptions.value.map((product) => ({
    value: product.id,
    label: `${product.code} ${product.name}`,
  })),
);
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));

async function load(): Promise<void> {
  loading.value = true;
  error.value = null;
  try {
    const result = await listPartnerPrices({
      partnerId: partnerFilter.value,
      q: query.value,
      page: page.value,
      pageSize: PAGE_SIZE,
    });
    rows.value = result.items;
    total.value = result.total;
  } catch (loadError: unknown) {
    error.value = errorMessage(loadError);
  } finally {
    loading.value = false;
  }
}

async function loadPartners(): Promise<void> {
  try {
    const result = await listPartners({ pageSize: 200 });
    partners.value = result.items;
  } catch (partnerError: unknown) {
    message.error(errorMessage(partnerError));
  }
}

async function searchProductOptions(search: string): Promise<void> {
  try {
    productOptions.value = await searchProducts({ q: search.trim() });
  } catch {
    productOptions.value = [];
  }
}

async function searchTrialProducts(search: string): Promise<void> {
  try {
    trialProductOptions.value = await searchProducts({ q: search.trim() });
  } catch {
    trialProductOptions.value = [];
  }
}

function openCreate(): void {
  editing.value = null;
  form.value = {
    partner_id: partnerFilter.value ?? undefined,
    product_id: undefined,
    sku_id: '',
    min_qty: '0',
    price: '',
    valid_from: '',
    valid_to: '',
    enabled: true,
  };
  productOptions.value = [];
  editorOpen.value = true;
}

function openEdit(row: PartnerPrice): void {
  editing.value = row;
  form.value = {
    partner_id: row.partner_id,
    product_id: row.product_id,
    sku_id: row.sku_id === '0' ? '' : row.sku_id,
    min_qty: row.min_qty,
    price: row.price,
    valid_from: row.valid_from ?? '',
    valid_to: row.valid_to ?? '',
    enabled: row.enabled,
  };
  editorOpen.value = true;
  void searchProductOptions(row.product_code);
}

function onProductChange(value: unknown): void {
  const product = productOptions.value.find((item) => item.id === String(value));
  form.value.product_id = String(value);
  form.value.sku_id = product?.default_sku_id ?? '';
}

async function submit(): Promise<void> {
  if (!form.value.partner_id || !form.value.product_id || !form.value.price.trim()) {
    message.warning('请选择客户/商品并填写价格');
    return;
  }
  const input: PartnerPriceInput = {
    partner_id: form.value.partner_id,
    product_id: form.value.product_id,
    sku_id: form.value.sku_id || undefined,
    min_qty: form.value.min_qty || '0',
    price: form.value.price.trim(),
    valid_from: form.value.valid_from || undefined,
    valid_to: form.value.valid_to || undefined,
    enabled: form.value.enabled,
  };
  saving.value = true;
  try {
    if (editing.value) {
      await updatePartnerPrice(editing.value.id, input);
      message.success('客户价已更新');
    } else {
      await createPartnerPrice(input);
      message.success('客户价已创建');
    }
    editorOpen.value = false;
    await load();
  } catch (saveError: unknown) {
    message.error(errorMessage(saveError));
  } finally {
    saving.value = false;
  }
}

async function remove(row: PartnerPrice): Promise<void> {
  try {
    await deletePartnerPrice(row.id);
    message.success('客户价已删除');
    await load();
  } catch (removeError: unknown) {
    message.error(errorMessage(removeError));
  }
}

async function runTrial(): Promise<void> {
  if (!trialPartner.value || !trialProduct.value || !trialQty.value.trim()) {
    message.warning('请选择客户/商品并填写数量');
    return;
  }
  trialRunning.value = true;
  trialResult.value = null;
  try {
    const product = trialProductOptions.value.find(
      (item) => item.id === trialProduct.value,
    );
    trialResult.value = await resolvePartnerPrice({
      partnerId: trialPartner.value,
      productId: trialProduct.value,
      skuId: product?.default_sku_id,
      quantity: trialQty.value.trim(),
    });
  } catch (trialError: unknown) {
    message.error(errorMessage(trialError));
  } finally {
    trialRunning.value = false;
  }
}

function changePage(next: number): void {
  page.value = Math.min(totalPages.value, Math.max(1, next));
  void load();
}

function search(): void {
  page.value = 1;
  void load();
}

onMounted(async () => {
  await Promise.all([loadPartners(), load()]);
});
</script>

<template>
  <section class="price-page">
    <PageHeader
      eyebrow="SALES / PARTNER PRICING"
      title="客户专属价"
      description="按客户 + 商品 + SKU 维护阶梯价与有效期；销售开单可按数量解析最优价格。"
    >
      <template #actions>
        <Button type="primary" @click="openCreate">新增客户价</Button>
      </template>
    </PageHeader>

    <section class="trial-card">
      <div>
        <p class="eyebrow">PRICE / RESOLVE</p>
        <h3>价格试算</h3>
      </div>
      <Select
        v-model:value="trialPartner"
        :options="partnerOptions"
        show-search
        option-filter-prop="label"
        placeholder="客户"
        style="min-width: 200px"
      />
      <Select
        v-model:value="trialProduct"
        :options="trialProductSelectOptions"
        show-search
        option-filter-prop="label"
        placeholder="搜索商品"
        style="min-width: 220px"
        @search="searchTrialProducts"
      />
      <Input v-model:value="trialQty" placeholder="数量" style="width: 90px" />
      <Button :loading="trialRunning" @click="runTrial">试算</Button>
      <div v-if="trialResult" class="trial-result">
        <template v-if="trialResult.found">
          命中价 <strong>{{ formatMoney(trialResult.price) }}</strong>
          <small>（起订量 {{ formatQuantity(trialResult.min_qty) }}）</small>
        </template>
        <template v-else>未命中客户专属价，将使用商品默认价。</template>
      </div>
    </section>

    <div class="price-toolbar">
      <Select
        v-model:value="partnerFilter"
        allow-clear
        :options="partnerOptions"
        show-search
        option-filter-prop="label"
        placeholder="按客户筛选"
        style="min-width: 220px"
        @change="search"
      />
      <Input
        v-model:value="query"
        allow-clear
        placeholder="搜索客户/商品编码或名称"
        style="max-width: 280px"
        @press-enter="search"
      />
      <Button size="small" :loading="loading" @click="search">搜索</Button>
      <span class="price-toolbar__spacer" />
      <span class="price-toolbar__count">共 {{ total }} 条阶梯价</span>
    </div>

    <p v-if="error" class="load-error">
      {{ error }}
      <button type="button" @click="load">重试</button>
    </p>

    <div class="price-table">
      <div class="price-row price-row--head">
        <span>客户</span>
        <span>商品</span>
        <span>SKU</span>
        <span>起订量</span>
        <span>价格</span>
        <span>有效期</span>
        <span>状态</span>
        <span>操作</span>
      </div>
      <div v-for="row in rows" :key="row.id" class="price-row">
        <span>{{ row.partner_name }}</span>
        <span>
          <strong>{{ row.product_code }}</strong>
          {{ row.product_name }}
          <small v-if="row.spec">{{ row.spec }}</small>
        </span>
        <span class="mono">{{ row.sku_barcode || (row.sku_id === '0' ? '全部' : row.sku_id) }}</span>
        <span class="mono">{{ formatQuantity(row.min_qty) }}</span>
        <span class="price-amount">{{ formatMoney(row.price) }}</span>
        <span class="mono price-validity">
          {{ row.valid_from ? formatDate(row.valid_from) : '不限' }} —
          {{ row.valid_to ? formatDate(row.valid_to) : '不限' }}
        </span>
        <span>
          <em class="status-pill" :class="row.enabled ? 'status-pill--ok' : 'status-pill--warn'">
            {{ row.enabled ? '启用' : '停用' }}
          </em>
        </span>
        <span class="price-actions">
          <button type="button" @click="openEdit(row)">编辑</button>
          <button type="button" class="is-danger" @click="remove(row)">删除</button>
        </span>
      </div>
      <p v-if="!loading && rows.length === 0" class="empty-note">尚未维护客户专属价。</p>
    </div>

    <div class="price-pager">
      <span>第 {{ page }} / {{ totalPages }} 页</span>
      <Button size="small" :disabled="page <= 1" @click="changePage(page - 1)">上一页</Button>
      <Button size="small" :disabled="page >= totalPages" @click="changePage(page + 1)">下一页</Button>
    </div>

    <div v-if="editorOpen" class="modal-mask" @click.self="editorOpen = false">
      <div class="modal-card">
        <h3>{{ editing ? '编辑客户价' : '新增客户价' }}</h3>
        <label>
          <span>客户</span>
          <Select
            v-model:value="form.partner_id"
            :options="partnerOptions"
            show-search
            option-filter-prop="label"
            placeholder="选择客户"
          />
        </label>
        <label>
          <span>商品</span>
          <Select
            :value="form.product_id"
            :options="productSelectOptions"
            show-search
            option-filter-prop="label"
            placeholder="搜索商品"
            @search="searchProductOptions"
            @change="onProductChange"
          />
        </label>
        <div class="form-grid">
          <label>
            <span>SKU ID（可选）</span>
            <Input v-model:value="form.sku_id" placeholder="默认商品默认 SKU" />
          </label>
          <label>
            <span>起订量</span>
            <Input v-model:value="form.min_qty" />
          </label>
        </div>
        <label>
          <span>价格</span>
          <Input v-model:value="form.price" placeholder="例如 12.50" />
        </label>
        <div class="form-grid">
          <label>
            <span>生效日</span>
            <Input v-model:value="form.valid_from" placeholder="YYYY-MM-DD" />
          </label>
          <label>
            <span>失效日</span>
            <Input v-model:value="form.valid_to" placeholder="YYYY-MM-DD" />
          </label>
        </div>
        <label class="check-row">
          <Checkbox v-model:checked="form.enabled" />
          <span>启用</span>
        </label>
        <div class="modal-actions">
          <Button @click="editorOpen = false">取消</Button>
          <Button type="primary" :loading="saving" @click="submit">保存</Button>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped src="./partnerPrices.css"></style>
