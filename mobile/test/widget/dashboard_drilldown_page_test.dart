import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/network/api_client.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/dashboard_drilldown.dart';
import 'package:stockforge_mobile/data/models/manufacturing.dart';
import 'package:stockforge_mobile/data/repositories/dashboard_repository.dart';
import 'package:stockforge_mobile/data/repositories/manufacturing_repository.dart';
import 'package:stockforge_mobile/features/dashboard/dashboard_drilldown_controller.dart';
import 'package:stockforge_mobile/features/dashboard/dashboard_drilldown_page.dart';

import '../support/fixtures.dart';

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

class _FakeDashboardRepository extends DashboardRepository {
  _FakeDashboardRepository({this.empty = false})
    : super(ApiClient(baseUrl: 'http://localhost'));

  final bool empty;

  @override
  Future<DashboardStockAlertsPage> stockAlerts({
    String? q,
    String? warehouseId,
    int page = 1,
    int pageSize = 20,
  }) async {
    if (empty) {
      return DashboardStockAlertsPage(
        items: const <DashboardStockAlertRow>[],
        totals: const DashboardStockAlertsTotals(alertCount: 0),
        pagination: const DashboardPagination(page: 1, pageSize: 20, total: 0),
      );
    }
    return _stockAlertsPage();
  }
}

ShortageRow _shortageRow({String shortageQty = '5.000000'}) {
  return ShortageRow(
    productId: '3',
    productCode: 'RAW-PAINT-001',
    productName: '油漆',
    spec: '黑色',
    skuId: '30',
    warehouseId: '9',
    warehouseName: '主仓',
    requiredQty: '10.000000',
    issuedQty: '3.000000',
    availableQty: '2.000000',
    shortageQty: shortageQty,
    workOrderCount: 2,
  );
}

class _FakeManufacturingRepository extends ApiManufacturingRepository {
  _FakeManufacturingRepository({List<ShortageRow>? rows})
    : rows = rows ?? <ShortageRow>[_shortageRow()],
      super(ApiClient(baseUrl: 'http://localhost'));

  final List<ShortageRow> rows;

  @override
  Future<List<ShortageRow>> listShortage() async => rows;
}

void main() {
  testWidgets(
    'stock drill-down places work-order shortage above safety stock',
    (tester) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            dashboardRepositoryProvider.overrideWithValue(
              _FakeDashboardRepository(),
            ),
            manufacturingRepositoryProvider.overrideWithValue(
              _FakeManufacturingRepository(),
            ),
            capabilitiesProvider.overrideWithValue(
              fixtureCapabilities(
                permissions: <String>{
                  Perm.reportingStockView,
                  Perm.manufacturingWorkOrderView,
                },
              ),
            ),
          ],
          child: MaterialApp(
            theme: stockForgeLightTheme(),
            home: const Scaffold(
              body: DashboardDrilldownPage(
                kind: DashboardDrilldownKind.stockAlerts,
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('工单缺料分析'), findsOneWidget);
      expect(find.text('安全库存预警'), findsOneWidget);
      expect(find.text('共 1 种物料缺料'), findsOneWidget);
      expect(find.text('油漆'), findsOneWidget);
      expect(find.text('金属片'), findsOneWidget);
      expect(find.text('缺 5'), findsOneWidget);
      expect(find.text('影响 2 张工单'), findsOneWidget);

      final shortageTop = tester.getTopLeft(find.text('工单缺料分析')).dy;
      final safetyTop = tester.getTopLeft(find.text('安全库存预警')).dy;
      expect(shortageTop, lessThan(safetyTop));
    },
  );

  testWidgets(
    'stock drill-down hides shortage without manufacturing permission',
    (tester) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            dashboardRepositoryProvider.overrideWithValue(
              _FakeDashboardRepository(),
            ),
            manufacturingRepositoryProvider.overrideWithValue(
              _FakeManufacturingRepository(),
            ),
            capabilitiesProvider.overrideWithValue(
              fixtureCapabilities(
                permissions: <String>{Perm.reportingStockView},
              ),
            ),
          ],
          child: MaterialApp(
            theme: stockForgeLightTheme(),
            home: const Scaffold(
              body: DashboardDrilldownPage(
                kind: DashboardDrilldownKind.stockAlerts,
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('工单缺料分析'), findsNothing);
      expect(find.text('安全库存预警'), findsOneWidget);
      expect(find.text('油漆'), findsNothing);
      expect(find.text('金属片'), findsOneWidget);
    },
  );

  Future<void> pumpStock(
    WidgetTester tester, {
    required _FakeDashboardRepository dashboard,
    required _FakeManufacturingRepository manufacturing,
  }) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          dashboardRepositoryProvider.overrideWithValue(dashboard),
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
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(
            body: DashboardDrilldownPage(
              kind: DashboardDrilldownKind.stockAlerts,
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets(
    'stock drill-down hides the shortage section for non-positive rows',
    (tester) async {
      await pumpStock(
        tester,
        dashboard: _FakeDashboardRepository(),
        manufacturing: _FakeManufacturingRepository(
          rows: <ShortageRow>[_shortageRow(shortageQty: '0.000000')],
        ),
      );

      expect(find.text('工单缺料分析'), findsNothing);
      expect(find.text('暂无缺料'), findsNothing);
      expect(find.text('油漆'), findsNothing);
      expect(find.text('安全库存预警'), findsOneWidget);
      expect(find.text('金属片'), findsOneWidget);
    },
  );

  testWidgets('stock drill-down shows one empty state when both are empty', (
    tester,
  ) async {
    await pumpStock(
      tester,
      dashboard: _FakeDashboardRepository(empty: true),
      manufacturing: _FakeManufacturingRepository(
        rows: <ShortageRow>[_shortageRow(shortageQty: '0.000000')],
      ),
    );

    expect(find.text('工单缺料分析'), findsNothing);
    expect(find.text('安全库存预警'), findsNothing);
    expect(find.text('当前没有工单缺料，也没有低于安全库存的商品。'), findsOneWidget);
  });
}
