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
    this.fulfillmentStatus = 'NONE',
    this.sourceDocId,
    this.sourceDocNo = '',
    this.totalQty,
    this.totalAmount,
    this.discountAmount,
    this.taxAmount,
    this.debtAmount,
    this.paidAmount,
    this.paymentMethod = '',
    this.remark = '',
    this.createdBy = '',
    this.createdByName = '',
    this.approvedByName = '',
    this.salesperson,
    this.handler,
    this.accountId,
    this.accountName = '',
    this.canUnapprove = false,
    this.unapproveBlockedReason,
    this.updatedAt = '',
  });

  final String id;
  final String docNo;
  final String docType;
  final String docDate;
  final String status;
  final int version;
  final NameRef? partner;
  final NameRef? warehouse;
  final String fulfillmentStatus;
  final String? sourceDocId;
  final String sourceDocNo;

  /// Masked fields arrive as `null` from the server.
  final String? totalQty;
  final String? totalAmount;
  final String? discountAmount;
  final String? taxAmount;
  final String? debtAmount;
  final String? paidAmount;

  /// `CASH / WECHAT / ALIPAY / BANK` for retail documents, empty otherwise.
  final String paymentMethod;
  final String remark;
  final String createdBy;

  /// Resolved display names for the document people. Empty when unknown.
  final String createdByName;
  final String approvedByName;

  /// Optional salesperson / outbound handler references.
  final NameRef? salesperson;
  final NameRef? handler;

  /// Finance account used to settle a retail document. Null when auto-matched.
  final String? accountId;
  final String accountName;

  /// False when an APPROVED document cannot be unapproved because downstream
  /// documents or finance postings depend on it.
  final bool canUnapprove;

  /// `DOWNSTREAM` / `FINANCE` / null.
  final String? unapproveBlockedReason;

  final String updatedAt;

  bool get hasSource =>
      sourceDocNo.isNotEmpty || (sourceDocId ?? '').isNotEmpty;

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
      fulfillmentStatus: asJsonString(
        map['fulfillment_status'],
        fallback: 'NONE',
      ),
      sourceDocId: asJsonStringOrNull(map['source_doc_id']),
      sourceDocNo: asJsonString(map['source_doc_no']),
      totalQty: asJsonStringOrNull(map['total_qty']),
      totalAmount: asJsonStringOrNull(map['total_amount']),
      discountAmount: asJsonStringOrNull(map['discount_amount']),
      taxAmount: asJsonStringOrNull(map['tax_amount']),
      debtAmount: asJsonStringOrNull(map['debt_amount']),
      paidAmount: asJsonStringOrNull(map['paid_amount']),
      paymentMethod: asJsonString(map['payment_method']),
      remark: asJsonString(map['remark']),
      createdBy: asJsonString(map['created_by']),
      createdByName: asJsonString(map['created_by_name']),
      approvedByName: asJsonString(map['approved_by_name']),
      salesperson: map['salesperson'] == null
          ? null
          : NameRef.fromJson(map['salesperson']),
      handler: map['handler'] == null ? null : NameRef.fromJson(map['handler']),
      accountId: asJsonStringOrNull(map['account_id']),
      accountName: asJsonString(map['account_name']),
      canUnapprove: asJsonBool(map['can_unapprove']),
      unapproveBlockedReason: asJsonStringOrNull(
        map['unapprove_blocked_reason'],
      ),
      updatedAt: asJsonString(map['updated_at']),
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
    super.debtAmount,
    super.paidAmount,
    super.paymentMethod,
    super.fulfillmentStatus,
    super.sourceDocId,
    super.sourceDocNo,
    super.remark,
    super.createdBy,
    super.createdByName,
    super.approvedByName,
    super.salesperson,
    super.handler,
    super.accountId,
    super.accountName,
    super.canUnapprove,
    super.unapproveBlockedReason,
    super.updatedAt,
    this.approvedBy,
    this.approvedAt,
    this.lines = const <DocumentLine>[],
    this.warnings = const <String>[],
  });

  final String? approvedBy;
  final String? approvedAt;
  final List<DocumentLine> lines;
  final List<String> warnings;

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
      debtAmount: asJsonStringOrNull(map['debt_amount']),
      paidAmount: asJsonStringOrNull(map['paid_amount']),
      paymentMethod: asJsonString(map['payment_method']),
      fulfillmentStatus: asJsonString(
        map['fulfillment_status'],
        fallback: 'NONE',
      ),
      sourceDocId: asJsonStringOrNull(map['source_doc_id']),
      sourceDocNo: asJsonString(map['source_doc_no']),
      remark: asJsonString(map['remark']),
      createdBy: asJsonString(map['created_by']),
      createdByName: asJsonString(map['created_by_name']),
      approvedByName: asJsonString(map['approved_by_name']),
      salesperson: map['salesperson'] == null
          ? null
          : NameRef.fromJson(map['salesperson']),
      handler: map['handler'] == null ? null : NameRef.fromJson(map['handler']),
      accountId: asJsonStringOrNull(map['account_id']),
      accountName: asJsonString(map['account_name']),
      canUnapprove: asJsonBool(map['can_unapprove']),
      unapproveBlockedReason: asJsonStringOrNull(
        map['unapprove_blocked_reason'],
      ),
      updatedAt: asJsonString(map['updated_at']),
      approvedBy: asJsonStringOrNull(map['approved_by']),
      approvedAt: asJsonStringOrNull(map['approved_at']),
      lines: List<DocumentLine>.unmodifiable(
        asJsonList(map['lines']).map(DocumentLine.fromJson),
      ),
      warnings: List<String>.unmodifiable(asJsonStringList(map['warnings'])),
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
    this.warehouseId = '',
    this.targetWarehouseId,
    this.targetWarehouseName = '',
    this.sourceLineId,
    this.fulfilledQuantity = '0',
    this.returnedQuantity = '0',
    this.countedQuantity,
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
  final String warehouseId;
  final String? targetWarehouseId;
  final String targetWarehouseName;
  final String? sourceLineId;
  final String fulfilledQuantity;
  final String returnedQuantity;
  final String? countedQuantity;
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
      warehouseId: asJsonString(map['warehouse_id']),
      targetWarehouseId: asJsonStringOrNull(map['target_warehouse_id']),
      targetWarehouseName: asJsonString(map['target_warehouse_name']),
      sourceLineId: asJsonStringOrNull(map['source_line_id']),
      fulfilledQuantity: asJsonString(map['fulfilled_quantity'], fallback: '0'),
      returnedQuantity: asJsonString(map['returned_quantity'], fallback: '0'),
      countedQuantity: asJsonStringOrNull(map['counted_quantity']),
      batchNo: asJsonString(map['batch_no']),
      remark: asJsonString(map['remark']),
    );
  }
}

/// Request line for create/update.
class DocumentLineInput {
  const DocumentLineInput({
    required this.productId,
    this.quantity = '',
    this.skuId = '',
    this.unitId = '',
    this.unitPrice = '',
    this.sourceLineId = '',
    this.targetWarehouseId = '',
    this.countedQuantity = '',
    this.batchNo = '',
    this.remark = '',
  });

  final String productId;

  /// Required unless [countedQuantity] is supplied (stocktake lines).
  final String quantity;
  final String skuId;
  final String unitId;
  final String unitPrice;
  final String sourceLineId;
  final String targetWarehouseId;
  final String countedQuantity;
  final String batchNo;
  final String remark;

  Map<String, Object?> toJson() {
    return <String, Object?>{
      'product_id': productId,
      if (skuId.isNotEmpty) 'sku_id': skuId,
      if (unitId.isNotEmpty) 'unit_id': unitId,
      if (quantity.isNotEmpty) 'quantity': quantity,
      if (unitPrice.isNotEmpty) 'unit_price': unitPrice,
      if (sourceLineId.isNotEmpty) 'source_line_id': sourceLineId,
      if (targetWarehouseId.isNotEmpty)
        'target_warehouse_id': targetWarehouseId,
      if (countedQuantity.isNotEmpty) 'counted_quantity': countedQuantity,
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
    required this.warehouseId,
    required this.lines,
    this.partnerId = '',
    this.sourceDocId = '',
    this.paymentMethod = '',
    this.salespersonId = '',
    this.handlerId = '',
    this.accountId = '',
    this.remark = '',
    this.version,
  });

  final String docType;
  final String docDate;
  final String partnerId;
  final String warehouseId;
  final String sourceDocId;

  /// Optional user references. Omitted when empty so the server defaults them.
  final String salespersonId;
  final String handlerId;

  /// Retail settlement account. Omitted when empty to auto-match.
  final String accountId;

  /// Retail only (`CASH / WECHAT / ALIPAY / BANK`). Omitted when empty so
  /// non-retail documents never send an unsupported field.
  final String paymentMethod;
  final String remark;
  final int? version;
  final List<DocumentLineInput> lines;

  Map<String, Object?> toJson() {
    return <String, Object?>{
      'doc_type': docType,
      'doc_date': docDate,
      if (partnerId.isNotEmpty) 'partner_id': partnerId,
      'warehouse_id': warehouseId,
      if (sourceDocId.isNotEmpty) 'source_doc_id': sourceDocId,
      if (paymentMethod.isNotEmpty) 'payment_method': paymentMethod,
      if (salespersonId.isNotEmpty) 'salesperson_id': salespersonId,
      if (handlerId.isNotEmpty) 'handler_id': handlerId,
      if (accountId.isNotEmpty) 'account_id': accountId,
      'remark': remark,
      if (version != null) 'version': version,
      'lines': lines.map((line) => line.toJson()).toList(growable: false),
    };
  }
}
