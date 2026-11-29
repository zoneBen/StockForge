import 'json_utils.dart';

/// Server-owned finance enums plus client labels (docs/01 财务管理, docs/03 §6).
abstract final class FinanceTypes {
  static const String receipt = 'RECEIPT';
  static const String payment = 'PAYMENT';
  static const String transfer = 'TRANSFER_FUND';

  static const List<String> all = <String>[receipt, payment, transfer];

  static String label(String type) => switch (type) {
    receipt => '收款',
    payment => '付款',
    transfer => '转账',
    _ => type,
  };

  /// AR is collected by a receipt; AP is settled by a payment.
  static String? familyForPayment(String type) => switch (type) {
    receipt => 'AR',
    payment => 'AP',
    _ => null,
  };
}

abstract final class FinanceStatuses {
  static const String draft = 'DRAFT';
  static const String approved = 'APPROVED';
  static const String voided = 'VOID';

  static const List<String> all = <String>[draft, approved, voided];

  static String label(String status) => switch (status) {
    draft => '草稿',
    approved => '已审核',
    voided => '已作废',
    _ => status,
  };
}

abstract final class FinanceAccountTypes {
  static const String cash = 'CASH';
  static const String bank = 'BANK';
  static const String wechat = 'WECHAT';
  static const String alipay = 'ALIPAY';
  static const String other = 'OTHER';

  static const List<String> all = <String>[cash, bank, wechat, alipay, other];

  static String label(String type) => switch (type) {
    cash => '现金',
    bank => '银行',
    wechat => '微信',
    alipay => '支付宝',
    other => '其他',
    _ => type,
  };
}

abstract final class FinanceFamilies {
  static const String ar = 'AR';
  static const String ap = 'AP';

  static const List<String> all = <String>[ar, ap];

  static String label(String family) => family == ap ? '应付' : '应收';
}

/// Bill document types included in AR/AP (mirror of server `DocTypesForFamily`).
String? financeFamilyForDocType(String docType) => switch (docType) {
  'SALES_DELIVERY' || 'SALES_RETURN' || 'RETAIL_SALE' => FinanceFamilies.ar,
  'PURCHASE_RECEIPT' || 'PURCHASE_RETURN' => FinanceFamilies.ap,
  _ => null,
};

String financeBillTypeLabel(String docType) => switch (docType) {
  'SALES_DELIVERY' => '销售出库',
  'SALES_RETURN' => '销售退货',
  'RETAIL_SALE' => '零售销售',
  'PURCHASE_RECEIPT' => '采购入库',
  'PURCHASE_RETURN' => '采购退货',
  _ => docType,
};

/// Display reference used by payments, bills and ledger rows.
class FinanceRef {
  const FinanceRef({required this.id, required this.name});

  final String id;
  final String name;

  factory FinanceRef.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinanceRef(
      id: asJsonString(map['id']),
      name: asJsonString(map['name']),
    );
  }
}

/// `GET /api/v1/accounts` item. Balance may be null when masked.
class FinanceAccount {
  const FinanceAccount({
    required this.id,
    required this.name,
    required this.accountType,
    this.initialAmount,
    this.balance,
    this.enabled = true,
  });

  final String id;
  final String name;
  final String accountType;
  final String? initialAmount;

  /// Null when the server field policy masks the balance.
  final String? balance;
  final bool enabled;

  String get typeLabel => FinanceAccountTypes.label(accountType);

  factory FinanceAccount.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinanceAccount(
      id: asJsonString(map['id']),
      name: asJsonString(map['name']),
      accountType: asJsonString(map['account_type']),
      initialAmount: asJsonStringOrNull(map['initial_amount']),
      balance: asJsonStringOrNull(map['balance']),
      enabled: asJsonBool(map['enabled'], fallback: true),
    );
  }
}

/// `GET /api/v1/accounts/{id}/ledger` item.
class FinanceLedgerRow {
  const FinanceLedgerRow({
    required this.id,
    required this.docNo,
    required this.paymentType,
    required this.docDate,
    required this.direction,
    this.partner,
    this.amount,
    this.signedAmount,
    this.balanceBefore,
    this.balanceAfter,
    this.sourceKind = 'PAYMENT',
    this.remark = '',
  });

  final String id;
  final String docNo;
  final String paymentType;
  final String docDate;
  final String direction; // IN / OUT
  final FinanceRef? partner;
  final String? amount;
  final String? signedAmount;
  final String? balanceBefore;
  final String? balanceAfter;
  final String sourceKind; // PAYMENT / ADJUSTMENT
  final String remark;

  bool get isIn => direction == 'IN';
  bool get isAdjustment =>
      sourceKind == 'ADJUSTMENT' || paymentType == 'ADJUSTMENT';

  String get typeLabel =>
      isAdjustment ? '余额调整' : FinanceTypes.label(paymentType);

  factory FinanceLedgerRow.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinanceLedgerRow(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      paymentType: asJsonString(map['payment_type']),
      docDate: asJsonString(map['doc_date']),
      direction: asJsonString(map['direction'], fallback: 'IN'),
      partner: map['partner'] == null
          ? null
          : FinanceRef.fromJson(map['partner']),
      amount: asJsonStringOrNull(map['amount']),
      signedAmount: asJsonStringOrNull(map['signed_amount']),
      balanceBefore: asJsonStringOrNull(map['balance_before']),
      balanceAfter: asJsonStringOrNull(map['balance_after']),
      sourceKind: asJsonString(map['source_kind'], fallback: 'PAYMENT'),
      remark: asJsonString(map['remark']),
    );
  }
}

/// `GET /api/v1/payments` item.
class FinancePaymentSummary {
  const FinancePaymentSummary({
    required this.id,
    required this.docNo,
    required this.paymentType,
    required this.docDate,
    required this.status,
    this.partner,
    this.account,
    this.targetAccount,
    this.amount,
    this.remark = '',
    this.createdBy = '',
    this.approvedBy,
    this.approvedAt,
    this.createdAt = '',
    this.version = 0,
  });

  final String id;
  final String docNo;
  final String paymentType;
  final String docDate;
  final String status;
  final FinanceRef? partner;
  final FinanceRef? account;
  final FinanceRef? targetAccount;

  /// Null when the server masks the amount.
  final String? amount;
  final String remark;
  final String createdBy;
  final String? approvedBy;
  final String? approvedAt;
  final String createdAt;
  final int version;

  bool get isTransfer => paymentType == FinanceTypes.transfer;

  String get typeLabel => FinanceTypes.label(paymentType);
  String get statusLabel => FinanceStatuses.label(status);

  factory FinancePaymentSummary.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinancePaymentSummary(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      paymentType: asJsonString(map['payment_type']),
      docDate: asJsonString(map['doc_date']),
      status: asJsonString(map['status']),
      partner: map['partner'] == null
          ? null
          : FinanceRef.fromJson(map['partner']),
      account: map['account'] == null
          ? null
          : FinanceRef.fromJson(map['account']),
      targetAccount: map['target_account'] == null
          ? null
          : FinanceRef.fromJson(map['target_account']),
      amount: asJsonStringOrNull(map['amount']),
      remark: asJsonString(map['remark']),
      createdBy: asJsonString(map['created_by']),
      approvedBy: asJsonStringOrNull(map['approved_by']),
      approvedAt: asJsonStringOrNull(map['approved_at']),
      createdAt: asJsonString(map['created_at']),
      version: asJsonInt(map['version']),
    );
  }
}

/// One bill allocation inside a payment detail.
class FinanceAllocation {
  const FinanceAllocation({
    required this.id,
    required this.billId,
    required this.billDocNo,
    required this.billDocType,
    required this.billDate,
    this.billTotal,
    this.billPaid,
    this.billOpenDebt,
    this.amount,
  });

  final String id;
  final String billId;
  final String billDocNo;
  final String billDocType;
  final String billDate;
  final String? billTotal;
  final String? billPaid;
  final String? billOpenDebt;
  final String? amount;

  factory FinanceAllocation.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinanceAllocation(
      id: asJsonString(map['id']),
      billId: asJsonString(map['bill_id']),
      billDocNo: asJsonString(map['bill_doc_no']),
      billDocType: asJsonString(map['bill_doc_type']),
      billDate: asJsonString(map['bill_date']),
      billTotal: asJsonStringOrNull(map['bill_total']),
      billPaid: asJsonStringOrNull(map['bill_paid']),
      billOpenDebt: asJsonStringOrNull(map['bill_open_debt']),
      amount: asJsonStringOrNull(map['amount']),
    );
  }
}

/// `GET /api/v1/payments/{id}` payload: summary plus allocations.
class FinancePaymentDetail {
  const FinancePaymentDetail({
    required this.summary,
    this.allocations = const <FinanceAllocation>[],
  });

  final FinancePaymentSummary summary;
  final List<FinanceAllocation> allocations;

  String get id => summary.id;
  String get docNo => summary.docNo;
  String get paymentType => summary.paymentType;
  String get docDate => summary.docDate;
  String get status => summary.status;
  String? get amount => summary.amount;
  String get remark => summary.remark;
  FinanceRef? get partner => summary.partner;
  FinanceRef? get account => summary.account;
  FinanceRef? get targetAccount => summary.targetAccount;
  int get version => summary.version;
  bool get isTransfer => summary.isTransfer;

  factory FinancePaymentDetail.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinancePaymentDetail(
      summary: FinancePaymentSummary.fromJson(map),
      allocations: decodeJsonList(
        map['allocations'],
        FinanceAllocation.fromJson,
      ),
    );
  }
}

/// One AR/AP bill row.
class FinanceBill {
  const FinanceBill({
    required this.id,
    required this.docNo,
    required this.docType,
    required this.docDate,
    required this.dueDate,
    required this.status,
    this.partner,
    this.totalAmount,
    this.paidAmount,
    this.openDebt,
  });

  final String id;
  final String docNo;
  final String docType;
  final String docDate;
  final String dueDate;
  final String status;
  final FinanceRef? partner;

  /// Amounts are null when the server masks the field.
  final String? totalAmount;
  final String? paidAmount;
  final String? openDebt;

  String get typeLabel => financeBillTypeLabel(docType);

  factory FinanceBill.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinanceBill(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      docType: asJsonString(map['doc_type']),
      docDate: asJsonString(map['doc_date']),
      dueDate: asJsonString(map['due_date']),
      status: asJsonString(map['status']),
      partner: map['partner'] == null
          ? null
          : FinanceRef.fromJson(map['partner']),
      totalAmount: asJsonStringOrNull(map['total_amount']),
      paidAmount: asJsonStringOrNull(map['paid_amount']),
      openDebt: asJsonStringOrNull(map['open_debt']),
    );
  }
}

/// Whole-filter-set totals returned with the AR/AP page.
class FinanceArapTotals {
  const FinanceArapTotals({this.totalAmount, this.paidAmount, this.openDebt});

  final String? totalAmount;
  final String? paidAmount;
  final String? openDebt;

  factory FinanceArapTotals.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinanceArapTotals(
      totalAmount: asJsonStringOrNull(map['total_amount']),
      paidAmount: asJsonStringOrNull(map['paid_amount']),
      openDebt: asJsonStringOrNull(map['open_debt']),
    );
  }
}

/// `data` object of `GET /api/v1/ar-ap`.
class FinanceArapPage {
  const FinanceArapPage({required this.rows, required this.totals});

  final List<FinanceBill> rows;
  final FinanceArapTotals totals;

  factory FinanceArapPage.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinanceArapPage(
      rows: decodeJsonList(map['rows'], FinanceBill.fromJson),
      totals: FinanceArapTotals.fromJson(map['totals']),
    );
  }
}

/// AR/AP list result carrying server pagination metadata.
class FinanceArapResult {
  const FinanceArapResult({
    required this.rows,
    required this.totals,
    required this.page,
    required this.pageSize,
    required this.total,
    this.traceId,
  });

  final List<FinanceBill> rows;
  final FinanceArapTotals totals;
  final int page;
  final int pageSize;
  final int total;
  final String? traceId;

  bool get hasMore => rows.length < total;
}

/// Four aging buckets plus total; amounts may be null when masked.
class FinanceAgingBuckets {
  const FinanceAgingBuckets({
    this.bucket0To30,
    this.bucket31To60,
    this.bucket61To90,
    this.bucketOver90,
    this.total,
  });

  final String? bucket0To30;
  final String? bucket31To60;
  final String? bucket61To90;
  final String? bucketOver90;
  final String? total;

  factory FinanceAgingBuckets.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinanceAgingBuckets(
      bucket0To30: asJsonStringOrNull(map['bucket_0_30']),
      bucket31To60: asJsonStringOrNull(map['bucket_31_60']),
      bucket61To90: asJsonStringOrNull(map['bucket_61_90']),
      bucketOver90: asJsonStringOrNull(map['bucket_over_90']),
      total: asJsonStringOrNull(map['total']),
    );
  }
}

/// One partner's aging buckets.
class FinancePartnerAging {
  const FinancePartnerAging({this.partner, required this.buckets});

  final FinanceRef? partner;
  final FinanceAgingBuckets buckets;

  factory FinancePartnerAging.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinancePartnerAging(
      partner: map['partner'] == null
          ? null
          : FinanceRef.fromJson(map['partner']),
      buckets: FinanceAgingBuckets.fromJson(map['buckets']),
    );
  }
}

/// `GET /api/v1/ar-ap/aging` payload.
class FinanceAgingResult {
  const FinanceAgingResult({
    required this.asOf,
    required this.type,
    required this.partners,
    required this.totals,
  });

  final String asOf;
  final String type;
  final List<FinancePartnerAging> partners;
  final FinanceAgingBuckets totals;

  factory FinanceAgingResult.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FinanceAgingResult(
      asOf: asJsonString(map['as_of']),
      type: asJsonString(map['type']),
      partners: decodeJsonList(map['partners'], FinancePartnerAging.fromJson),
      totals: FinanceAgingBuckets.fromJson(map['totals']),
    );
  }
}
