import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/money.dart';
import '../../data/models/dashboard_drilldown.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/document_status.dart';
import '../../data/models/finance.dart';
import '../../data/models/manufacturing.dart';
import '../../data/repositories/dashboard_repository.dart';
import '../../data/repositories/manufacturing_repository.dart';

/// One dashboard KPI drill-down destination.
enum DashboardDrilldownKind {
  salesDocuments(
    path: '/dashboard/sales-documents',
    title: '销售单据',
    permission: Perm.reportingSalesView,
    searchHint: '搜索单据号 / 客户',
    supportsSearch: true,
    emptyMessage: '所选期间没有销售单据。',
  ),
  purchaseDocuments(
    path: '/dashboard/purchase-documents',
    title: '采购单据',
    permission: Perm.reportingPurchaseView,
    searchHint: '搜索单据号 / 供应商',
    supportsSearch: true,
    emptyMessage: '所选期间没有采购单据。',
  ),
  receivables(
    path: '/dashboard/receivables',
    title: '应收未收',
    permission: Perm.financeARAPView,
    searchHint: '搜索单据号 / 客户',
    supportsSearch: true,
    emptyMessage: '当前没有未结应收单据。',
  ),
  stockAlerts(
    path: '/dashboard/stock-alerts',
    title: '库存预警',
    permission: Perm.reportingStockView,
    searchHint: '搜索商品编码 / 名称',
    supportsSearch: true,
    emptyMessage: '当前没有低于安全库存的商品。',
  ),
  workOrders(
    path: '/dashboard/work-orders',
    title: '在制工作单',
    permission: Perm.manufacturingWorkOrderView,
    searchHint: '搜索工作单号 / 产品',
    supportsSearch: true,
    emptyMessage: '当前没有未完成的工作单。',
  ),
  cashAccounts(
    path: '/dashboard/cash-accounts',
    title: '资金余额',
    permission: Perm.financeAccountView,
    searchHint: '',
    supportsSearch: false,
    emptyMessage: '当前账号范围内没有启用的资金账户。',
  );

  const DashboardDrilldownKind({
    required this.path,
    required this.title,
    required this.permission,
    required this.searchHint,
    required this.supportsSearch,
    required this.emptyMessage,
  });

  final String path;
  final String title;
  final String permission;
  final String searchHint;
  final bool supportsSearch;
  final String emptyMessage;

  bool get isCash => this == DashboardDrilldownKind.cashAccounts;
}

/// Immutable identity of one drill-down controller instance.
@immutable
class DashboardDrilldownArgs {
  const DashboardDrilldownArgs({
    required this.kind,
    this.from,
    this.to,
    this.warehouseId,
  });

  final DashboardDrilldownKind kind;
  final String? from;
  final String? to;
  final String? warehouseId;

  @override
  bool operator ==(Object other) {
    return other is DashboardDrilldownArgs &&
        other.kind == kind &&
        other.from == from &&
        other.to == to &&
        other.warehouseId == warehouseId;
  }

  @override
  int get hashCode => Object.hash(kind, from, to, warehouseId);
}

/// One headline number above a drill-down list.
@immutable
class DrilldownMetric {
  const DrilldownMetric({
    required this.label,
    required this.value,
    this.isMoney = false,
    this.tone = 'neutral',
  });

  final String label;
  final String value;
  final bool isMoney;
  final String tone; // primary / danger / warning / neutral
}

/// Uniform row rendered by the generic drill-down page.
@immutable
class DrilldownEntry {
  const DrilldownEntry({
    required this.key,
    required this.title,
    required this.subtitle,
    required this.meta,
    this.amount,
    this.trailing,
    this.badge,
    this.badgeTone = 'neutral',
    this.route,
    this.routePermission,
  });

  final String key;
  final String title;
  final String subtitle;
  final String meta;
  final String? amount;
  final String? trailing;
  final String? badge;
  final String badgeTone; // danger / warning / neutral
  final String? route;
  final String? routePermission;
}

@immutable
class DashboardDrilldownState {
  const DashboardDrilldownState({
    required this.kind,
    this.entries = const <DrilldownEntry>[],
    this.metrics = const <DrilldownMetric>[],
    this.caption = '',
    this.query = '',
    this.warehouseId,
    this.warehouseName,
    this.loading = false,
    this.loadingMore = false,
    this.page = 1,
    this.pageSize = 20,
    this.total = 0,
    this.shortageEntries = const <DrilldownEntry>[],
    this.shortageTotal = 0,
    this.shortageVisible = false,
    this.shortageLoading = false,
    this.shortageError,
    this.error,
    this.traceId,
  });

  final DashboardDrilldownKind kind;
  final List<DrilldownEntry> entries;
  final List<DrilldownMetric> metrics;
  final String caption;
  final String query;
  final String? warehouseId;
  final String? warehouseName;
  final bool loading;
  final bool loadingMore;
  final int page;
  final int pageSize;
  final int total;
  final List<DrilldownEntry> shortageEntries;
  final int shortageTotal;
  final bool shortageVisible;
  final bool shortageLoading;
  final String? shortageError;
  final String? error;
  final String? traceId;

  bool get hasMore => !kind.isCash && entries.length < total;

  DashboardDrilldownState copyWith({
    List<DrilldownEntry>? entries,
    List<DrilldownMetric>? metrics,
    String? caption,
    String? query,
    String? warehouseId,
    String? warehouseName,
    bool clearWarehouse = false,
    bool? loading,
    bool? loadingMore,
    int? page,
    int? pageSize,
    int? total,
    List<DrilldownEntry>? shortageEntries,
    int? shortageTotal,
    bool? shortageVisible,
    bool? shortageLoading,
    String? shortageError,
    String? error,
    String? traceId,
    bool clearError = false,
    bool clearShortageError = false,
  }) {
    return DashboardDrilldownState(
      kind: kind,
      entries: entries ?? this.entries,
      metrics: metrics ?? this.metrics,
      caption: caption ?? this.caption,
      query: query ?? this.query,
      warehouseId: clearWarehouse ? null : warehouseId ?? this.warehouseId,
      warehouseName: clearWarehouse
          ? null
          : warehouseName ?? this.warehouseName,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      page: page ?? this.page,
      pageSize: pageSize ?? this.pageSize,
      total: total ?? this.total,
      shortageEntries: shortageEntries ?? this.shortageEntries,
      shortageTotal: shortageTotal ?? this.shortageTotal,
      shortageVisible: shortageVisible ?? this.shortageVisible,
      shortageLoading: shortageLoading ?? this.shortageLoading,
      shortageError: clearShortageError
          ? null
          : shortageError ?? this.shortageError,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

typedef _DrilldownPayload = ({
  List<DrilldownEntry> entries,
  List<DrilldownMetric> metrics,
  String caption,
  int total,
});

/// Result of the parallel work-order shortage request; failures are kept
/// separate so the safety-stock list still renders.
@immutable
class _ShortageResult {
  const _ShortageResult({
    this.entries = const <DrilldownEntry>[],
    this.total = 0,
    this.error,
  });

  final List<DrilldownEntry> entries;
  final int total;
  final String? error;
}

class DashboardDrilldownController extends Notifier<DashboardDrilldownState> {
  DashboardDrilldownController(this.args);

  final DashboardDrilldownArgs args;
  bool _disposed = false;

  @override
  DashboardDrilldownState build() {
    ref.onDispose(() => _disposed = true);
    Future<void>.microtask(refresh);
    return DashboardDrilldownState(
      kind: args.kind,
      warehouseId: args.warehouseId,
      loading: true,
    );
  }

  DashboardRepository get _repository => ref.read(dashboardRepositoryProvider);

  bool get _canViewShortage =>
      ref.read(capabilitiesProvider)?.can(Perm.manufacturingWorkOrderView) ??
      false;

  Future<_ShortageResult> _loadShortage() async {
    try {
      final rows = await ref
          .read(manufacturingRepositoryProvider)
          .listShortage();
      // The server already drops non-positive rows, but filter defensively so
      // an older/rolled-back server can never render an empty shortage table.
      final entries = rows
          .where((row) => (num.tryParse(row.shortageQty.trim()) ?? 0) > 0)
          .map(_shortageEntry)
          .toList(growable: false);
      return _ShortageResult(entries: entries, total: entries.length);
    } on ApiException catch (error) {
      return _ShortageResult(error: error.message);
    } on Exception catch (error) {
      return _ShortageResult(error: error.toString());
    }
  }

  Future<void> setQuery(String query) async {
    if (state.query == query) return;
    state = state.copyWith(query: query);
    await refresh();
  }

  Future<void> setWarehouse(String? warehouseId, {String? name}) async {
    state = warehouseId == null
        ? state.copyWith(clearWarehouse: true)
        : state.copyWith(warehouseId: warehouseId, warehouseName: name);
    await refresh();
  }

  Future<void> refresh() async {
    if (_disposed) return;
    final stockMode = state.kind == DashboardDrilldownKind.stockAlerts;
    final canShortage = stockMode && _canViewShortage;
    state = state.copyWith(
      loading: true,
      clearError: true,
      shortageVisible: canShortage,
      shortageLoading: canShortage,
      shortageEntries: const <DrilldownEntry>[],
      shortageTotal: 0,
      clearShortageError: true,
    );
    final shortageFuture = canShortage
        ? _loadShortage()
        : Future<_ShortageResult>.value(const _ShortageResult());
    try {
      final payload = await _fetch(1);
      final shortage = await shortageFuture;
      if (_disposed) return;
      state = state.copyWith(
        entries: payload.entries,
        metrics: payload.metrics,
        caption: payload.caption,
        page: 1,
        total: payload.total,
        loading: false,
        clearError: true,
        shortageVisible: canShortage,
        shortageLoading: false,
        shortageEntries: shortage.entries,
        shortageTotal: shortage.total,
        shortageError: shortage.error,
      );
    } on ApiException catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        loading: false,
        shortageLoading: false,
        error: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        loading: false,
        shortageLoading: false,
        error: error.toString(),
      );
    }
  }

  Future<void> loadMore() async {
    if (_disposed ||
        state.kind.isCash ||
        state.loading ||
        state.loadingMore ||
        !state.hasMore) {
      return;
    }
    state = state.copyWith(loadingMore: true, clearError: true);
    try {
      final payload = await _fetch(state.page + 1);
      if (_disposed) return;
      state = state.copyWith(
        entries: <DrilldownEntry>[...state.entries, ...payload.entries],
        page: state.page + 1,
        total: payload.total,
        loadingMore: false,
      );
    } on ApiException catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        loadingMore: false,
        error: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (_disposed) return;
      state = state.copyWith(loadingMore: false, error: error.toString());
    }
  }

  Future<_DrilldownPayload> _fetch(int page) async {
    final repo = _repository;
    switch (args.kind) {
      case DashboardDrilldownKind.salesDocuments:
        final data = await repo.salesDocuments(
          from: args.from,
          to: args.to,
          q: state.query,
          page: page,
          pageSize: state.pageSize,
        );
        return (
          entries: data.items.map(_documentEntry).toList(growable: false),
          metrics: <DrilldownMetric>[
            DrilldownMetric(
              label: '销售额',
              value: data.totals.amount,
              isMoney: true,
              tone: 'primary',
            ),
            DrilldownMetric(label: '单据数', value: '${data.totals.count}'),
          ],
          caption: _periodCaption(data.period.from, data.period.to),
          total: data.pagination.total,
        );
      case DashboardDrilldownKind.purchaseDocuments:
        final data = await repo.purchaseDocuments(
          from: args.from,
          to: args.to,
          q: state.query,
          page: page,
          pageSize: state.pageSize,
        );
        return (
          entries: data.items.map(_documentEntry).toList(growable: false),
          metrics: <DrilldownMetric>[
            DrilldownMetric(
              label: '采购额',
              value: data.totals.amount,
              isMoney: true,
              tone: 'primary',
            ),
            DrilldownMetric(label: '单据数', value: '${data.totals.count}'),
          ],
          caption: _periodCaption(data.period.from, data.period.to),
          total: data.pagination.total,
        );
      case DashboardDrilldownKind.receivables:
        final data = await repo.receivables(
          q: state.query,
          page: page,
          pageSize: state.pageSize,
        );
        return (
          entries: data.items.map(_receivableEntry).toList(growable: false),
          metrics: <DrilldownMetric>[
            DrilldownMetric(
              label: '未结金额',
              value: data.totals.openAmount,
              isMoney: true,
              tone: 'danger',
            ),
            DrilldownMetric(label: '未结单数', value: '${data.totals.openCount}'),
            DrilldownMetric(
              label: '逾期金额',
              value: data.totals.overdueAmount,
              isMoney: true,
              tone: 'warning',
            ),
            DrilldownMetric(
              label: '逾期单数',
              value: '${data.totals.overdueCount}',
              tone: 'warning',
            ),
          ],
          caption: '截至 ${data.asOf}',
          total: data.pagination.total,
        );
      case DashboardDrilldownKind.stockAlerts:
        final data = await repo.stockAlerts(
          q: state.query,
          warehouseId: state.warehouseId,
          page: page,
          pageSize: state.pageSize,
        );
        return (
          entries: data.items.map(_stockAlertEntry).toList(growable: false),
          metrics: <DrilldownMetric>[
            DrilldownMetric(
              label: '预警商品',
              value: '${data.totals.alertCount}',
              tone: 'warning',
            ),
          ],
          caption: '低于安全库存',
          total: data.pagination.total,
        );
      case DashboardDrilldownKind.workOrders:
        final data = await repo.workOrders(
          q: state.query,
          page: page,
          pageSize: state.pageSize,
        );
        return (
          entries: data.items.map(_workOrderEntry).toList(growable: false),
          metrics: <DrilldownMetric>[
            DrilldownMetric(label: '待开工', value: '${data.totals.openCount}'),
            DrilldownMetric(
              label: '生产中',
              value: '${data.totals.inProgressCount}',
              tone: 'primary',
            ),
            DrilldownMetric(
              label: '逾期',
              value: '${data.totals.overdueCount}',
              tone: 'danger',
            ),
          ],
          caption: '截至 ${data.asOf}',
          total: data.pagination.total,
        );
      case DashboardDrilldownKind.cashAccounts:
        final data = await repo.cashAccounts();
        return (
          entries: data.accounts.map(_cashAccountEntry).toList(growable: false),
          metrics: <DrilldownMetric>[
            DrilldownMetric(
              label: '账户总余额',
              value: data.totals.totalBalance,
              isMoney: true,
              tone: 'primary',
            ),
            DrilldownMetric(
              label: '应付',
              value: data.totals.payables ?? '',
              isMoney: true,
              tone: 'danger',
            ),
            DrilldownMetric(
              label: '净现金',
              value: data.totals.netCash,
              isMoney: true,
              tone: 'primary',
            ),
          ],
          caption: '截至 ${data.asOf}',
          total: data.accounts.length,
        );
    }
  }

  DrilldownEntry _documentEntry(DashboardDocumentRow row) {
    final spec = DocumentTypes.tryOf(row.docType);
    return DrilldownEntry(
      key: row.id,
      title: row.docNo.isEmpty ? '（未编号）' : row.docNo,
      subtitle: _joinNonEmpty(<String?>[row.partnerName, row.warehouseName]),
      meta: _joinNonEmpty(<String?>[
        row.docDate,
        _docTypeLabel(row.docType),
        DocumentStatus.label(row.status),
      ]),
      amount: row.totalAmount,
      route: spec == null
          ? null
          : '/documents/${spec.code}/${Uri.encodeComponent(row.id)}/edit',
      routePermission: spec?.viewPermission,
    );
  }

  DrilldownEntry _receivableEntry(DashboardReceivableRow row) {
    final spec = DocumentTypes.tryOf(row.docType);
    return DrilldownEntry(
      key: row.id,
      title: row.docNo.isEmpty ? '（未编号）' : row.docNo,
      subtitle: _joinNonEmpty(<String?>[
        row.customer,
        _docTypeLabel(row.docType),
      ]),
      meta: _joinNonEmpty(<String?>[
        row.docDate,
        '到期 ${row.dueDate}',
        row.overdueDays > 0 ? '逾期 ${row.overdueDays} 天' : null,
      ]),
      amount: row.debtAmount,
      badge: DocumentStatus.label(row.status),
      badgeTone: row.overdueDays > 0 ? 'danger' : 'neutral',
      route: spec == null
          ? null
          : '/documents/${spec.code}/${Uri.encodeComponent(row.id)}/edit',
      routePermission: spec?.viewPermission,
    );
  }

  DrilldownEntry _stockAlertEntry(DashboardStockAlertRow row) {
    final unit = row.unit.isEmpty ? '' : ' ${row.unit}';
    return DrilldownEntry(
      key: row.productId,
      title: row.productName,
      subtitle: _joinNonEmpty(<String?>[
        row.productCode,
        row.spec,
        row.warehouseName,
      ]),
      meta:
          '当前 ${Money.formatQuantity(row.currentQty)}$unit / '
          '安全 ${Money.formatQuantity(row.safeStock)}$unit',
      trailing: '缺 ${Money.formatQuantity(row.shortage)}$unit',
      badge: '预警',
      badgeTone: 'warning',
    );
  }

  DrilldownEntry _shortageEntry(ShortageRow row) {
    return DrilldownEntry(
      key: '${row.skuId}-${row.warehouseId}',
      title: row.productName.isEmpty ? row.productCode : row.productName,
      subtitle: _joinNonEmpty(<String?>[
        row.productCode,
        row.spec,
        row.warehouseName,
      ]),
      meta:
          '需求 ${Money.formatQuantity(row.requiredQty)} · '
          '已领 ${Money.formatQuantity(row.issuedQty)} · '
          '可用 ${Money.formatQuantity(row.availableQty)}',
      trailing: '缺 ${Money.formatQuantity(row.shortageQty)}',
      badge: '影响 ${row.workOrderCount} 张工单',
      badgeTone: 'danger',
    );
  }

  DrilldownEntry _workOrderEntry(DashboardWorkOrderRow row) {
    return DrilldownEntry(
      key: row.id,
      title: row.docNo.isEmpty ? '（未编号）' : row.docNo,
      subtitle: _joinNonEmpty(<String?>[row.productName, row.productCode]),
      meta: _joinNonEmpty(<String?>[
        _workOrderStatusLabel(row.status),
        row.plannedFinish == null ? null : '计划完工 ${row.plannedFinish}',
        '完成 ${Money.formatQuantity(row.completedQty)}/'
            '${Money.formatQuantity(row.plannedQty)} ${row.unit}',
      ]),
      trailing: '进度 ${row.progressPercent}%',
      badge: row.overdue ? '逾期 ${row.overdueDays} 天' : null,
      badgeTone: row.overdue ? 'danger' : 'neutral',
      route: '/manufacturing/work-orders/${Uri.encodeComponent(row.id)}',
      routePermission: Perm.manufacturingWorkOrderView,
    );
  }

  DrilldownEntry _cashAccountEntry(DashboardCashAccountRow row) {
    return DrilldownEntry(
      key: row.id,
      title: row.name,
      subtitle: FinanceAccountTypes.label(row.accountType),
      meta: '账户余额',
      amount: row.balance,
      route: '/finance/accounts/${Uri.encodeComponent(row.id)}/ledger',
      routePermission: Perm.financeAccountView,
    );
  }
}

String _periodCaption(String from, String to) {
  if (from.isEmpty && to.isEmpty) return '全部期间';
  return '$from — $to';
}

String _joinNonEmpty(List<String?> parts) {
  return parts
      .where((part) => part != null && part.trim().isNotEmpty)
      .map((part) => part!.trim())
      .join(' · ');
}

String _docTypeLabel(String code) {
  return DocumentTypes.tryOf(code)?.label ?? financeBillTypeLabel(code);
}

String _workOrderStatusLabel(String status) => switch (status) {
  'OPEN' => '待开工',
  'IN_PROGRESS' => '生产中',
  'COMPLETED' => '已完成',
  'CLOSED' => '已关闭',
  'CANCELLED' => '已取消',
  _ => status,
};

final dashboardDrilldownControllerProvider = NotifierProvider.autoDispose
    .family<
      DashboardDrilldownController,
      DashboardDrilldownState,
      DashboardDrilldownArgs
    >(DashboardDrilldownController.new);
