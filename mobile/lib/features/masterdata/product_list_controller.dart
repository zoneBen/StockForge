import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_error.dart';
import '../../data/models/master_data.dart';
import '../../data/repositories/masterdata_repository.dart';

@immutable
class ProductListState {
  const ProductListState({
    this.items = const <Product>[],
    this.loading = false,
    this.loadingMore = false,
    this.query = '',
    this.page = 1,
    this.pageSize = 20,
    this.total = 0,
    this.error,
    this.traceId,
  });

  final List<Product> items;
  final bool loading;
  final bool loadingMore;
  final String query;
  final int page;
  final int pageSize;
  final int total;
  final String? error;
  final String? traceId;

  bool get hasMore => items.length < total;

  ProductListState copyWith({
    List<Product>? items,
    bool? loading,
    bool? loadingMore,
    String? query,
    int? page,
    int? pageSize,
    int? total,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return ProductListState(
      items: items ?? this.items,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      query: query ?? this.query,
      page: page ?? this.page,
      pageSize: pageSize ?? this.pageSize,
      total: total ?? this.total,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

class ProductListController extends Notifier<ProductListState> {
  @override
  ProductListState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refresh);
    return const ProductListState(loading: true);
  }

  bool _disposed = false;

  MasterDataRepository get _repository =>
      ref.read(masterDataRepositoryProvider);

  Future<void> setQuery(String query) async {
    state = state.copyWith(query: query);
    await refresh();
  }

  Future<void> refresh() async {
    if (_disposed) return;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final page = await _repository.listProducts(
        q: state.query,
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
      final page = await _repository.listProducts(
        q: state.query,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: <Product>[...state.items, ...page.items],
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

final productListControllerProvider =
    NotifierProvider.autoDispose<ProductListController, ProductListState>(
      ProductListController.new,
    );
