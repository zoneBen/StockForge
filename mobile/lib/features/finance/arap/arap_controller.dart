import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_error.dart';
import '../../../data/models/finance.dart';
import '../../../data/repositories/finance_repository.dart';

@immutable
class ArapState {
  const ArapState({
    this.family = FinanceFamilies.ar,
    this.bills = const <FinanceBill>[],
    this.totals = const FinanceArapTotals(),
    this.aging,
    this.partner,
    this.from,
    this.to,
    this.loading = false,
    this.loadingMore = false,
    this.agingLoading = false,
    this.page = 1,
    this.pageSize = 20,
    this.total = 0,
    this.error,
    this.traceId,
  });

  final String family;
  final List<FinanceBill> bills;
  final FinanceArapTotals totals;
  final FinanceAgingResult? aging;
  final FinanceRef? partner;
  final String? from;
  final String? to;
  final bool loading;
  final bool loadingMore;
  final bool agingLoading;
  final int page;
  final int pageSize;
  final int total;
  final String? error;
  final String? traceId;

  bool get hasMore => bills.length < total;

  ArapState copyWith({
    String? family,
    List<FinanceBill>? bills,
    FinanceArapTotals? totals,
    FinanceAgingResult? aging,
    bool clearAging = false,
    FinanceRef? partner,
    bool clearPartner = false,
    String? from,
    String? to,
    bool clearFrom = false,
    bool clearTo = false,
    bool? loading,
    bool? loadingMore,
    bool? agingLoading,
    int? page,
    int? pageSize,
    int? total,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return ArapState(
      family: family ?? this.family,
      bills: bills ?? this.bills,
      totals: totals ?? this.totals,
      aging: clearAging ? null : aging ?? this.aging,
      partner: clearPartner ? null : partner ?? this.partner,
      from: clearFrom ? null : from ?? this.from,
      to: clearTo ? null : to ?? this.to,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      agingLoading: agingLoading ?? this.agingLoading,
      page: page ?? this.page,
      pageSize: pageSize ?? this.pageSize,
      total: total ?? this.total,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

class ArapController extends Notifier<ArapState> {
  bool _disposed = false;

  @override
  ArapState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refreshAll);
    return const ArapState(loading: true, agingLoading: true);
  }

  FinanceRepository get _repository => ref.read(financeRepositoryProvider);

  Future<void> setFamily(String family) async {
    if (family == state.family) return;
    state = state.copyWith(
      family: family,
      bills: const <FinanceBill>[],
      total: 0,
      clearAging: true,
    );
    await refreshAll();
  }

  Future<void> setPartner(FinanceRef? partner) async {
    state = state.copyWith(
      partner: partner,
      clearPartner: partner == null,
      bills: const <FinanceBill>[],
      total: 0,
    );
    await refreshAll();
  }

  Future<void> setRange({String? from, String? to}) async {
    state = state.copyWith(
      from: from,
      to: to,
      clearFrom: from == null,
      clearTo: to == null,
    );
    await refresh();
  }

  Future<void> refreshAll() async {
    await Future.wait<void>([refresh(), refreshAging()]);
  }

  Future<void> refresh() async {
    if (_disposed) return;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final result = await _repository.listArap(
        type: state.family,
        partnerId: state.partner?.id,
        from: state.from,
        to: state.to,
        page: 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        bills: result.rows,
        totals: result.totals,
        page: result.page,
        total: result.total,
        loading: false,
        traceId: result.traceId,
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

  Future<void> refreshAging() async {
    if (_disposed) return;
    state = state.copyWith(agingLoading: true);
    try {
      final aging = await _repository.aging(
        type: state.family,
        partnerId: state.partner?.id,
      );
      if (_disposed) return;
      state = state.copyWith(aging: aging, agingLoading: false);
    } on ApiException catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        agingLoading: false,
        error: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (_disposed) return;
      state = state.copyWith(agingLoading: false, error: error.toString());
    }
  }

  Future<void> loadMore() async {
    if (_disposed || state.loading || state.loadingMore || !state.hasMore) {
      return;
    }
    state = state.copyWith(loadingMore: true, clearError: true);
    try {
      final result = await _repository.listArap(
        type: state.family,
        partnerId: state.partner?.id,
        from: state.from,
        to: state.to,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        bills: <FinanceBill>[...state.bills, ...result.rows],
        totals: result.totals,
        page: result.page,
        total: result.total,
        loadingMore: false,
        traceId: result.traceId,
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

final arapControllerProvider =
    NotifierProvider.autoDispose<ArapController, ArapState>(ArapController.new);
