import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/account_adjustment.dart';
import '../models/finance.dart';
import '../models/json_utils.dart';
import '../models/paged_result.dart';
import '../models/partner_statement.dart';

/// Create/update payload for a finance account.
class FinanceAccountPayload {
  const FinanceAccountPayload({
    required this.name,
    required this.accountType,
    this.initialAmount,
    this.enabled,
  });

  final String name;
  final String accountType;
  final String? initialAmount;
  final bool? enabled;

  Map<String, Object?> toJson() => <String, Object?>{
    'name': name.trim(),
    'account_type': accountType,
    if (initialAmount != null && initialAmount!.trim().isNotEmpty)
      'initial_amount': initialAmount!.trim(),
    if (enabled != null) 'enabled': enabled,
  };
}

/// One allocation line in a create/update payment payload.
class FinanceAllocationInput {
  const FinanceAllocationInput({required this.billId, required this.amount});

  final String billId;
  final String amount;

  Map<String, Object?> toJson() => <String, Object?>{
    'bill_id': billId,
    'amount': amount.trim(),
  };
}

/// Create/update payload for a receipt, payment or fund transfer.
class FinancePaymentPayload {
  const FinancePaymentPayload({
    required this.paymentType,
    required this.accountId,
    required this.amount,
    required this.docDate,
    this.partnerId,
    this.targetAccountId,
    this.remark = '',
    this.version,
    this.allocations = const <FinanceAllocationInput>[],
  });

  final String paymentType;
  final String? partnerId;
  final String accountId;
  final String? targetAccountId;
  final String amount;
  final String docDate;
  final String remark;
  final int? version;
  final List<FinanceAllocationInput> allocations;

  Map<String, Object?> toJson() => <String, Object?>{
    'payment_type': paymentType,
    if (partnerId != null && partnerId!.isNotEmpty) 'partner_id': partnerId,
    'account_id': accountId,
    if (targetAccountId != null && targetAccountId!.isNotEmpty)
      'target_account_id': targetAccountId,
    'amount': amount.trim(),
    'doc_date': docDate,
    if (remark.trim().isNotEmpty) 'remark': remark.trim(),
    if (version != null) 'version': version,
    if (allocations.isNotEmpty)
      'allocations': allocations.map((item) => item.toJson()).toList(),
  };
}

/// Finance API surface used by accounts, payments and AR/AP screens.
abstract interface class FinanceRepository {
  Future<PageResult<FinanceAccount>> listAccounts({
    String? q,
    String? accountType,
    bool? enabled,
    int page,
    int pageSize,
  });

  Future<FinanceAccount> getAccount(String id);

  Future<FinanceAccount> createAccount(FinanceAccountPayload payload);

  Future<FinanceAccount> updateAccount(
    String id,
    FinanceAccountPayload payload,
  );

  Future<PageResult<FinanceLedgerRow>> accountLedger(
    String accountId, {
    String? from,
    String? to,
    int page,
    int pageSize,
  });

  Future<PageResult<FinancePaymentSummary>> listPayments({
    String? paymentType,
    String? partnerId,
    String? status,
    String? from,
    String? to,
    String? q,
    int page,
    int pageSize,
  });

  Future<FinancePaymentDetail> getPayment(String id);

  Future<FinancePaymentDetail> createPayment(FinancePaymentPayload payload);

  Future<FinancePaymentDetail> updatePayment(
    String id,
    FinancePaymentPayload payload,
  );

  Future<FinancePaymentDetail> approvePayment(String id);

  Future<FinancePaymentDetail> unapprovePayment(String id);

  Future<FinancePaymentDetail> voidPayment(String id);

  Future<FinanceArapResult> listArap({
    required String type,
    String? partnerId,
    String? from,
    String? to,
    int page,
    int pageSize,
  });

  Future<FinanceAgingResult> aging({
    required String type,
    String? asOf,
    String? partnerId,
  });

  Future<PartnerLedgerResult> partnerLedger(
    String partnerId, {
    String? from,
    String? to,
    int page,
    int pageSize,
  });

  Future<EnsurePartnerStatementsResult> ensurePartnerStatements();

  Future<PageResult<PartnerStatementSummary>> listPartnerStatements({
    String? partnerId,
    String? period,
    String? status,
    int page,
    int pageSize,
  });

  Future<PartnerStatementDetail> getPartnerStatement(String id);

  Future<PartnerStatementDetail> approvePartnerStatement(String id);

  Future<AccountAdjustment> adjustAccount(
    String accountId, {
    required String amount,
    required String reason,
  });

  Future<PageResult<AccountAdjustment>> listAdjustments(
    String accountId, {
    int page,
    int pageSize,
  });

  Future<AccountAdjustment> reverseAdjustment(
    String adjustmentId, {
    required String reason,
  });
}

class ApiFinanceRepository implements FinanceRepository {
  ApiFinanceRepository(this._api);

  static final Random _random = Random();

  final ApiClient _api;

  @override
  Future<PageResult<FinanceAccount>> listAccounts({
    String? q,
    String? accountType,
    bool? enabled,
    int page = 1,
    int pageSize = 50,
  }) async {
    final envelope = await _api.get<List<FinanceAccount>>(
      '/api/v1/accounts',
      query: <String, dynamic>{
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        if (accountType != null && accountType.isNotEmpty)
          'account_type': accountType,
        if (enabled != null) 'enabled': enabled ? 'true' : 'false',
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, FinanceAccount.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }

  @override
  Future<FinanceAccount> getAccount(String id) async {
    final envelope = await _api.get<FinanceAccount>(
      '/api/v1/accounts/${Uri.encodeComponent(id)}',
      decode: FinanceAccount.fromJson,
    );
    return envelope.data;
  }

  @override
  Future<FinanceAccount> createAccount(FinanceAccountPayload payload) async {
    final envelope = await _api.post<FinanceAccount>(
      '/api/v1/accounts',
      body: payload.toJson(),
      decode: FinanceAccount.fromJson,
      idempotencyKey: _idempotencyKey(),
    );
    return envelope.data;
  }

  @override
  Future<FinanceAccount> updateAccount(
    String id,
    FinanceAccountPayload payload,
  ) async {
    final envelope = await _api.put<FinanceAccount>(
      '/api/v1/accounts/${Uri.encodeComponent(id)}',
      body: payload.toJson(),
      decode: FinanceAccount.fromJson,
    );
    return envelope.data;
  }

  @override
  Future<PageResult<FinanceLedgerRow>> accountLedger(
    String accountId, {
    String? from,
    String? to,
    int page = 1,
    int pageSize = 30,
  }) async {
    final envelope = await _api.get<List<FinanceLedgerRow>>(
      '/api/v1/accounts/${Uri.encodeComponent(accountId)}/ledger',
      query: <String, dynamic>{
        if (from != null && from.isNotEmpty) 'from': from,
        if (to != null && to.isNotEmpty) 'to': to,
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, FinanceLedgerRow.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }

  @override
  Future<PageResult<FinancePaymentSummary>> listPayments({
    String? paymentType,
    String? partnerId,
    String? status,
    String? from,
    String? to,
    String? q,
    int page = 1,
    int pageSize = 20,
  }) async {
    final envelope = await _api.get<List<FinancePaymentSummary>>(
      '/api/v1/payments',
      query: <String, dynamic>{
        if (paymentType != null && paymentType.isNotEmpty)
          'payment_type': paymentType,
        if (partnerId != null && partnerId.isNotEmpty) 'partner_id': partnerId,
        if (status != null && status.isNotEmpty) 'status': status,
        if (from != null && from.isNotEmpty) 'from': from,
        if (to != null && to.isNotEmpty) 'to': to,
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, FinancePaymentSummary.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }

  @override
  Future<FinancePaymentDetail> getPayment(String id) async {
    final envelope = await _api.get<FinancePaymentDetail>(
      '/api/v1/payments/${Uri.encodeComponent(id)}',
      decode: FinancePaymentDetail.fromJson,
    );
    return envelope.data;
  }

  @override
  Future<FinancePaymentDetail> createPayment(
    FinancePaymentPayload payload,
  ) async {
    final envelope = await _api.post<FinancePaymentDetail>(
      '/api/v1/payments',
      body: payload.toJson(),
      decode: FinancePaymentDetail.fromJson,
      idempotencyKey: _idempotencyKey(),
    );
    return envelope.data;
  }

  @override
  Future<FinancePaymentDetail> updatePayment(
    String id,
    FinancePaymentPayload payload,
  ) async {
    final envelope = await _api.put<FinancePaymentDetail>(
      '/api/v1/payments/${Uri.encodeComponent(id)}',
      body: payload.toJson(),
      decode: FinancePaymentDetail.fromJson,
    );
    return envelope.data;
  }

  @override
  Future<FinancePaymentDetail> approvePayment(String id) =>
      _transition(id, 'approve');

  @override
  Future<FinancePaymentDetail> unapprovePayment(String id) =>
      _transition(id, 'unapprove');

  @override
  Future<FinancePaymentDetail> voidPayment(String id) =>
      _transition(id, 'void');

  Future<FinancePaymentDetail> _transition(String id, String action) async {
    final envelope = await _api.post<FinancePaymentDetail>(
      '/api/v1/payments/${Uri.encodeComponent(id)}/$action',
      decode: FinancePaymentDetail.fromJson,
      idempotencyKey: _idempotencyKey(),
    );
    return envelope.data;
  }

  @override
  Future<FinanceArapResult> listArap({
    required String type,
    String? partnerId,
    String? from,
    String? to,
    int page = 1,
    int pageSize = 20,
  }) async {
    final envelope = await _api.get<FinanceArapPage>(
      '/api/v1/ar-ap',
      query: <String, dynamic>{
        'type': type,
        if (partnerId != null && partnerId.isNotEmpty) 'partner_id': partnerId,
        if (from != null && from.isNotEmpty) 'from': from,
        if (to != null && to.isNotEmpty) 'to': to,
        'page': page,
        'page_size': pageSize,
      },
      decode: FinanceArapPage.fromJson,
    );
    final data = envelope.data;
    final meta = envelope.meta;
    return FinanceArapResult(
      rows: data.rows,
      totals: data.totals,
      page: meta?.page ?? page,
      pageSize: meta?.pageSize ?? pageSize,
      total: meta?.total ?? data.rows.length,
      traceId: asJsonStringOrNull(meta?.extra?['trace_id']),
    );
  }

  @override
  Future<FinanceAgingResult> aging({
    required String type,
    String? asOf,
    String? partnerId,
  }) async {
    final envelope = await _api.get<FinanceAgingResult>(
      '/api/v1/ar-ap/aging',
      query: <String, dynamic>{
        'type': type,
        if (asOf != null && asOf.isNotEmpty) 'as_of': asOf,
        if (partnerId != null && partnerId.isNotEmpty) 'partner_id': partnerId,
      },
      decode: FinanceAgingResult.fromJson,
    );
    return envelope.data;
  }

  @override
  Future<PartnerLedgerResult> partnerLedger(
    String partnerId, {
    String? from,
    String? to,
    int page = 1,
    int pageSize = 30,
  }) async {
    final envelope = await _api.get<PartnerLedger>(
      '/api/v1/finance/partners/${Uri.encodeComponent(partnerId)}/ledger',
      query: <String, dynamic>{
        if (from != null && from.isNotEmpty) 'from': from,
        if (to != null && to.isNotEmpty) 'to': to,
        'page': page,
        'page_size': pageSize,
      },
      decode: PartnerLedger.fromJson,
    );
    final meta = envelope.meta;
    return PartnerLedgerResult(
      ledger: envelope.data,
      page: meta?.page ?? page,
      pageSize: meta?.pageSize ?? pageSize,
      total: meta?.total ?? envelope.data.rows.length,
      traceId: asJsonStringOrNull(meta?.extra?['trace_id']),
    );
  }

  @override
  Future<EnsurePartnerStatementsResult> ensurePartnerStatements() async {
    final envelope = await _api.post<EnsurePartnerStatementsResult>(
      '/api/v1/finance/partner-statements/ensure',
      decode: EnsurePartnerStatementsResult.fromJson,
      idempotencyKey: _idempotencyKey(),
    );
    return envelope.data;
  }

  @override
  Future<PageResult<PartnerStatementSummary>> listPartnerStatements({
    String? partnerId,
    String? period,
    String? status,
    int page = 1,
    int pageSize = 20,
  }) async {
    final envelope = await _api.get<List<PartnerStatementSummary>>(
      '/api/v1/finance/partner-statements',
      query: <String, dynamic>{
        if (partnerId != null && partnerId.isNotEmpty) 'partner_id': partnerId,
        if (period != null && period.isNotEmpty) 'period': period,
        if (status != null && status.isNotEmpty) 'status': status,
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, PartnerStatementSummary.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }

  @override
  Future<PartnerStatementDetail> getPartnerStatement(String id) async {
    final envelope = await _api.get<PartnerStatementDetail>(
      '/api/v1/finance/partner-statements/${Uri.encodeComponent(id)}',
      decode: PartnerStatementDetail.fromJson,
    );
    return envelope.data;
  }

  @override
  Future<PartnerStatementDetail> approvePartnerStatement(String id) async {
    final envelope = await _api.post<PartnerStatementDetail>(
      '/api/v1/finance/partner-statements/${Uri.encodeComponent(id)}/approve',
      decode: PartnerStatementDetail.fromJson,
      idempotencyKey: _idempotencyKey(),
    );
    return envelope.data;
  }

  @override
  Future<AccountAdjustment> adjustAccount(
    String accountId, {
    required String amount,
    required String reason,
  }) async {
    final envelope = await _api.post<AccountAdjustment>(
      '/api/v1/accounts/${Uri.encodeComponent(accountId)}/adjustments',
      body: <String, Object?>{'amount': amount.trim(), 'reason': reason.trim()},
      decode: AccountAdjustment.fromJson,
      idempotencyKey: _idempotencyKey(),
    );
    return envelope.data;
  }

  @override
  Future<PageResult<AccountAdjustment>> listAdjustments(
    String accountId, {
    int page = 1,
    int pageSize = 20,
  }) async {
    final envelope = await _api.get<List<AccountAdjustment>>(
      '/api/v1/accounts/${Uri.encodeComponent(accountId)}/adjustments',
      query: <String, dynamic>{'page': page, 'page_size': pageSize},
      decode: (data) => decodeJsonList(data, AccountAdjustment.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }

  @override
  Future<AccountAdjustment> reverseAdjustment(
    String adjustmentId, {
    required String reason,
  }) async {
    final envelope = await _api.post<AccountAdjustment>(
      '/api/v1/account-adjustments/${Uri.encodeComponent(adjustmentId)}/reverse',
      body: <String, Object?>{'reason': reason.trim()},
      decode: AccountAdjustment.fromJson,
      idempotencyKey: _idempotencyKey(),
    );
    return envelope.data;
  }

  static String _idempotencyKey() {
    final now = DateTime.now().microsecondsSinceEpoch.toRadixString(16);
    final salt = _random.nextInt(1 << 32).toRadixString(16).padLeft(8, '0');
    return 'fin-$now-$salt';
  }
}

final financeRepositoryProvider = Provider<FinanceRepository>((ref) {
  return ApiFinanceRepository(ref.watch(apiClientProvider));
});
