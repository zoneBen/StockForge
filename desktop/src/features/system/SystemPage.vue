<script setup lang="ts">
import PlaceholderPage from '@/components/PlaceholderPage.vue';
import BackupPanel from './BackupPanel.vue';
import SystemPreferencesPanel from './SystemPreferencesPanel.vue';

const items = [
  {
    title: '用户与角色',
    detail: '账号、角色、权限树。能力集版本变化后，客户端会重新拉取并刷新权限指令。',
    tag: 'identity',
  },
  {
    title: '数据范围',
    detail: '按仓库、部门或自定义集合限制可见数据。服务端在列表、详情、导出与打印全路径生效。',
    tag: 'scope',
  },
  {
    title: '字段策略',
    detail: 'VISIBLE / MASKED / HIDDEN 三态。价格与成本的唯一出口在服务端字段投影层。',
    tag: 'policy',
  },
  {
    title: '审计与打印日志',
    detail: '登录、单据状态迁移、打印与导出事件。仅管理员可见，敏感值不入日志。',
    tag: 'audit',
  },
];
</script>

<template>
  <PlaceholderPage
    eyebrow="SYSTEM / CONTROL PLANE"
    title="系统设置"
    description="角色、数据范围、字段策略与审计是 StockForge 的安全控制面。当前版本暴露权限入口与能力集快照。"
    :items="items"
  >
    <div class="system-note">
      <span class="status-pill status-pill--info">服务端为准</span>
      <p>
        前端能力集仅用于界面呈现。任何权限判断、字段裁剪和状态迁移都以服务端为最终权威；
        客户端缓存不保存原始成本或价格。
      </p>
    </div>

    <SystemPreferencesPanel />

    <BackupPanel />
  </PlaceholderPage>
</template>

<style scoped>
.system-note {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  margin-top: 18px;
  padding: 16px 18px;
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
  background: var(--surface);
}

.system-note p {
  margin: 0;
  color: var(--ink-muted);
  font-size: 0.73rem;
  line-height: 1.65;
}
</style>
