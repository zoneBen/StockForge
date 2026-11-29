import 'json_utils.dart';

/// Short reference to a document in the inventory lineage graph.
class TraceDocRef {
  const TraceDocRef({
    required this.id,
    required this.docNo,
    required this.docType,
    required this.docDate,
  });

  final String id;
  final String docNo;
  final String docType;
  final String docDate;

  factory TraceDocRef.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return TraceDocRef(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      docType: asJsonString(map['doc_type']),
      docDate: asJsonString(map['doc_date']),
    );
  }
}

/// Traced document header (`document` in the trace payload).
class TraceDocument {
  const TraceDocument({
    required this.id,
    required this.docNo,
    required this.docType,
    required this.docDate,
    required this.status,
    required this.warehouseId,
    required this.warehouseName,
    required this.direction,
  });

  final String id;
  final String docNo;
  final String docType;
  final String docDate;
  final String status;
  final String warehouseId;
  final String warehouseName;

  /// `IN` / `OUT` / `NONE`.
  final String direction;

  factory TraceDocument.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return TraceDocument(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      docType: asJsonString(map['doc_type']),
      docDate: asJsonString(map['doc_date']),
      status: asJsonString(map['status']),
      warehouseId: asJsonString(map['warehouse_id']),
      warehouseName: asJsonString(map['warehouse_name']),
      direction: asJsonString(map['direction']),
    );
  }
}

/// One traced document line with its sources and consumers.
class TraceLine {
  const TraceLine({
    required this.lineId,
    required this.lineNo,
    required this.productId,
    required this.productCode,
    required this.productName,
    required this.skuId,
    required this.unitName,
    required this.quantity,
    required this.batchNo,
    required this.direction,
    required this.hasSourceData,
    required this.noSourceReason,
    this.sources = const <TraceSource>[],
    this.consumedBy = const <TraceConsumedBy>[],
  });

  final String lineId;
  final int lineNo;
  final String productId;
  final String productCode;
  final String productName;
  final String skuId;
  final String unitName;
  final String quantity;
  final String batchNo;
  final String direction;
  final bool hasSourceData;

  /// `HISTORICAL` / `NOT_CONSUMED` / `NO_INVENTORY_EFFECT` / empty.
  final String noSourceReason;
  final List<TraceSource> sources;
  final List<TraceConsumedBy> consumedBy;

  bool get hasSources => sources.isNotEmpty;
  bool get hasConsumers => consumedBy.isNotEmpty;

  factory TraceLine.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return TraceLine(
      lineId: asJsonString(map['line_id']),
      lineNo: asJsonInt(map['line_no']),
      productId: asJsonString(map['product_id']),
      productCode: asJsonString(map['product_code']),
      productName: asJsonString(map['product_name']),
      skuId: asJsonString(map['sku_id']),
      unitName: asJsonString(map['unit_name']),
      quantity: asJsonString(map['quantity']),
      batchNo: asJsonString(map['batch_no']),
      direction: asJsonString(map['direction']),
      hasSourceData: asJsonBool(map['has_source_data']),
      noSourceReason: asJsonString(map['no_source_reason']),
      sources: List<TraceSource>.unmodifiable(
        asJsonList(map['sources']).map(TraceSource.fromJson),
      ),
      consumedBy: List<TraceConsumedBy>.unmodifiable(
        asJsonList(map['consumed_by']).map(TraceConsumedBy.fromJson),
      ),
    );
  }
}

/// One lot consumed by a line, optionally with its own upstream chain.
class TraceSource {
  const TraceSource({
    required this.lotId,
    required this.quantity,
    required this.batchNo,
    this.unitCost,
    this.amount,
    required this.originType,
    this.document,
    this.lineId = '',
    this.upstream = const <TraceSource>[],
    this.depth = 0,
  });

  final String lotId;
  final String quantity;
  final String batchNo;

  /// Null when the server masks the value.
  final String? unitCost;
  final String? amount;
  final String originType;
  final TraceDocRef? document;
  final String lineId;
  final List<TraceSource> upstream;
  final int depth;

  factory TraceSource.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return TraceSource(
      lotId: asJsonString(map['lot_id']),
      quantity: asJsonString(map['quantity']),
      batchNo: asJsonString(map['batch_no']),
      unitCost: asJsonStringOrNull(map['unit_cost']),
      amount: asJsonStringOrNull(map['amount']),
      originType: asJsonString(map['origin_type']),
      document: map['document'] == null
          ? null
          : TraceDocRef.fromJson(map['document']),
      lineId: asJsonString(map['line_id']),
      upstream: List<TraceSource>.unmodifiable(
        asJsonList(map['upstream']).map(TraceSource.fromJson),
      ),
      depth: asJsonInt(map['depth']),
    );
  }
}

/// One outbound document that consumed a traced inbound lot.
class TraceConsumedBy {
  const TraceConsumedBy({
    this.document,
    required this.lineId,
    required this.quantity,
    this.amount,
    required this.date,
  });

  final TraceDocRef? document;
  final String lineId;
  final String quantity;
  final String? amount;
  final String date;

  factory TraceConsumedBy.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return TraceConsumedBy(
      document: map['document'] == null
          ? null
          : TraceDocRef.fromJson(map['document']),
      lineId: asJsonString(map['line_id']),
      quantity: asJsonString(map['quantity']),
      amount: asJsonStringOrNull(map['amount']),
      date: asJsonString(map['date']),
    );
  }
}

/// `GET /api/v1/inventory/documents/{id}/trace` payload.
class DocumentTrace {
  const DocumentTrace({
    required this.document,
    this.lines = const <TraceLine>[],
    this.truncated = false,
    this.nodeCount = 0,
  });

  final TraceDocument document;
  final List<TraceLine> lines;
  final bool truncated;
  final int nodeCount;

  factory DocumentTrace.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DocumentTrace(
      document: TraceDocument.fromJson(map['document']),
      lines: List<TraceLine>.unmodifiable(
        asJsonList(map['lines']).map(TraceLine.fromJson),
      ),
      truncated: asJsonBool(map['truncated']),
      nodeCount: asJsonInt(map['node_count']),
    );
  }
}
