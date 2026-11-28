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
  });

  final String label;
  final String value;
  final String detail;

  /// `sales`, `receivable`, `stock`, `workorder`, `cash` or `muted`.
  final String tone;
  final bool locked;
}

List<SnapshotMetric> buildSnapshotMetrics(DashboardSummary summary) {
  final sales = summary.sales;
  final receivables = summary.receivables;
  final stock = summary.stock;
  final manufacturing = summary.manufacturing;
  final cash = summary.cash;

  return <SnapshotMetric>[
    SnapshotMetric(
      label: '销售额',
      value: sales == null ? '—' : _money(sales.amount),
      detail: sales == null ? '无报表权限' : '${sales.docCount} 张单据',
      tone: sales == null ? 'muted' : 'sales',
      locked: sales == null,
    ),
    SnapshotMetric(
      label: '应收未收',
      value: receivables == null ? '—' : _money(receivables.openAmount),
      detail: receivables == null
          ? '无应收权限'
          : '逾期 ${receivables.overdueCount} 张',
      tone: receivables == null ? 'muted' : 'receivable',
      locked: receivables == null,
    ),
    SnapshotMetric(
      label: '库存预警',
      value: stock == null ? '—' : '${stock.lowStockCount}',
      detail: stock == null ? '无库存权限' : '有货 SKU ${stock.skuCount}',
      tone: stock == null ? 'muted' : 'stock',
      locked: stock == null,
    ),
    SnapshotMetric(
      label: '在制工作单',
      value: manufacturing == null ? '—' : '${manufacturing.openCount}',
      detail: manufacturing == null
          ? '无生产权限'
          : '逾期 ${manufacturing.overdueCount}',
      tone: manufacturing == null ? 'muted' : 'workorder',
      locked: manufacturing == null,
    ),
    SnapshotMetric(
      label: '资金余额',
      value: cash == null ? '—' : _money(cash.balance),
      detail: cash == null ? '无资金权限' : '账户范围合计',
      tone: cash == null ? 'muted' : 'cash',
      locked: cash == null,
    ),
  ];
}

/// Maps a server todo link to the mobile route.
String todoRoute(DashboardTodo todo) {
  return switch (todo.code) {
    'LOW_STOCK' => '/inventory',
    'OVERDUE_AR' || 'OVERDUE_AP' => '/finance/arap',
    'WORK_ORDER_DUE' => '/manufacturing/work-orders',
    _ => '/documents',
  };
}

String formatSnapshotMoney(String? value) =>
    value == null || value.isEmpty ? '—' : _money(value);

String _money(String value) {
  final formatted = Money.format(value);
  return formatted.isEmpty ? '—' : '¥$formatted';
}
