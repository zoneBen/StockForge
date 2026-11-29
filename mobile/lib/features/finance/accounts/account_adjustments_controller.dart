import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_error.dart';
import '../../../data/models/account_adjustment.dart';
import '../../../data/repositories/finance_repository.dart';

@immutable
class AccountAdjustmentsState {
  const AccountAdjustmentsState({
    this.items = const <AccountAdjustment>[],
    this.loading = false,
    this.loadingMore = false,
    this.page = 1,
    this.pageSize = 20,
    this.total = 0,
    this.error,
    this.traceId,
  });

  final List<AccountAdjustment> items;
  final bool loading;
  final bool loadingMore;
  final int page;
  final int pageSize;
  final int total;
  final String? error;
  final String? traceId;

  bool get hasMore => items.length < total;

  AccountAdjustmentsState copyWith({
    List<AccountAdjustment>? items,
    bool? loading,
    bool? loadingMore,
    int? page,
    int? pageSize,
    int? total,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return AccountAdjustmentsState(
      items: items ?? this.items,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      page: page ?? this.page,
      pageSize: pageSize ?? this.pageSize,
      total: total ?? this.total,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

class AccountAdjustmentsController extends Notifier<AccountAdjustmentsState> {
  AccountAdjustmentsController(this.accountId);

  final String accountId;
  bool _disposed = false;

  @override
  AccountAdjustmentsState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refresh);
    return const AccountAdjustmentsState(loading: true);
  }

  FinanceRepository get _repository => ref.read(financeRepositoryProvider);

  Future<void> refresh() async {
    if (_disposed) return;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final page = await _repository.listAdjustments(
        accountId,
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
      final page = await _repository.listAdjustments(
        accountId,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: <AccountAdjustment>[...state.items, ...page.items],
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

final accountAdjustmentsControllerProvider = NotifierProvider.autoDispose
    .family<AccountAdjustmentsController, AccountAdjustmentsState, String>(
      AccountAdjustmentsController.new,
    );
