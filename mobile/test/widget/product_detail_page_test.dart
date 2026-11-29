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
import 'package:stockforge_mobile/data/models/product_assets.dart';
import 'package:stockforge_mobile/data/models/stock.dart';
import 'package:stockforge_mobile/data/repositories/inventory_repository.dart';
import 'package:stockforge_mobile/data/repositories/masterdata_repository.dart';
import 'package:stockforge_mobile/data/repositories/product_assets_repository.dart';
import 'package:stockforge_mobile/features/masterdata/product_detail_page.dart';

import '../support/fixtures.dart';

class _FakeMasterDataRepository extends MasterDataRepository {
  _FakeMasterDataRepository(this.detail)
    : super(ApiClient(baseUrl: 'http://localhost:8080'));

  final ProductDetail detail;

  @override
  Future<ProductDetail> getProductDetail(
    String id, {
    CancelToken? cancelToken,
  }) async {
    return detail;
  }
}

class _FakeProductAssetsRepository extends ProductAssetsRepository {
  _FakeProductAssetsRepository()
    : super(ApiClient(baseUrl: 'http://localhost:8080'));

  @override
  Future<List<ProductMedia>> listMedia(
    String productId, {
    CancelToken? cancelToken,
  }) async {
    return const <ProductMedia>[];
  }

  @override
  Future<List<ProductAttachment>> listAttachments(
    String productId, {
    CancelToken? cancelToken,
  }) async {
    return const <ProductAttachment>[];
  }

  @override
  Future<Map<String, String>> primaryImageUrls(
    List<String> productIds, {
    CancelToken? cancelToken,
  }) async {
    return const <String, String>{};
  }
}

class _FakeInventoryRepository extends InventoryRepository {
  _FakeInventoryRepository(this.entries)
    : super(ApiClient(baseUrl: 'http://localhost:8080'));

  final List<LedgerEntry> entries;
  final List<int?> directions = <int?>[];
  final List<int> pages = <int>[];

  @override
  Future<PageResult<LedgerEntry>> listLedger({
    String? productId,
    String? warehouseId,
    String? from,
    String? to,
    String? docType,
    String? q,
    int? direction,
    int page = 1,
    int pageSize = 20,
  }) async {
    directions.add(direction);
    pages.add(page);
    return PageResult<LedgerEntry>(
      items: entries,
      page: page,
      pageSize: pageSize,
      total: entries.length,
    );
  }
}

void main() {
  final detail = ProductDetail(
    product: const Product(
      id: 'p1',
      code: 'FIN-1',
      name: '示例成品',
      baseUnitId: 'u1',
      baseUnitName: '件',
    ),
    stockByWarehouse: const <ProductStockRow>[
      ProductStockRow(
        warehouseId: '20',
        warehouseName: '主仓',
        quantity: '12.000000',
      ),
      ProductStockRow(
        warehouseId: '21',
        warehouseName: '分仓',
        quantity: '3.000000',
      ),
    ],
    stockTotal: '15.000000',
    stockUnit: '件',
    stockVisible: true,
    stockScopeLimited: true,
  );

  final ledgerEntries = <LedgerEntry>[
    const LedgerEntry(
      id: '5',
      occurredAt: '2026-11-28T09:10:00Z',
      documentId: '100',
      docNo: 'CGRK-202611-00001',
      docType: 'PURCHASE_RECEIPT',
      productId: 'p1',
      productCode: 'FIN-1',
      productName: '示例成品',
      skuId: 's1',
      warehouseId: '20',
      warehouseName: '主仓',
      bizType: 'PURCHASE_RECEIPT',
      direction: 1,
      quantity: '12.000000',
      unitCost: '2.500000',
      amount: '30.000000',
      batchNo: 'B1',
    ),
  ];

  Future<_FakeInventoryRepository> pumpPage(
    WidgetTester tester, {
    required Set<String> permissions,
  }) async {
    final inventory = _FakeInventoryRepository(ledgerEntries);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(permissions: permissions),
          ),
          masterDataRepositoryProvider.overrideWithValue(
            _FakeMasterDataRepository(detail),
          ),
          productAssetsRepositoryProvider.overrideWithValue(
            _FakeProductAssetsRepository(),
          ),
          inventoryRepositoryProvider.overrideWithValue(inventory),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(body: ProductDetailPage(productId: 'p1')),
        ),
      ),
    );
    await tester.pumpAndSettle();
    return inventory;
  }

  testWidgets('renders the stock distribution card', (tester) async {
    await pumpPage(
      tester,
      permissions: <String>{Perm.productView, Perm.ledgerView},
    );

    expect(find.text('库存分布'), findsOneWidget);
    expect(find.text('可见库存合计'), findsOneWidget);
    expect(find.text('15 件'), findsOneWidget);
    expect(find.text('主仓'), findsOneWidget);
    expect(find.text('分仓'), findsOneWidget);
    expect(find.text('12 件'), findsOneWidget);
    expect(find.text('3 件'), findsOneWidget);
  });

  testWidgets('loads inbound ledger lazily with direction=1', (tester) async {
    final inventory = await pumpPage(
      tester,
      permissions: <String>{Perm.productView, Perm.ledgerView},
    );

    expect(inventory.directions, isEmpty);
    expect(find.text('入库流水'), findsOneWidget);

    await tester.tap(find.text('入库流水'));
    await tester.pumpAndSettle();

    expect(inventory.directions, <int?>[1]);
    expect(inventory.pages, <int>[1]);
    expect(find.text('CGRK-202611-00001'), findsOneWidget);
    expect(find.textContaining('采购入库'), findsOneWidget);
    expect(find.textContaining('主仓'), findsWidgets);
    expect(find.textContaining('批次 B1'), findsOneWidget);
  });

  testWidgets('does not overflow on a narrow phone', (tester) async {
    tester.view.physicalSize = const Size(320, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    await pumpPage(
      tester,
      permissions: <String>{Perm.productView, Perm.ledgerView},
    );
    expect(tester.takeException(), isNull);

    await tester.tap(find.text('入库流水'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.text('CGRK-202611-00001'), findsOneWidget);
  });

  testWidgets('hides the inbound tab without ledger permission', (
    tester,
  ) async {
    await pumpPage(tester, permissions: const <String>{Perm.productView});

    expect(find.text('入库流水'), findsNothing);
    expect(find.text('近期销售'), findsOneWidget);
    expect(find.text('暂无近期销售'), findsOneWidget);
  });
}
