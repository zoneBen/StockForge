import '../../core/utils/money.dart';
import '../../data/models/dashboard.dart';

/// One compact KPI in the mobile business snapshot.
class SnapshotMetric {
  const SnapshotMetric({
    required this.label,
    required this.value,
    required this.detail,
    required this.tone,
    required this.locked,
    this.route,
  });

  final String label;
  final String value;
  final String detail;

  /// `sales`, `purchase`, `receivable`, `stock`, `workorder`, `cash` or
  /// `muted`.
  final String tone;
  final bool locked;

  /// Drill-down route; null when the metric is locked or has no detail page.
  final String? route;
}

List<SnapshotMetric> buildSnapshotMetrics(DashboardSummary summary) {
  final sales = summary.sales;
  final purchases = summary.purchases;
  final receivables = summary.receivables;
  final stock = summary.stock;
  final manufacturing = summary.manufacturing;
  final cash = summary.cash;
  final periodQuery = _periodQuery(summary.period);

  return <SnapshotMetric>[
    SnapshotMetric(
      label: '销售额',
      value: sales == null ? '—' : _money(sales.amount),
      detail: sales == null ? '无报表权限' : '${sales.docCount} 张单据',
      tone: sales == null ? 'muted' : 'sales',
      locked: sales == null,
      route: sales == null ? null : '/dashboard/sales-documents$periodQuery',
    ),
    SnapshotMetric(
      label: '采购额',
      value: purchases == null ? '—' : _money(purchases.amount),
      detail: purchases == null ? '无报表权限' : '${purchases.docCount} 张单据',
      tone: purchases == null ? 'muted' : 'purchase',
      locked: purchases == null,
      route: purchases == null
          ? null
          : '/dashboard/purchase-documents$periodQuery',
    ),
    SnapshotMetric(
      label: '应收未收',
      value: receivables == null ? '—' : _money(receivables.openAmount),
      detail: receivables == null
          ? '无应收权限'
          : '逾期 ${receivables.overdueCount} 张',
      tone: receivables == null ? 'muted' : 'receivable',
      locked: receivables == null,
      route: receivables == null ? null : '/dashboard/receivables',
    ),
    SnapshotMetric(
      label: '库存预警',
      value: stock == null ? '—' : '${stock.lowStockCount}',
      detail: stock == null ? '无库存权限' : '有货 SKU ${stock.skuCount}',
      tone: stock == null ? 'muted' : 'stock',
      locked: stock == null,
      route: stock == null ? null : '/dashboard/stock-alerts',
    ),
    SnapshotMetric(
      label: '在制工作单',
      value: manufacturing == null ? '—' : '${manufacturing.openCount}',
      detail: manufacturing == null
          ? '无生产权限'
          : '逾期 ${manufacturing.overdueCount}',
      tone: manufacturing == null ? 'muted' : 'workorder',
      locked: manufacturing == null,
      route: manufacturing == null ? null : '/dashboard/work-orders',
    ),
    SnapshotMetric(
      label: '资金余额',
      value: cash == null ? '—' : _money(cash.netBalance ?? cash.balance),
      detail: cash == null
          ? '无资金权限'
          : cash.payables == null
          ? '账户范围合计'
          : '账户 ${_money(cash.balance)} · 应付 ${_money(cash.payables ?? "")}',
      tone: cash == null ? 'muted' : 'cash',
      locked: cash == null,
      route: cash == null ? null : '/dashboard/cash-accounts',
    ),
  ];
}

String _periodQuery(DashboardPeriod period) {
  final params = <String>[
    if (period.from.isNotEmpty) 'from=${Uri.encodeQueryComponent(period.from)}',
    if (period.to.isNotEmpty) 'to=${Uri.encodeQueryComponent(period.to)}',
  ];
  if (params.isEmpty) return '';
  return '?${params.join('&')}';
}

/// Maps a server todo to a mobile route. Server links are adapted here so
/// `/dashboard/stock-alerts` and `/dashboard/work-orders` resolve directly.
String todoRoute(DashboardTodo todo) {
  return switch (todo.code) {
    'LOW_STOCK' => '/dashboard/stock-alerts',
    'OVERDUE_AR' => '/dashboard/receivables',
    'OVERDUE_AP' => '/finance/arap?type=AP',
    'WORK_ORDER_DUE' => '/dashboard/work-orders',
    _ => _adaptTodoLink(todo.link) ?? '/documents',
  };
}

String? _adaptTodoLink(String link) {
  if (link.isEmpty) return null;
  if (link.startsWith('/dashboard/stock-alerts')) {
    return '/dashboard/stock-alerts';
  }
  if (link.startsWith('/dashboard/work-orders')) {
    return '/dashboard/work-orders';
  }
  if (link.startsWith('/finance/ar-ap')) return '/finance/arap';
  if (link.startsWith('/documents')) return '/documents';
  return null;
}

String formatSnapshotMoney(String? value) =>
    value == null || value.isEmpty ? '—' : _money(value);

String _money(String value) {
  final formatted = Money.format(value);
  return formatted.isEmpty ? '—' : '¥$formatted';
}
