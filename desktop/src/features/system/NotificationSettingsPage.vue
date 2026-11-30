<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import PageHeader from '@/components/PageHeader.vue';
import {
  listNotificationChannels,
  listNotificationEvents,
  listNotificationRules,
  updateNotificationChannel,
  updateNotificationRule,
} from '@/api/notifications';
import type {
  NotificationChannel,
  NotificationEvent,
  NotificationRule,
} from '@/api/notifications';
import { listUserOptions } from '@/api/client';
import type { UserOption } from '@/api/types';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { describeError } from '@/utils/errors';
import { formatDateTime } from '@/utils/date';
import {
  groupRulesByEntity,
  normalizeSeverity,
  severityMeta,
  summarizePayload,
} from '@/features/notifications/model';
import { t } from '@/i18n';

type TabKey = 'rules' | 'channels' | 'events';

interface RuleDraft {
  record_enabled: boolean;
  broadcast_enabled: boolean;
  recipientsAll: boolean;
  userIds: string[];
  channels: string[];
  title_template: string;
  body_template: string;
  severity: string;
}

interface ChannelDraft {
  name: string;
  enabled: boolean;
  config: Record<string, string>;
}

interface ChannelField {
  key: string;
  label: string;
  secret?: boolean;
}

const capabilities = useCapabilitiesStore();
const canView = computed(() => capabilities.can('system.notification.view'));
const canManage = computed(() => capabilities.can('system.notification.manage'));

const activeTab = ref<TabKey>('rules');

const rules = ref<NotificationRule[]>([]);
const catalogVersion = ref(0);
const rulesLoading = ref(false);
const rulesError = ref<string | null>(null);
const drafts = reactive<Record<string, RuleDraft>>({});
const savingRules = reactive<Record<string, boolean>>({});
const savedKey = ref<string | null>(null);

const users = ref<UserOption[]>([]);
const usersError = ref<string | null>(null);

const channels = ref<NotificationChannel[]>([]);
const channelDrafts = reactive<Record<string, ChannelDraft>>({});
const channelsLoading = ref(false);
const channelsError = ref<string | null>(null);
const savingChannels = reactive<Record<string, boolean>>({});
const savedChannel = ref<string | null>(null);

const events = ref<NotificationEvent[]>([]);
const eventsLoading = ref(false);
const eventsError = ref<string | null>(null);
const eventPage = ref(1);
const eventPageSize = 20;
const eventTotal = ref(0);
const eventFilter = ref('');

const ruleGroups = computed(() => groupRulesByEntity(rules.value));
const eventPages = computed(() =>
  Math.max(1, Math.ceil(eventTotal.value / eventPageSize)),
);

const CHANNEL_FIELDS: Record<string, ChannelField[]> = {
  SMS_ALIYUN: [
    { key: 'access_key_id', label: 'AccessKey ID', secret: true },
    { key: 'access_key_secret', label: 'AccessKey Secret', secret: true },
    { key: 'sign_name', label: '短信签名' },
    { key: 'template_code', label: '模板 Code' },
  ],
  SMS_TENCENT: [
    { key: 'secret_id', label: 'SecretId', secret: true },
    { key: 'secret_key', label: 'SecretKey', secret: true },
    { key: 'sdk_app_id', label: 'SDK AppId' },
    { key: 'sign_name', label: '短信签名' },
    { key: 'template_id', label: '模板 ID' },
  ],
  WECOM: [
    { key: 'corp_id', label: '企业 CorpId' },
    { key: 'agent_id', label: 'AgentId' },
    { key: 'secret', label: 'Secret', secret: true },
  ],
  WEBHOOK: [{ key: 'url', label: 'Webhook URL' }],
};

onMounted(() => {
  if (!canManage.value) {
    return;
  }
  void loadRules();
  void loadChannels();
  void loadUsers();
  void loadEvents(1);
});

async function loadRules(): Promise<void> {
  rulesLoading.value = true;
  rulesError.value = null;
  try {
    const result = await listNotificationRules();
    rules.value = result.items;
    catalogVersion.value = result.catalog_version;
    for (const rule of result.items) {
      drafts[rule.event_key] = toDraft(rule);
    }
  } catch (error: unknown) {
    rulesError.value = describeError(error).message;
  } finally {
    rulesLoading.value = false;
  }
}

async function loadUsers(): Promise<void> {
  try {
    users.value = await listUserOptions();
    usersError.value = null;
  } catch (error: unknown) {
    usersError.value = describeError(error).message;
  }
}

async function loadChannels(): Promise<void> {
  channelsLoading.value = true;
  channelsError.value = null;
  try {
    channels.value = await listNotificationChannels();
    for (const channel of channels.value) {
      channelDrafts[channel.code] = toChannelDraft(channel);
    }
  } catch (error: unknown) {
    channelsError.value = describeError(error).message;
  } finally {
    channelsLoading.value = false;
  }
}

async function loadEvents(page: number): Promise<void> {
  eventsLoading.value = true;
  eventsError.value = null;
  try {
    const result = await listNotificationEvents({
      page,
      pageSize: eventPageSize,
      eventKey: eventFilter.value,
    });
    events.value = result.items;
    eventTotal.value = result.total;
    eventPage.value = result.page > 0 ? result.page : page;
  } catch (error: unknown) {
    eventsError.value = describeError(error).message;
  } finally {
    eventsLoading.value = false;
  }
}

function recipientsAreAll(
  recipients: NotificationRule['recipients'] | undefined,
): boolean {
  return recipients?.all === true || !(recipients?.user_ids?.length);
}

function toDraft(rule: NotificationRule): RuleDraft {
  return {
    record_enabled: rule.record_enabled,
    broadcast_enabled: rule.broadcast_enabled,
    recipientsAll: recipientsAreAll(rule.recipients),
    userIds: [...(rule.recipients?.user_ids ?? [])],
    channels: [...(rule.channels ?? [])],
    title_template: rule.title_template ?? '',
    body_template: rule.body_template ?? '',
    severity: normalizeSeverity(rule.severity),
  };
}

function toChannelDraft(channel: NotificationChannel): ChannelDraft {
  const config: Record<string, string> = {};
  for (const [key, value] of Object.entries(channel.config ?? {})) {
    config[key] = value === null || value === undefined ? '' : String(value);
  }
  return { name: channel.name, enabled: channel.enabled, config };
}

async function saveRule(rule: NotificationRule): Promise<void> {
  const draft = drafts[rule.event_key];
  if (!draft || savingRules[rule.event_key]) {
    return;
  }
  if (
    draft.broadcast_enabled &&
    !draft.recipientsAll &&
    draft.userIds.length === 0
  ) {
    rulesError.value = t('notifications.recipientsRequired');
    return;
  }
  savingRules[rule.event_key] = true;
  rulesError.value = null;
  try {
    const updated = await updateNotificationRule(rule.event_key, {
      record_enabled: draft.record_enabled,
      broadcast_enabled: draft.broadcast_enabled,
      recipients: draft.recipientsAll
        ? { all: true }
        : { all: false, user_ids: draft.userIds },
      channels: draft.channels,
      title_template: draft.title_template,
      body_template: draft.body_template,
      severity: draft.severity,
    });
    const index = rules.value.findIndex((item) => item.event_key === rule.event_key);
    if (index >= 0) {
      rules.value[index] = updated;
    }
    drafts[rule.event_key] = toDraft(updated);
    savedKey.value = rule.event_key;
    window.setTimeout(() => {
      if (savedKey.value === rule.event_key) {
        savedKey.value = null;
      }
    }, 2200);
  } catch (error: unknown) {
    rulesError.value = describeError(error).message;
  } finally {
    savingRules[rule.event_key] = false;
  }
}

function toggleRecipientMode(rule: NotificationRule, all: boolean): void {
  const draft = drafts[rule.event_key];
  if (draft) {
    draft.recipientsAll = all;
  }
}

function hasChannel(draft: RuleDraft, code: string): boolean {
  return draft.channels.includes(code);
}

function toggleInApp(rule: NotificationRule): void {
  const draft = drafts[rule.event_key];
  if (!draft) {
    return;
  }
  draft.channels = hasChannel(draft, 'inapp')
    ? draft.channels.filter((code) => code !== 'inapp')
    : [...draft.channels, 'inapp'];
}

function channelLabel(channel: NotificationChannel): string {
  if (channel.type === 'INAPP') {
    return t('notifications.inapp');
  }
  return channel.name;
}

async function saveChannel(channel: NotificationChannel): Promise<void> {
  const draft = channelDrafts[channel.code];
  if (!draft || savingChannels[channel.code]) {
    return;
  }
  savingChannels[channel.code] = true;
  channelsError.value = null;
  try {
    const updated = await updateNotificationChannel(channel.code, {
      name: draft.name,
      enabled: draft.enabled,
      config: { ...draft.config },
    });
    const index = channels.value.findIndex((item) => item.code === channel.code);
    if (index >= 0) {
      channels.value[index] = updated;
    }
    channelDrafts[channel.code] = toChannelDraft(updated);
    savedChannel.value = channel.code;
    window.setTimeout(() => {
      if (savedChannel.value === channel.code) {
        savedChannel.value = null;
      }
    }, 2200);
  } catch (error: unknown) {
    channelsError.value = describeError(error).message;
  } finally {
    savingChannels[channel.code] = false;
  }
}

function fieldsFor(channel: NotificationChannel): ChannelField[] {
  return CHANNEL_FIELDS[String(channel.type).toUpperCase()] ?? [];
}

function isWired(channel: NotificationChannel): boolean {
  return channel.type === 'INAPP';
}

async function searchEvents(): Promise<void> {
  await loadEvents(1);
}

async function changeEventPage(delta: number): Promise<void> {
  const next = eventPage.value + delta;
  if (next < 1 || next > eventPages.value) {
    return;
  }
  await loadEvents(next);
}

function ruleDefaultsText(rule: NotificationRule): string {
  const defaults = rule.defaults;
  const recipients = recipientsAreAll(defaults.recipients)
    ? t('notifications.recipientsAll')
    : t('notifications.recipientsSelected');
  return [
    defaults.record_enabled ? t('notifications.record') : '—',
    defaults.broadcast_enabled ? t('notifications.broadcast') : '—',
    recipients,
    (defaults.channels ?? []).join(' / ') || '—',
    t(severityMeta(defaults.severity).labelKey),
  ].join(' · ');
}
</script>

<template>
  <section class="settings-page">
    <PageHeader
      :title="t('notifications.settingsTitle')"
      :description="t('notifications.settingsDescription')"
    >
      <template #actions>
        <span v-if="catalogVersion" class="status-pill status-pill--info">
          {{ t('notifications.catalogVersion', { version: catalogVersion }) }}
        </span>
      </template>
    </PageHeader>

    <div v-if="!canView" class="permission-note">
      {{ t('notifications.manageRequired') }}
    </div>

    <template v-else>
      <div class="settings-tabs" role="tablist">
        <button
          type="button"
          role="tab"
          :aria-selected="activeTab === 'rules'"
          :class="{ 'is-active': activeTab === 'rules' }"
          @click="activeTab = 'rules'"
        >
          {{ t('notifications.tabRules') }}
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="activeTab === 'channels'"
          :class="{ 'is-active': activeTab === 'channels' }"
          @click="activeTab = 'channels'"
        >
          {{ t('notifications.tabChannels') }}
        </button>
        <button
          type="button"
          role="tab"
          :aria-selected="activeTab === 'events'"
          :class="{ 'is-active': activeTab === 'events' }"
          @click="activeTab = 'events'"
        >
          {{ t('notifications.tabEvents') }}
        </button>
      </div>

      <div v-if="!canManage" class="permission-note">
        {{ t('notifications.manageRequired') }}
      </div>

      <p v-if="rulesError" class="banner banner--error">{{ rulesError }}</p>
      <p v-if="channelsError" class="banner banner--error">{{ channelsError }}</p>
      <p v-if="eventsError" class="banner banner--error">{{ eventsError }}</p>

      <!-- Event rules -->
      <div v-show="activeTab === 'rules'" class="panel rules-panel">
        <div v-if="rulesLoading" class="state-line">{{ t('common.loading') }}</div>
        <div v-else-if="!rules.length" class="state-line">{{ t('notifications.noRules') }}</div>

        <template v-else>
          <section
            v-for="group in ruleGroups"
            :key="group.entityType"
            class="rule-group"
          >
            <header class="rule-group__head">
              <h2>{{ group.label }}</h2>
              <code>{{ group.entityType }}</code>
            </header>

            <article
              v-for="rule in group.items"
              :key="rule.event_key"
              class="rule-row"
            >
            <header class="rule-row__head">
              <div class="rule-row__title">
                <strong>{{ rule.label }}</strong>
                <span class="rule-key">{{ rule.event_key }}</span>
                <span v-if="rule.description" class="rule-desc">{{ rule.description }}</span>
              </div>
              <div class="rule-row__actions">
                <span v-if="savedKey === rule.event_key" class="saved-flag">
                  {{ t('notifications.saved') }}
                </span>
                <button
                  type="button"
                  class="primary-button"
                  :disabled="!canManage || savingRules[rule.event_key]"
                  @click="saveRule(rule)"
                >
                  {{ savingRules[rule.event_key] ? t('common.loading') : t('notifications.save') }}
                </button>
              </div>
            </header>

            <p class="rule-defaults">
              <span>{{ t('notifications.defaults') }}</span>
              {{ ruleDefaultsText(rule) }}
            </p>

            <div v-if="drafts[rule.event_key]" class="rule-grid">
              <label class="switch-line">
                <input v-model="drafts[rule.event_key].record_enabled" type="checkbox" :disabled="!canManage" />
                <span>{{ t('notifications.record') }}</span>
              </label>
              <label class="switch-line">
                <input v-model="drafts[rule.event_key].broadcast_enabled" type="checkbox" :disabled="!canManage" />
                <span>{{ t('notifications.broadcast') }}</span>
              </label>

              <div class="field-group">
                <span class="field-label">{{ t('notifications.recipients') }}</span>
                <div class="segmented">
                  <button
                    type="button"
                    :class="{ 'is-active': drafts[rule.event_key].recipientsAll }"
                    :disabled="!canManage"
                    @click="toggleRecipientMode(rule, true)"
                  >
                    {{ t('notifications.recipientsAll') }}
                  </button>
                  <button
                    type="button"
                    :class="{ 'is-active': !drafts[rule.event_key].recipientsAll }"
                    :disabled="!canManage"
                    @click="toggleRecipientMode(rule, false)"
                  >
                    {{ t('notifications.recipientsSelected') }}
                  </button>
                </div>
                <select
                  v-if="!drafts[rule.event_key].recipientsAll"
                  v-model="drafts[rule.event_key].userIds"
                  class="user-select"
                  multiple
                  size="3"
                  :disabled="!canManage"
                >
                  <option v-for="user in users" :key="user.id" :value="user.id">
                    {{ user.display_name }} ({{ user.id }})
                  </option>
                </select>
                <span v-if="usersError" class="field-hint field-hint--error">{{ usersError }}</span>
              </div>

              <div class="field-group">
                <span class="field-label">{{ t('notifications.channels') }}</span>
                <div class="channel-checks">
                  <label class="switch-line">
                    <input
                      type="checkbox"
                      :checked="hasChannel(drafts[rule.event_key], 'inapp')"
                      :disabled="!canManage"
                      @change="toggleInApp(rule)"
                    />
                    <span>{{ t('notifications.inapp') }}</span>
                  </label>
                  <label
                    v-for="channel in channels.filter((item) => item.type !== 'INAPP')"
                    :key="channel.code"
                    class="switch-line switch-line--muted"
                    :title="t('notifications.unsupportedChannel')"
                  >
                    <input type="checkbox" disabled />
                    <span>{{ channelLabel(channel) }}</span>
                    <em>{{ t('notifications.channelReserved') }}</em>
                  </label>
                </div>
              </div>
            </div>

            <details class="rule-advanced">
              <summary>{{ t('notifications.advanced') }}</summary>
              <div v-if="drafts[rule.event_key]" class="advanced-grid">
                <label class="field-group">
                  <span class="field-label">{{ t('notifications.severity') }}</span>
                  <select v-model="drafts[rule.event_key].severity" :disabled="!canManage">
                    <option value="INFO">{{ t('notifications.severityInfo') }}</option>
                    <option value="SUCCESS">{{ t('notifications.severitySuccess') }}</option>
                    <option value="WARNING">{{ t('notifications.severityWarning') }}</option>
                    <option value="ERROR">{{ t('notifications.severityError') }}</option>
                    <option value="CRITICAL">{{ t('notifications.severityCritical') }}</option>
                  </select>
                </label>
                <label class="field-group">
                  <span class="field-label">{{ t('notifications.titleTemplate') }}</span>
                  <input v-model="drafts[rule.event_key].title_template" type="text" :disabled="!canManage" />
                </label>
                <label class="field-group field-group--wide">
                  <span class="field-label">{{ t('notifications.bodyTemplate') }}</span>
                  <textarea v-model="drafts[rule.event_key].body_template" rows="2" :disabled="!canManage" />
                  <span class="field-hint">{{ t('notifications.templateHint') }}</span>
                </label>
              </div>
            </details>
          </article>
          </section>
        </template>
      </div>

      <!-- Channels -->
      <div v-show="activeTab === 'channels'" class="panel channels-panel">
        <div v-if="channelsLoading" class="state-line">{{ t('common.loading') }}</div>
        <div v-else-if="!channels.length" class="state-line">
          {{ t('notifications.unconfigured') }}
        </div>
        <template v-else>
          <article
            v-for="channel in channels"
            :key="channel.code"
            class="channel-row"
          >
          <header class="channel-row__head">
            <div>
              <strong>{{ channelLabel(channel) }}</strong>
              <span class="channel-code">{{ channel.code }} · {{ channel.type }}</span>
            </div>
            <div class="channel-badges">
              <span v-if="isWired(channel)" class="status-pill status-pill--ok">
                {{ t('notifications.configured') }}
              </span>
              <span v-else class="status-pill status-pill--warn">
                {{ t('notifications.channelNotWired') }}
              </span>
            </div>
          </header>

          <p v-if="!isWired(channel)" class="channel-warning">
            {{ t('notifications.unsupportedChannel') }}
          </p>

          <div class="channel-form">
            <label class="field-group">
              <span class="field-label">名称</span>
              <input v-model="channelDrafts[channel.code].name" type="text" :disabled="!canManage" />
            </label>
            <label class="switch-line">
              <input v-model="channelDrafts[channel.code].enabled" type="checkbox" :disabled="!canManage" />
              <span>{{ t('notifications.enabled') }}</span>
            </label>
            <label
              v-for="field in fieldsFor(channel)"
              :key="field.key"
              class="field-group"
            >
              <span class="field-label">
                {{ field.label }}
                <em v-if="field.secret" class="secret-mark">secret</em>
              </span>
              <input
                v-model="channelDrafts[channel.code].config[field.key]"
                :type="field.secret ? 'password' : 'text'"
                autocomplete="off"
                :disabled="!canManage"
              />
            </label>
          </div>
          <p v-if="fieldsFor(channel).some((field) => field.secret)" class="field-hint">
            {{ t('notifications.secretHint') }}
          </p>

          <footer class="channel-row__foot">
            <span v-if="savedChannel === channel.code" class="saved-flag">
              {{ t('notifications.saved') }}
            </span>
            <button
              type="button"
              class="primary-button"
              :disabled="!canManage || savingChannels[channel.code]"
              @click="saveChannel(channel)"
            >
              {{ savingChannels[channel.code] ? t('common.loading') : t('notifications.save') }}
            </button>
          </footer>
          </article>
        </template>
      </div>

      <!-- Event log -->
      <div v-show="activeTab === 'events'" class="panel events-panel">
        <header class="events-toolbar">
          <label class="field-group field-group--inline">
            <span class="field-label">{{ t('notifications.eventKey') }}</span>
            <input
              v-model="eventFilter"
              type="text"
              placeholder="biz_document.APPROVE"
              @keydown.enter="searchEvents"
            />
          </label>
          <button type="button" class="ghost-button" :disabled="eventsLoading" @click="searchEvents">
            {{ t('common.search') }}
          </button>
        </header>

        <div v-if="eventsLoading" class="state-line">{{ t('common.loading') }}</div>
        <div v-else-if="!events.length" class="state-line">{{ t('notifications.emptyEvents') }}</div>
        <div v-else class="event-table-scroll">
          <table class="event-table">
            <thead>
              <tr>
                <th>{{ t('notifications.eventKey') }}</th>
                <th>{{ t('notifications.actor') }}</th>
                <th>{{ t('notifications.entity') }}</th>
                <th>{{ t('notifications.time') }}</th>
                <th>{{ t('notifications.payload') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="event in events" :key="event.id">
                <td class="mono">{{ event.event_key }}</td>
                <td>{{ event.actor_name || event.actor_id || '—' }}</td>
                <td>
                  <span class="mono">{{ event.entity_type }}</span>
                  <span class="action-chip">{{ event.action }}</span>
                </td>
                <td class="mono">{{ formatDateTime(event.created_at) }}</td>
                <td class="payload-cell">{{ summarizePayload(event.payload) }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <footer class="events-footer">
          <span class="page-info">
            {{ t('notifications.pageInfo', { page: eventPage, pages: eventPages, total: eventTotal }) }}
          </span>
          <div class="pager">
            <button type="button" :disabled="eventPage <= 1 || eventsLoading" @click="changeEventPage(-1)">
              {{ t('notifications.pagePrev') }}
            </button>
            <button
              type="button"
              :disabled="eventPage >= eventPages || eventsLoading"
              @click="changeEventPage(1)"
            >
              {{ t('notifications.pageNext') }}
            </button>
          </div>
        </footer>
      </div>
    </template>
  </section>
</template>

<style scoped src="./notificationSettings.css"></style>
