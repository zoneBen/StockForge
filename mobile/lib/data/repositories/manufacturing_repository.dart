import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/document.dart';
import '../models/json_utils.dart';
import '../models/manufacturing.dart';
import '../models/paged_result.dart';

/// Work order queries and production actions (docs/06 §4–§6).
abstract interface class ManufacturingRepository {
  Future<List<WorkOrderSummary>> listWorkOrders({String? status, String? q});

  Future<WorkOrderDetail> getWorkOrder(String id);

  Future<WorkOrderDetail> release(String id);

  Future<WorkOrderDetail> issue(
    String id, {
    required List<IssueLineDraft> lines,
    String? warehouseId,
    String? remark,
  });

  Future<WorkOrderDetail> report(
    String id, {
    required String operationId,
    required String goodQty,
    required String scrapQty,
    String? remark,
  });

  Future<WorkOrderDetail> complete(
    String id, {
    required String quantity,
    required String warehouseId,
    String? batchNo,
    String? remark,
  });

  Future<List<ShortageRow>> listShortage();

  Future<PageResult<DocumentSummary>> listProductionDocuments({
    String? docType,
    String? status,
    String? warehouseId,
    String? q,
    int page,
    int pageSize,
  });

  Future<DocumentDetail> getProductionDocument(String id, String docType);
}

class IssueLineDraft {
  const IssueLineDraft({
    required this.materialId,
    required this.quantity,
    this.batchNo,
  });

  final String materialId;
  final String quantity;
  final String? batchNo;

  Map<String, Object?> toJson() => <String, Object?>{
    'material_id': materialId,
    'quantity': quantity,
    if (batchNo != null && batchNo!.isNotEmpty) 'batch_no': batchNo,
  };
}

class ApiManufacturingRepository implements ManufacturingRepository {
  ApiManufacturingRepository(this._api);

  static final Random _random = Random();

  final ApiClient _api;

  @override
  Future<List<WorkOrderSummary>> listWorkOrders({
    String? status,
    String? q,
  }) async {
    final envelope = await _api.get<List<WorkOrderSummary>>(
      '/api/v1/work-orders',
      query: <String, dynamic>{
        if (status != null && status.isNotEmpty) 'status': status,
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
      },
      decode: (data) => decodeJsonList(data, WorkOrderSummary.fromJson),
    );
    return envelope.data;
  }

  @override
  Future<WorkOrderDetail> getWorkOrder(String id) async {
    final envelope = await _api.get<WorkOrderDetail>(
      '/api/v1/work-orders/${Uri.encodeComponent(id)}',
      decode: WorkOrderDetail.fromJson,
    );
    return envelope.data;
  }

  @override
  Future<WorkOrderDetail> release(String id) => _action(id, 'release');

  @override
  Future<WorkOrderDetail> issue(
    String id, {
    required List<IssueLineDraft> lines,
    String? warehouseId,
    String? remark,
  }) {
    return _action(
      id,
      'issue',
      body: <String, Object?>{
        if (warehouseId != null && warehouseId.isNotEmpty)
          'warehouse_id': warehouseId,
        if (remark != null && remark.trim().isNotEmpty) 'remark': remark.trim(),
        'lines': lines.map((line) => line.toJson()).toList(growable: false),
      },
    );
  }

  @override
  Future<WorkOrderDetail> report(
    String id, {
    required String operationId,
    required String goodQty,
    required String scrapQty,
    String? remark,
  }) {
    return _action(
      id,
      'report',
      body: <String, Object?>{
        'operation_id': operationId,
        'good_qty': goodQty,
        'scrap_qty': scrapQty,
        if (remark != null && remark.trim().isNotEmpty) 'remark': remark.trim(),
      },
    );
  }

  @override
  Future<WorkOrderDetail> complete(
    String id, {
    required String quantity,
    required String warehouseId,
    String? batchNo,
    String? remark,
  }) {
    return _action(
      id,
      'complete',
      body: <String, Object?>{
        'quantity': quantity,
        'warehouse_id': warehouseId,
        if (batchNo != null && batchNo.isNotEmpty) 'batch_no': batchNo,
        if (remark != null && remark.trim().isNotEmpty) 'remark': remark.trim(),
      },
    );
  }

  Future<WorkOrderDetail> _action(
    String id,
    String action, {
    Map<String, Object?>? body,
  }) async {
    final envelope = await _api.post<WorkOrderDetail>(
      '/api/v1/work-orders/${Uri.encodeComponent(id)}/$action',
      body: body,
      decode: WorkOrderDetail.fromJson,
      idempotencyKey: _idempotencyKey(action),
    );
    return envelope.data;
  }

  @override
  Future<List<ShortageRow>> listShortage() async {
    final envelope = await _api.get<List<ShortageRow>>(
      '/api/v1/manufacturing/shortage',
      decode: (data) => decodeJsonList(data, ShortageRow.fromJson),
    );
    return envelope.data;
  }

  @override
  Future<PageResult<DocumentSummary>> listProductionDocuments({
    String? docType,
    String? status,
    String? warehouseId,
    String? q,
    int page = 1,
    int pageSize = 20,
  }) async {
    final envelope = await _api.get<List<DocumentSummary>>(
      '/api/v1/manufacturing/documents',
      query: <String, dynamic>{
        if (docType != null && docType.isNotEmpty) 'doc_type': docType,
        if (status != null && status.isNotEmpty) 'status': status,
        if (warehouseId != null && warehouseId.isNotEmpty)
          'warehouse_id': warehouseId,
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, DocumentSummary.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }

  @override
  Future<DocumentDetail> getProductionDocument(
    String id,
    String docType,
  ) async {
    final envelope = await _api.get<DocumentDetail>(
      '/api/v1/manufacturing/documents/${Uri.encodeComponent(id)}',
      query: <String, dynamic>{'doc_type': docType},
      decode: DocumentDetail.fromJson,
    );
    return envelope.data;
  }

  static String _idempotencyKey(String action) {
    final now = DateTime.now().microsecondsSinceEpoch.toRadixString(16);
    final salt = _random.nextInt(1 << 32).toRadixString(16).padLeft(8, '0');
    return 'wo-$action-$now-$salt';
  }
}

final manufacturingRepositoryProvider = Provider<ManufacturingRepository>((
  ref,
) {
  return ApiManufacturingRepository(ref.watch(apiClientProvider));
});
