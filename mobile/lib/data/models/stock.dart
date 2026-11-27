import 'json_utils.dart';

/// `GET /api/v1/inventory/stock` item.
class StockItem {
  const StockItem({
    required this.productId,
    required this.productCode,
    required this.productName,
    required this.skuId,
    required this.warehouseId,
    required this.warehouseCode,
    required this.warehouseName,
    required this.unitId,
    required this.unitName,
    required this.quantity,
    this.spec,
    this.skuBarcode,
    this.avgCost,
    this.stockAmount,
    this.updatedAt,
  });

  final String productId;
  final String productCode;
  final String productName;
  final String? spec;
  final String skuId;
  final String? skuBarcode;
  final String warehouseId;
  final String warehouseCode;
  final String warehouseName;
  final String unitId;
  final String unitName;
  final String quantity;

  /// Masked fields arrive as `null` from the server.
  final String? avgCost;
  final String? stockAmount;
  final String? updatedAt;

  factory StockItem.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return StockItem(
      productId: asJsonString(map['product_id']),
      productCode: asJsonString(map['product_code']),
      productName: asJsonString(map['product_name']),
      spec: asJsonStringOrNull(map['spec']),
      skuId: asJsonString(map['sku_id']),
      skuBarcode: asJsonStringOrNull(map['sku_barcode']),
      warehouseId: asJsonString(map['warehouse_id']),
      warehouseCode: asJsonString(map['warehouse_code']),
      warehouseName: asJsonString(map['warehouse_name']),
      unitId: asJsonString(map['unit_id']),
      unitName: asJsonString(map['unit_name']),
      quantity: asJsonString(map['quantity']),
      avgCost: asJsonStringOrNull(map['avg_cost']),
      stockAmount: asJsonStringOrNull(map['stock_amount']),
      updatedAt: asJsonStringOrNull(map['updated_at']),
    );
  }
}

/// `GET /api/v1/inventory/ledger` item. Direction is +1 inbound, -1 outbound.
class LedgerEntry {
  const LedgerEntry({
    required this.id,
    required this.occurredAt,
    required this.documentId,
    required this.docNo,
    required this.docType,
    required this.productId,
    required this.productCode,
    required this.productName,
    required this.skuId,
    required this.warehouseId,
    required this.warehouseName,
    required this.bizType,
    required this.direction,
    required this.quantity,
    this.unitCost,
    this.amount,
    this.batchNo = '',
  });

  final String id;
  final String occurredAt;
  final String documentId;
  final String docNo;
  final String docType;
  final String productId;
  final String productCode;
  final String productName;
  final String skuId;
  final String warehouseId;
  final String warehouseName;
  final String bizType;
  final int direction;
  final String quantity;
  final String? unitCost;
  final String? amount;
  final String batchNo;

  bool get isInbound => direction > 0;
  String get directionLabel => isInbound ? '入' : '出';

  factory LedgerEntry.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return LedgerEntry(
      id: asJsonString(map['id']),
      occurredAt: asJsonString(map['occurred_at']),
      documentId: asJsonString(map['document_id']),
      docNo: asJsonString(map['doc_no']),
      docType: asJsonString(map['doc_type']),
      productId: asJsonString(map['product_id']),
      productCode: asJsonString(map['product_code']),
      productName: asJsonString(map['product_name']),
      skuId: asJsonString(map['sku_id']),
      warehouseId: asJsonString(map['warehouse_id']),
      warehouseName: asJsonString(map['warehouse_name']),
      bizType: asJsonString(map['biz_type']),
      direction: asJsonInt(map['direction']),
      quantity: asJsonString(map['quantity']),
      unitCost: asJsonStringOrNull(map['unit_cost']),
      amount: asJsonStringOrNull(map['amount']),
      batchNo: asJsonString(map['batch_no']),
    );
  }
}
