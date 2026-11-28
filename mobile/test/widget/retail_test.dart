import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/network/api_client.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/master_data.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/models/retail.dart';
import 'package:stockforge_mobile/data/repositories/masterdata_repository.dart';
import 'package:stockforge_mobile/data/repositories/retail_repository.dart';
import 'package:stockforge_mobile/features/retail/retail_cashier_page.dart';
import 'package:stockforge_mobile/features/retail/retail_daily_close_page.dart';

import '../support/fixtures.dart';

class _FakeMasterDataRepository extends MasterDataRepository {
  _FakeMasterDataRepository({
    this.products = const <Product>[],
    this.warehouses = const <Warehouse>[],
  }) : super(ApiClient(baseUrl: 'http://localhost:8080'));

  final List<Product> products;
  final List<Warehouse> warehouses;

  @override
  Future<PageResult<Warehouse>> listWarehouses({
    int page = 1,
    int pageSize = 200,
    CancelToken? cancelToken,
  }) async {
    return PageResult<Warehouse>(
      items: warehouses,
      page: page,
      pageSize: pageSize,
      total: warehouses.length,
    );
  }

  @override
  Future<List<Product>> searchProducts({
    String? q,
    String? barcode,
    CancelToken? cancelToken,
  }) async {
    return products;
  }
}

class _FakeRetailRepository implements RetailRepository {
  _FakeRetailRepository(this.report);

  final RetailDailyClose report;
  int calls = 0;
  String? lastDate;
  String? lastWarehouseId;

  @override
  Future<RetailDailyClose> getDailyClose({
    required String date,
    String? warehouseId,
  }) async {
    calls += 1;
    lastDate = date;
    lastWarehouseId = warehouseId;
    return report;
  }
}

void main() {
  final product = Product(
    id: 'p1',
    code: 'SKU-1',
    name: '示例可乐',
    baseUnitId: 'u1',
    baseUnitName: '瓶',
    defaultSkuId: 's1',
    retailPrice: '3.50',
  );
  final warehouse = Warehouse(
    id: 'w1',
    code: 'WH-1',
    name: '门店仓',
    isDefault: true,
  );

  Future<void> pumpCashier(
    WidgetTester tester, {
    required _FakeMasterDataRepository masterData,
    required Set<String> permissions,
  }) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(permissions: permissions),
          ),
          masterDataRepositoryProvider.overrideWithValue(masterData),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(body: RetailCashierPage()),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('cashier scanning adds a cart line and removal clears it', (
    tester,
  ) async {
    await pumpCashier(
      tester,
      masterData: _FakeMasterDataRepository(
        products: <Product>[product],
        warehouses: <Warehouse>[warehouse],
      ),
      permissions: <String>{
        Perm.retailSaleView,
        Perm.retailSaleCreate,
        Perm.retailSaleApprove,
      },
    );

    expect(find.text('门店仓'), findsOneWidget);
    expect(find.text('购物车为空'), findsOneWidget);

    await tester.enterText(
      find.byKey(const ValueKey('retail_scan_input')),
      '6901234567890',
    );
    await tester.testTextInput.receiveAction(TextInputAction.search);
    await tester.pumpAndSettle();

    expect(find.text('示例可乐'), findsOneWidget);
    expect(find.byKey(const ValueKey('retail_cart_p1')), findsOneWidget);
    expect(
      tester.widget<Text>(find.byKey(const ValueKey('retail_total'))).data,
      '¥3.50',
    );

    await tester.tap(find.byKey(const ValueKey('retail_qty_plus_p1')));
    await tester.pumpAndSettle();
    expect(
      tester.widget<Text>(find.byKey(const ValueKey('retail_total'))).data,
      '¥7.00',
    );

    await tester.tap(find.byKey(const ValueKey('retail_remove_p1')));
    await tester.pumpAndSettle();
    expect(find.text('示例可乐'), findsNothing);
    expect(find.text('购物车为空'), findsOneWidget);
    expect(find.byKey(const ValueKey('retail_checkout')), findsOneWidget);
  });

  testWidgets('cashier hides the counter without create permission', (
    tester,
  ) async {
    await pumpCashier(
      tester,
      masterData: _FakeMasterDataRepository(warehouses: <Warehouse>[warehouse]),
      permissions: <String>{Perm.retailSaleView},
    );

    expect(find.text('没有零售开单权限'), findsOneWidget);
    expect(find.byKey(const ValueKey('retail_scan_input')), findsNothing);
  });

  testWidgets('daily close renders payment methods and cash expected', (
    tester,
  ) async {
    final repository = _FakeRetailRepository(
      RetailDailyClose.fromJson(<String, Object?>{
        'date': '2026-11-28',
        'methods': <Object?>[
          <String, Object?>{
            'payment_method': 'CASH',
            'sale_count': 3,
            'sales_amount': '1250.00',
            'return_count': 1,
            'return_amount': '15.50',
            'net_amount': '1234.50',
          },
          <String, Object?>{
            'payment_method': 'WECHAT',
            'sale_count': 2,
            'sales_amount': '88.00',
            'return_count': 0,
            'return_amount': '0',
            'net_amount': '88.00',
          },
        ],
        'totals': <String, Object?>{
          'sale_count': 5,
          'sales_amount': '1338.00',
          'return_count': 1,
          'return_amount': '15.50',
          'net_amount': '1322.50',
          'cash_expected': '1234.50',
        },
      }),
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(permissions: <String>{Perm.retailSaleView}),
          ),
          retailRepositoryProvider.overrideWithValue(repository),
          masterDataRepositoryProvider.overrideWithValue(
            _FakeMasterDataRepository(warehouses: <Warehouse>[warehouse]),
          ),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(body: RetailDailyClosePage()),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('现金应缴'), findsOneWidget);
    expect(
      tester
          .widget<Text>(find.byKey(const ValueKey('retail_cash_expected')))
          .data,
      '¥1,234.50',
    );
    expect(find.byKey(const ValueKey('retail_method_CASH')), findsOneWidget);
    expect(find.byKey(const ValueKey('retail_method_WECHAT')), findsOneWidget);
    expect(find.text('现金'), findsOneWidget);
    expect(find.text('微信'), findsOneWidget);
    expect(find.textContaining('销售 3 笔'), findsOneWidget);
    expect(find.text('¥1,322.50'), findsOneWidget);
    expect(repository.calls, 1);
    expect(repository.lastWarehouseId, isNull);
  });

  testWidgets('daily close hides without view permission', (tester) async {
    final repository = _FakeRetailRepository(
      RetailDailyClose.fromJson(<String, Object?>{'date': '2026-11-28'}),
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(permissions: const <String>{}),
          ),
          retailRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(body: RetailDailyClosePage()),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('没有零售日结权限'), findsOneWidget);
    expect(repository.calls, 0);
  });
}
