import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_error.dart';
import '../../data/models/document.dart';
import '../../data/repositories/documents_repository.dart';
import 'purchase_receipt_ui.dart';

@immutable
class PurchaseReceiptListState {
  const PurchaseReceiptListState({
    this.items = const <DocumentSummary>[],
    this.loading = false,
    this.loadingMore = false,
    this.query = '',
    this.status = '',
    this.page = 1,
    this.pageSize = 20,
    this.total = 0,
    this.error,
    this.traceId,
  });

  final List<DocumentSummary> items;
  final bool loading;
  final bool loadingMore;
  final String query;

  /// Empty means all statuses.
  final String status;
  final int page;
  final int pageSize;
  final int total;
  final String? error;
  final String? traceId;

  bool get hasMore => items.length < total;

  PurchaseReceiptListState copyWith({
    List<DocumentSummary>? items,
    bool? loading,
    bool? loadingMore,
    String? query,
    String? status,
    int? page,
    int? pageSize,
    int? total,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return PurchaseReceiptListState(
      items: items ?? this.items,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      query: query ?? this.query,
      status: status ?? this.status,
      page: page ?? this.page,
      pageSize: pageSize ?? this.pageSize,
      total: total ?? this.total,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

class PurchaseReceiptListController extends Notifier<PurchaseReceiptListState> {
  bool _disposed = false;

  @override
  PurchaseReceiptListState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refresh);
    return const PurchaseReceiptListState(loading: true);
  }

  DocumentsRepository get _repository => ref.read(documentsRepositoryProvider);

  Future<void> setQuery(String query) async {
    state = state.copyWith(query: query);
    await refresh();
  }

  Future<void> setStatus(String status) async {
    state = state.copyWith(status: status);
    await refresh();
  }

  Future<void> refresh() async {
    if (_disposed) return;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final page = await _repository.listDocuments(
        docType: PurchaseReceiptUi.docType,
        status: state.status.isEmpty ? null : state.status,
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
      final page = await _repository.listDocuments(
        docType: PurchaseReceiptUi.docType,
        status: state.status.isEmpty ? null : state.status,
        q: state.query,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: <DocumentSummary>[...state.items, ...page.items],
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

final purchaseReceiptListControllerProvider =
    NotifierProvider.autoDispose<
      PurchaseReceiptListController,
      PurchaseReceiptListState
    >(PurchaseReceiptListController.new);
