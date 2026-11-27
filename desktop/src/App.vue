<script setup lang="ts">
import { RouterView } from 'vue-router';
import { ConfigProvider } from 'ant-design-vue';

const theme = {
  token: {
    colorPrimary: '#e4572e',
    colorInfo: '#1a5fb4',
    colorSuccess: '#2f7d5a',
    colorWarning: '#a86a17',
    colorError: '#b33232',
    colorText: '#303b45',
    colorTextHeading: '#1c252d',
    colorBgContainer: '#fffcf6',
    colorBgLayout: '#f7f3ea',
    colorBorder: 'rgba(47, 58, 69, 0.18)',
    borderRadius: 8,
    controlHeight: 38,
    fontFamily:
      '"Aptos", "Segoe UI Variable", "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif',
  },
  components: {
    Button: {
      primaryShadow: 'none',
      fontWeight: 620,
    },
    Input: {
      activeShadow: '0 0 0 3px rgba(228, 87, 46, 0.12)',
    },
    Table: {
      headerBg: '#f3eee4',
      headerColor: '#303b45',
      rowHoverBg: '#fff6ed',
    },
  },
};
</script>

<template>
  <ConfigProvider :theme="theme">
    <RouterView />
  </ConfigProvider>
</template>
