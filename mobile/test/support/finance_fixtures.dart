import 'package:stockforge_mobile/core/network/api_error.dart';
import 'package:stockforge_mobile/data/models/account_adjustment.dart';
import 'package:stockforge_mobile/data/models/finance.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/models/partner_statement.dart';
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
  String? balanceBefore = '1000.0000',
  String? balanceAfter = '1100.0000',
  String sourceKind = 'PAYMENT',
  String paymentType = FinanceTypes.receipt,
  String docNo = 'SK-202611-00001',
}) {
  return FinanceLedgerRow(
    id: id,
    docNo: docNo,
    paymentType: paymentType,
    docDate: '2026-11-28',
    direction: direction,
    partner: const FinanceRef(id: '3001', name: '示例客户'),
    amount: amount,
    signedAmount: signedAmount,
    balanceBefore: balanceBefore,
    balanceAfter: balanceAfter,
    sourceKind: sourceKind,
  );
}

PartnerStatementPartner fixtureStatementPartner({
  String id = '3001',
  String name = '示例客户',
  String partnerType = 'CUSTOMER',
}) {
  return PartnerStatementPartner(
    id: id,
    code: 'KH-001',
    name: name,
    partnerType: partnerType,
  );
}

PartnerLedgerRow fixturePartnerLedgerRow({
  String date = '2026-11-20',
  String docNo = 'XSCK-202611-00001',
  String type = 'SALES_DELIVERY',
  String increase = '120.0000',
  String decrease = '0.0000',
  String balance = '120.0000',
}) {
  return PartnerLedgerRow(
    date: date,
    docNo: docNo,
    type: type,
    docType: type,
    paymentType: '',
    sourceKind: 'DOCUMENT',
    summary: '销售出库',
    increase: increase,
    decrease: decrease,
    balance: balance,
    sourceId: '5001',
  );
}

PartnerLedgerResult fixturePartnerLedger({List<PartnerLedgerRow>? rows}) {
  final ledgerRows =
      rows ??
      <PartnerLedgerRow>[
        fixturePartnerLedgerRow(),
        fixturePartnerLedgerRow(
          date: '2026-11-25',
          docNo: 'SK-202611-00001',
          type: 'RECEIPT',
          increase: '0.0000',
          decrease: '20.0000',
          balance: '100.0000',
        ),
      ];
  return PartnerLedgerResult(
    ledger: PartnerLedger(
      partner: fixtureStatementPartner(),
      period: const PartnerLedgerPeriod(from: '2026-11-01', to: '2026-11-30'),
      openingBalance: '0.0000',
      increaseTotal: '120.0000',
      decreaseTotal: '20.0000',
      closingBalance: '100.0000',
      rows: ledgerRows,
    ),
    page: 1,
    pageSize: 30,
    total: ledgerRows.length,
  );
}

PartnerStatementSummary fixtureStatementSummary({
  String id = '7001',
  String period = '2026-10',
  String status = PartnerStatementStatus.pending,
  String closingBalance = '100.0000',
  String increaseTotal = '120.0000',
  String decreaseTotal = '20.0000',
}) {
  return PartnerStatementSummary(
    id: id,
    partner: fixtureStatementPartner(),
    period: period,
    periodStart: '$period-01',
    periodEnd: '$period-31',
    openingBalance: '0.0000',
    increaseTotal: increaseTotal,
    decreaseTotal: decreaseTotal,
    closingBalance: closingBalance,
    lineCount: 2,
    status: status,
    generatedAt: '2026-11-01T00:00:00Z',
    approvedBy: status == PartnerStatementStatus.approved ? '1' : null,
    approvedAt: status == PartnerStatementStatus.approved
        ? '2026-11-02T00:00:00Z'
        : null,
  );
}

PartnerStatementDetail fixtureStatementDetail({
  PartnerStatementSummary? summary,
  List<PartnerStatementLine>? lines,
}) {
  return PartnerStatementDetail(
    summary: summary ?? fixtureStatementSummary(),
    lines:
        lines ??
        <PartnerStatementLine>[
          const PartnerStatementLine(
            date: '2026-10-20',
            docNo: 'XSCK-202610-00001',
            type: 'SALES_DELIVERY',
            summary: '销售出库',
            increase: '120.0000',
            decrease: '0.0000',
            balance: '120.0000',
          ),
          const PartnerStatementLine(
            date: '2026-10-25',
            docNo: 'SK-202610-00001',
            type: 'RECEIPT',
            summary: '收款',
            increase: '0.0000',
            decrease: '20.0000',
            balance: '100.0000',
          ),
        ],
  );
}

AccountAdjustment fixtureAdjustment({
  String id = '8001',
  String direction = 'IN',
  String amount = '100.0000',
  String status = AccountAdjustmentStatus.approved,
  String? reversesId,
}) {
  return AccountAdjustment(
    id: id,
    docNo: 'TZ-202611-00001',
    accountId: '1001',
    accountName: '现金账户',
    amount: amount,
    direction: direction,
    balanceBefore: '1000.0000',
    balanceAfter: direction == 'IN' ? '1100.0000' : '900.0000',
    reason: '盘点差异调整',
    status: status,
    reversesId: reversesId,
    reversedBy: null,
    createdBy: '1',
    createdAt: '2026-11-28T10:00:00Z',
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
    PartnerLedgerResult? partnerLedgerResult,
    PageResult<PartnerStatementSummary>? statements,
    PartnerStatementDetail? statementDetail,
    EnsurePartnerStatementsResult? ensureResult,
    List<AccountAdjustment>? adjustments,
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
       ledgerRows = ledgerRows ?? <FinanceLedgerRow>[fixtureLedgerRow()],
       partnerLedgerResult = partnerLedgerResult ?? fixturePartnerLedger(),
       statements =
           statements ??
           PageResult<PartnerStatementSummary>(
             items: <PartnerStatementSummary>[fixtureStatementSummary()],
             page: 1,
             pageSize: 20,
             total: 1,
           ),
       statementDetail = statementDetail ?? fixtureStatementDetail(),
       ensureResult =
           ensureResult ??
           const EnsurePartnerStatementsResult(
             generatedCount: 0,
             partnerCount: 1,
             throughPeriod: '2026-10',
           ),
       adjustmentItems =
           adjustments ?? <AccountAdjustment>[fixtureAdjustment()];

  List<FinanceAccount> accounts;
  PageResult<FinancePaymentSummary> payments;
  FinancePaymentDetail paymentDetail;
  FinanceArapResult arap;
  FinanceAgingResult agingResult;
  List<FinanceLedgerRow> ledgerRows;
  PartnerLedgerResult partnerLedgerResult;
  PageResult<PartnerStatementSummary> statements;
  PartnerStatementDetail statementDetail;
  EnsurePartnerStatementsResult ensureResult;
  List<AccountAdjustment> adjustmentItems;
  ApiException? createFailure;
  ApiException? updateFailure;
  ApiException? transitionFailure;

  final List<String?> paymentTypeQueries = <String?>[];
  final List<String> arapTypeQueries = <String>[];
  final List<FinanceAccountPayload> accountPayloads = <FinanceAccountPayload>[];
  final List<FinancePaymentPayload> paymentPayloads = <FinancePaymentPayload>[];
  final List<String> transitions = <String>[];
  int ensureCalls = 0;
  final List<String> approvedStatementIds = <String>[];
  final List<({String accountId, String amount, String reason})>
  adjustmentRequests = <({String accountId, String amount, String reason})>[];
  final List<({String id, String reason})> reverseRequests =
      <({String id, String reason})>[];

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

  @override
  Future<PartnerLedgerResult> partnerLedger(
    String partnerId, {
    String? from,
    String? to,
    int page = 1,
    int pageSize = 30,
  }) async {
    return partnerLedgerResult;
  }

  @override
  Future<EnsurePartnerStatementsResult> ensurePartnerStatements() async {
    ensureCalls++;
    return ensureResult;
  }

  @override
  Future<PageResult<PartnerStatementSummary>> listPartnerStatements({
    String? partnerId,
    String? period,
    String? status,
    int page = 1,
    int pageSize = 20,
  }) async {
    final filtered = statements.items
        .where(
          (item) =>
              (partnerId == null ||
                  partnerId.isEmpty ||
                  item.partner.id == partnerId) &&
              (period == null || period.isEmpty || item.period == period) &&
              (status == null || status.isEmpty || item.status == status),
        )
        .toList(growable: false);
    return PageResult<PartnerStatementSummary>(
      items: filtered,
      page: page,
      pageSize: pageSize,
      total: filtered.length,
    );
  }

  @override
  Future<PartnerStatementDetail> getPartnerStatement(String id) async {
    return statementDetail;
  }

  @override
  Future<PartnerStatementDetail> approvePartnerStatement(String id) async {
    approvedStatementIds.add(id);
    final summary = fixtureStatementSummary(
      id: id,
      status: PartnerStatementStatus.approved,
    );
    statementDetail = PartnerStatementDetail(
      summary: summary,
      lines: statementDetail.lines,
    );
    return statementDetail;
  }

  @override
  Future<AccountAdjustment> adjustAccount(
    String accountId, {
    required String amount,
    required String reason,
  }) async {
    adjustmentRequests.add((
      accountId: accountId,
      amount: amount,
      reason: reason,
    ));
    final adjustment = fixtureAdjustment(
      direction: amount.startsWith('-') ? 'OUT' : 'IN',
      amount: amount.replaceFirst('-', ''),
    );
    adjustmentItems = <AccountAdjustment>[adjustment, ...adjustmentItems];
    return adjustment;
  }

  @override
  Future<PageResult<AccountAdjustment>> listAdjustments(
    String accountId, {
    int page = 1,
    int pageSize = 20,
  }) async {
    return PageResult<AccountAdjustment>(
      items: adjustmentItems,
      page: page,
      pageSize: pageSize,
      total: adjustmentItems.length,
    );
  }

  @override
  Future<AccountAdjustment> reverseAdjustment(
    String adjustmentId, {
    required String reason,
  }) async {
    reverseRequests.add((id: adjustmentId, reason: reason));
    return fixtureAdjustment(
      id: '8999',
      direction: 'OUT',
      reversesId: adjustmentId,
    );
  }
}
