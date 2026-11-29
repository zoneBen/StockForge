import 'json_utils.dart';

class DashboardPeriod {
  const DashboardPeriod({required this.from, required this.to});

  final String from;
  final String to;

  factory DashboardPeriod.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardPeriod(
      from: asJsonString(map['from']),
      to: asJsonString(map['to']),
    );
  }
}

class DashboardSales {
  const DashboardSales({
    required this.amount,
    required this.docCount,
    required this.retailAmount,
    required this.retailCount,
    required this.returnAmount,
    required this.debtAmount,
  });

  final String amount;
  final int docCount;
  final String retailAmount;
  final int retailCount;
  final String returnAmount;
  final String debtAmount;

  factory DashboardSales.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardSales(
      amount: asJsonString(map['amount']),
      docCount: asJsonInt(map['doc_count']),
      retailAmount: asJsonString(map['retail_amount']),
      retailCount: asJsonInt(map['retail_count']),
      returnAmount: asJsonString(map['return_amount']),
      debtAmount: asJsonString(map['debt_amount']),
    );
  }
}

class DashboardPurchases {
  const DashboardPurchases({
    required this.amount,
    required this.docCount,
    required this.returnAmount,
  });

  final String amount;
  final int docCount;
  final String returnAmount;

  factory DashboardPurchases.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardPurchases(
      amount: asJsonString(map['amount']),
      docCount: asJsonInt(map['doc_count']),
      returnAmount: asJsonString(map['return_amount']),
    );
  }
}

class DashboardBalance {
  const DashboardBalance({
    required this.openAmount,
    required this.openCount,
    required this.overdueAmount,
    required this.overdueCount,
  });

  final String openAmount;
  final int openCount;
  final String overdueAmount;
  final int overdueCount;

  factory DashboardBalance.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardBalance(
      openAmount: asJsonString(map['open_amount']),
      openCount: asJsonInt(map['open_count']),
      overdueAmount: asJsonString(map['overdue_amount']),
      overdueCount: asJsonInt(map['overdue_count']),
    );
  }
}

class DashboardStock {
  const DashboardStock({
    required this.skuCount,
    required this.lowStockCount,
    required this.stockValue,
  });

  final int skuCount;
  final int lowStockCount;
  final String? stockValue;

  factory DashboardStock.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardStock(
      skuCount: asJsonInt(map['sku_count']),
      lowStockCount: asJsonInt(map['low_stock_count']),
      stockValue: asJsonStringOrNull(map['stock_value']),
    );
  }
}

class DashboardManufacturing {
  const DashboardManufacturing({
    required this.openCount,
    required this.inProgressCount,
    required this.overdueCount,
    required this.completedInPeriod,
  });

  final int openCount;
  final int inProgressCount;
  final int overdueCount;
  final int completedInPeriod;

  factory DashboardManufacturing.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardManufacturing(
      openCount: asJsonInt(map['open_count']),
      inProgressCount: asJsonInt(map['in_progress_count']),
      overdueCount: asJsonInt(map['overdue_count']),
      completedInPeriod: asJsonInt(map['completed_in_period']),
    );
  }
}

class DashboardCash {
  const DashboardCash({required this.balance, this.payables, this.netBalance});

  final String balance;
  final String? payables;
  final String? netBalance;

  factory DashboardCash.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardCash(
      balance: asJsonString(map['balance']),
      payables: asJsonStringOrNull(map['payables']),
      netBalance: asJsonStringOrNull(map['net_balance']),
    );
  }
}

class DashboardSummary {
  const DashboardSummary({
    required this.period,
    required this.sales,
    required this.purchases,
    required this.receivables,
    required this.payables,
    required this.stock,
    required this.manufacturing,
    required this.cash,
    required this.generatedAt,
  });

  final DashboardPeriod period;
  final DashboardSales? sales;
  final DashboardPurchases? purchases;
  final DashboardBalance? receivables;
  final DashboardBalance? payables;
  final DashboardStock? stock;
  final DashboardManufacturing? manufacturing;
  final DashboardCash? cash;
  final String generatedAt;

  factory DashboardSummary.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardSummary(
      period: DashboardPeriod.fromJson(map['period']),
      sales: map['sales'] == null
          ? null
          : DashboardSales.fromJson(map['sales']),
      purchases: map['purchases'] == null
          ? null
          : DashboardPurchases.fromJson(map['purchases']),
      receivables: map['receivables'] == null
          ? null
          : DashboardBalance.fromJson(map['receivables']),
      payables: map['payables'] == null
          ? null
          : DashboardBalance.fromJson(map['payables']),
      stock: map['stock'] == null
          ? null
          : DashboardStock.fromJson(map['stock']),
      manufacturing: map['manufacturing'] == null
          ? null
          : DashboardManufacturing.fromJson(map['manufacturing']),
      cash: map['cash'] == null ? null : DashboardCash.fromJson(map['cash']),
      generatedAt: asJsonString(map['generated_at']),
    );
  }
}

class DashboardTrendPoint {
  const DashboardTrendPoint({required this.date, required this.value});

  final String date;
  final String value;

  factory DashboardTrendPoint.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardTrendPoint(
      date: asJsonString(map['date']),
      value: asJsonString(map['value']),
    );
  }
}

class DashboardTrendSeries {
  const DashboardTrendSeries({
    required this.code,
    required this.label,
    required this.total,
    required this.points,
  });

  final String code;
  final String label;
  final String total;
  final List<DashboardTrendPoint> points;

  factory DashboardTrendSeries.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardTrendSeries(
      code: asJsonString(map['code']),
      label: asJsonString(map['label']),
      total: asJsonString(map['total']),
      points: List<DashboardTrendPoint>.unmodifiable(
        asJsonList(map['points']).map(DashboardTrendPoint.fromJson),
      ),
    );
  }
}

class DashboardTrends {
  const DashboardTrends({
    required this.period,
    required this.series,
    required this.generatedAt,
  });

  final DashboardPeriod period;
  final List<DashboardTrendSeries> series;
  final String generatedAt;

  factory DashboardTrends.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardTrends(
      period: DashboardPeriod.fromJson(map['period']),
      series: List<DashboardTrendSeries>.unmodifiable(
        asJsonList(map['series']).map(DashboardTrendSeries.fromJson),
      ),
      generatedAt: asJsonString(map['generated_at']),
    );
  }
}

class DashboardTodo {
  const DashboardTodo({
    required this.code,
    required this.title,
    required this.detail,
    required this.count,
    required this.amount,
    required this.severity,
    required this.link,
  });

  final String code;
  final String title;
  final String detail;
  final int count;
  final String? amount;
  final String severity;
  final String link;

  factory DashboardTodo.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardTodo(
      code: asJsonString(map['code']),
      title: asJsonString(map['title']),
      detail: asJsonString(map['detail']),
      count: asJsonInt(map['count']),
      amount: asJsonStringOrNull(map['amount']),
      severity: asJsonString(map['severity'], fallback: 'info'),
      link: asJsonString(map['link']),
    );
  }
}

class DashboardTodos {
  const DashboardTodos({required this.items, required this.generatedAt});

  final List<DashboardTodo> items;
  final String generatedAt;

  factory DashboardTodos.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DashboardTodos(
      items: List<DashboardTodo>.unmodifiable(
        asJsonList(map['items']).map(DashboardTodo.fromJson),
      ),
      generatedAt: asJsonString(map['generated_at']),
    );
  }
}
