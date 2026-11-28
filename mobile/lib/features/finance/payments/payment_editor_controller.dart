import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_error.dart';
import '../../../core/utils/date_utils.dart';
import '../../../core/utils/decimal_math.dart';
import '../../../data/models/finance.dart';
import '../../../data/models/finance_allocation.dart';
import '../../../data/repositories/finance_repository.dart';

/// Riverpod family key: an empty [paymentId] means create.
typedef PaymentEditorArgs = ({String paymentType, String paymentId});

@immutable
class PaymentEditorState {
  const PaymentEditorState({
    required this.paymentType,
    required this.docDate,
    this.paymentId = '',
    this.docNo = '',
    this.status = FinanceStatuses.draft,
    this.partner,
    this.account,
    this.targetAccount,
    this.amount = '',
    this.remark = '',
    this.allocations = const <AllocationDraft>[],
    this.version = 0,
    this.accounts = const <FinanceAccount>[],
    this.loading = false,
    this.saving = false,
    this.acting = false,
    this.error,
    this.traceId,
  });

  final String paymentId;
  final String docNo;
  final String paymentType;
  final String docDate;
  final String status;
  final FinanceRef? partner;
  final FinanceRef? account;
  final FinanceRef? targetAccount;
  final String amount;
  final String remark;
  final List<AllocationDraft> allocations;
  final int version;
  final List<FinanceAccount> accounts;
  final bool loading;
  final bool saving;
  final bool acting;
  final String? error;
  final String? traceId;

  bool get isNew => paymentId.isEmpty;
  bool get isTransfer => paymentType == FinanceTypes.transfer;
  bool get editable => isNew || status == FinanceStatuses.draft;
  bool get busy => saving || acting;

  String get typeLabel => FinanceTypes.label(paymentType);
  String get statusLabel => FinanceStatuses.label(status);

  String get allocated => allocatedTotal(allocations);
  String get remaining => remainingAmount(amount, allocations);

  PaymentEditorState copyWith({
    String? paymentId,
    String? docNo,
    String? paymentType,
    String? docDate,
    String? status,
    FinanceRef? partner,
    bool clearPartner = false,
    FinanceRef? account,
    bool clearAccount = false,
    FinanceRef? targetAccount,
    bool clearTarget = false,
    String? amount,
    String? remark,
    List<AllocationDraft>? allocations,
    int? version,
    List<FinanceAccount>? accounts,
    bool? loading,
    bool? saving,
    bool? acting,
    String? error,
    String? traceId,
    bool clearError = false,
  }) {
    return PaymentEditorState(
      paymentId: paymentId ?? this.paymentId,
      docNo: docNo ?? this.docNo,
      paymentType: paymentType ?? this.paymentType,
      docDate: docDate ?? this.docDate,
      status: status ?? this.status,
      partner: clearPartner ? null : partner ?? this.partner,
      account: clearAccount ? null : account ?? this.account,
      targetAccount: clearTarget ? null : targetAccount ?? this.targetAccount,
      amount: amount ?? this.amount,
      remark: remark ?? this.remark,
      allocations: allocations ?? this.allocations,
      version: version ?? this.version,
      accounts: accounts ?? this.accounts,
      loading: loading ?? this.loading,
      saving: saving ?? this.saving,
      acting: acting ?? this.acting,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

@immutable
class PaymentActionOutcome {
  const PaymentActionOutcome({
    required this.ok,
    this.conflict = false,
    this.message,
    this.traceId,
  });

  final bool ok;
  final bool conflict;
  final String? message;
  final String? traceId;
}

class PaymentEditorController extends Notifier<PaymentEditorState> {
  PaymentEditorController(this.args);

  final PaymentEditorArgs args;
  bool _disposed = false;

  @override
  PaymentEditorState build() {
    ref.onDispose(() => _disposed = true);
    final state = PaymentEditorState(
      paymentId: args.paymentId,
      paymentType: args.paymentType.isEmpty
          ? FinanceTypes.receipt
          : args.paymentType,
      docDate: DateFmt.formatDocDate(DateTime.now()),
      loading: args.paymentId.isNotEmpty,
    );
    Future<void>.microtask(() async {
      await loadAccounts();
      if (args.paymentId.isNotEmpty) await load();
    });
    return state;
  }

  FinanceRepository get _repository => ref.read(financeRepositoryProvider);

  Future<void> loadAccounts() async {
    try {
      final page = await _repository.listAccounts(
        enabled: true,
        page: 1,
        pageSize: 200,
      );
      if (_disposed) return;
      state = state.copyWith(accounts: page.items);
    } on ApiException catch (error) {
      if (_disposed) return;
      state = state.copyWith(error: error.message, traceId: error.traceId);
    } on Exception catch (error) {
      if (_disposed) return;
      state = state.copyWith(error: error.toString());
    }
  }

  Future<void> load() async {
    final id = state.paymentId;
    if (id.isEmpty) return;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final detail = await _repository.getPayment(id);
      if (_disposed) return;
      _applyDetail(detail, loading: false);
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

  void setPartner(FinanceRef? partner) {
    final changed = partner?.id != state.partner?.id;
    state = state.copyWith(
      partner: partner,
      clearPartner: partner == null,
      allocations: changed ? const <AllocationDraft>[] : state.allocations,
    );
  }

  void setAccount(FinanceRef? account) {
    state = state.copyWith(account: account, clearAccount: account == null);
  }

  void setTargetAccount(FinanceRef? account) {
    state = state.copyWith(
      targetAccount: account,
      clearTarget: account == null,
    );
  }

  void setAmount(String value) {
    state = state.copyWith(amount: value);
  }

  void setDocDate(String value) {
    state = state.copyWith(docDate: value);
  }

  void setRemark(String value) {
    state = state.copyWith(remark: value);
  }

  void setAllocations(List<AllocationDraft> allocations) {
    state = state.copyWith(allocations: allocations);
  }

  void updateAllocationAmount(String billId, String amount) {
    state = state.copyWith(
      allocations: <AllocationDraft>[
        for (final item in state.allocations)
          item.billId == billId ? item.copyWith(amount: amount) : item,
      ],
    );
  }

  void removeAllocation(String billId) {
    state = state.copyWith(
      allocations: state.allocations
          .where((item) => item.billId != billId)
          .toList(growable: false),
    );
  }

  /// Returns a user-facing validation message or null when the form is valid.
  String? validate() {
    if (state.isTransfer) {
      if (state.account == null) return '请选择转出账户';
      if (state.targetAccount == null) return '请选择转入账户';
      if (state.targetAccount!.id == state.account!.id) {
        return '转入账户不能与转出账户相同';
      }
    } else {
      if (state.partner == null) {
        return state.paymentType == FinanceTypes.receipt
            ? '请选择收款客户'
            : '请选择付款供应商';
      }
      if (state.account == null) return '请选择资金账户';
    }
    if (!DecimalMath.isValid(state.amount) ||
        !DecimalMath.isPositive(state.amount)) {
      return '请输入有效的金额';
    }
    if (!state.isTransfer && state.allocations.isNotEmpty) {
      return validateAllocationDrafts(state.amount, state.allocations);
    }
    return null;
  }

  FinancePaymentPayload _payload() {
    return FinancePaymentPayload(
      paymentType: state.paymentType,
      partnerId: state.isTransfer ? null : state.partner?.id,
      accountId: state.account!.id,
      targetAccountId: state.isTransfer ? state.targetAccount?.id : null,
      amount: DecimalMath.normalize(state.amount),
      docDate: state.docDate,
      remark: state.remark,
      version: state.isNew ? null : state.version,
      allocations: state.isTransfer
          ? const <FinanceAllocationInput>[]
          : <FinanceAllocationInput>[
              for (final item in state.allocations)
                if (item.hasPositiveAmount)
                  FinanceAllocationInput(
                    billId: item.billId,
                    amount: item.amount,
                  ),
            ],
    );
  }

  Future<PaymentActionOutcome> save() async {
    final message = validate();
    if (message != null) {
      state = state.copyWith(error: message);
      return PaymentActionOutcome(ok: false);
    }
    state = state.copyWith(saving: true, clearError: true);
    try {
      final detail = state.isNew
          ? await _repository.createPayment(_payload())
          : await _repository.updatePayment(state.paymentId, _payload());
      if (_disposed) return const PaymentActionOutcome(ok: false);
      _applyDetail(detail, saving: false);
      return const PaymentActionOutcome(ok: true);
    } on ApiException catch (error) {
      if (!_disposed) {
        state = state.copyWith(
          saving: false,
          error: error.message,
          traceId: error.traceId,
        );
      }
      return PaymentActionOutcome(
        ok: false,
        conflict: error.statusCode == 409,
        message: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (!_disposed) state = state.copyWith(saving: false);
      return PaymentActionOutcome(ok: false, message: error.toString());
    }
  }

  Future<PaymentActionOutcome> approve() =>
      _transition(_repository.approvePayment);

  Future<PaymentActionOutcome> unapprove() =>
      _transition(_repository.unapprovePayment);

  Future<PaymentActionOutcome> voidPayment() =>
      _transition(_repository.voidPayment);

  Future<PaymentActionOutcome> _transition(
    Future<FinancePaymentDetail> Function(String id) call,
  ) async {
    final id = state.paymentId;
    if (id.isEmpty) return const PaymentActionOutcome(ok: false);
    state = state.copyWith(acting: true, clearError: true);
    try {
      final detail = await call(id);
      if (_disposed) return const PaymentActionOutcome(ok: false);
      _applyDetail(detail, acting: false);
      return const PaymentActionOutcome(ok: true);
    } on ApiException catch (error) {
      if (!_disposed) {
        state = state.copyWith(
          acting: false,
          error: error.message,
          traceId: error.traceId,
        );
      }
      return PaymentActionOutcome(
        ok: false,
        conflict: error.statusCode == 409,
        message: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (!_disposed) state = state.copyWith(acting: false);
      return PaymentActionOutcome(ok: false, message: error.toString());
    }
  }

  void _applyDetail(
    FinancePaymentDetail detail, {
    bool? loading,
    bool? saving,
    bool? acting,
  }) {
    final summary = detail.summary;
    state = PaymentEditorState(
      paymentId: summary.id,
      docNo: summary.docNo,
      paymentType: summary.paymentType,
      docDate: summary.docDate,
      status: summary.status,
      partner: summary.partner,
      account: summary.account,
      targetAccount: summary.targetAccount,
      amount: summary.amount ?? '',
      remark: summary.remark,
      allocations: <AllocationDraft>[
        for (final item in detail.allocations)
          AllocationDraft(
            billId: item.billId,
            docNo: item.billDocNo,
            openDebt: item.billOpenDebt ?? item.amount ?? '',
            amount: item.amount ?? '',
            docType: item.billDocType,
            docDate: item.billDate,
          ),
      ],
      version: summary.version,
      accounts: state.accounts,
      loading: loading ?? false,
      saving: saving ?? false,
      acting: acting ?? false,
    );
  }
}

final paymentEditorControllerProvider = NotifierProvider.autoDispose
    .family<PaymentEditorController, PaymentEditorState, PaymentEditorArgs>(
      PaymentEditorController.new,
    );
