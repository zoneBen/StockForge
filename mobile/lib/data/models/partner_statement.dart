import 'json_utils.dart';

/// Partner snapshot returned with ledgers and monthly statements.
class PartnerStatementPartner {
  const PartnerStatementPartner({
    required this.id,
    required this.code,
    required this.name,
    required this.partnerType,
  });

  final String id;
  final String code;
  final String name;
  final String partnerType;

  String get typeLabel => switch (partnerType) {
    'SUPPLIER' => '供应商',
    'CUSTOMER' => '客户',
    'BOTH' => '客户/供应商',
    _ => partnerType,
  };

  factory PartnerStatementPartner.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return PartnerStatementPartner(
      id: asJsonString(map['id']),
      code: asJsonString(map['code']),
      name: asJsonString(map['name']),
      partnerType: asJsonString(map['partner_type']),
    );
  }
}

class PartnerLedgerPeriod {
  const PartnerLedgerPeriod({required this.from, required this.to});

  final String from;
  final String to;

  factory PartnerLedgerPeriod.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return PartnerLedgerPeriod(
      from: asJsonString(map['from']),
      to: asJsonString(map['to']),
    );
  }
}

/// One approved partner movement with its running balance.
class PartnerLedgerRow {
  const PartnerLedgerRow({
    required this.date,
    required this.docNo,
    required this.type,
    required this.docType,
    required this.paymentType,
    required this.sourceKind,
    required this.summary,
    required this.increase,
    required this.decrease,
    required this.balance,
    required this.sourceId,
  });

  final String date;
  final String docNo;
  final String type;
  final String docType;
  final String paymentType;
  final String sourceKind; // DOCUMENT / PAYMENT
  final String summary;
  final String increase;
  final String decrease;
  final String balance;
  final String sourceId;

  bool get isDocument => sourceKind == 'DOCUMENT';

  factory PartnerLedgerRow.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return PartnerLedgerRow(
      date: asJsonString(map['date']),
      docNo: asJsonString(map['doc_no']),
      type: asJsonString(map['type']),
      docType: asJsonString(map['doc_type']),
      paymentType: asJsonString(map['payment_type']),
      sourceKind: asJsonString(map['source_kind'], fallback: 'DOCUMENT'),
      summary: asJsonString(map['summary']),
      increase: asJsonString(map['increase']),
      decrease: asJsonString(map['decrease']),
      balance: asJsonString(map['balance']),
      sourceId: asJsonString(map['source_id']),
    );
  }
}

/// `GET /api/v1/finance/partners/{id}/ledger` payload.
class PartnerLedger {
  const PartnerLedger({
    required this.partner,
    required this.period,
    required this.openingBalance,
    required this.increaseTotal,
    required this.decreaseTotal,
    required this.closingBalance,
    required this.rows,
  });

  final PartnerStatementPartner partner;
  final PartnerLedgerPeriod period;
  final String openingBalance;
  final String increaseTotal;
  final String decreaseTotal;
  final String closingBalance;
  final List<PartnerLedgerRow> rows;

  factory PartnerLedger.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return PartnerLedger(
      partner: PartnerStatementPartner.fromJson(map['partner']),
      period: PartnerLedgerPeriod.fromJson(map['period']),
      openingBalance: asJsonString(map['opening_balance']),
      increaseTotal: asJsonString(map['increase_total']),
      decreaseTotal: asJsonString(map['decrease_total']),
      closingBalance: asJsonString(map['closing_balance']),
      rows: decodeJsonList(map['rows'], PartnerLedgerRow.fromJson),
    );
  }
}

/// Ledger payload plus server pagination metadata.
class PartnerLedgerResult {
  const PartnerLedgerResult({
    required this.ledger,
    required this.page,
    required this.pageSize,
    required this.total,
    this.traceId,
  });

  final PartnerLedger ledger;
  final int page;
  final int pageSize;
  final int total;
  final String? traceId;

  bool get hasMore => rows.length < total;
  List<PartnerLedgerRow> get rows => ledger.rows;
}

abstract final class PartnerStatementStatus {
  static const String pending = 'PENDING';
  static const String approved = 'APPROVED';

  static const List<String> all = <String>[pending, approved];

  static String label(String status) => switch (status) {
    pending => '待审核',
    approved => '已审核',
    _ => status,
  };
}

/// List/approval row of one immutable monthly statement.
class PartnerStatementSummary {
  const PartnerStatementSummary({
    required this.id,
    required this.partner,
    required this.period,
    required this.periodStart,
    required this.periodEnd,
    required this.openingBalance,
    required this.increaseTotal,
    required this.decreaseTotal,
    required this.closingBalance,
    required this.lineCount,
    required this.status,
    required this.generatedAt,
    required this.approvedBy,
    required this.approvedAt,
  });

  final String id;
  final PartnerStatementPartner partner;
  final String period;
  final String periodStart;
  final String periodEnd;
  final String openingBalance;
  final String increaseTotal;
  final String decreaseTotal;
  final String closingBalance;
  final int lineCount;
  final String status;
  final String generatedAt;
  final String? approvedBy;
  final String? approvedAt;

  bool get isPending => status == PartnerStatementStatus.pending;
  String get statusLabel => PartnerStatementStatus.label(status);

  factory PartnerStatementSummary.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return PartnerStatementSummary(
      id: asJsonString(map['id']),
      partner: PartnerStatementPartner.fromJson(map['partner']),
      period: asJsonString(map['period']),
      periodStart: asJsonString(map['period_start']),
      periodEnd: asJsonString(map['period_end']),
      openingBalance: asJsonString(map['opening_balance']),
      increaseTotal: asJsonString(map['increase_total']),
      decreaseTotal: asJsonString(map['decrease_total']),
      closingBalance: asJsonString(map['closing_balance']),
      lineCount: asJsonInt(map['line_count']),
      status: asJsonString(map['status']),
      generatedAt: asJsonString(map['generated_at']),
      approvedBy: asJsonStringOrNull(map['approved_by']),
      approvedAt: asJsonStringOrNull(map['approved_at']),
    );
  }
}

/// One immutable line in a monthly statement snapshot.
class PartnerStatementLine {
  const PartnerStatementLine({
    required this.date,
    required this.docNo,
    required this.type,
    required this.summary,
    required this.increase,
    required this.decrease,
    required this.balance,
  });

  final String date;
  final String docNo;
  final String type;
  final String summary;
  final String increase;
  final String decrease;
  final String balance;

  factory PartnerStatementLine.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return PartnerStatementLine(
      date: asJsonString(map['date']),
      docNo: asJsonString(map['doc_no']),
      type: asJsonString(map['type']),
      summary: asJsonString(map['summary']),
      increase: asJsonString(map['increase']),
      decrease: asJsonString(map['decrease']),
      balance: asJsonString(map['balance']),
    );
  }
}

/// `GET /api/v1/finance/partner-statements/{id}` payload. The server embeds
/// the summary fields at the top level and adds `lines`.
class PartnerStatementDetail {
  const PartnerStatementDetail({required this.summary, required this.lines});

  final PartnerStatementSummary summary;
  final List<PartnerStatementLine> lines;

  String get id => summary.id;
  String get status => summary.status;
  bool get isPending => summary.isPending;

  factory PartnerStatementDetail.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return PartnerStatementDetail(
      summary: PartnerStatementSummary.fromJson(map),
      lines: decodeJsonList(map['lines'], PartnerStatementLine.fromJson),
    );
  }
}

/// `POST /api/v1/finance/partner-statements/ensure` result.
class EnsurePartnerStatementsResult {
  const EnsurePartnerStatementsResult({
    required this.generatedCount,
    required this.partnerCount,
    required this.throughPeriod,
  });

  final int generatedCount;
  final int partnerCount;
  final String throughPeriod;

  factory EnsurePartnerStatementsResult.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return EnsurePartnerStatementsResult(
      generatedCount: asJsonInt(map['generated_count']),
      partnerCount: asJsonInt(map['partner_count']),
      throughPeriod: asJsonString(map['through_period']),
    );
  }
}
