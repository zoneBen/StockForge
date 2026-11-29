import 'dashboard.dart';
import 'json_utils.dart';

/// Pagination block embedded in dashboard drill-down payloads.
class DashboardPagination {
  const DashboardPagination({
    required this.page,
    required this.pageSize,
    required this.total,
  });

  final int page;
  final int pageSize;
  final int total;

  bool get hasMore => page * pageSize < total;

  factory DashboardPagination.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardPagination(
      page: asJsonInt(map['page'], fallback: 1),
      pageSize: asJsonInt(map['page_size'], fallback: 20),
      total: asJsonInt(map['total']),
    );
  }
}

// ---------------------------------------------------------------------------
// Sales / purchase documents
// ---------------------------------------------------------------------------

class DashboardDocumentRow {
  const DashboardDocumentRow({
    required this.id,
    required this.docNo,
    required this.docType,
    required this.docDate,
    required this.partnerName,
    required this.warehouseName,
    required this.totalAmount,
    required this.debtAmount,
    required this.status,
  });

  final String id;
  final String docNo;
  final String docType;
  final String docDate;
  final String partnerName;
  final String warehouseName;
  final String totalAmount;
  final String debtAmount;
  final String status;

  factory DashboardDocumentRow.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardDocumentRow(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      docType: asJsonString(map['doc_type']),
      docDate: asJsonString(map['doc_date']),
      partnerName: asJsonString(map['partner_name']),
      warehouseName: asJsonString(map['warehouse_name']),
      totalAmount: asJsonString(map['total_amount']),
      debtAmount: asJsonString(map['debt_amount']),
      status: asJsonString(map['status']),
    );
  }
}

class DashboardDocumentTotals {
  const DashboardDocumentTotals({required this.amount, required this.count});

  final String amount;
  final int count;

  factory DashboardDocumentTotals.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardDocumentTotals(
      amount: asJsonString(map['amount']),
      count: asJsonInt(map['count']),
    );
  }
}

class DashboardDocumentPage {
  const DashboardDocumentPage({
    required this.period,
    required this.items,
    required this.totals,
    required this.pagination,
  });

  final DashboardPeriod period;
  final List<DashboardDocumentRow> items;
  final DashboardDocumentTotals totals;
  final DashboardPagination pagination;

  factory DashboardDocumentPage.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardDocumentPage(
      period: DashboardPeriod.fromJson(map['period']),
      items: decodeJsonList(map['items'], DashboardDocumentRow.fromJson),
      totals: DashboardDocumentTotals.fromJson(map['totals']),
      pagination: DashboardPagination.fromJson(map['pagination']),
    );
  }
}

// ---------------------------------------------------------------------------
// Open receivables
// ---------------------------------------------------------------------------

class DashboardReceivableRow {
  const DashboardReceivableRow({
    required this.id,
    required this.docNo,
    required this.docType,
    required this.docDate,
    required this.customer,
    required this.totalAmount,
    required this.paidAmount,
    required this.debtAmount,
    required this.dueDate,
    required this.overdueDays,
    required this.status,
  });

  final String id;
  final String docNo;
  final String docType;
  final String docDate;
  final String customer;
  final String totalAmount;
  final String paidAmount;
  final String debtAmount;
  final String dueDate;
  final int overdueDays;
  final String status;

  factory DashboardReceivableRow.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardReceivableRow(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      docType: asJsonString(map['doc_type']),
      docDate: asJsonString(map['doc_date']),
      customer: asJsonString(map['customer']),
      totalAmount: asJsonString(map['total_amount']),
      paidAmount: asJsonString(map['paid_amount']),
      debtAmount: asJsonString(map['debt_amount']),
      dueDate: asJsonString(map['due_date']),
      overdueDays: asJsonInt(map['overdue_days']),
      status: asJsonString(map['status']),
    );
  }
}

class DashboardReceivablesTotals {
  const DashboardReceivablesTotals({
    required this.openAmount,
    required this.openCount,
    required this.overdueAmount,
    required this.overdueCount,
  });

  final String openAmount;
  final int openCount;
  final String overdueAmount;
  final int overdueCount;

  factory DashboardReceivablesTotals.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardReceivablesTotals(
      openAmount: asJsonString(map['open_amount']),
      openCount: asJsonInt(map['open_count']),
      overdueAmount: asJsonString(map['overdue_amount']),
      overdueCount: asJsonInt(map['overdue_count']),
    );
  }
}

class DashboardReceivablesPage {
  const DashboardReceivablesPage({
    required this.asOf,
    required this.items,
    required this.totals,
    required this.pagination,
  });

  final String asOf;
  final List<DashboardReceivableRow> items;
  final DashboardReceivablesTotals totals;
  final DashboardPagination pagination;

  factory DashboardReceivablesPage.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardReceivablesPage(
      asOf: asJsonString(map['as_of']),
      items: decodeJsonList(map['items'], DashboardReceivableRow.fromJson),
      totals: DashboardReceivablesTotals.fromJson(map['totals']),
      pagination: DashboardPagination.fromJson(map['pagination']),
    );
  }
}

// ---------------------------------------------------------------------------
// Low stock alerts
// ---------------------------------------------------------------------------

class DashboardStockAlertRow {
  const DashboardStockAlertRow({
    required this.productId,
    required this.productCode,
    required this.productName,
    required this.spec,
    required this.sku,
    required this.warehouseId,
    required this.warehouseName,
    required this.currentQty,
    required this.safeStock,
    required this.shortage,
    required this.unit,
  });

  final String productId;
  final String productCode;
  final String productName;
  final String? spec;
  final String? sku;
  final String? warehouseId;
  final String? warehouseName;
  final String currentQty;
  final String safeStock;
  final String shortage;
  final String unit;

  factory DashboardStockAlertRow.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardStockAlertRow(
      productId: asJsonString(map['product_id']),
      productCode: asJsonString(map['product_code']),
      productName: asJsonString(map['product_name']),
      spec: asJsonStringOrNull(map['spec']),
      sku: asJsonStringOrNull(map['sku']),
      warehouseId: asJsonStringOrNull(map['warehouse_id']),
      warehouseName: asJsonStringOrNull(map['warehouse_name']),
      currentQty: asJsonString(map['current_qty']),
      safeStock: asJsonString(map['safe_stock']),
      shortage: asJsonString(map['shortage']),
      unit: asJsonString(map['unit']),
    );
  }
}

class DashboardStockAlertsTotals {
  const DashboardStockAlertsTotals({required this.alertCount});

  final int alertCount;

  factory DashboardStockAlertsTotals.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardStockAlertsTotals(
      alertCount: asJsonInt(map['alert_count']),
    );
  }
}

class DashboardStockAlertsPage {
  const DashboardStockAlertsPage({
    required this.items,
    required this.totals,
    required this.pagination,
  });

  final List<DashboardStockAlertRow> items;
  final DashboardStockAlertsTotals totals;
  final DashboardPagination pagination;

  factory DashboardStockAlertsPage.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardStockAlertsPage(
      items: decodeJsonList(map['items'], DashboardStockAlertRow.fromJson),
      totals: DashboardStockAlertsTotals.fromJson(map['totals']),
      pagination: DashboardPagination.fromJson(map['pagination']),
    );
  }
}

// ---------------------------------------------------------------------------
// Work orders
// ---------------------------------------------------------------------------

class DashboardWorkOrderRow {
  const DashboardWorkOrderRow({
    required this.id,
    required this.docNo,
    required this.productCode,
    required this.productName,
    required this.unit,
    required this.plannedQty,
    required this.completedQty,
    required this.progressPercent,
    required this.status,
    required this.plannedFinish,
    required this.overdue,
    required this.overdueDays,
  });

  final String id;
  final String docNo;
  final String productCode;
  final String productName;
  final String unit;
  final String plannedQty;
  final String completedQty;
  final int progressPercent;
  final String status;
  final String? plannedFinish;
  final bool overdue;
  final int overdueDays;

  factory DashboardWorkOrderRow.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardWorkOrderRow(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      productCode: asJsonString(map['product_code']),
      productName: asJsonString(map['product_name']),
      unit: asJsonString(map['unit']),
      plannedQty: asJsonString(map['planned_qty']),
      completedQty: asJsonString(map['completed_qty']),
      progressPercent: asJsonInt(map['progress_percent']),
      status: asJsonString(map['status']),
      plannedFinish: asJsonStringOrNull(map['planned_finish']),
      overdue: asJsonBool(map['overdue']),
      overdueDays: asJsonInt(map['overdue_days']),
    );
  }
}

class DashboardWorkOrdersTotals {
  const DashboardWorkOrdersTotals({
    required this.openCount,
    required this.inProgressCount,
    required this.overdueCount,
  });

  final int openCount;
  final int inProgressCount;
  final int overdueCount;

  factory DashboardWorkOrdersTotals.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardWorkOrdersTotals(
      openCount: asJsonInt(map['open_count']),
      inProgressCount: asJsonInt(map['in_progress_count']),
      overdueCount: asJsonInt(map['overdue_count']),
    );
  }
}

class DashboardWorkOrdersPage {
  const DashboardWorkOrdersPage({
    required this.asOf,
    required this.items,
    required this.totals,
    required this.pagination,
  });

  final String asOf;
  final List<DashboardWorkOrderRow> items;
  final DashboardWorkOrdersTotals totals;
  final DashboardPagination pagination;

  factory DashboardWorkOrdersPage.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardWorkOrdersPage(
      asOf: asJsonString(map['as_of']),
      items: decodeJsonList(map['items'], DashboardWorkOrderRow.fromJson),
      totals: DashboardWorkOrdersTotals.fromJson(map['totals']),
      pagination: DashboardPagination.fromJson(map['pagination']),
    );
  }
}

// ---------------------------------------------------------------------------
// Cash accounts
// ---------------------------------------------------------------------------

class DashboardCashAccountRow {
  const DashboardCashAccountRow({
    required this.id,
    required this.name,
    required this.accountType,
    required this.balance,
  });

  final String id;
  final String name;
  final String accountType;
  final String balance;

  factory DashboardCashAccountRow.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardCashAccountRow(
      id: asJsonString(map['id']),
      name: asJsonString(map['name']),
      accountType: asJsonString(map['account_type']),
      balance: asJsonString(map['balance']),
    );
  }
}

class DashboardCashAccountsTotals {
  const DashboardCashAccountsTotals({
    required this.totalBalance,
    required this.payables,
    required this.netCash,
  });

  final String totalBalance;
  final String? payables;
  final String netCash;

  factory DashboardCashAccountsTotals.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardCashAccountsTotals(
      totalBalance: asJsonString(map['total_balance']),
      payables: asJsonStringOrNull(map['payables']),
      netCash: asJsonString(map['net_cash']),
    );
  }
}

class DashboardCashAccountsPage {
  const DashboardCashAccountsPage({
    required this.asOf,
    required this.accounts,
    required this.totals,
  });

  final String asOf;
  final List<DashboardCashAccountRow> accounts;
  final DashboardCashAccountsTotals totals;

  factory DashboardCashAccountsPage.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardCashAccountsPage(
      asOf: asJsonString(map['as_of']),
      accounts: decodeJsonList(
        map['accounts'],
        DashboardCashAccountRow.fromJson,
      ),
      totals: DashboardCashAccountsTotals.fromJson(map['totals']),
    );
  }
}
