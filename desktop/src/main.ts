import { createApp } from 'vue';
import { createPinia } from 'pinia';
import 'ant-design-vue/dist/reset.css';
import '@/styles/global.css';
import App from './App.vue';
import { router, installRouterGuards } from '@/app/router';
import { permissionDirective } from '@/components/Permission';

const app = createApp(App);
const pinia = createPinia();

installRouterGuards(router, pinia);

app.use(pinia);
app.use(router);
app.directive('perm', permissionDirective);
app.mount('#app');
