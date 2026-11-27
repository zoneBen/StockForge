import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_error.dart';
import '../../data/models/stock.dart';
import '../../data/repositories/inventory_repository.dart';

@immutable
class InventoryFilter {
  const InventoryFilter({
    this.productId = '',
    this.productLabel = '',
    this.warehouseId = '',
    this.warehouseLabel = '',
  });

  final String productId;
  final String productLabel;
  final String warehouseId;
  final String warehouseLabel;

  bool get hasProduct => productId.isNotEmpty;
  bool get hasWarehouse => warehouseId.isNotEmpty;

  InventoryFilter withProduct(String id, String label) {
    return InventoryFilter(
      productId: id,
      productLabel: label,
      warehouseId: warehouseId,
      warehouseLabel: warehouseLabel,
    );
  }

  InventoryFilter withWarehouse(String id, String label) {
    return InventoryFilter(
      productId: productId,
      productLabel: productLabel,
      warehouseId: id,
      warehouseLabel: label,
    );
  }

  InventoryFilter clearProduct() {
    return InventoryFilter(
      warehouseId: warehouseId,
      warehouseLabel: warehouseLabel,
    );
  }

  InventoryFilter clearWarehouse() {
    return InventoryFilter(productId: productId, productLabel: productLabel);
  }
}

@immutable
class StockListState {
  const StockListState({
    this.items = const <StockItem>[],
    this.loading = false,
    this.loadingMore = false,
    this.filter = const InventoryFilter(),
    this.page = 1,
    this.pageSize = 20,
    this.total = 0,
    this.error,
    this.traceId,
  });

  final List<StockItem> items;
  final bool loading;
  final bool loadingMore;
  final InventoryFilter filter;
  final int page;
  final int pageSize;
  final int total;
  final String? error;
  final String? traceId;

  bool get hasMore => items.length < total;

  StockListState copyWith({
    List<StockItem>? items,
    bool? loading,
    bool? loadingMore,
    InventoryFilter? filter,
    int? page,
    int? total,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return StockListState(
      items: items ?? this.items,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      filter: filter ?? this.filter,
      page: page ?? this.page,
      pageSize: pageSize,
      total: total ?? this.total,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

class StockListController extends Notifier<StockListState> {
  bool _disposed = false;

  @override
  StockListState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refresh);
    return const StockListState(loading: true);
  }

  InventoryRepository get _repository => ref.read(inventoryRepositoryProvider);

  Future<void> setFilter(InventoryFilter filter) async {
    state = state.copyWith(filter: filter);
    await refresh();
  }

  Future<void> refresh() async {
    if (_disposed) return;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final page = await _repository.listStock(
        productId: state.filter.productId,
        warehouseId: state.filter.warehouseId,
        page: 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: page.items,
        page: page.page,
        total: page.total,
        loading: false,
        traceId: page.traceId,
        clearError: true,
      );
    } on ApiException catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        loading: false,
        error: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (_disposed) return;
      state = state.copyWith(loading: false, error: error.toString());
    }
  }

  Future<void> loadMore() async {
    if (_disposed || state.loading || state.loadingMore || !state.hasMore) {
      return;
    }
    state = state.copyWith(loadingMore: true, clearError: true);
    try {
      final page = await _repository.listStock(
        productId: state.filter.productId,
        warehouseId: state.filter.warehouseId,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: <StockItem>[...state.items, ...page.items],
        page: page.page,
        total: page.total,
        loadingMore: false,
        traceId: page.traceId,
      );
    } on ApiException catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        loadingMore: false,
        error: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (_disposed) return;
      state = state.copyWith(loadingMore: false, error: error.toString());
    }
  }
}

@immutable
class LedgerListState {
  const LedgerListState({
    this.items = const <LedgerEntry>[],
    this.loading = false,
    this.loadingMore = false,
    this.filter = const InventoryFilter(),
    this.page = 1,
    this.pageSize = 20,
    this.total = 0,
    this.error,
    this.traceId,
  });

  final List<LedgerEntry> items;
  final bool loading;
  final bool loadingMore;
  final InventoryFilter filter;
  final int page;
  final int pageSize;
  final int total;
  final String? error;
  final String? traceId;

  bool get hasMore => items.length < total;

  LedgerListState copyWith({
    List<LedgerEntry>? items,
    bool? loading,
    bool? loadingMore,
    InventoryFilter? filter,
    int? page,
    int? total,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return LedgerListState(
      items: items ?? this.items,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      filter: filter ?? this.filter,
      page: page ?? this.page,
      pageSize: pageSize,
      total: total ?? this.total,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

class LedgerListController extends Notifier<LedgerListState> {
  bool _disposed = false;

  @override
  LedgerListState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refresh);
    return const LedgerListState(loading: true);
  }

  InventoryRepository get _repository => ref.read(inventoryRepositoryProvider);

  Future<void> setFilter(InventoryFilter filter) async {
    state = state.copyWith(filter: filter);
    await refresh();
  }

  Future<void> refresh() async {
    if (_disposed) return;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final page = await _repository.listLedger(
        productId: state.filter.productId,
        warehouseId: state.filter.warehouseId,
        page: 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: page.items,
        page: page.page,
        total: page.total,
        loading: false,
        traceId: page.traceId,
        clearError: true,
      );
    } on ApiException catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        loading: false,
        error: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (_disposed) return;
      state = state.copyWith(loading: false, error: error.toString());
    }
  }

  Future<void> loadMore() async {
    if (_disposed || state.loading || state.loadingMore || !state.hasMore) {
      return;
    }
    state = state.copyWith(loadingMore: true, clearError: true);
    try {
      final page = await _repository.listLedger(
        productId: state.filter.productId,
        warehouseId: state.filter.warehouseId,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: <LedgerEntry>[...state.items, ...page.items],
        page: page.page,
        total: page.total,
        loadingMore: false,
        traceId: page.traceId,
      );
    } on ApiException catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        loadingMore: false,
        error: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (_disposed) return;
      state = state.copyWith(loadingMore: false, error: error.toString());
    }
  }
}

final stockListControllerProvider =
    NotifierProvider.autoDispose<StockListController, StockListState>(
      StockListController.new,
    );

final ledgerListControllerProvider =
    NotifierProvider.autoDispose<LedgerListController, LedgerListState>(
      LedgerListController.new,
    );
