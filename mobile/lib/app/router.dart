import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../core/auth/session_controller.dart';
import '../features/auth/login_page.dart';
import '../features/dashboard/dashboard_drilldown_controller.dart';
import '../features/dashboard/dashboard_drilldown_page.dart';
import '../features/dashboard/dashboard_page.dart';
import '../features/dashboard/todos_page.dart';
import '../features/documents/document_editor_page.dart';
import '../features/documents/documents_hub_page.dart';
import '../features/documents/documents_list_page.dart';
import '../features/manufacturing/production_document_page.dart';
import '../features/manufacturing/production_documents_page.dart';
import '../features/finance/accounts/account_ledger_page.dart';
import '../features/finance/accounts/accounts_page.dart';
import '../features/finance/arap/arap_page.dart';
import '../features/finance/finance_hub_page.dart';
import '../features/finance/partner/partner_ledger_page.dart';
import '../features/finance/partner/partner_statements_page.dart';
import '../features/finance/payments/payment_editor_page.dart';
import '../features/finance/payments/payments_page.dart';
import '../features/inventory/inventory_page.dart';
import '../features/manufacturing/work_order_page.dart';
import '../features/manufacturing/work_orders_page.dart';
import '../features/masterdata/master_data_page.dart';
import '../features/masterdata/product_detail_page.dart';
import '../features/notifications/notifications_page.dart';
import '../features/retail/retail_cashier_page.dart';
import '../features/retail/retail_daily_close_page.dart';
import '../features/retail/retail_documents_page.dart';
import '../features/system/settings_page.dart';
import '../shared/widgets/app_scaffold.dart';

final routerProvider = Provider<GoRouter>((ref) {
  final refresh = _RouterRefresh();
  ref.onDispose(refresh.dispose);

  ref.listen<SessionState>(sessionControllerProvider, (previous, next) {
    if (previous?.status != next.status) refresh.notify();
  });

  return GoRouter(
    initialLocation: '/',
    refreshListenable: refresh,
    redirect: (context, state) {
      final session = ref.read(sessionControllerProvider);
      final atLogin = state.matchedLocation == '/login';
      if (!session.isAuthenticated && !atLogin) return '/login';
      if (session.isAuthenticated && atLogin) return '/';
      return null;
    },
    routes: [
      GoRoute(
        path: '/login',
        name: 'login',
        builder: (context, state) => const LoginPage(),
      ),
      ShellRoute(
        builder: (context, state, child) =>
            AppScaffold(location: state.uri.path, child: child),
        routes: [
          GoRoute(
            path: '/',
            name: 'dashboard',
            builder: (context, state) => const DashboardPage(),
          ),
          GoRoute(
            path: '/todos',
            name: 'todos',
            builder: (context, state) => const TodosPage(),
          ),
          GoRoute(
            path: '/notifications',
            name: 'notifications',
            builder: (context, state) => const NotificationsPage(),
          ),
          GoRoute(
            path: '/dashboard/sales-documents',
            name: 'dashboardSalesDocuments',
            builder: (context, state) => DashboardDrilldownPage(
              kind: DashboardDrilldownKind.salesDocuments,
              from: state.uri.queryParameters['from'],
              to: state.uri.queryParameters['to'],
            ),
          ),
          GoRoute(
            path: '/dashboard/purchase-documents',
            name: 'dashboardPurchaseDocuments',
            builder: (context, state) => DashboardDrilldownPage(
              kind: DashboardDrilldownKind.purchaseDocuments,
              from: state.uri.queryParameters['from'],
              to: state.uri.queryParameters['to'],
            ),
          ),
          GoRoute(
            path: '/dashboard/receivables',
            name: 'dashboardReceivables',
            builder: (context, state) => const DashboardDrilldownPage(
              kind: DashboardDrilldownKind.receivables,
            ),
          ),
          GoRoute(
            path: '/dashboard/stock-alerts',
            name: 'dashboardStockAlerts',
            builder: (context, state) => DashboardDrilldownPage(
              kind: DashboardDrilldownKind.stockAlerts,
              warehouseId: state.uri.queryParameters['warehouse_id'],
            ),
          ),
          GoRoute(
            path: '/dashboard/work-orders',
            name: 'dashboardWorkOrders',
            builder: (context, state) => const DashboardDrilldownPage(
              kind: DashboardDrilldownKind.workOrders,
            ),
          ),
          GoRoute(
            path: '/dashboard/cash-accounts',
            name: 'dashboardCashAccounts',
            builder: (context, state) => const DashboardDrilldownPage(
              kind: DashboardDrilldownKind.cashAccounts,
            ),
          ),
          GoRoute(
            path: '/documents',
            name: 'documents',
            builder: (context, state) => const DocumentsHubPage(),
          ),
          GoRoute(
            path: '/documents/production',
            name: 'productionDocumentList',
            builder: (context, state) => ProductionDocumentsPage(
              docType:
                  state.uri.queryParameters['doc_type'] ?? 'PRODUCTION_ISSUE',
            ),
          ),
          GoRoute(
            path: '/documents/production/:id',
            name: 'productionDocument',
            builder: (context, state) => ProductionDocumentPage(
              documentId: state.pathParameters['id'] ?? '',
              docType:
                  state.uri.queryParameters['doc_type'] ?? 'PRODUCTION_ISSUE',
            ),
          ),
          GoRoute(
            path: '/documents/:docType',
            name: 'documentList',
            builder: (context, state) => DocumentsListPage(
              docType: state.pathParameters['docType'] ?? '',
            ),
          ),
          GoRoute(
            path: '/documents/:docType/new',
            name: 'documentCreate',
            builder: (context, state) => DocumentEditorPage(
              docType: state.pathParameters['docType'] ?? '',
            ),
          ),
          GoRoute(
            path: '/documents/:docType/:id/edit',
            name: 'documentEdit',
            builder: (context, state) => DocumentEditorPage(
              docType: state.pathParameters['docType'] ?? '',
              documentId: state.pathParameters['id'] ?? '',
            ),
          ),
          GoRoute(
            path: '/manufacturing/work-orders',
            name: 'manufacturingWorkOrders',
            builder: (context, state) => const WorkOrdersPage(),
          ),
          GoRoute(
            path: '/manufacturing/work-orders/:id',
            name: 'manufacturingWorkOrder',
            builder: (context, state) =>
                WorkOrderPage(workOrderId: state.pathParameters['id'] ?? ''),
          ),
          GoRoute(
            path: '/retail',
            name: 'retailCashier',
            builder: (context, state) => const RetailCashierPage(),
          ),
          GoRoute(
            path: '/retail/documents',
            name: 'retailDocuments',
            builder: (context, state) => const RetailDocumentsPage(),
          ),
          GoRoute(
            path: '/retail/daily-close',
            name: 'retailDailyClose',
            builder: (context, state) => const RetailDailyClosePage(),
          ),
          GoRoute(
            path: '/masterdata',
            name: 'masterdata',
            builder: (context, state) => const MasterDataPage(),
          ),
          GoRoute(
            path: '/products/:id',
            name: 'productDetail',
            builder: (context, state) =>
                ProductDetailPage(productId: state.pathParameters['id'] ?? ''),
          ),
          GoRoute(
            path: '/inventory',
            name: 'inventory',
            builder: (context, state) => const InventoryPage(),
          ),
          GoRoute(
            path: '/finance',
            name: 'finance',
            builder: (context, state) => const FinanceHubPage(),
          ),
          GoRoute(
            path: '/finance/accounts',
            name: 'financeAccounts',
            builder: (context, state) => const AccountsPage(),
          ),
          GoRoute(
            path: '/finance/accounts/:id/ledger',
            name: 'financeAccountLedger',
            builder: (context, state) =>
                AccountLedgerPage(accountId: state.pathParameters['id'] ?? ''),
          ),
          GoRoute(
            path: '/finance/payments',
            name: 'financePayments',
            builder: (context, state) => const PaymentsPage(),
          ),
          GoRoute(
            path: '/finance/payments/new',
            name: 'financePaymentCreate',
            builder: (context, state) => PaymentEditorPage(
              paymentType: state.uri.queryParameters['type'] ?? 'RECEIPT',
            ),
          ),
          GoRoute(
            path: '/finance/payments/:id/edit',
            name: 'financePaymentEdit',
            builder: (context, state) =>
                PaymentEditorPage(paymentId: state.pathParameters['id'] ?? ''),
          ),
          GoRoute(
            path: '/finance/arap',
            name: 'financeArap',
            builder: (context, state) =>
                ArapPage(initialFamily: state.uri.queryParameters['type']),
          ),
          GoRoute(
            path: '/finance/partner-ledger',
            name: 'financePartnerLedger',
            builder: (context, state) => PartnerLedgerPage(
              partnerId: state.uri.queryParameters['partner_id'] ?? '',
            ),
          ),
          GoRoute(
            path: '/finance/partner-statements',
            name: 'financePartnerStatements',
            builder: (context, state) => const PartnerStatementsPage(),
          ),
          GoRoute(
            path: '/settings',
            name: 'settings',
            builder: (context, state) => const SettingsPage(),
          ),
        ],
      ),
    ],
  );
});

class _RouterRefresh extends ChangeNotifier {
  void notify() => notifyListeners();
}
