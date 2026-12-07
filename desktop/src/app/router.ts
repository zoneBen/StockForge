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
        path: 'dashboard/:kind',
        name: 'dashboard-detail',
        component: () => import('@/features/dashboard/DashboardDetailPage.vue'),
        meta: { title: '看板明细' },
      },
      {
        path: 'todos',
        name: 'todos',
        component: () => import('@/features/dashboard/TodosPage.vue'),
        meta: { title: '待办中心', permission: 'reporting.dashboard.view' },
      },
      {
        path: 'notifications',
        name: 'notifications',
        component: () => import('@/features/notifications/NotificationsPage.vue'),
        meta: { title: '通知中心' },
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
        path: 'documents/production/:documentId',
        name: 'production-document',
        component: () => import('@/features/documents/ProductionDocumentPage.vue'),
        meta: { title: '生产单据', permission: 'manufacturing.work_order.view' },
      },
      {
        path: 'documents/:docType/:documentId',
        name: 'document-edit',
        component: () => import('@/features/documents/DocumentEditorPage.vue'),
        meta: { title: '单据编辑器' },
      },
      {
        path: 'sales/prices',
        name: 'sales-prices',
        component: () => import('@/features/sales/PartnerPricesPage.vue'),
        meta: { title: '客户专属价', permission: 'sales.partner_price.view' },
      },
      {
        path: 'retail',
        name: 'retail-cashier',
        component: () => import('@/features/retail/CashierPage.vue'),
        meta: { title: '零售收银台', permission: 'sales.retail_sale.view' },
      },
      {
        path: 'retail/documents',
        name: 'retail-documents',
        component: () => import('@/features/retail/RetailDocumentsPage.vue'),
        meta: { title: '零售单据', permission: 'sales.retail_sale.view' },
      },
      {
        path: 'retail/daily-close',
        name: 'retail-daily-close',
        component: () => import('@/features/retail/RetailDailyClosePage.vue'),
        meta: { title: '零售日结', permission: 'sales.retail_sale.view' },
      },
      {
        path: 'inventory',
        name: 'inventory',
        component: () => import('@/features/inventory/StockPage.vue'),
        meta: { title: '库存查询', permission: 'inventory.stock.view' },
      },
      {
        path: 'products/:id',
        name: 'product-detail',
        component: () => import('@/features/masterdata/ProductDetailPage.vue'),
        meta: { title: '商品详情', permission: 'masterdata.product.view' },
      },
      {
        path: 'manufacturing/bom',
        name: 'manufacturing-bom',
        component: () => import('@/features/manufacturing/BomPage.vue'),
        meta: { title: 'BOM 与配方', permission: 'manufacturing.bom.view' },
      },
      {
        path: 'manufacturing/work-orders',
        name: 'manufacturing-work-orders',
        component: () => import('@/features/manufacturing/WorkOrdersPage.vue'),
        meta: { title: '工作单', permission: 'manufacturing.work_order.view' },
      },
      {
        path: 'masterdata',
        name: 'masterdata',
        component: () => import('@/features/masterdata/MasterDataPage.vue'),
        meta: { title: '主数据' },
      },
      {
        path: 'finance/accounts',
        name: 'finance-accounts',
        component: () => import('@/features/finance/AccountsPage.vue'),
        meta: { title: '资金账户', permission: 'finance.account.view' },
      },
      {
        path: 'finance/payments',
        name: 'finance-payments',
        component: () => import('@/features/finance/PaymentsPage.vue'),
        meta: { title: '收付款', permission: 'finance.payment.view' },
      },
      {
        path: 'finance/ar-ap',
        name: 'finance-ar-ap',
        component: () => import('@/features/finance/ArApPage.vue'),
        meta: { title: '应收应付', permission: 'finance.ar_ap.view' },
      },
      {
        path: 'finance/partner-statements',
        name: 'finance-partner-statements',
        component: () => import('@/features/finance/PartnerStatementsPage.vue'),
        meta: { title: '月度对账单', permission: 'finance.ar_ap.view' },
      },
      {
        path: 'finance/general-ledger',
        name: 'finance-general-ledger',
        component: () => import('@/features/finance/GeneralLedgerPage.vue'),
        meta: { title: '总账', permission: 'finance.account.view' },
      },
      {
        path: 'printing',
        name: 'printing',
        component: () => import('@/features/printing/PrintingPage.vue'),
        meta: { title: '打印模板', permission: 'printing.template.view' },
      },
      {
        path: 'system/company',
        name: 'system-company',
        component: () => import('@/features/system/CompanySettingsPage.vue'),
        meta: { title: '公司信息', permission: 'system.company.view' },
      },
      {
        path: 'system/notifications',
        name: 'system-notifications',
        component: () =>
          import('@/features/system/NotificationSettingsPage.vue'),
        meta: {
          title: '通知设置',
          permission: 'system.notification.view',
        },
      },
      {
        path: 'system/roles',
        name: 'system-roles',
        component: () => import('@/features/system/RoleAdminPage.vue'),
        meta: { title: '角色与用户', permission: 'system.role.view' },
      },
      {
        path: 'system/license',
        name: 'system-license',
        component: () => import('@/features/system/LicensePage.vue'),
        meta: { title: '授权管理', permission: 'system.license.view' },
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
