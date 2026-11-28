import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_error.dart';
import '../../../data/models/finance.dart';
import '../../../data/repositories/finance_repository.dart';

@immutable
class PaymentsState {
  const PaymentsState({
    this.paymentType = FinanceTypes.receipt,
    this.items = const <FinancePaymentSummary>[],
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

  final String paymentType;
  final List<FinancePaymentSummary> items;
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

  PaymentsState copyWith({
    String? paymentType,
    List<FinancePaymentSummary>? items,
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
    return PaymentsState(
      paymentType: paymentType ?? this.paymentType,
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

class PaymentsController extends Notifier<PaymentsState> {
  bool _disposed = false;

  @override
  PaymentsState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refresh);
    return const PaymentsState(loading: true);
  }

  FinanceRepository get _repository => ref.read(financeRepositoryProvider);

  Future<void> setType(String type) async {
    if (type == state.paymentType) return;
    state = state.copyWith(
      paymentType: type,
      items: const <FinancePaymentSummary>[],
      total: 0,
    );
    await refresh();
  }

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
      final page = await _repository.listPayments(
        paymentType: state.paymentType,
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
      final page = await _repository.listPayments(
        paymentType: state.paymentType,
        status: state.status.isEmpty ? null : state.status,
        q: state.query,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: <FinancePaymentSummary>[...state.items, ...page.items],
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

final paymentsControllerProvider =
    NotifierProvider.autoDispose<PaymentsController, PaymentsState>(
      PaymentsController.new,
    );
