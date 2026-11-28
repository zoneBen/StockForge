import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/retail.dart';

/// Retail daily-close reporting. Retail documents themselves are created and
/// transitioned through [DocumentsRepository] like every other document type.
abstract interface class RetailRepository {
  Future<RetailDailyClose> getDailyClose({
    required String date,
    String? warehouseId,
  });
}

class ApiRetailRepository implements RetailRepository {
  const ApiRetailRepository(this._api);

  final ApiClient _api;

  @override
  Future<RetailDailyClose> getDailyClose({
    required String date,
    String? warehouseId,
  }) async {
    final envelope = await _api.get<RetailDailyClose>(
      '/api/v1/retail/daily-close',
      query: <String, dynamic>{
        'date': date,
        if (warehouseId != null && warehouseId.isNotEmpty)
          'warehouse_id': warehouseId,
      },
      decode: RetailDailyClose.fromJson,
    );
    return envelope.data;
  }
}

final retailRepositoryProvider = Provider<RetailRepository>((ref) {
  return ApiRetailRepository(ref.watch(apiClientProvider));
});
