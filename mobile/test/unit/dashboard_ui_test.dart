import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/data/models/dashboard.dart';
import 'package:stockforge_mobile/features/dashboard/dashboard_ui.dart';

DashboardTodo _todo(String code) => DashboardTodo(
  code: code,
  title: code,
  detail: '',
  count: 1,
  amount: null,
  severity: 'info',
  link: '',
);

void main() {
  group('buildSnapshotMetrics', () {
    test('marks sections without permission as locked', () {
      const summary = DashboardSummary(
        period: DashboardPeriod(from: '2026-11-01', to: '2026-11-14'),
        sales: null,
        purchases: null,
        receivables: null,
        payables: null,
        stock: DashboardStock(skuCount: 9, lowStockCount: 2, stockValue: null),
        manufacturing: null,
        cash: null,
        generatedAt: '',
      );
      final metrics = buildSnapshotMetrics(summary);
      expect(metrics, hasLength(6));
      expect(metrics[0].locked, isTrue);
      expect(metrics[0].detail, '无报表权限');
      expect(metrics[1].locked, isTrue);
      expect(metrics[2].locked, isTrue);
      expect(metrics[3].locked, isFalse);
      expect(metrics[3].value, '2');
      expect(metrics[3].detail, '有货 SKU 9');
      expect(metrics[3].route, '/dashboard/stock-alerts');
    });

    test('formats permitted amounts', () {
      const summary = DashboardSummary(
        period: DashboardPeriod(from: '2026-11-01', to: '2026-11-14'),
        sales: DashboardSales(
          amount: '1234.5',
          docCount: 3,
          retailAmount: '0',
          retailCount: 0,
          returnAmount: '0',
          debtAmount: '0',
        ),
        purchases: null,
        receivables: DashboardBalance(
          openAmount: '500',
          openCount: 2,
          overdueAmount: '100',
          overdueCount: 1,
        ),
        payables: null,
        stock: null,
        manufacturing: DashboardManufacturing(
          openCount: 4,
          inProgressCount: 2,
          overdueCount: 1,
          completedInPeriod: 0,
        ),
        cash: DashboardCash(balance: '88'),
        generatedAt: '',
      );
      final metrics = buildSnapshotMetrics(summary);
      expect(metrics[0].value, '¥1,234.50');
      expect(metrics[0].detail, '3 张单据');
      expect(
        metrics[0].route,
        '/dashboard/sales-documents?from=2026-11-01&to=2026-11-14',
      );
      expect(metrics[2].detail, '逾期 1 张');
      expect(metrics[2].route, '/dashboard/receivables');
      expect(metrics[4].value, '4');
      expect(metrics[4].route, '/dashboard/work-orders');
      expect(metrics[5].value, '¥88.00');
      expect(metrics[5].route, '/dashboard/cash-accounts');
    });
  });

  test('todoRoute maps server categories to mobile routes', () {
    expect(todoRoute(_todo('LOW_STOCK')), '/dashboard/stock-alerts');
    expect(todoRoute(_todo('OVERDUE_AR')), '/dashboard/receivables');
    expect(todoRoute(_todo('OVERDUE_AP')), '/finance/arap?type=AP');
    expect(todoRoute(_todo('WORK_ORDER_DUE')), '/dashboard/work-orders');
    expect(todoRoute(_todo('PENDING_APPROVAL')), '/documents');
    expect(todoRoute(_todo('DRAFTS')), '/documents');
  });

  test('todoRoute adapts dashboard links from the server', () {
    expect(
      todoRoute(
        const DashboardTodo(
          code: 'UNKNOWN',
          title: '',
          detail: '',
          count: 1,
          amount: null,
          severity: 'info',
          link: '/dashboard/stock-alerts',
        ),
      ),
      '/dashboard/stock-alerts',
    );
    expect(
      todoRoute(
        const DashboardTodo(
          code: 'UNKNOWN',
          title: '',
          detail: '',
          count: 1,
          amount: null,
          severity: 'info',
          link: '/dashboard/work-orders?foo=1',
        ),
      ),
      '/dashboard/work-orders',
    );
  });
}
