<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import PageHeader from '@/components/PageHeader.vue';
import TemplateDrawer from './TemplateDrawer.vue';
import BindingDrawer from './BindingDrawer.vue';
import { errorMessage, listPartners } from '@/api/client';
import {
  listPrintBindings,
  listPrintLogs,
  listPrintTemplates,
} from '@/api/printing';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate } from '@/utils/date';
import {
  PRINT_DOC_TYPE_OPTIONS,
  bindingTargetLabel,
  printDocTypeLabel,
  printResultLabel,
  printResultTone,
  templateBlockCount,
  templatePageLabel,
  templateStatusLabel,
  templateStatusTone,
} from './printingModel';
import type {
  Partner,
  PrintBinding,
  PrintLog,
  PrintTemplate,
} from '@/api/types';

type TabKey = 'templates' | 'bindings' | 'logs';

const LOG_PAGE_SIZE = 20;

const TABS: readonly { key: TabKey; label: string; hint: string }[] = [
  { key: 'templates', label: '模板', hint: '版本化的 TemplateModel 与内置版式' },
  { key: 'bindings', label: '绑定', hint: '按客户、往来类型或默认规则匹配模板' },
  { key: 'logs', label: '打印日志', hint: '成功与失败的打印尝试都会记录' },
];

const capabilities = useCapabilitiesStore();

const canView = computed(() => capabilities.can('printing.template.view'));
const canEdit = computed(() => capabilities.can('printing.template.edit'));
const canPrint = computed(() => capabilities.can('printing.print.execute'));

const activeTab = ref<TabKey>('templates');
const templateFilter = ref('');

const templates = ref<PrintTemplate[]>([]);
const templatesLoading = ref(false);
const templatesError = ref<string | null>(null);

const bindings = ref<PrintBinding[]>([]);
const bindingsLoading = ref(false);
const bindingsError = ref<string | null>(null);
const partners = ref<Partner[]>([]);

const logs = ref<PrintLog[]>([]);
const logsLoading = ref(false);
const logsError = ref<string | null>(null);
const logTotal = ref(0);
const logPage = ref(1);
const logDocType = ref('');
const logDocId = ref('');

const templateDrawerOpen = ref(false);
const editingTemplate = ref<PrintTemplate | null>(null);

const bindingDrawerOpen = ref(false);
const editingBinding = ref<PrintBinding | null>(null);

const visibleTemplates = computed(() => {
  if (!templateFilter.value) {
    return templates.value;
  }
  return templates.value.filter(
    (template) => template.doc_type === templateFilter.value,
  );
});

const visibleBindings = computed(() => {
  if (!templateFilter.value) {
    return bindings.value;
  }
  return bindings.value.filter(
    (binding) => binding.doc_type === templateFilter.value,
  );
});

const logTotalPages = computed(() =>
  Math.max(1, Math.ceil(logTotal.value / LOG_PAGE_SIZE)),
);

const defaultDocType = computed(() => templateFilter.value || '');

onMounted(() => {
  if (canView.value) {
    void loadTemplates();
  }
});

watch(
  () => capabilities.loaded,
  (loaded) => {
    if (loaded && canView.value && templates.value.length === 0 && !templatesLoading.value) {
      void loadTemplates();
    }
  },
);

watch(activeTab, (tab) => {
  if (tab === 'bindings') {
    void ensureBindings();
  } else if (tab === 'logs') {
    void loadLogs();
  }
});

async function loadTemplates(): Promise<void> {
  if (!canView.value) {
    return;
  }
  templatesLoading.value = true;
  templatesError.value = null;
  try {
    templates.value = await listPrintTemplates();
  } catch (error: unknown) {
    templates.value = [];
    templatesError.value = errorMessage(error);
  } finally {
    templatesLoading.value = false;
  }
}

async function ensureBindings(): Promise<void> {
  if (!canView.value) {
    return;
  }
  if (bindings.value.length > 0 && !bindingsError.value) {
    return;
  }
  bindingsLoading.value = true;
  bindingsError.value = null;
  try {
    const [bindingList] = await Promise.all([
      listPrintBindings(),
      ensurePartners(),
    ]);
    bindings.value = bindingList;
  } catch (error: unknown) {
    bindings.value = [];
    bindingsError.value = errorMessage(error);
  } finally {
    bindingsLoading.value = false;
  }
}

async function ensurePartners(): Promise<void> {
  if (partners.value.length > 0) {
    return;
  }
  try {
    const result = await listPartners({ page: 1, pageSize: 500 });
    partners.value = result.items;
  } catch {
    // Partner names are decorative here; the binding table falls back to IDs.
    partners.value = [];
  }
}

async function loadLogs(): Promise<void> {
  if (!canView.value) {
    return;
  }
  logsLoading.value = true;
  logsError.value = null;
  try {
    const result = await listPrintLogs({
      docType: logDocType.value || undefined,
      docId: logDocId.value.trim() || undefined,
      page: logPage.value,
      pageSize: LOG_PAGE_SIZE,
    });
    logs.value = result.items;
    logTotal.value = result.total;
  } catch (error: unknown) {
    logs.value = [];
    logTotal.value = 0;
    logsError.value = errorMessage(error);
  } finally {
    logsLoading.value = false;
  }
}

async function applyLogFilters(): Promise<void> {
  logPage.value = 1;
  await loadLogs();
}

function resetLogFilters(): void {
  logDocType.value = '';
  logDocId.value = '';
  logPage.value = 1;
  void loadLogs();
}

async function goToLogPage(next: number): Promise<void> {
  if (next < 1 || next > logTotalPages.value || next === logPage.value) {
    return;
  }
  logPage.value = next;
  await loadLogs();
}

function openCreateTemplate(): void {
  editingTemplate.value = null;
  templateDrawerOpen.value = true;
}

function openTemplate(template: PrintTemplate): void {
  editingTemplate.value = template;
  templateDrawerOpen.value = true;
}

function openCreateBinding(): void {
  editingBinding.value = null;
  bindingDrawerOpen.value = true;
}

function openBinding(binding: PrintBinding): void {
  editingBinding.value = binding;
  bindingDrawerOpen.value = true;
}

async function onTemplateSaved(_template: PrintTemplate): Promise<void> {
  templateDrawerOpen.value = false;
  await Promise.all([loadTemplates(), loadBindings()]);
}

async function onBindingSaved(_binding: PrintBinding): Promise<void> {
  bindingDrawerOpen.value = false;
  await loadBindings();
  await loadTemplates();
}

async function onBindingDeleted(_id: string): Promise<void> {
  bindingDrawerOpen.value = false;
  await loadBindings();
}

async function loadBindings(): Promise<void> {
  try {
    bindings.value = await listPrintBindings();
  } catch (error: unknown) {
    bindingsError.value = errorMessage(error);
  }
}

function partnerName(id: string | null): string {
  if (!id) {
    return '';
  }
  const partner = partners.value.find((item) => item.id === id);
  return partner ? `${partner.code} · ${partner.name}` : `ID ${id}`;
}

function templateName(templateId: string): string {
  const template = templates.value.find((item) => item.id === templateId);
  return template ? template.name : templateId;
}
</script>

<template>
  <section class="workspace-page">
    <PageHeader
      eyebrow="PRINTING / TEMPLATES"
      title="打印模板"
      description="模板是版本化的 TemplateModel；预览与打印同源，均使用服务端最终 PDF。绑定按客户、往来类型与默认规则匹配，仓库等受限角色只看到脱敏后的版式。"
    >
      <template #actions>
        <template v-if="canView">
          <span v-if="canPrint" class="status-pill status-pill--ok">可打印</span>
          <span v-else class="status-pill status-pill--warn">无打印权限</span>
          <button
            v-if="canEdit && activeTab === 'templates'"
            type="button"
            class="primary-button"
            @click="openCreateTemplate"
          >
            + 新建模板
          </button>
          <button
            v-else-if="canEdit && activeTab === 'bindings'"
            type="button"
            class="primary-button"
            @click="openCreateBinding"
          >
            + 新建绑定
          </button>
        </template>
      </template>
    </PageHeader>

    <div v-if="!canView" class="state-block state-block--error">
      <strong>没有打印模板查看权限</strong>
      <p>当前账号缺少 printing.template.view，无法查看模板、绑定与打印日志。</p>
    </div>

    <template v-else>
      <nav class="workspace-tabs" aria-label="打印工作区">
        <button
          v-for="tab in TABS"
          :key="tab.key"
          type="button"
          class="workspace-tab"
          :class="{ 'is-active': tab.key === activeTab }"
          :title="tab.hint"
          @click="activeTab = tab.key"
        >
          {{ tab.label }}
        </button>
      </nav>

      <!-- Templates -->
      <template v-if="activeTab === 'templates'">
        <div class="filter-bar">
          <label class="filter-field filter-field--wide">
            <span>单据类型</span>
            <select v-model="templateFilter">
              <option value="">全部单据类型</option>
              <option
                v-for="option in PRINT_DOC_TYPE_OPTIONS"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
              </option>
            </select>
          </label>
          <div class="filter-actions">
            <button type="button" class="ghost-button" @click="loadTemplates">
              刷新
            </button>
          </div>
        </div>

        <div v-if="templatesError" class="notice-banner notice-banner--error">
          <span>{{ templatesError }}</span>
          <button type="button" @click="loadTemplates">重新加载</button>
        </div>

        <section v-else class="data-panel">
          <div class="data-head">
            <div>
              <p class="eyebrow">TEMPLATES</p>
              <h2>打印模板</h2>
            </div>
            <span class="data-count">{{ visibleTemplates.length }} templates</span>
          </div>
          <div class="table-scroll">
            <table class="data-table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>代码</th>
                  <th>单据类型</th>
                  <th class="align-right">版本</th>
                  <th>纸张</th>
                  <th class="align-right">区块</th>
                  <th>状态</th>
                  <th>默认</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="templatesLoading">
                  <td colspan="9" class="table-empty">
                    <span class="table-loading"><span class="spinner" />正在读取模板…</span>
                  </td>
                </tr>
                <tr v-else-if="visibleTemplates.length === 0">
                  <td colspan="9" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">▤</span>
                      <strong>还没有打印模板</strong>
                      <p>先创建模板并启用，再通过绑定限制客户或往来类型。</p>
                    </div>
                  </td>
                </tr>
                <template v-else>
                  <tr v-for="template in visibleTemplates" :key="template.id">
                    <td>{{ template.name }}</td>
                    <td class="mono-cell">{{ template.code }}</td>
                    <td>{{ printDocTypeLabel(template.doc_type) }}</td>
                    <td class="align-right mono-cell">v{{ template.current_version }}</td>
                    <td class="muted-cell">{{ templatePageLabel(template.model) }}</td>
                    <td class="align-right mono-cell">
                      {{ templateBlockCount(template.model) }}
                    </td>
                    <td>
                      <span
                        class="status-pill"
                        :class="`status-pill--${templateStatusTone(template.status)}`"
                      >
                        {{ templateStatusLabel(template.status) }}
                      </span>
                    </td>
                    <td>
                      <span v-if="template.is_default" class="default-mark">默认</span>
                      <span v-else class="muted-cell">—</span>
                    </td>
                    <td>
                      <button
                        type="button"
                        class="row-link"
                        @click="openTemplate(template)"
                      >
                        {{ canEdit ? '编辑' : '查看' }}
                      </button>
                    </td>
                  </tr>
                </template>
              </tbody>
            </table>
          </div>
        </section>
      </template>

      <!-- Bindings -->
      <template v-else-if="activeTab === 'bindings'">
        <div class="filter-bar">
          <label class="filter-field filter-field--wide">
            <span>单据类型</span>
            <select v-model="templateFilter">
              <option value="">全部单据类型</option>
              <option
                v-for="option in PRINT_DOC_TYPE_OPTIONS"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
              </option>
            </select>
          </label>
          <div class="filter-actions">
            <button type="button" class="ghost-button" @click="loadBindings">
              刷新
            </button>
          </div>
        </div>

        <div v-if="bindingsError" class="notice-banner notice-banner--error">
          <span>{{ bindingsError }}</span>
          <button type="button" @click="loadBindings">重新加载</button>
        </div>

        <section v-else class="data-panel">
          <div class="data-head">
            <div>
              <p class="eyebrow">BINDINGS</p>
              <h2>模板绑定</h2>
            </div>
            <span class="data-count">{{ visibleBindings.length }} bindings</span>
          </div>
          <div class="table-scroll">
            <table class="data-table">
              <thead>
                <tr>
                  <th>单据类型</th>
                  <th>模板</th>
                  <th>匹配范围</th>
                  <th class="align-right">优先级</th>
                  <th>默认</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="bindingsLoading">
                  <td colspan="6" class="table-empty">
                    <span class="table-loading"><span class="spinner" />正在读取绑定…</span>
                  </td>
                </tr>
                <tr v-else-if="visibleBindings.length === 0">
                  <td colspan="6" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">⌁</span>
                      <strong>没有模板绑定</strong>
                      <p>没有绑定时按模板默认标记与同类型启用模板自动匹配。</p>
                    </div>
                  </td>
                </tr>
                <template v-else>
                  <tr v-for="binding in visibleBindings" :key="binding.id">
                    <td>{{ printDocTypeLabel(binding.doc_type) }}</td>
                    <td>
                      {{ binding.template_name || templateName(binding.template_id) }}
                      <span class="muted-cell">· {{ binding.template_code }}</span>
                    </td>
                    <td class="muted-cell">
                      {{ bindingTargetLabel(binding) }}
                      <span v-if="binding.partner_id">
                        （{{ partnerName(binding.partner_id) }}）
                      </span>
                    </td>
                    <td class="align-right mono-cell">{{ binding.priority }}</td>
                    <td>
                      <span v-if="binding.is_default" class="default-mark">默认</span>
                      <span v-else class="muted-cell">—</span>
                    </td>
                    <td>
                      <button
                        v-if="canEdit"
                        type="button"
                        class="row-link"
                        @click="openBinding(binding)"
                      >
                        编辑
                      </button>
                      <span v-else class="muted-cell">—</span>
                    </td>
                  </tr>
                </template>
              </tbody>
            </table>
          </div>
        </section>
      </template>

      <!-- Logs -->
      <template v-else>
        <form class="filter-bar" @submit.prevent="applyLogFilters">
          <label class="filter-field filter-field--wide">
            <span>单据类型</span>
            <select v-model="logDocType">
              <option value="">全部单据类型</option>
              <option
                v-for="option in PRINT_DOC_TYPE_OPTIONS"
                :key="option.value"
                :value="option.value"
              >
                {{ option.label }}
              </option>
            </select>
          </label>
          <label class="filter-field filter-field--wide">
            <span>单据 ID</span>
            <input v-model="logDocId" type="search" placeholder="按单据 ID 过滤" />
          </label>
          <div class="filter-actions">
            <button type="submit" class="primary-button">查询</button>
            <button type="button" class="ghost-button" @click="resetLogFilters">
              清除
            </button>
          </div>
        </form>

        <div v-if="logsError" class="notice-banner notice-banner--error">
          <span>{{ logsError }}</span>
          <button type="button" @click="loadLogs">重新加载</button>
        </div>

        <section v-else class="data-panel">
          <div class="data-head">
            <div>
              <p class="eyebrow">PRINT LOG</p>
              <h2>打印日志</h2>
            </div>
            <span class="data-count">{{ logTotal }} records</span>
          </div>
          <div class="table-scroll">
            <table class="data-table">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>用户</th>
                  <th>单据</th>
                  <th>模板</th>
                  <th class="align-right">份数</th>
                  <th>结果</th>
                  <th>设备</th>
                </tr>
              </thead>
              <tbody>
                <tr v-if="logsLoading">
                  <td colspan="7" class="table-empty">
                    <span class="table-loading"><span class="spinner" />正在读取日志…</span>
                  </td>
                </tr>
                <tr v-else-if="logs.length === 0">
                  <td colspan="7" class="table-empty">
                    <div class="empty-copy">
                      <span class="empty-copy__mark">◷</span>
                      <strong>还没有打印记录</strong>
                      <p>打印成功与失败都会写入日志，便于追溯价格泄露与渲染问题。</p>
                    </div>
                  </td>
                </tr>
                <template v-else>
                  <tr v-for="log in logs" :key="log.id">
                    <td class="mono-cell">{{ formatDate(log.created_at) }}</td>
                    <td>{{ log.user_name || log.user_id }}</td>
                    <td>
                      <span class="mono-cell">{{ log.doc_no || log.doc_id }}</span>
                      <span class="muted-cell"> · {{ printDocTypeLabel(log.doc_type) }}</span>
                    </td>
                    <td>
                      {{ log.template_name || log.template_id }}
                      <span class="muted-cell">v{{ log.template_version }}</span>
                    </td>
                    <td class="align-right mono-cell">{{ log.copies }}</td>
                    <td>
                      <span
                        class="status-pill"
                        :class="`status-pill--${printResultTone(log.result)}`"
                        :title="log.error_message || ''"
                      >
                        {{ printResultLabel(log.result) }}
                      </span>
                    </td>
                    <td class="muted-cell">{{ log.device || '—' }}</td>
                  </tr>
                </template>
              </tbody>
            </table>
          </div>
          <div class="data-foot">
            <span>
              第 {{ logPage }} / {{ logTotalPages }} 页 · 每页 {{ LOG_PAGE_SIZE }} 条
            </span>
            <div class="pager">
              <button
                type="button"
                :disabled="logPage <= 1 || logsLoading"
                @click="goToLogPage(logPage - 1)"
              >
                上一页
              </button>
              <button
                type="button"
                :disabled="logPage >= logTotalPages || logsLoading"
                @click="goToLogPage(logPage + 1)"
              >
                下一页
              </button>
            </div>
          </div>
        </section>
      </template>

      <TemplateDrawer
        :open="templateDrawerOpen"
        :template="editingTemplate"
        :templates="templates"
        :default-doc-type="defaultDocType"
        :readonly="!canEdit"
        @close="templateDrawerOpen = false"
        @saved="onTemplateSaved"
      />

      <BindingDrawer
        :open="bindingDrawerOpen"
        :binding="editingBinding"
        :templates="templates"
        :default-doc-type="defaultDocType"
        @close="bindingDrawerOpen = false"
        @saved="onBindingSaved"
        @deleted="onBindingDeleted"
      />
    </template>
  </section>
</template>

<style scoped>
.default-mark {
  display: inline-flex;
  padding: 2px 7px;
  border-radius: var(--radius-pill);
  background: var(--success-wash);
  color: var(--success);
  font-family: var(--font-mono);
  font-size: 0.56rem;
  font-weight: 700;
  letter-spacing: 0.06em;
}

.row-link {
  border: 0;
  background: transparent;
  color: var(--flow-blue);
  font-size: 0.72rem;
  font-weight: 620;
  cursor: pointer;
}

.row-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
</style>
