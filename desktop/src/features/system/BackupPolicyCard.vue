<script setup lang="ts">
import { computed } from 'vue';
import {
  describeNextBackupRun,
  type BackupPolicyDraft,
  type BackupSchedule,
} from '@/api/backups';

interface Props {
  draft: BackupPolicyDraft;
  busy: boolean;
  disabled: boolean;
  errors: string[];
  savedLabel: string;
  scheduleOptions: readonly { value: BackupSchedule; label: string }[];
  weekdayOptions: readonly string[];
}

const props = defineProps<Props>();
const emit = defineEmits<{
  save: [];
  patch: [patch: Partial<BackupPolicyDraft>];
}>();

const kindLabel = computed(() => (props.draft.kind === 'DB' ? '数据库备份' : '文件备份'));
const kindCode = computed(() => (props.draft.kind === 'DB' ? 'DB' : 'FILES'));
const kindClass = computed(() =>
  props.draft.kind === 'DB' ? 'kind-badge--db' : 'kind-badge--files',
);
const hint = computed(() => describeNextBackupRun(props.draft));

function onEnabled(event: Event): void {
  emit('patch', { enabled: (event.target as HTMLInputElement).checked });
}

function onSchedule(event: Event): void {
  emit('patch', {
    schedule: (event.target as HTMLSelectElement).value as BackupSchedule,
  });
}

function onTime(event: Event): void {
  emit('patch', { at_time: (event.target as HTMLInputElement).value });
}

function onWeekday(event: Event): void {
  emit('patch', { weekday: Number((event.target as HTMLSelectElement).value) });
}

function onNumber(
  field: 'interval_hours' | 'retention_days',
  event: Event,
): void {
  const value = Number((event.target as HTMLInputElement).value);
  emit('patch', { [field]: Number.isFinite(value) ? value : 0 });
}
</script>

<template>
  <article class="policy-card">
    <header class="policy-card__head">
      <div>
        <span :class="['kind-badge', kindClass]">{{ kindCode }}</span>
        <h3>{{ kindLabel }}</h3>
      </div>
      <span :class="['status-pill', draft.enabled ? 'status-pill--ok' : 'status-pill--warn']">
        {{ draft.enabled ? '已启用' : '已停用' }}
      </span>
    </header>

    <label class="form-check">
      <input
        type="checkbox"
        :checked="draft.enabled"
        :disabled="disabled || busy"
        @change="onEnabled"
      />
      启用定时备份
    </label>

    <div class="form-grid policy-form">
      <label class="form-field">
        <span>备份周期</span>
        <select :value="draft.schedule" :disabled="disabled || busy" @change="onSchedule">
          <option
            v-for="option in scheduleOptions"
            :key="option.value"
            :value="option.value"
          >
            {{ option.label }}
          </option>
        </select>
      </label>

      <label v-if="draft.schedule === 'HOURLY'" class="form-field">
        <span>间隔小时</span>
        <input
          type="number"
          min="1"
          max="8760"
          :value="draft.interval_hours"
          :disabled="disabled || busy"
          @input="onNumber('interval_hours', $event)"
        />
      </label>

      <label v-else class="form-field">
        <span>执行时间</span>
        <input
          type="time"
          :value="draft.at_time"
          :disabled="disabled || busy"
          @input="onTime"
        />
      </label>

      <label v-if="draft.schedule === 'WEEKLY'" class="form-field">
        <span>星期</span>
        <select
          :value="String(draft.weekday)"
          :disabled="disabled || busy"
          @change="onWeekday"
        >
          <option
            v-for="(label, index) in weekdayOptions"
            :key="label"
            :value="String(index)"
          >
            {{ label }}
          </option>
        </select>
      </label>

      <label class="form-field">
        <span>保留天数</span>
        <input
          type="number"
          min="1"
          max="3650"
          :value="draft.retention_days"
          :disabled="disabled || busy"
          @input="onNumber('retention_days', $event)"
        />
      </label>
    </div>

    <p class="form-hint">{{ hint }}</p>
    <p v-if="!draft.enabled" class="form-hint">
      停用后不再生成新归档；已有归档仍按保留天数清理。
    </p>

    <ul v-if="errors.length" class="policy-errors">
      <li v-for="message in errors" :key="message">{{ message }}</li>
    </ul>

    <footer class="policy-card__foot">
      <span class="form-hint">最近保存：{{ savedLabel }}</span>
      <button
        v-if="!disabled"
        type="button"
        class="primary-button"
        :disabled="busy"
        @click="emit('save')"
      >
        {{ busy ? '保存中…' : '保存策略' }}
      </button>
    </footer>
  </article>
</template>

<style scoped>
.kind-badge {
  display: inline-flex;
  padding: 2px 7px;
  border-radius: 4px;
  font-family: var(--font-mono);
  font-size: 0.59rem;
  font-weight: 700;
  letter-spacing: 0.04em;
  white-space: nowrap;
}

.kind-badge--db {
  background: var(--info-wash);
  color: var(--info);
}

.kind-badge--files {
  background: var(--success-wash);
  color: var(--success);
}

.policy-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 18px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
}

.policy-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.policy-card__head > div {
  display: flex;
  align-items: center;
  gap: 9px;
}

.policy-card__head h3 {
  margin: 0;
  color: var(--ink-strong);
  font-size: 0.9rem;
  font-weight: 700;
}

.policy-form {
  gap: 12px;
}

.policy-errors {
  margin: 0;
  padding-left: 18px;
  color: var(--danger);
  font-size: 0.66rem;
  line-height: 1.6;
}

.policy-card__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: auto;
  padding-top: 4px;
}
</style>
