import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_error.dart';
import '../../../data/models/finance.dart';
import '../../../data/repositories/finance_repository.dart';

@immutable
class AccountLedgerState {
  const AccountLedgerState({
    this.account,
    this.items = const <FinanceLedgerRow>[],
    this.from,
    this.to,
    this.loading = false,
    this.loadingMore = false,
    this.page = 1,
    this.pageSize = 30,
    this.total = 0,
    this.error,
    this.traceId,
  });

  final FinanceAccount? account;
  final List<FinanceLedgerRow> items;
  final String? from;
  final String? to;
  final bool loading;
  final bool loadingMore;
  final int page;
  final int pageSize;
  final int total;
  final String? error;
  final String? traceId;

  bool get hasMore => items.length < total;

  AccountLedgerState copyWith({
    FinanceAccount? account,
    List<FinanceLedgerRow>? items,
    String? from,
    String? to,
    bool clearFrom = false,
    bool clearTo = false,
    bool? loading,
    bool? loadingMore,
    int? page,
    int? pageSize,
    int? total,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return AccountLedgerState(
      account: account ?? this.account,
      items: items ?? this.items,
      from: clearFrom ? null : from ?? this.from,
      to: clearTo ? null : to ?? this.to,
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

class AccountLedgerController extends Notifier<AccountLedgerState> {
  AccountLedgerController(this.accountId);

  final String accountId;
  bool _disposed = false;

  @override
  AccountLedgerState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refresh);
    return const AccountLedgerState(loading: true);
  }

  FinanceRepository get _repository => ref.read(financeRepositoryProvider);

  Future<void> setRange({String? from, String? to}) async {
    state = state.copyWith(
      from: from,
      to: to,
      clearFrom: from == null,
      clearTo: to == null,
    );
    await refresh();
  }

  Future<void> refresh() async {
    if (_disposed) return;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final account = await _repository.getAccount(accountId);
      final page = await _repository.accountLedger(
        accountId,
        from: state.from,
        to: state.to,
        page: 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        account: account,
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
      final page = await _repository.accountLedger(
        accountId,
        from: state.from,
        to: state.to,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: <FinanceLedgerRow>[...state.items, ...page.items],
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

final accountLedgerControllerProvider = NotifierProvider.autoDispose
    .family<AccountLedgerController, AccountLedgerState, String>(
      AccountLedgerController.new,
    );
