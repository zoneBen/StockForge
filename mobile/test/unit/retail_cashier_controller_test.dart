import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/network/api_client.dart';
import 'package:stockforge_mobile/core/network/api_error.dart';
import 'package:stockforge_mobile/data/models/document.dart';
import 'package:stockforge_mobile/data/models/master_data.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/models/stock.dart';
import 'package:stockforge_mobile/data/repositories/documents_repository.dart';
import 'package:stockforge_mobile/data/repositories/inventory_repository.dart';
import 'package:stockforge_mobile/data/repositories/masterdata_repository.dart';
import 'package:stockforge_mobile/features/retail/retail_cashier_controller.dart';

class _FakeMasterDataRepository extends MasterDataRepository {
  _FakeMasterDataRepository()
    : super(ApiClient(baseUrl: 'http://localhost:8080'));

  @override
  Future<PageResult<Warehouse>> listWarehouses({
    int page = 1,
    int pageSize = 200,
    CancelToken? cancelToken,
  }) async {
    return PageResult<Warehouse>(
      items: const <Warehouse>[],
      page: page,
      pageSize: pageSize,
      total: 0,
    );
  }
}

class _FakeInventoryRepository extends InventoryRepository {
  _FakeInventoryRepository({this.items = const <StockItem>[]})
    : super(ApiClient(baseUrl: 'http://localhost:8080'));

  final List<StockItem> items;
  Object? error;
  final List<({String? productId, String? warehouseId})> calls =
      <({String? productId, String? warehouseId})>[];

  @override
  Future<PageResult<StockItem>> listStock({
    String? productId,
    String? warehouseId,
    String? q,
    int page = 1,
    int pageSize = 20,
  }) async {
    calls.add((productId: productId, warehouseId: warehouseId));
    final failure = error;
    if (failure != null) throw failure;
    final filtered = items
        .where((item) {
          final productMatches =
              productId == null ||
              productId.isEmpty ||
              item.productId == productId;
          final warehouseMatches =
              warehouseId == null ||
              warehouseId.isEmpty ||
              item.warehouseId == warehouseId;
          return productMatches && warehouseMatches;
        })
        .toList(growable: false);
    return PageResult<StockItem>(
      items: filtered,
      page: page,
      pageSize: pageSize,
      total: filtered.length,
    );
  }
}

class _FakeDocumentsRepository implements DocumentsRepository {
  int createCalls = 0;

  @override
  Future<DocumentDetail> createDocument(DocumentPayload payload) async {
    createCalls += 1;
    throw const ApiException(message: '不应创建单据');
  }

  @override
  dynamic noSuchMethod(Invocation invocation) {
    throw UnimplementedError(invocation.memberName.toString());
  }
}

StockItem stockItem({
  required String productId,
  required String warehouseId,
  required String quantity,
  String warehouseName = '门店仓',
  String skuId = 's1',
  String unitName = '瓶',
}) {
  return StockItem(
    productId: productId,
    productCode: 'SKU-$productId',
    productName: '商品$productId',
    skuId: skuId,
    warehouseId: warehouseId,
    warehouseCode: 'WH-$warehouseId',
    warehouseName: warehouseName,
    unitId: 'u1',
    unitName: unitName,
    quantity: quantity,
  );
}

Product product(String id, {String name = '示例可乐'}) {
  return Product(
    id: id,
    code: 'SKU-$id',
    name: name,
    baseUnitId: 'u1',
    baseUnitName: '瓶',
    defaultSkuId: 's1',
    retailPrice: '3.50',
  );
}

const Warehouse warehouseOne = Warehouse(
  id: 'w1',
  code: 'WH-1',
  name: '门店仓',
  isDefault: true,
);
const Warehouse warehouseTwo = Warehouse(id: 'w2', code: 'WH-2', name: '二号仓');

void main() {
  late _FakeInventoryRepository inventory;
  late _FakeDocumentsRepository documents;
  late ProviderContainer container;
  late ProviderSubscription<RetailCashierState> subscription;

  RetailCashierController notifier() =>
      container.read(retailCashierControllerProvider.notifier);
  RetailCashierState state() => container.read(retailCashierControllerProvider);

  Future<void> setUpCashier({
    List<StockItem> items = const <StockItem>[],
  }) async {
    inventory = _FakeInventoryRepository(items: items);
    documents = _FakeDocumentsRepository();
    container = ProviderContainer(
      overrides: [
        masterDataRepositoryProvider.overrideWithValue(
          _FakeMasterDataRepository(),
        ),
        inventoryRepositoryProvider.overrideWithValue(inventory),
        documentsRepositoryProvider.overrideWithValue(documents),
      ],
    );
    addTearDown(container.dispose);
    subscription = container.listen(
      retailCashierControllerProvider,
      (_, _) {},
      fireImmediately: true,
    );
    addTearDown(subscription.close);
    await pumpEventQueue();
    notifier().setWarehouse(warehouseOne);
    await pumpEventQueue();
  }

  test(
    'aggregates SKU rows per product and loads one request per product',
    () async {
      await setUpCashier(
        items: <StockItem>[
          stockItem(productId: 'p1', warehouseId: 'w1', quantity: '2'),
          stockItem(
            productId: 'p1',
            warehouseId: 'w1',
            quantity: '3.5',
            skuId: 's2',
          ),
          stockItem(productId: 'p2', warehouseId: 'w1', quantity: '1'),
        ],
      );
      notifier().addProduct(product('p1'));
      notifier().addProduct(product('p2', name: '示例面包'));
      await notifier().refreshAvailability();

      final current = state();
      expect(current.stockLoaded, isTrue);
      expect(current.stockLoading, isFalse);
      expect(current.availableByProduct, <String, String>{
        'p1': '5.5',
        'p2': '1',
      });
      expect(current.stockShortages, isEmpty);
      expect(current.canCheckout, isTrue);

      final warehouseCalls = inventory.calls
          .where((call) => call.warehouseId == 'w1')
          .toList(growable: false);
      expect(warehouseCalls, hasLength(2));
      expect(warehouseCalls.map((call) => call.productId).toSet(), <String>{
        'p1',
        'p2',
      });
    },
  );

  test(
    'blocks checkout with an inline shortage and never creates a document',
    () async {
      await setUpCashier(
        items: <StockItem>[
          stockItem(productId: 'p1', warehouseId: 'w1', quantity: '2.5'),
        ],
      );
      notifier().addProduct(product('p1'));
      final key = state().lines.first.key;
      notifier().updateLineAmounts(key, quantity: '3', unitPrice: '3.50');
      await notifier().refreshAvailability();

      final current = state();
      expect(current.canCheckout, isFalse);
      expect(current.hasStockShortage, isTrue);
      final shortage = current.stockShortages.single;
      expect(shortage.message, contains('示例可乐'));
      expect(shortage.message, contains('门店仓'));
      expect(shortage.message, contains('可用 2.5瓶'));
      expect(shortage.message, contains('购物车数量 3瓶'));

      final outcome = await notifier().checkout(canApprove: true);
      expect(outcome.ok, isFalse);
      expect(outcome.message, contains('库存不足'));
      expect(documents.createCalls, 0);
    },
  );

  test('clears stale availability when the warehouse changes', () async {
    await setUpCashier(
      items: <StockItem>[
        stockItem(productId: 'p1', warehouseId: 'w1', quantity: '4'),
        stockItem(productId: 'p1', warehouseId: 'w2', quantity: '9'),
      ],
    );
    notifier().addProduct(product('p1'));
    await notifier().refreshAvailability();
    expect(state().availableByProduct['p1'], '4');

    notifier().setWarehouse(warehouseTwo);
    expect(state().availableByProduct, isEmpty);
    expect(state().stockLoaded, isFalse);

    await notifier().refreshAvailability();
    expect(state().availableByProduct['p1'], '9');
    expect(state().stockLoaded, isTrue);
  });

  test('does not block checkout when availability loading fails', () async {
    await setUpCashier();
    inventory.error = const ApiException(message: '网络错误');
    notifier().addProduct(product('p1'));
    await notifier().refreshAvailability();

    final current = state();
    expect(current.stockLoaded, isFalse);
    expect(current.stockLoading, isFalse);
    expect(current.stockError, contains('网络错误'));
    expect(current.stockShortages, isEmpty);
    expect(current.canCheckout, isTrue);
  });

  test(
    'parses an alternate-warehouse hint when the selected one is empty',
    () async {
      await setUpCashier(
        items: <StockItem>[
          stockItem(productId: 'p1', warehouseId: 'w2', quantity: '4'),
          stockItem(
            productId: 'p1',
            warehouseId: 'w2',
            quantity: '3',
            skuId: 's2',
            warehouseName: '二号仓',
          ),
        ],
      );
      notifier().addProduct(product('p1'));
      await notifier().refreshAvailability();

      final current = state();
      expect(current.availableByProduct['p1'], '0');
      final hint = current.alternateHints['p1'];
      expect(hint, isNotNull);
      expect(hint!.warehouseName, '二号仓');
      expect(hint.quantity, '7');
      expect(hint.message, '示例可乐：该商品在 二号仓 有库存 7，可切换仓库');
      expect(current.canCheckout, isFalse);
    },
  );

  test('treats a product absent from stock rows as zero available', () async {
    await setUpCashier();
    notifier().addProduct(product('p1'));
    await notifier().refreshAvailability();

    final current = state();
    expect(current.availableByProduct['p1'], '0');
    expect(current.alternateHints, isEmpty);
    final shortage = current.stockShortages.single;
    expect(shortage.available, '0');
    expect(shortage.message, contains('可用 0瓶'));
  });
}
