import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/network/api_client.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/dashboard.dart';
import 'package:stockforge_mobile/data/models/dashboard_drilldown.dart';
import 'package:stockforge_mobile/data/models/manufacturing.dart';
import 'package:stockforge_mobile/data/repositories/dashboard_repository.dart';
import 'package:stockforge_mobile/data/repositories/manufacturing_repository.dart';
import 'package:stockforge_mobile/features/dashboard/dashboard_drilldown_controller.dart';

import '../support/fixtures.dart';

DashboardDocumentPage _documentPage() {
  return const DashboardDocumentPage(
    period: DashboardPeriod(from: '2026-11-01', to: '2026-11-30'),
    items: <DashboardDocumentRow>[
      DashboardDocumentRow(
        id: '500',
        docNo: 'XSCK-202611-00001',
        docType: 'SALES_DELIVERY',
        docDate: '2026-11-20',
        partnerName: '示例客户',
        warehouseName: '主仓',
        totalAmount: '120.0000',
        debtAmount: '20.0000',
        status: 'APPROVED',
      ),
    ],
    totals: DashboardDocumentTotals(amount: '120.0000', count: 1),
    pagination: DashboardPagination(page: 1, pageSize: 20, total: 1),
  );
}

DashboardCashAccountsPage _cashPage() {
  return const DashboardCashAccountsPage(
    asOf: '2026-11-29',
    accounts: <DashboardCashAccountRow>[
      DashboardCashAccountRow(
        id: '1001',
        name: '现金账户',
        accountType: 'CASH',
        balance: '1000.0000',
      ),
    ],
    totals: DashboardCashAccountsTotals(
      totalBalance: '1000.0000',
      payables: '200.0000',
      netCash: '800.0000',
    ),
  );
}

class _FakeDashboardRepository extends DashboardRepository {
  _FakeDashboardRepository() : super(ApiClient(baseUrl: 'http://localhost'));

  @override
  Future<DashboardDocumentPage> salesDocuments({
    String? from,
    String? to,
    String? q,
    int page = 1,
    int pageSize = 20,
  }) async {
    return _documentPage();
  }

  @override
  Future<DashboardCashAccountsPage> cashAccounts() async {
    return _cashPage();
  }

  @override
  Future<DashboardStockAlertsPage> stockAlerts({
    String? q,
    String? warehouseId,
    int page = 1,
    int pageSize = 20,
  }) async {
    return _stockAlertsPage();
  }
}

DashboardStockAlertsPage _stockAlertsPage() {
  return const DashboardStockAlertsPage(
    items: <DashboardStockAlertRow>[
      DashboardStockAlertRow(
        productId: '2',
        productCode: 'RAW-METAL-001',
        productName: '金属片',
        spec: '1mm',
        sku: null,
        warehouseId: '9',
        warehouseName: '主仓',
        currentQty: '2.000000',
        safeStock: '10.000000',
        shortage: '8.000000',
        unit: '张',
      ),
    ],
    totals: DashboardStockAlertsTotals(alertCount: 1),
    pagination: DashboardPagination(page: 1, pageSize: 20, total: 1),
  );
}

ShortageRow _shortageRow() {
  return const ShortageRow(
    productId: '2',
    productCode: 'RAW-METAL-001',
    productName: '金属片',
    spec: '1mm',
    skuId: '20',
    warehouseId: '9',
    warehouseName: '主仓',
    requiredQty: '10.000000',
    issuedQty: '3.000000',
    availableQty: '2.000000',
    shortageQty: '5.000000',
    workOrderCount: 2,
  );
}

class _FakeManufacturingRepository extends ApiManufacturingRepository {
  _FakeManufacturingRepository(this.rows)
    : super(ApiClient(baseUrl: 'http://localhost'));

  final List<ShortageRow> rows;
  int calls = 0;

  @override
  Future<List<ShortageRow>> listShortage() async {
    calls += 1;
    return rows;
  }
}

void main() {
  test('sales drill-down maps totals, caption and source route', () async {
    final container = ProviderContainer(
      overrides: [
        dashboardRepositoryProvider.overrideWithValue(
          _FakeDashboardRepository(),
        ),
      ],
    );
    addTearDown(container.dispose);
    const args = DashboardDrilldownArgs(
      kind: DashboardDrilldownKind.salesDocuments,
      from: '2026-11-01',
      to: '2026-11-30',
    );
    final provider = dashboardDrilldownControllerProvider(args);

    await container.read(provider.notifier).refresh();
    final state = container.read(provider);

    expect(state.metrics, hasLength(2));
    expect(state.metrics[0].label, '销售额');
    expect(state.metrics[0].value, '120.0000');
    expect(state.metrics[1].value, '1');
    expect(state.caption, '2026-11-01 — 2026-11-30');
    final row = state.entries.single;
    expect(row.title, 'XSCK-202611-00001');
    expect(row.subtitle, '示例客户 · 主仓');
    expect(row.meta, '2026-11-20 · 销售出库 · 已审核');
    expect(row.route, '/documents/SALES_DELIVERY/500/edit');
    expect(row.routePermission, Perm.salesDeliveryView);
    expect(state.total, 1);
    expect(state.hasMore, isFalse);
  });

  test('cash drill-down exposes balance, payables and net cash', () async {
    final container = ProviderContainer(
      overrides: [
        dashboardRepositoryProvider.overrideWithValue(
          _FakeDashboardRepository(),
        ),
      ],
    );
    addTearDown(container.dispose);
    const args = DashboardDrilldownArgs(
      kind: DashboardDrilldownKind.cashAccounts,
    );
    final provider = dashboardDrilldownControllerProvider(args);

    await container.read(provider.notifier).refresh();
    final state = container.read(provider);

    expect(state.metrics.map((metric) => metric.label), <String>[
      '账户总余额',
      '应付',
      '净现金',
    ]);
    expect(state.metrics[0].value, '1000.0000');
    expect(state.metrics[1].value, '200.0000');
    expect(state.metrics[2].value, '800.0000');
    expect(state.caption, '截至 2026-11-29');
    final account = state.entries.single;
    expect(account.title, '现金账户');
    expect(account.subtitle, '现金');
    expect(account.route, '/finance/accounts/1001/ledger');
    expect(account.routePermission, Perm.financeAccountView);
    expect(state.hasMore, isFalse);
  });

  test(
    'stock drill-down shows permitted shortage rows with safety stock',
    () async {
      final manufacturing = _FakeManufacturingRepository(<ShortageRow>[
        _shortageRow(),
      ]);
      final container = ProviderContainer(
        overrides: [
          dashboardRepositoryProvider.overrideWithValue(
            _FakeDashboardRepository(),
          ),
          manufacturingRepositoryProvider.overrideWithValue(manufacturing),
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(
              permissions: <String>{
                Perm.reportingStockView,
                Perm.manufacturingWorkOrderView,
              },
            ),
          ),
        ],
      );
      addTearDown(container.dispose);
      const args = DashboardDrilldownArgs(
        kind: DashboardDrilldownKind.stockAlerts,
      );
      final provider = dashboardDrilldownControllerProvider(args);

      await container.read(provider.notifier).refresh();
      final state = container.read(provider);

      expect(state.shortageVisible, isTrue);
      expect(state.shortageTotal, 1);
      expect(manufacturing.calls, greaterThanOrEqualTo(1));
      final shortage = state.shortageEntries.single;
      expect(shortage.title, '金属片');
      expect(shortage.subtitle, 'RAW-METAL-001 · 1mm · 主仓');
      expect(shortage.meta, '需求 10 · 已领 3 · 可用 2');
      expect(shortage.trailing, '缺 5');
      expect(shortage.badge, '影响 2 张工单');
      expect(shortage.badgeTone, 'danger');
      expect(state.entries, hasLength(1));
      expect(state.entries.single.title, '金属片');
    },
  );

  test(
    'stock drill-down hides shortage without manufacturing permission',
    () async {
      final manufacturing = _FakeManufacturingRepository(<ShortageRow>[
        _shortageRow(),
      ]);
      final container = ProviderContainer(
        overrides: [
          dashboardRepositoryProvider.overrideWithValue(
            _FakeDashboardRepository(),
          ),
          manufacturingRepositoryProvider.overrideWithValue(manufacturing),
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(permissions: <String>{Perm.reportingStockView}),
          ),
        ],
      );
      addTearDown(container.dispose);
      const args = DashboardDrilldownArgs(
        kind: DashboardDrilldownKind.stockAlerts,
      );
      final provider = dashboardDrilldownControllerProvider(args);

      await container.read(provider.notifier).refresh();
      final state = container.read(provider);

      expect(state.shortageVisible, isFalse);
      expect(state.shortageEntries, isEmpty);
      expect(state.shortageTotal, 0);
      expect(manufacturing.calls, 0);
      expect(state.entries, hasLength(1));
    },
  );
}
