import 'json_utils.dart';

/// Small `{id, name}` reference used by document payloads.
class NameRef {
  const NameRef({required this.id, required this.name});

  final String id;
  final String name;

  factory NameRef.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return NameRef(
      id: asJsonString(map['id']),
      name: asJsonString(map['name']),
    );
  }
}

/// `GET /api/v1/documents` item.
class DocumentSummary {
  const DocumentSummary({
    required this.id,
    required this.docNo,
    required this.docType,
    required this.docDate,
    required this.status,
    this.version = 0,
    this.partner,
    this.warehouse,
    this.totalQty,
    this.totalAmount,
    this.discountAmount,
    this.taxAmount,
    this.remark = '',
    this.createdBy = '',
  });

  final String id;
  final String docNo;
  final String docType;
  final String docDate;
  final String status;
  final int version;
  final NameRef? partner;
  final NameRef? warehouse;

  /// Masked fields arrive as `null` from the server.
  final String? totalQty;
  final String? totalAmount;
  final String? discountAmount;
  final String? taxAmount;
  final String remark;
  final String createdBy;

  factory DocumentSummary.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DocumentSummary(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      docType: asJsonString(map['doc_type']),
      docDate: asJsonString(map['doc_date']),
      status: asJsonString(map['status']),
      version: asJsonInt(map['version']),
      partner: map['partner'] == null ? null : NameRef.fromJson(map['partner']),
      warehouse: map['warehouse'] == null
          ? null
          : NameRef.fromJson(map['warehouse']),
      totalQty: asJsonStringOrNull(map['total_qty']),
      totalAmount: asJsonStringOrNull(map['total_amount']),
      discountAmount: asJsonStringOrNull(map['discount_amount']),
      taxAmount: asJsonStringOrNull(map['tax_amount']),
      remark: asJsonString(map['remark']),
      createdBy: asJsonString(map['created_by']),
    );
  }
}

/// `GET /api/v1/documents/{id}` item.
class DocumentDetail extends DocumentSummary {
  const DocumentDetail({
    required super.id,
    required super.docNo,
    required super.docType,
    required super.docDate,
    required super.status,
    super.version,
    super.partner,
    super.warehouse,
    super.totalQty,
    super.totalAmount,
    super.discountAmount,
    super.taxAmount,
    super.remark,
    super.createdBy,
    this.approvedBy,
    this.approvedAt,
    this.lines = const <DocumentLine>[],
  });

  final String? approvedBy;
  final String? approvedAt;
  final List<DocumentLine> lines;

  factory DocumentDetail.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DocumentDetail(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      docType: asJsonString(map['doc_type']),
      docDate: asJsonString(map['doc_date']),
      status: asJsonString(map['status']),
      version: asJsonInt(map['version']),
      partner: map['partner'] == null ? null : NameRef.fromJson(map['partner']),
      warehouse: map['warehouse'] == null
          ? null
          : NameRef.fromJson(map['warehouse']),
      totalQty: asJsonStringOrNull(map['total_qty']),
      totalAmount: asJsonStringOrNull(map['total_amount']),
      discountAmount: asJsonStringOrNull(map['discount_amount']),
      taxAmount: asJsonStringOrNull(map['tax_amount']),
      remark: asJsonString(map['remark']),
      createdBy: asJsonString(map['created_by']),
      approvedBy: asJsonStringOrNull(map['approved_by']),
      approvedAt: asJsonStringOrNull(map['approved_at']),
      lines: List<DocumentLine>.unmodifiable(
        asJsonList(map['lines']).map(DocumentLine.fromJson),
      ),
    );
  }
}

/// One persisted document line.
class DocumentLine {
  const DocumentLine({
    required this.id,
    required this.lineNo,
    required this.productId,
    required this.productCode,
    required this.productName,
    required this.quantity,
    this.spec,
    this.skuId = '',
    this.unitId = '',
    this.unitName = '',
    this.baseQuantity,
    this.unitPrice,
    this.amount,
    this.batchNo = '',
    this.remark = '',
  });

  final String id;
  final int lineNo;
  final String productId;
  final String productCode;
  final String productName;
  final String? spec;
  final String skuId;
  final String unitId;
  final String unitName;
  final String quantity;
  final String? baseQuantity;
  final String? unitPrice;
  final String? amount;
  final String batchNo;
  final String remark;

  factory DocumentLine.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DocumentLine(
      id: asJsonString(map['id']),
      lineNo: asJsonInt(map['line_no']),
      productId: asJsonString(map['product_id']),
      productCode: asJsonString(map['product_code']),
      productName: asJsonString(map['product_name']),
      spec: asJsonStringOrNull(map['spec']),
      skuId: asJsonString(map['sku_id']),
      unitId: asJsonString(map['unit_id']),
      unitName: asJsonString(map['unit_name']),
      quantity: asJsonString(map['quantity']),
      baseQuantity: asJsonStringOrNull(map['base_quantity']),
      unitPrice: asJsonStringOrNull(map['unit_price']),
      amount: asJsonStringOrNull(map['amount']),
      batchNo: asJsonString(map['batch_no']),
      remark: asJsonString(map['remark']),
    );
  }
}

/// Request line for create/update.
class DocumentLineInput {
  const DocumentLineInput({
    required this.productId,
    required this.quantity,
    this.skuId = '',
    this.unitId = '',
    this.unitPrice = '',
    this.batchNo = '',
    this.remark = '',
  });

  final String productId;
  final String quantity;
  final String skuId;
  final String unitId;
  final String unitPrice;
  final String batchNo;
  final String remark;

  Map<String, Object?> toJson() {
    return <String, Object?>{
      'product_id': productId,
      if (skuId.isNotEmpty) 'sku_id': skuId,
      if (unitId.isNotEmpty) 'unit_id': unitId,
      'quantity': quantity,
      if (unitPrice.isNotEmpty) 'unit_price': unitPrice,
      if (batchNo.isNotEmpty) 'batch_no': batchNo,
      if (remark.isNotEmpty) 'remark': remark,
    };
  }
}

/// Create/update body for the unified document endpoint.
class DocumentPayload {
  const DocumentPayload({
    required this.docType,
    required this.docDate,
    required this.partnerId,
    required this.warehouseId,
    required this.lines,
    this.remark = '',
    this.version,
  });

  final String docType;
  final String docDate;
  final String partnerId;
  final String warehouseId;
  final String remark;
  final int? version;
  final List<DocumentLineInput> lines;

  Map<String, Object?> toJson() {
    return <String, Object?>{
      'doc_type': docType,
      'doc_date': docDate,
      'partner_id': partnerId,
      'warehouse_id': warehouseId,
      'remark': remark,
      if (version != null) 'version': version,
      'lines': lines.map((line) => line.toJson()).toList(growable: false),
    };
  }
}
