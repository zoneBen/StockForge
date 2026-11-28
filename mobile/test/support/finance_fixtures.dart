import 'package:stockforge_mobile/core/network/api_error.dart';
import 'package:stockforge_mobile/data/models/finance.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/repositories/finance_repository.dart';

FinanceAccount fixtureAccount({
  String id = '1001',
  String name = '现金账户',
  String accountType = FinanceAccountTypes.cash,
  String? initialAmount = '1000.0000',
  String? balance = '1000.0000',
  bool enabled = true,
}) {
  return FinanceAccount(
    id: id,
    name: name,
    accountType: accountType,
    initialAmount: initialAmount,
    balance: balance,
    enabled: enabled,
  );
}

FinancePaymentSummary fixturePaymentSummary({
  String id = '2001',
  String docNo = 'SK-202611-00001',
  String paymentType = FinanceTypes.receipt,
  String docDate = '2026-11-28',
  String status = FinanceStatuses.draft,
  int version = 2,
  String? amount = '60.0000',
  String partnerName = '示例客户',
  String accountName = '现金账户',
  String? targetName,
}) {
  return FinancePaymentSummary(
    id: id,
    docNo: docNo,
    paymentType: paymentType,
    docDate: docDate,
    status: status,
    version: version,
    amount: amount,
    partner: paymentType == FinanceTypes.transfer
        ? null
        : FinanceRef(id: '3001', name: partnerName),
    account: FinanceRef(id: '1001', name: accountName),
    targetAccount: targetName == null
        ? null
        : FinanceRef(id: '1002', name: targetName),
    remark: '',
  );
}

FinanceAllocation fixtureAllocation({
  String id = '4001',
  String billId = '5001',
  String billDocNo = 'XSCK-202611-00001',
  String amount = '40.0000',
  String openDebt = '80.0000',
}) {
  return FinanceAllocation(
    id: id,
    billId: billId,
    billDocNo: billDocNo,
    billDocType: 'SALES_DELIVERY',
    billDate: '2026-11-20',
    billTotal: '120.0000',
    billPaid: '40.0000',
    billOpenDebt: openDebt,
    amount: amount,
  );
}

FinancePaymentDetail fixturePaymentDetail({
  FinancePaymentSummary? summary,
  List<FinanceAllocation>? allocations,
}) {
  return FinancePaymentDetail(
    summary: summary ?? fixturePaymentSummary(),
    allocations: allocations ?? <FinanceAllocation>[fixtureAllocation()],
  );
}

FinanceBill fixtureBill({
  String id = '5001',
  String docNo = 'XSCK-202611-00001',
  String docType = 'SALES_DELIVERY',
  String docDate = '2026-11-20',
  String dueDate = '2026-12-20',
  String status = 'APPROVED',
  String? totalAmount = '120.0000',
  String? paidAmount = '40.0000',
  String? openDebt = '80.0000',
  String partnerName = '示例客户',
}) {
  return FinanceBill(
    id: id,
    docNo: docNo,
    docType: docType,
    docDate: docDate,
    dueDate: dueDate,
    status: status,
    totalAmount: totalAmount,
    paidAmount: paidAmount,
    openDebt: openDebt,
    partner: FinanceRef(id: '3001', name: partnerName),
  );
}

FinanceArapResult fixtureArap({
  List<FinanceBill>? rows,
  String totalAmount = '120.0000',
  String paidAmount = '40.0000',
  String openDebt = '80.0000',
  int total = 1,
}) {
  final bills = rows ?? <FinanceBill>[fixtureBill()];
  return FinanceArapResult(
    rows: bills,
    totals: FinanceArapTotals(
      totalAmount: totalAmount,
      paidAmount: paidAmount,
      openDebt: openDebt,
    ),
    page: 1,
    pageSize: 20,
    total: total,
  );
}

FinanceAgingBuckets fixtureBuckets({
  String b0 = '80.0000',
  String b31 = '0.0000',
  String b61 = '0.0000',
  String b90 = '0.0000',
}) {
  return FinanceAgingBuckets(
    bucket0To30: b0,
    bucket31To60: b31,
    bucket61To90: b61,
    bucketOver90: b90,
    total: '80.0000',
  );
}

FinanceAgingResult fixtureAging({
  String type = FinanceFamilies.ar,
  List<FinancePartnerAging>? partners,
}) {
  return FinanceAgingResult(
    asOf: '2026-11-28',
    type: type,
    partners:
        partners ??
        <FinancePartnerAging>[
          FinancePartnerAging(
            partner: const FinanceRef(id: '3001', name: '示例客户'),
            buckets: fixtureBuckets(),
          ),
        ],
    totals: fixtureBuckets(),
  );
}

FinanceLedgerRow fixtureLedgerRow({
  String id = '6001',
  String direction = 'IN',
  String amount = '100.0000',
  String signedAmount = '100.0000',
}) {
  return FinanceLedgerRow(
    id: id,
    docNo: 'SK-202611-00001',
    paymentType: FinanceTypes.receipt,
    docDate: '2026-11-28',
    direction: direction,
    partner: const FinanceRef(id: '3001', name: '示例客户'),
    amount: amount,
    signedAmount: signedAmount,
  );
}

/// Hand-written fake for finance widget tests. Only read paths used by the
/// pages are wired; writes return fixtures and record their payloads.
class FakeFinanceRepository implements FinanceRepository {
  FakeFinanceRepository({
    List<FinanceAccount>? accounts,
    PageResult<FinancePaymentSummary>? payments,
    FinancePaymentDetail? paymentDetail,
    FinanceArapResult? arap,
    FinanceAgingResult? agingResult,
    List<FinanceLedgerRow>? ledgerRows,
    this.createFailure,
    this.updateFailure,
    this.transitionFailure,
  }) : accounts =
           accounts ??
           <FinanceAccount>[
             fixtureAccount(),
             fixtureAccount(
               id: '1002',
               name: '银行账户',
               accountType: FinanceAccountTypes.bank,
               initialAmount: '500.0000',
               balance: '500.0000',
             ),
           ],
       payments =
           payments ??
           PageResult<FinancePaymentSummary>(
             items: <FinancePaymentSummary>[fixturePaymentSummary()],
             page: 1,
             pageSize: 20,
             total: 1,
           ),
       paymentDetail = paymentDetail ?? fixturePaymentDetail(),
       arap = arap ?? fixtureArap(),
       agingResult = agingResult ?? fixtureAging(),
       ledgerRows = ledgerRows ?? <FinanceLedgerRow>[fixtureLedgerRow()];

  List<FinanceAccount> accounts;
  PageResult<FinancePaymentSummary> payments;
  FinancePaymentDetail paymentDetail;
  FinanceArapResult arap;
  FinanceAgingResult agingResult;
  List<FinanceLedgerRow> ledgerRows;
  ApiException? createFailure;
  ApiException? updateFailure;
  ApiException? transitionFailure;

  final List<String?> paymentTypeQueries = <String?>[];
  final List<String> arapTypeQueries = <String>[];
  final List<FinanceAccountPayload> accountPayloads = <FinanceAccountPayload>[];
  final List<FinancePaymentPayload> paymentPayloads = <FinancePaymentPayload>[];
  final List<String> transitions = <String>[];

  @override
  Future<PageResult<FinanceAccount>> listAccounts({
    String? q,
    String? accountType,
    bool? enabled,
    int page = 1,
    int pageSize = 50,
  }) async {
    final filtered = accounts
        .where(
          (account) =>
              (accountType == null ||
                  accountType.isEmpty ||
                  account.accountType == accountType) &&
              (enabled == null || account.enabled == enabled),
        )
        .toList(growable: false);
    return PageResult<FinanceAccount>(
      items: filtered,
      page: page,
      pageSize: pageSize,
      total: filtered.length,
    );
  }

  @override
  Future<FinanceAccount> getAccount(String id) async {
    return accounts.firstWhere(
      (account) => account.id == id,
      orElse: () => fixtureAccount(id: id),
    );
  }

  @override
  Future<FinanceAccount> createAccount(FinanceAccountPayload payload) async {
    accountPayloads.add(payload);
    final failure = createFailure;
    if (failure != null) throw failure;
    final account = fixtureAccount(
      id: '1999',
      name: payload.name,
      accountType: payload.accountType,
      initialAmount: payload.initialAmount ?? '0',
      balance: payload.initialAmount ?? '0',
      enabled: payload.enabled ?? true,
    );
    accounts = <FinanceAccount>[...accounts, account];
    return account;
  }

  @override
  Future<FinanceAccount> updateAccount(
    String id,
    FinanceAccountPayload payload,
  ) async {
    accountPayloads.add(payload);
    final failure = updateFailure;
    if (failure != null) throw failure;
    return fixtureAccount(
      id: id,
      name: payload.name,
      accountType: payload.accountType,
      enabled: payload.enabled ?? true,
    );
  }

  @override
  Future<PageResult<FinanceLedgerRow>> accountLedger(
    String accountId, {
    String? from,
    String? to,
    int page = 1,
    int pageSize = 30,
  }) async {
    return PageResult<FinanceLedgerRow>(
      items: ledgerRows,
      page: page,
      pageSize: pageSize,
      total: ledgerRows.length,
    );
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
    paymentTypeQueries.add(paymentType);
    return payments;
  }

  @override
  Future<FinancePaymentDetail> getPayment(String id) async => paymentDetail;

  @override
  Future<FinancePaymentDetail> createPayment(
    FinancePaymentPayload payload,
  ) async {
    paymentPayloads.add(payload);
    final failure = createFailure;
    if (failure != null) throw failure;
    return paymentDetail;
  }

  @override
  Future<FinancePaymentDetail> updatePayment(
    String id,
    FinancePaymentPayload payload,
  ) async {
    paymentPayloads.add(payload);
    final failure = updateFailure;
    if (failure != null) throw failure;
    return paymentDetail;
  }

  @override
  Future<FinancePaymentDetail> approvePayment(String id) async {
    transitions.add('approve');
    final failure = transitionFailure;
    if (failure != null) throw failure;
    return paymentDetail;
  }

  @override
  Future<FinancePaymentDetail> unapprovePayment(String id) async {
    transitions.add('unapprove');
    final failure = transitionFailure;
    if (failure != null) throw failure;
    return paymentDetail;
  }

  @override
  Future<FinancePaymentDetail> voidPayment(String id) async {
    transitions.add('void');
    final failure = transitionFailure;
    if (failure != null) throw failure;
    return paymentDetail;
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
    arapTypeQueries.add(type);
    return arap;
  }

  @override
  Future<FinanceAgingResult> aging({
    required String type,
    String? asOf,
    String? partnerId,
  }) async {
    return FinanceAgingResult(
      asOf: agingResult.asOf,
      type: type,
      partners: agingResult.partners,
      totals: agingResult.totals,
    );
  }
}
