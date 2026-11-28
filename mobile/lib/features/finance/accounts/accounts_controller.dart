import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_error.dart';
import '../../../data/models/finance.dart';
import '../../../data/repositories/finance_repository.dart';

@immutable
class AccountsState {
  const AccountsState({
    this.items = const <FinanceAccount>[],
    this.loading = false,
    this.loadingMore = false,
    this.saving = false,
    this.query = '',
    this.accountType = '',
    this.enabled,
    this.page = 1,
    this.pageSize = 30,
    this.total = 0,
    this.error,
    this.traceId,
  });

  final List<FinanceAccount> items;
  final bool loading;
  final bool loadingMore;
  final bool saving;
  final String query;
  final String accountType;
  final bool? enabled;
  final int page;
  final int pageSize;
  final int total;
  final String? error;
  final String? traceId;

  bool get hasMore => items.length < total;

  AccountsState copyWith({
    List<FinanceAccount>? items,
    bool? loading,
    bool? loadingMore,
    bool? saving,
    String? query,
    String? accountType,
    bool? enabled,
    bool clearEnabled = false,
    int? page,
    int? pageSize,
    int? total,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return AccountsState(
      items: items ?? this.items,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      saving: saving ?? this.saving,
      query: query ?? this.query,
      accountType: accountType ?? this.accountType,
      enabled: clearEnabled ? null : enabled ?? this.enabled,
      page: page ?? this.page,
      pageSize: pageSize ?? this.pageSize,
      total: total ?? this.total,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

class AccountsController extends Notifier<AccountsState> {
  bool _disposed = false;

  @override
  AccountsState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refresh);
    return const AccountsState(loading: true);
  }

  FinanceRepository get _repository => ref.read(financeRepositoryProvider);

  Future<void> setQuery(String query) async {
    state = state.copyWith(query: query);
    await refresh();
  }

  Future<void> setAccountType(String type) async {
    state = state.copyWith(accountType: type);
    await refresh();
  }

  Future<void> setEnabled(bool? enabled) async {
    state = enabled == null
        ? state.copyWith(clearEnabled: true)
        : state.copyWith(enabled: enabled);
    await refresh();
  }

  Future<void> refresh() async {
    if (_disposed) return;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final page = await _repository.listAccounts(
        q: state.query,
        accountType: state.accountType,
        enabled: state.enabled,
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
      final page = await _repository.listAccounts(
        q: state.query,
        accountType: state.accountType,
        enabled: state.enabled,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: <FinanceAccount>[...state.items, ...page.items],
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

  /// Returns null on success or a user-facing error message.
  Future<String?> createAccount(FinanceAccountPayload payload) async {
    state = state.copyWith(saving: true, clearError: true);
    try {
      await _repository.createAccount(payload);
      if (_disposed) return null;
      state = state.copyWith(saving: false);
      await refresh();
      return null;
    } on ApiException catch (error) {
      if (!_disposed) {
        state = state.copyWith(
          saving: false,
          error: error.message,
          traceId: error.traceId,
        );
      }
      return error.message;
    } on Exception catch (error) {
      if (!_disposed) state = state.copyWith(saving: false);
      return error.toString();
    }
  }

  /// Returns null on success or a user-facing error message.
  Future<String?> updateAccount(
    String id,
    FinanceAccountPayload payload,
  ) async {
    state = state.copyWith(saving: true, clearError: true);
    try {
      await _repository.updateAccount(id, payload);
      if (_disposed) return null;
      state = state.copyWith(saving: false);
      await refresh();
      return null;
    } on ApiException catch (error) {
      if (!_disposed) {
        state = state.copyWith(
          saving: false,
          error: error.message,
          traceId: error.traceId,
        );
      }
      return error.message;
    } on Exception catch (error) {
      if (!_disposed) state = state.copyWith(saving: false);
      return error.toString();
    }
  }
}

final accountsControllerProvider =
    NotifierProvider.autoDispose<AccountsController, AccountsState>(
      AccountsController.new,
    );
