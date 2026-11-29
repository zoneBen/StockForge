import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_error.dart';
import '../../../data/models/partner_statement.dart';
import '../../../data/repositories/finance_repository.dart';

@immutable
class PartnerStatementsState {
  const PartnerStatementsState({
    this.partnerId,
    this.partnerName,
    this.period,
    this.status = '',
    this.items = const <PartnerStatementSummary>[],
    this.loading = false,
    this.loadingMore = false,
    this.ensuring = false,
    this.ensureMessage,
    this.page = 1,
    this.pageSize = 20,
    this.total = 0,
    this.error,
    this.traceId,
  });

  final String? partnerId;
  final String? partnerName;
  final String? period;
  final String status;
  final List<PartnerStatementSummary> items;
  final bool loading;
  final bool loadingMore;
  final bool ensuring;
  final String? ensureMessage;
  final int page;
  final int pageSize;
  final int total;
  final String? error;
  final String? traceId;

  bool get hasMore => items.length < total;

  PartnerStatementsState copyWith({
    String? partnerId,
    String? partnerName,
    bool clearPartner = false,
    String? period,
    bool clearPeriod = false,
    String? status,
    List<PartnerStatementSummary>? items,
    bool? loading,
    bool? loadingMore,
    bool? ensuring,
    String? ensureMessage,
    int? page,
    int? pageSize,
    int? total,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return PartnerStatementsState(
      partnerId: clearPartner ? null : partnerId ?? this.partnerId,
      partnerName: clearPartner ? null : partnerName ?? this.partnerName,
      period: clearPeriod ? null : period ?? this.period,
      status: status ?? this.status,
      items: items ?? this.items,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      ensuring: ensuring ?? this.ensuring,
      ensureMessage: ensureMessage ?? this.ensureMessage,
      page: page ?? this.page,
      pageSize: pageSize ?? this.pageSize,
      total: total ?? this.total,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

class PartnerStatementsController extends Notifier<PartnerStatementsState> {
  bool _disposed = false;
  bool _ensuredThisSession = false;

  @override
  PartnerStatementsState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(() => refresh(ensure: true));
    return const PartnerStatementsState(loading: true, ensuring: true);
  }

  FinanceRepository get _repository => ref.read(financeRepositoryProvider);

  Future<void> setPartner(String? partnerId, {String? name}) async {
    state = partnerId == null
        ? state.copyWith(clearPartner: true)
        : state.copyWith(partnerId: partnerId, partnerName: name);
    await refresh();
  }

  Future<void> setPeriod(String? period) async {
    state = period == null
        ? state.copyWith(clearPeriod: true)
        : state.copyWith(period: period);
    await refresh();
  }

  Future<void> setStatus(String status) async {
    state = state.copyWith(status: status);
    await refresh();
  }

  Future<void> refresh({bool ensure = false}) async {
    if (_disposed) return;
    state = state.copyWith(loading: true, clearError: true);
    String? message = state.ensureMessage;
    if (ensure && !_ensuredThisSession) {
      _ensuredThisSession = true;
      state = state.copyWith(ensuring: true);
      try {
        final result = await _repository.ensurePartnerStatements();
        message = result.generatedCount > 0
            ? '已自动补齐 ${result.generatedCount} 张月度对账单（截至 ${result.throughPeriod}）'
            : '月度对账单已是最新（截至 ${result.throughPeriod}）';
      } on ApiException catch (error) {
        message = '自动补齐失败：${error.message}';
      } on Exception catch (error) {
        message = '自动补齐失败：$error';
      }
      if (_disposed) return;
      state = state.copyWith(ensuring: false, ensureMessage: message);
    }
    try {
      final page = await _repository.listPartnerStatements(
        partnerId: state.partnerId,
        period: state.period,
        status: state.status,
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
      final page = await _repository.listPartnerStatements(
        partnerId: state.partnerId,
        period: state.period,
        status: state.status,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        items: <PartnerStatementSummary>[...state.items, ...page.items],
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

final partnerStatementsControllerProvider =
    NotifierProvider.autoDispose<
      PartnerStatementsController,
      PartnerStatementsState
    >(PartnerStatementsController.new);
