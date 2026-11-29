import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_error.dart';
import '../../core/utils/date_utils.dart';
import '../../core/utils/decimal_math.dart';
import '../../data/models/document.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/master_data.dart';
import '../../data/models/paged_result.dart';
import '../../data/models/retail.dart';
import '../../data/models/stock.dart';
import '../../data/repositories/documents_repository.dart';
import '../../data/repositories/inventory_repository.dart';
import '../../data/repositories/masterdata_repository.dart';
import 'retail_cart.dart';

/// One cart line whose quantity exceeds the selected warehouse availability.
@immutable
class RetailStockShortage {
  const RetailStockShortage({
    required this.line,
    required this.available,
    required this.warehouseName,
  });

  final RetailCartLine line;
  final String available;
  final String warehouseName;

  String get unitSuffix => line.unitName.isEmpty ? '' : line.unitName;

  /// Inline error naming product, warehouse, availability and cart quantity.
  String get message =>
      '${line.productName} 库存不足：$warehouseName 可用 $available$unitSuffix，'
      '购物车数量 ${line.quantity}$unitSuffix';
}

/// Non-blocking suggestion that another warehouse holds the product.
@immutable
class RetailStockHint {
  const RetailStockHint({
    required this.productId,
    required this.productName,
    required this.warehouseName,
    required this.quantity,
  });

  final String productId;
  final String productName;
  final String warehouseName;
  final String quantity;

  String get message => '$productName：该商品在 $warehouseName 有库存 $quantity，可切换仓库';
}

@immutable
class RetailCashierState {
  const RetailCashierState({
    this.lines = const <RetailCartLine>[],
    this.paymentMethod = RetailPaymentMethods.cash,
    this.warehouse,
    this.warehouseLoading = false,
    this.warehouseError,
    this.availableByProduct = const <String, String>{},
    this.alternateHints = const <String, RetailStockHint>{},
    this.stockLoaded = false,
    this.stockLoading = false,
    this.stockError,
    this.busy = false,
    this.error,
    this.traceId,
  });

  final List<RetailCartLine> lines;
  final String paymentMethod;
  final NameRef? warehouse;
  final bool warehouseLoading;
  final String? warehouseError;

  /// Aggregated available quantity per product id for [warehouse].
  final Map<String, String> availableByProduct;

  /// Alternate warehouse suggestions keyed by product id.
  final Map<String, RetailStockHint> alternateHints;

  /// True when [availableByProduct] reflects a successful stock load.
  final bool stockLoaded;

  /// True while availability is being refreshed. Checkout waits for it.
  final bool stockLoading;

  /// Non-blocking stock load failure; the server stays authoritative.
  final String? stockError;

  final bool busy;
  final String? error;
  final String? traceId;

  bool get isEmpty => lines.isEmpty;

  String get total => retailCartTotal(lines);

  bool get hasValidPrices => lines.every((line) => line.hasValidPrice);

  /// Cart lines exceeding the known warehouse availability.
  List<RetailStockShortage> get stockShortages {
    final selected = warehouse;
    if (!stockLoaded || selected == null) return const <RetailStockShortage>[];
    final shortages = <RetailStockShortage>[];
    for (final line in lines) {
      final available = availableByProduct[line.productId] ?? '0';
      final comparison = DecimalMath.compare(line.quantity, available);
      if (comparison != null && comparison > 0) {
        shortages.add(
          RetailStockShortage(
            line: line,
            available: available,
            warehouseName: selected.name,
          ),
        );
      }
    }
    return List<RetailStockShortage>.unmodifiable(shortages);
  }

  bool get hasStockShortage => stockShortages.isNotEmpty;

  bool get canCheckout =>
      !busy &&
      !stockLoading &&
      lines.isNotEmpty &&
      warehouse != null &&
      hasValidPrices &&
      !hasStockShortage;

  RetailCashierState copyWith({
    List<RetailCartLine>? lines,
    String? paymentMethod,
    NameRef? warehouse,
    bool clearWarehouse = false,
    bool? warehouseLoading,
    String? warehouseError,
    bool clearWarehouseError = false,
    Map<String, String>? availableByProduct,
    Map<String, RetailStockHint>? alternateHints,
    bool clearStock = false,
    bool? stockLoaded,
    bool? stockLoading,
    String? stockError,
    bool clearStockError = false,
    bool? busy,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return RetailCashierState(
      lines: lines ?? this.lines,
      paymentMethod: paymentMethod ?? this.paymentMethod,
      warehouse: clearWarehouse ? null : warehouse ?? this.warehouse,
      warehouseLoading: warehouseLoading ?? this.warehouseLoading,
      warehouseError: clearWarehouseError
          ? null
          : warehouseError ?? this.warehouseError,
      availableByProduct: clearStock
          ? const <String, String>{}
          : availableByProduct ?? this.availableByProduct,
      alternateHints: clearStock
          ? const <String, RetailStockHint>{}
          : alternateHints ?? this.alternateHints,
      stockLoaded: clearStock ? false : stockLoaded ?? this.stockLoaded,
      stockLoading: stockLoading ?? this.stockLoading,
      stockError: clearStockError ? null : stockError ?? this.stockError,
      busy: busy ?? this.busy,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

@immutable
class RetailCheckoutOutcome {
  const RetailCheckoutOutcome._({
    required this.ok,
    required this.message,
    this.document,
    this.approved = false,
    this.traceId,
  });

  const RetailCheckoutOutcome.success({
    required DocumentDetail document,
    required bool approved,
    required String message,
  }) : this._(
         ok: true,
         message: message,
         document: document,
         approved: approved,
       );

  const RetailCheckoutOutcome.failure(String message, {String? traceId})
    : this._(ok: false, message: message, traceId: traceId);

  final bool ok;
  final String message;
  final DocumentDetail? document;
  final bool approved;
  final String? traceId;
}

class RetailCashierController extends Notifier<RetailCashierState> {
  bool _disposed = false;
  int _lineSeq = 0;
  int _stockRequestId = 0;
  String _stockSignature = '';
  bool _stockRefreshScheduled = false;

  @override
  RetailCashierState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(loadDefaultWarehouse);
    return const RetailCashierState(warehouseLoading: true);
  }

  MasterDataRepository get _masterData =>
      ref.read(masterDataRepositoryProvider);
  DocumentsRepository get _documents => ref.read(documentsRepositoryProvider);
  InventoryRepository get _inventory => ref.read(inventoryRepositoryProvider);

  /// Coalesces line/warehouse mutations into a single availability refresh.
  void _scheduleStockRefresh() {
    // Invalidate any in-flight response for the previous cart/warehouse.
    _stockRequestId += 1;
    if (_stockRefreshScheduled) return;
    _stockRefreshScheduled = true;
    Future<void>.microtask(() {
      _stockRefreshScheduled = false;
      if (_disposed) return;
      _loadStock();
    });
  }

  /// Reloads warehouse availability for every distinct cart product.
  ///
  /// One request per distinct product (not per cart row); SKU rows are summed
  /// per product. When the selected warehouse is empty for a product, one extra
  /// product-wide query looks for another warehouse that can serve it.
  Future<void> refreshAvailability() => _loadStock(force: true);

  Future<void> _loadStock({bool force = false}) async {
    if (_disposed) return;
    final selected = state.warehouse;
    final productIds =
        state.lines
            .map((line) => line.productId)
            .where((id) => id.isNotEmpty)
            .toSet()
            .toList(growable: false)
          ..sort();
    if (selected == null || productIds.isEmpty) {
      _stockSignature = '';
      state = state.copyWith(
        clearStock: true,
        stockLoading: false,
        clearStockError: true,
      );
      return;
    }

    final signature = '${selected.id}|${productIds.join(',')}';
    if (!force && signature == _stockSignature) return;
    _stockSignature = signature;
    final requestId = ++_stockRequestId;
    state = state.copyWith(stockLoading: true, clearStockError: true);
    try {
      final pages = await Future.wait(
        productIds.map(
          (productId) => _inventory.listStock(
            warehouseId: selected.id,
            productId: productId,
            pageSize: 200,
          ),
        ),
      );
      if (_disposed || requestId != _stockRequestId) return;

      final available = <String, String>{};
      final zeroProducts = <String>[];
      for (var index = 0; index < productIds.length; index++) {
        final quantity = _sumQuantity(pages[index]);
        available[productIds[index]] = quantity;
        if (DecimalMath.isZero(quantity)) zeroProducts.add(productIds[index]);
      }

      final hints = <String, RetailStockHint>{};
      if (zeroProducts.isNotEmpty) {
        final alternates = await Future.wait(
          zeroProducts.map(
            (productId) =>
                _inventory.listStock(productId: productId, pageSize: 200),
          ),
        );
        if (_disposed || requestId != _stockRequestId) return;
        for (var index = 0; index < zeroProducts.length; index++) {
          final hint = _bestAlternate(alternates[index], selected.id);
          if (hint != null) hints[zeroProducts[index]] = hint;
        }
      }

      final names = <String, String>{
        for (final line in state.lines) line.productId: line.productName,
      };
      state = state.copyWith(
        availableByProduct: Map<String, String>.unmodifiable(available),
        alternateHints:
            Map<String, RetailStockHint>.unmodifiable(<String, RetailStockHint>{
              for (final entry in hints.entries)
                entry.key: RetailStockHint(
                  productId: entry.key,
                  productName: names[entry.key] ?? entry.value.productName,
                  warehouseName: entry.value.warehouseName,
                  quantity: entry.value.quantity,
                ),
            }),
        stockLoaded: true,
        stockLoading: false,
        clearStockError: true,
      );
    } on ApiException catch (error) {
      if (_disposed || requestId != _stockRequestId) return;
      _stockSignature = '';
      state = state.copyWith(
        clearStock: true,
        stockLoading: false,
        stockError: '库存可用量加载失败：${error.message}',
      );
    } on Exception catch (error) {
      if (_disposed || requestId != _stockRequestId) return;
      _stockSignature = '';
      state = state.copyWith(
        clearStock: true,
        stockLoading: false,
        stockError: '库存可用量加载失败：$error',
      );
    }
  }

  String _sumQuantity(PageResult<StockItem> page) {
    return DecimalMath.sum(page.items.map((item) => item.quantity));
  }

  /// Picks the warehouse (other than [excludeWarehouseId]) with the most stock.
  RetailStockHint? _bestAlternate(
    PageResult<StockItem> page,
    String excludeWarehouseId,
  ) {
    final byWarehouse = <String, ({String name, String quantity})>{};
    for (final item in page.items) {
      if (item.warehouseId == excludeWarehouseId) continue;
      final previous = byWarehouse[item.warehouseId];
      byWarehouse[item.warehouseId] = (
        name: item.warehouseName,
        quantity: DecimalMath.add(previous?.quantity, item.quantity),
      );
    }
    ({String name, String quantity})? best;
    for (final entry in byWarehouse.values) {
      if (!DecimalMath.isPositive(entry.quantity)) continue;
      final comparison = best == null
          ? 1
          : DecimalMath.compare(entry.quantity, best.quantity) ?? 0;
      if (comparison > 0) best = entry;
    }
    if (best == null) return null;
    return RetailStockHint(
      productId: page.items.first.productId,
      productName: page.items.first.productName,
      warehouseName: best.name.isEmpty ? '其他仓库' : best.name,
      quantity: best.quantity,
    );
  }

  Future<void> loadDefaultWarehouse() async {
    if (_disposed) return;
    state = state.copyWith(warehouseLoading: true, clearWarehouseError: true);
    try {
      final warehouses = await _masterData.listWarehouses();
      if (_disposed) return;
      if (state.warehouse != null) {
        // The cashier picked a warehouse while the default was loading.
        state = state.copyWith(
          warehouseLoading: false,
          clearWarehouseError: true,
        );
        return;
      }
      final candidates = warehouses.items
          .where((warehouse) => warehouse.enabled)
          .toList(growable: false);
      final selected = candidates.isEmpty
          ? null
          : candidates.firstWhere(
              (warehouse) => warehouse.isDefault,
              orElse: () => candidates.first,
            );
      if (selected == null) {
        state = state.copyWith(
          warehouseLoading: false,
          warehouseError: '没有可用仓库，请先在主数据中启用仓库',
        );
        return;
      }
      state = state.copyWith(
        warehouse: NameRef(id: selected.id, name: selected.name),
        warehouseLoading: false,
        clearWarehouseError: true,
        clearStock: true,
      );
      _scheduleStockRefresh();
    } on ApiException catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        warehouseLoading: false,
        warehouseError: error.message,
      );
    } on Exception catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        warehouseLoading: false,
        warehouseError: error.toString(),
      );
    }
  }

  void setWarehouse(Warehouse warehouse) {
    if (state.warehouse?.id == warehouse.id) return;
    state = state.copyWith(
      warehouse: NameRef(id: warehouse.id, name: warehouse.name),
      clearWarehouseError: true,
      // Availability belongs to the previous warehouse; never reuse it.
      clearStock: true,
      clearStockError: true,
    );
    _scheduleStockRefresh();
  }

  void setPaymentMethod(String method) {
    final normalized = RetailPaymentMethods.normalize(method);
    if (normalized.isEmpty) return;
    state = state.copyWith(paymentMethod: normalized, clearError: true);
  }

  void addProduct(Product product) {
    if (state.busy) return;
    final existingIndex = state.lines.indexWhere(
      (line) =>
          line.productId == product.id && line.skuId == product.defaultSkuId,
    );
    if (existingIndex >= 0) {
      final existing = state.lines[existingIndex];
      final updated = existing.copyWith(
        quantity: DecimalMath.add(existing.quantity, '1'),
      );
      final lines = <RetailCartLine>[...state.lines];
      lines[existingIndex] = updated;
      state = state.copyWith(lines: lines, clearError: true);
      _scheduleStockRefresh();
      return;
    }
    final line = RetailCartLine.fromProduct(
      product,
      key: 'retail:${product.id}:${_lineSeq++}',
    );
    state = state.copyWith(
      lines: <RetailCartLine>[...state.lines, line],
      clearError: true,
    );
    _scheduleStockRefresh();
  }

  void incrementQuantity(String key) {
    _updateLine(
      key,
      (line) => line.copyWith(quantity: DecimalMath.add(line.quantity, '1')),
    );
  }

  void decrementQuantity(String key) {
    _updateLine(key, (line) {
      final next = DecimalMath.subtract(line.quantity, '1');
      if (next.isEmpty || !DecimalMath.isPositive(next)) return line;
      return line.copyWith(quantity: next);
    });
  }

  void updateLineAmounts(
    String key, {
    required String quantity,
    required String unitPrice,
  }) {
    _updateLine(
      key,
      (line) => line.copyWith(quantity: quantity, unitPrice: unitPrice),
    );
  }

  void _updateLine(
    String key,
    RetailCartLine Function(RetailCartLine line) transform,
  ) {
    final index = state.lines.indexWhere((line) => line.key == key);
    if (index < 0) return;
    final lines = <RetailCartLine>[...state.lines];
    lines[index] = transform(lines[index]);
    state = state.copyWith(lines: lines, clearError: true);
  }

  void removeLine(String key) {
    state = state.copyWith(
      lines: state.lines
          .where((line) => line.key != key)
          .toList(growable: false),
      clearError: true,
    );
    _scheduleStockRefresh();
  }

  void clearCart() {
    state = state.copyWith(lines: const <RetailCartLine>[], clearError: true);
    _scheduleStockRefresh();
  }

  /// Creates a `RETAIL_SALE`, submits it, and approves it when the account has
  /// `sales.retail_sale.approve`. The server remains authoritative for stock
  /// deduction and payment status.
  Future<RetailCheckoutOutcome> checkout({required bool canApprove}) async {
    if (state.busy) {
      return const RetailCheckoutOutcome.failure('正在处理，请稍候');
    }
    final validation = _validate();
    if (validation != null) {
      state = state.copyWith(error: validation);
      return RetailCheckoutOutcome.failure(validation);
    }

    state = state.copyWith(busy: true, clearError: true);
    final payload = DocumentPayload(
      docType: DocumentTypes.retailSale,
      docDate: DateFmt.formatDocDate(DateTime.now()),
      warehouseId: state.warehouse?.id ?? '',
      paymentMethod: state.paymentMethod,
      lines: state.lines.map((line) => line.toInput()).toList(growable: false),
    );

    DocumentDetail created;
    try {
      created = await _documents.createDocument(payload);
    } on ApiException catch (error) {
      return _failure(error);
    } on Exception catch (error) {
      return _failureMessage(error.toString());
    }
    if (_disposed) return const RetailCheckoutOutcome.failure('页面已关闭');

    DocumentDetail submitted;
    try {
      submitted = await _documents.submit(created.id);
    } on ApiException catch (error) {
      return _failure(error, prefix: '已创建草稿 ${created.docNo}，提交失败：');
    } on Exception catch (error) {
      return _failureMessage('已创建草稿 ${created.docNo}，提交失败：$error');
    }
    if (_disposed) return const RetailCheckoutOutcome.failure('页面已关闭');

    if (!canApprove) {
      state = state.copyWith(
        lines: const <RetailCartLine>[],
        busy: false,
        clearError: true,
        clearStock: true,
      );
      return RetailCheckoutOutcome.success(
        document: submitted,
        approved: false,
        message: '已提交 ${submitted.docNo}，等待审核后扣减库存',
      );
    }

    DocumentDetail approved;
    try {
      approved = await _documents.approve(submitted.id);
    } on ApiException catch (error) {
      return _failure(error, prefix: '已提交 ${submitted.docNo}，审核失败：');
    } on Exception catch (error) {
      return _failureMessage('已提交 ${submitted.docNo}，审核失败：$error');
    }
    if (_disposed) return const RetailCheckoutOutcome.failure('页面已关闭');

    state = state.copyWith(
      lines: const <RetailCartLine>[],
      busy: false,
      clearError: true,
      clearStock: true,
    );
    return RetailCheckoutOutcome.success(
      document: approved,
      approved: true,
      message: '收款完成 ${approved.docNo}',
    );
  }

  String? _validate() {
    if (state.warehouse == null) return '请选择门店仓库';
    if (state.lines.isEmpty) return '请先添加商品';
    for (var index = 0; index < state.lines.length; index++) {
      final line = state.lines[index];
      if (!DecimalMath.isPositive(line.quantity)) {
        return '第 ${index + 1} 行数量必须大于 0';
      }
      if (!DecimalMath.isPositive(line.unitPrice)) {
        return '第 ${index + 1} 行单价必须大于 0';
      }
    }
    if (state.stockLoading) return '正在检查库存，请稍候';
    final shortages = state.stockShortages;
    if (shortages.isNotEmpty) return shortages.first.message;
    return null;
  }

  RetailCheckoutOutcome _failure(ApiException error, {String prefix = ''}) {
    final message = '${prefix.isEmpty ? '' : prefix}${error.message}';
    state = state.copyWith(busy: false, error: message, traceId: error.traceId);
    return RetailCheckoutOutcome.failure(message, traceId: error.traceId);
  }

  RetailCheckoutOutcome _failureMessage(String message) {
    state = state.copyWith(busy: false, error: message);
    return RetailCheckoutOutcome.failure(message);
  }
}

final retailCashierControllerProvider =
    NotifierProvider.autoDispose<RetailCashierController, RetailCashierState>(
      RetailCashierController.new,
    );
