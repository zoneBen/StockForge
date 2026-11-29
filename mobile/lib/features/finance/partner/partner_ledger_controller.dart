import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_error.dart';
import '../../../data/models/partner_statement.dart';
import '../../../data/repositories/finance_repository.dart';

@immutable
class PartnerLedgerState {
  const PartnerLedgerState({
    required this.partnerId,
    this.partner,
    this.from,
    this.to,
    this.rows = const <PartnerLedgerRow>[],
    this.openingBalance = '',
    this.increaseTotal = '',
    this.decreaseTotal = '',
    this.closingBalance = '',
    this.loading = false,
    this.loadingMore = false,
    this.page = 1,
    this.pageSize = 30,
    this.total = 0,
    this.error,
    this.traceId,
  });

  final String partnerId;
  final PartnerStatementPartner? partner;
  final String? from;
  final String? to;
  final List<PartnerLedgerRow> rows;
  final String openingBalance;
  final String increaseTotal;
  final String decreaseTotal;
  final String closingBalance;
  final bool loading;
  final bool loadingMore;
  final int page;
  final int pageSize;
  final int total;
  final String? error;
  final String? traceId;

  bool get hasPartner => partnerId.isNotEmpty;
  bool get hasMore => rows.length < total;

  PartnerLedgerState copyWith({
    String? partnerId,
    PartnerStatementPartner? partner,
    String? from,
    String? to,
    bool clearFrom = false,
    bool clearTo = false,
    List<PartnerLedgerRow>? rows,
    String? openingBalance,
    String? increaseTotal,
    String? decreaseTotal,
    String? closingBalance,
    bool? loading,
    bool? loadingMore,
    int? page,
    int? pageSize,
    int? total,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return PartnerLedgerState(
      partnerId: partnerId ?? this.partnerId,
      partner: partner ?? this.partner,
      from: clearFrom ? null : from ?? this.from,
      to: clearTo ? null : to ?? this.to,
      rows: rows ?? this.rows,
      openingBalance: openingBalance ?? this.openingBalance,
      increaseTotal: increaseTotal ?? this.increaseTotal,
      decreaseTotal: decreaseTotal ?? this.decreaseTotal,
      closingBalance: closingBalance ?? this.closingBalance,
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

class PartnerLedgerController extends Notifier<PartnerLedgerState> {
  PartnerLedgerController(this.initialPartnerId);

  final String initialPartnerId;
  bool _disposed = false;

  @override
  PartnerLedgerState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refresh);
    return PartnerLedgerState(
      partnerId: initialPartnerId,
      loading: initialPartnerId.isNotEmpty,
    );
  }

  FinanceRepository get _repository => ref.read(financeRepositoryProvider);

  Future<void> setPartner(String partnerId) async {
    state = state.copyWith(partnerId: partnerId, clearError: true);
    await refresh();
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

  Future<void> refresh() async {
    if (_disposed) return;
    if (!state.hasPartner) {
      state = state.copyWith(
        loading: false,
        rows: const <PartnerLedgerRow>[],
        total: 0,
        clearError: true,
      );
      return;
    }
    state = state.copyWith(loading: true, clearError: true);
    try {
      final result = await _repository.partnerLedger(
        state.partnerId,
        from: state.from,
        to: state.to,
        page: 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        partner: result.ledger.partner,
        rows: result.rows,
        openingBalance: result.ledger.openingBalance,
        increaseTotal: result.ledger.increaseTotal,
        decreaseTotal: result.ledger.decreaseTotal,
        closingBalance: result.ledger.closingBalance,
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

  Future<void> loadMore() async {
    if (_disposed ||
        !state.hasPartner ||
        state.loading ||
        state.loadingMore ||
        !state.hasMore) {
      return;
    }
    state = state.copyWith(loadingMore: true, clearError: true);
    try {
      final result = await _repository.partnerLedger(
        state.partnerId,
        from: state.from,
        to: state.to,
        page: state.page + 1,
        pageSize: state.pageSize,
      );
      if (_disposed) return;
      state = state.copyWith(
        rows: <PartnerLedgerRow>[...state.rows, ...result.rows],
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

final partnerLedgerControllerProvider = NotifierProvider.autoDispose
    .family<PartnerLedgerController, PartnerLedgerState, String>(
      PartnerLedgerController.new,
    );
