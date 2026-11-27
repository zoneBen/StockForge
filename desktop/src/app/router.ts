import {
  createRouter,
  createWebHashHistory,
  type RouteRecordRaw,
  type Router,
} from 'vue-router';
import type { Pinia } from 'pinia';
import { useSessionStore } from '@/stores/session';

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/features/auth/LoginPage.vue'),
    meta: { public: true, title: '登录' },
  },
  {
    path: '/',
    component: () => import('@/components/AppShell.vue'),
    children: [
      {
        path: '',
        redirect: { name: 'dashboard' },
      },
      {
        path: 'dashboard',
        name: 'dashboard',
        component: () => import('@/features/dashboard/DashboardPage.vue'),
        meta: { title: '工作台' },
      },
      {
        path: 'documents',
        name: 'documents',
        component: () => import('@/features/documents/DocumentListPage.vue'),
        meta: { title: '单据中心' },
      },
      {
        path: 'documents/:docType/new',
        name: 'document-create',
        component: () => import('@/features/documents/DocumentEditorPage.vue'),
        meta: { title: '新建单据' },
      },
      {
        path: 'documents/:docType/:documentId',
        name: 'document-edit',
        component: () => import('@/features/documents/DocumentEditorPage.vue'),
        meta: { title: '单据编辑器' },
      },
      {
        path: 'inventory',
        name: 'inventory',
        component: () => import('@/features/inventory/StockPage.vue'),
        meta: { title: '库存查询', permission: 'inventory.stock.view' },
      },
      {
        path: 'masterdata',
        name: 'masterdata',
        component: () => import('@/features/masterdata/MasterDataPage.vue'),
        meta: { title: '主数据', permission: 'masterdata.product.view' },
      },
      {
        path: 'system',
        name: 'system',
        component: () => import('@/features/system/SystemPage.vue'),
        meta: { title: '系统设置', permission: 'system.user.view' },
      },
    ],
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: { name: 'dashboard' },
  },
];

export const router = createRouter({
  history: createWebHashHistory(),
  routes,
  scrollBehavior: () => ({ top: 0 }),
});

export function installRouterGuards(routerInstance: Router, pinia: Pinia): void {
  routerInstance.beforeEach(async (to) => {
    const session = useSessionStore(pinia);

    // `restore()` is defensive: a blank/unreachable server never throws out of
    // the guard, it simply leaves the session unauthenticated.
    if (!session.ready) {
      await session.ensureReady();
    }

    if (to.meta.public) {
      if (to.name === 'login' && session.authenticated) {
        return { name: 'dashboard' };
      }
      return true;
    }

    if (!session.authenticated) {
      return {
        name: 'login',
        query: { redirect: to.fullPath },
      };
    }

    return true;
  });
}
