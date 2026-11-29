import 'json_utils.dart';

/// Work-order summary/detail models (server `manufacturing.WorkOrderDTO`).
class WorkOrderSummary {
  const WorkOrderSummary({
    required this.id,
    required this.docNo,
    required this.productId,
    required this.productCode,
    required this.productName,
    required this.spec,
    required this.bomVersion,
    required this.sourceDocNo,
    required this.partnerName,
    required this.plannedQty,
    required this.completedQty,
    required this.status,
    required this.plannedStart,
    required this.plannedEnd,
    required this.version,
  });

  final String id;
  final String docNo;
  final String productId;
  final String productCode;
  final String productName;
  final String? spec;
  final String bomVersion;
  final String sourceDocNo;
  final String partnerName;
  final String plannedQty;
  final String completedQty;
  final String status;
  final String? plannedStart;
  final String? plannedEnd;
  final int version;

  bool get isOpen => status == 'RELEASED' || status == 'IN_PROGRESS';
  bool get needsLaser => false;

  factory WorkOrderSummary.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) throw const FormatException('工作单数据格式不正确');
    return WorkOrderSummary(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      productId: asJsonString(map['product_id']),
      productCode: asJsonString(map['product_code']),
      productName: asJsonString(map['product_name']),
      spec: asJsonStringOrNull(map['spec']),
      bomVersion: asJsonString(map['bom_version']),
      sourceDocNo: asJsonString(map['source_doc_no']),
      partnerName: asJsonString(map['partner_name']),
      plannedQty: asJsonString(map['planned_qty'], fallback: '0'),
      completedQty: asJsonString(map['completed_qty'], fallback: '0'),
      status: asJsonString(map['status'], fallback: 'DRAFT').toUpperCase(),
      plannedStart: asJsonStringOrNull(map['planned_start']),
      plannedEnd: asJsonStringOrNull(map['planned_end']),
      version: asJsonInt(map['version']),
    );
  }
}

class WorkOrderMaterial {
  const WorkOrderMaterial({
    required this.id,
    required this.productId,
    required this.productCode,
    required this.productName,
    required this.unitName,
    required this.requiredQty,
    required this.issuedQty,
    required this.remainingQty,
    required this.warehouseId,
  });

  final String id;
  final String productId;
  final String productCode;
  final String productName;
  final String unitName;
  final String requiredQty;
  final String issuedQty;
  final String remainingQty;
  final String warehouseId;

  factory WorkOrderMaterial.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) throw const FormatException('领料行数据格式不正确');
    return WorkOrderMaterial(
      id: asJsonString(map['id']),
      productId: asJsonString(map['product_id']),
      productCode: asJsonString(map['product_code']),
      productName: asJsonString(map['product_name']),
      unitName: asJsonString(map['unit_name']),
      requiredQty: asJsonString(map['required_qty'], fallback: '0'),
      issuedQty: asJsonString(map['issued_qty'], fallback: '0'),
      remainingQty: asJsonString(map['remaining_qty'], fallback: '0'),
      warehouseId: asJsonString(map['warehouse_id']),
    );
  }
}

class WorkOrderOperation {
  const WorkOrderOperation({
    required this.id,
    required this.seqNo,
    required this.operationType,
    required this.name,
    required this.status,
    required this.goodQty,
    required this.scrapQty,
    required this.cost,
  });

  final String id;
  final int seqNo;
  final String operationType;
  final String name;
  final String status;
  final String goodQty;
  final String scrapQty;
  final String cost;

  bool get isDone => status == 'DONE';

  factory WorkOrderOperation.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) throw const FormatException('工序数据格式不正确');
    return WorkOrderOperation(
      id: asJsonString(map['id']),
      seqNo: asJsonInt(map['seq_no']),
      operationType: asJsonString(map['operation_type']),
      name: asJsonString(map['name']),
      status: asJsonString(map['status'], fallback: 'PENDING').toUpperCase(),
      goodQty: asJsonString(map['good_qty'], fallback: '0'),
      scrapQty: asJsonString(map['scrap_qty'], fallback: '0'),
      cost: asJsonString(map['cost'], fallback: '0'),
    );
  }
}

class WorkOrderDetail {
  const WorkOrderDetail({
    required this.summary,
    required this.customFields,
    required this.remark,
    required this.materials,
    required this.operations,
    required this.materialCost,
    required this.operationCost,
    required this.totalCost,
    required this.unitCost,
    required this.productionDocs,
  });

  final WorkOrderSummary summary;
  final Map<String, dynamic>? customFields;
  final String remark;
  final List<WorkOrderMaterial> materials;
  final List<WorkOrderOperation> operations;
  final String materialCost;
  final String operationCost;
  final String totalCost;
  final String unitCost;
  final List<ProductionDocRef> productionDocs;

  String? get laserText {
    final value = customFields?['laser_text'];
    return value is String && value.isNotEmpty ? value : null;
  }

  bool get hasLogo {
    final value = customFields?['logo_file'];
    return value is String && value.startsWith('data:image/');
  }

  factory WorkOrderDetail.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) throw const FormatException('工作单详情格式不正确');
    final cost = asJsonMap(map['cost']) ?? const <String, dynamic>{};
    return WorkOrderDetail(
      summary: WorkOrderSummary.fromJson(map),
      customFields: asJsonMap(map['custom_fields']),
      remark: asJsonString(map['remark']),
      materials: asJsonList(
        map['materials'],
      ).map(WorkOrderMaterial.fromJson).toList(growable: false),
      operations: asJsonList(
        map['operations'],
      ).map(WorkOrderOperation.fromJson).toList(growable: false),
      materialCost: asJsonString(cost['material_cost'], fallback: '0'),
      operationCost: asJsonString(cost['operation_cost'], fallback: '0'),
      totalCost: asJsonString(cost['total_cost'], fallback: '0'),
      unitCost: asJsonString(cost['unit_cost'], fallback: '0'),
      productionDocs: asJsonList(
        map['production_docs'],
      ).map(ProductionDocRef.fromJson).toList(growable: false),
    );
  }
}

class ProductionDocRef {
  const ProductionDocRef({
    required this.id,
    required this.docType,
    required this.docTypeName,
    required this.docNo,
    required this.docDate,
    required this.totalQty,
  });

  final String id;
  final String docType;
  final String docTypeName;
  final String docNo;
  final String docDate;
  final String totalQty;

  factory ProductionDocRef.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) throw const FormatException('生产单据数据格式不正确');
    return ProductionDocRef(
      id: asJsonString(map['id']),
      docType: asJsonString(map['doc_type']),
      docTypeName: asJsonString(map['doc_type_name']),
      docNo: asJsonString(map['doc_no']),
      docDate: asJsonString(map['doc_date']),
      totalQty: asJsonString(map['total_qty'], fallback: '0'),
    );
  }
}

/// One aggregated component gap for open work orders
/// (server `manufacturing.ShortageRowDTO`).
class ShortageRow {
  const ShortageRow({
    required this.productId,
    required this.productCode,
    required this.productName,
    required this.spec,
    required this.skuId,
    required this.warehouseId,
    required this.warehouseName,
    required this.requiredQty,
    required this.issuedQty,
    required this.availableQty,
    required this.shortageQty,
    required this.workOrderCount,
  });

  final String productId;
  final String productCode;
  final String productName;
  final String? spec;
  final String skuId;
  final String warehouseId;
  final String warehouseName;
  final String requiredQty;
  final String issuedQty;
  final String availableQty;
  final String shortageQty;
  final int workOrderCount;

  factory ShortageRow.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return ShortageRow(
      productId: asJsonString(map['product_id']),
      productCode: asJsonString(map['product_code']),
      productName: asJsonString(map['product_name']),
      spec: asJsonStringOrNull(map['spec']),
      skuId: asJsonString(map['sku_id']),
      warehouseId: asJsonString(map['warehouse_id']),
      warehouseName: asJsonString(map['warehouse_name']),
      requiredQty: asJsonString(map['required_qty'], fallback: '0'),
      issuedQty: asJsonString(map['issued_qty'], fallback: '0'),
      availableQty: asJsonString(map['available_qty'], fallback: '0'),
      shortageQty: asJsonString(map['shortage_qty'], fallback: '0'),
      workOrderCount: asJsonInt(map['work_order_count']),
    );
  }
}

abstract final class WorkOrderStatuses {
  static const String draft = 'DRAFT';
  static const String released = 'RELEASED';
  static const String inProgress = 'IN_PROGRESS';
  static const String completed = 'COMPLETED';
  static const String closed = 'CLOSED';

  static const List<String> all = <String>[
    draft,
    released,
    inProgress,
    completed,
    closed,
  ];

  static String label(String status) => switch (status.toUpperCase()) {
    draft => '草稿',
    released => '已下达',
    inProgress => '生产中',
    completed => '已完工',
    closed => '已关闭',
    _ => status,
  };
}
