<script setup lang="ts">
import {
  logisticsExpandedByDefault,
  setLogisticsExpandedByDefault,
} from '@/stores/uiPreferences';

function onLogisticsToggle(event: Event): void {
  setLogisticsExpandedByDefault((event.target as HTMLInputElement).checked);
}
</script>

<template>
  <section class="data-panel preference-panel">
    <div class="data-head">
      <div>
        <p class="eyebrow">PREFERENCES / 界面偏好</p>
        <h2>单据界面</h2>
      </div>
      <span class="data-count">本机生效</span>
    </div>

    <div class="panel-body">
      <label class="preference-row">
        <span>
          <strong>销售出库 · 物流与收件信息默认展开</strong>
          <small>
            关闭时默认折叠，点击单据中的「物流与收件信息」标题即可临时展开。
            该偏好保存在当前电脑，不影响其他用户。
          </small>
        </span>
        <input
          :checked="logisticsExpandedByDefault"
          type="checkbox"
          @change="onLogisticsToggle"
        />
      </label>
    </div>
  </section>
</template>

<style scoped>
.preference-panel {
  margin-top: 18px;
}

.preference-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 18px;
  padding: 4px 2px;
  cursor: pointer;
}

.preference-row strong {
  display: block;
  color: var(--ink-strong);
  font-size: 0.84rem;
  font-weight: 640;
}

.preference-row small {
  display: block;
  margin-top: 4px;
  color: var(--ink-muted);
  font-size: 0.72rem;
  line-height: 1.6;
}

.preference-row input {
  width: 18px;
  height: 18px;
  margin-top: 3px;
  flex: 0 0 auto;
}
</style>
