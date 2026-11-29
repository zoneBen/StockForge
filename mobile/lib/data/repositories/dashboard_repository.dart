import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/dashboard.dart';
import '../models/dashboard_drilldown.dart';

/// Dashboard summary, trends and todo-center queries (M4-B).
class DashboardRepository {
  const DashboardRepository(this._api);

  final ApiClient _api;

  Future<DashboardSummary> summary({String? from, String? to}) {
    return _api
        .get<DashboardSummary>(
          '/api/v1/dashboard/summary',
          query: <String, dynamic>{
            if (from != null && from.isNotEmpty) 'from': from,
            if (to != null && to.isNotEmpty) 'to': to,
          },
          decode: DashboardSummary.fromJson,
        )
        .then((envelope) => envelope.data);
  }

  Future<DashboardTrends> trends({int days = 14, String? to}) {
    return _api
        .get<DashboardTrends>(
          '/api/v1/dashboard/trends',
          query: <String, dynamic>{
            'days': days,
            if (to != null && to.isNotEmpty) 'to': to,
          },
          decode: DashboardTrends.fromJson,
        )
        .then((envelope) => envelope.data);
  }

  Future<DashboardTodos> todos() {
    return _api
        .get<DashboardTodos>(
          '/api/v1/dashboard/todos',
          decode: DashboardTodos.fromJson,
        )
        .then((envelope) => envelope.data);
  }

  Future<DashboardDocumentPage> salesDocuments({
    String? from,
    String? to,
    String? q,
    int page = 1,
    int pageSize = 20,
  }) {
    return _documentPage(
      '/api/v1/dashboard/sales-documents',
      from,
      to,
      q,
      page,
      pageSize,
    );
  }

  Future<DashboardDocumentPage> purchaseDocuments({
    String? from,
    String? to,
    String? q,
    int page = 1,
    int pageSize = 20,
  }) {
    return _documentPage(
      '/api/v1/dashboard/purchase-documents',
      from,
      to,
      q,
      page,
      pageSize,
    );
  }

  Future<DashboardDocumentPage> _documentPage(
    String path,
    String? from,
    String? to,
    String? q,
    int page,
    int pageSize,
  ) {
    return _api
        .get<DashboardDocumentPage>(
          path,
          query: <String, dynamic>{
            if (from != null && from.isNotEmpty) 'from': from,
            if (to != null && to.isNotEmpty) 'to': to,
            if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
            'page': page,
            'page_size': pageSize,
          },
          decode: DashboardDocumentPage.fromJson,
        )
        .then((envelope) => envelope.data);
  }

  Future<DashboardReceivablesPage> receivables({
    String? q,
    int page = 1,
    int pageSize = 20,
  }) {
    return _api
        .get<DashboardReceivablesPage>(
          '/api/v1/dashboard/receivables',
          query: <String, dynamic>{
            if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
            'page': page,
            'page_size': pageSize,
          },
          decode: DashboardReceivablesPage.fromJson,
        )
        .then((envelope) => envelope.data);
  }

  Future<DashboardStockAlertsPage> stockAlerts({
    String? q,
    String? warehouseId,
    int page = 1,
    int pageSize = 20,
  }) {
    return _api
        .get<DashboardStockAlertsPage>(
          '/api/v1/dashboard/stock-alerts',
          query: <String, dynamic>{
            if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
            if (warehouseId != null && warehouseId.isNotEmpty)
              'warehouse_id': warehouseId,
            'page': page,
            'page_size': pageSize,
          },
          decode: DashboardStockAlertsPage.fromJson,
        )
        .then((envelope) => envelope.data);
  }

  Future<DashboardWorkOrdersPage> workOrders({
    String? q,
    int page = 1,
    int pageSize = 20,
  }) {
    return _api
        .get<DashboardWorkOrdersPage>(
          '/api/v1/dashboard/work-orders',
          query: <String, dynamic>{
            if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
            'page': page,
            'page_size': pageSize,
          },
          decode: DashboardWorkOrdersPage.fromJson,
        )
        .then((envelope) => envelope.data);
  }

  Future<DashboardCashAccountsPage> cashAccounts() {
    return _api
        .get<DashboardCashAccountsPage>(
          '/api/v1/dashboard/cash-accounts',
          decode: DashboardCashAccountsPage.fromJson,
        )
        .then((envelope) => envelope.data);
  }
}

final dashboardRepositoryProvider = Provider<DashboardRepository>(
  (ref) => DashboardRepository(ref.watch(apiClientProvider)),
);

final dashboardSummaryProvider = FutureProvider.autoDispose
    .family<DashboardSummary, int>((ref, days) {
      final repo = ref.watch(dashboardRepositoryProvider);
      final to = _isoDate(DateTime.now());
      final from = _isoDate(DateTime.now().subtract(Duration(days: days - 1)));
      return repo.summary(from: from, to: to);
    });

final dashboardTodosProvider = FutureProvider.autoDispose<DashboardTodos>((
  ref,
) {
  return ref.watch(dashboardRepositoryProvider).todos();
});

String _isoDate(DateTime date) {
  final month = date.month.toString().padLeft(2, '0');
  final day = date.day.toString().padLeft(2, '0');
  return '${date.year}-$month-$day';
}
