import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/dashboard.dart';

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
