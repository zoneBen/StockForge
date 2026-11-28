import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_error.dart';
import '../../core/utils/date_utils.dart';
import '../../core/utils/decimal_math.dart';
import '../../data/models/document.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/master_data.dart';
import '../../data/models/retail.dart';
import '../../data/repositories/documents_repository.dart';
import '../../data/repositories/masterdata_repository.dart';
import 'retail_cart.dart';

@immutable
class RetailCashierState {
  const RetailCashierState({
    this.lines = const <RetailCartLine>[],
    this.paymentMethod = RetailPaymentMethods.cash,
    this.warehouse,
    this.warehouseLoading = false,
    this.warehouseError,
    this.busy = false,
    this.error,
    this.traceId,
  });

  final List<RetailCartLine> lines;
  final String paymentMethod;
  final NameRef? warehouse;
  final bool warehouseLoading;
  final String? warehouseError;
  final bool busy;
  final String? error;
  final String? traceId;

  bool get isEmpty => lines.isEmpty;

  String get total => retailCartTotal(lines);

  bool get hasValidPrices => lines.every((line) => line.hasValidPrice);

  bool get canCheckout =>
      !busy && lines.isNotEmpty && warehouse != null && hasValidPrices;

  RetailCashierState copyWith({
    List<RetailCartLine>? lines,
    String? paymentMethod,
    NameRef? warehouse,
    bool clearWarehouse = false,
    bool? warehouseLoading,
    String? warehouseError,
    bool clearWarehouseError = false,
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

  @override
  RetailCashierState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(loadDefaultWarehouse);
    return const RetailCashierState(warehouseLoading: true);
  }

  MasterDataRepository get _masterData =>
      ref.read(masterDataRepositoryProvider);
  DocumentsRepository get _documents => ref.read(documentsRepositoryProvider);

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
      );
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
    state = state.copyWith(
      warehouse: NameRef(id: warehouse.id, name: warehouse.name),
      clearWarehouseError: true,
    );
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
  }

  void clearCart() {
    state = state.copyWith(lines: const <RetailCartLine>[], clearError: true);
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
