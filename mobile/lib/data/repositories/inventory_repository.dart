import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/document_trace.dart';
import '../models/json_utils.dart';
import '../models/paged_result.dart';
import '../models/stock.dart';

/// Inventory stock and ledger queries.
class InventoryRepository {
  const InventoryRepository(this._api);

  final ApiClient _api;

  Future<PageResult<StockItem>> listStock({
    String? productId,
    String? warehouseId,
    String? q,
    int page = 1,
    int pageSize = 20,
  }) async {
    final envelope = await _api.get<List<StockItem>>(
      '/api/v1/inventory/stock',
      query: <String, dynamic>{
        if (productId != null && productId.isNotEmpty) 'product_id': productId,
        if (warehouseId != null && warehouseId.isNotEmpty)
          'warehouse_id': warehouseId,
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, StockItem.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }

  Future<PageResult<LedgerEntry>> listLedger({
    String? productId,
    String? warehouseId,
    String? from,
    String? to,
    String? docType,
    String? q,
    int? direction,
    int page = 1,
    int pageSize = 20,
  }) async {
    final envelope = await _api.get<List<LedgerEntry>>(
      '/api/v1/inventory/ledger',
      query: <String, dynamic>{
        if (productId != null && productId.isNotEmpty) 'product_id': productId,
        if (warehouseId != null && warehouseId.isNotEmpty)
          'warehouse_id': warehouseId,
        if (from != null && from.isNotEmpty) 'from': from,
        if (to != null && to.isNotEmpty) 'to': to,
        if (docType != null && docType.isNotEmpty) 'doc_type': docType,
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        if (direction != null && direction != 0) 'direction': direction,
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, LedgerEntry.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }

  /// Returns the inventory source/consumer lineage for one document.
  Future<DocumentTrace> getDocumentTrace(
    String documentId, {
    int depth = 3,
    int maxNodes = 200,
  }) async {
    final envelope = await _api.get<DocumentTrace>(
      '/api/v1/inventory/documents/${Uri.encodeComponent(documentId)}/trace',
      query: <String, dynamic>{'depth': depth, 'max_nodes': maxNodes},
      decode: DocumentTrace.fromJson,
    );
    return envelope.data;
  }
}

final inventoryRepositoryProvider = Provider<InventoryRepository>(
  (ref) => InventoryRepository(ref.watch(apiClientProvider)),
);
