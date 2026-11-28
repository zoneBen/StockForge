<script setup lang="ts">
import { RouterView } from 'vue-router';
import { ConfigProvider } from 'ant-design-vue';

const theme = {
  token: {
    colorPrimary: '#2b5a9c',
    colorInfo: '#1a5fb4',
    colorSuccess: '#3c8c5e',
    colorWarning: '#c58a2a',
    colorError: '#c24b4b',
    colorText: '#555555',
    colorTextHeading: '#333333',
    colorBgContainer: '#ffffff',
    colorBgLayout: '#f5f7fa',
    colorBorder: '#e8e8e8',
    borderRadius: 6,
    controlHeight: 36,
    fontFamily:
      '"PingFang SC", "Microsoft YaHei", "Segoe UI", "Hiragino Sans GB", sans-serif',
  },
  components: {
    Button: {
      primaryShadow: 'none',
      fontWeight: 620,
    },
    Input: {
      activeShadow: '0 0 0 3px rgba(43, 90, 156, 0.12)',
    },
    Table: {
      headerBg: '#fafafa',
      headerColor: '#555555',
      rowHoverBg: '#f0f5fc',
    },
  },
};
</script>

<template>
  <ConfigProvider :theme="theme">
    <RouterView />
  </ConfigProvider>
</template>
