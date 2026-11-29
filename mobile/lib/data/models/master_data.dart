import 'json_utils.dart';

/// `GET /api/v1/units` item.
class UnitOfMeasure {
  const UnitOfMeasure({
    required this.id,
    required this.name,
    required this.decimals,
  });

  final String id;
  final String name;
  final int decimals;

  factory UnitOfMeasure.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return UnitOfMeasure(
      id: asJsonString(map['id']),
      name: asJsonString(map['name']),
      decimals: asJsonInt(map['decimals']),
    );
  }
}

/// `GET /api/v1/categories` item.
class Category {
  const Category({
    required this.id,
    required this.name,
    this.parentId,
    this.sortNo = 0,
  });

  final String id;
  final String name;
  final String? parentId;
  final int sortNo;

  factory Category.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return Category(
      id: asJsonString(map['id']),
      name: asJsonString(map['name']),
      parentId: asJsonStringOrNull(map['parent_id']),
      sortNo: asJsonInt(map['sort_no']),
    );
  }
}

/// `GET /api/v1/warehouses` item.
class Warehouse {
  const Warehouse({
    required this.id,
    required this.code,
    required this.name,
    this.address,
    this.isDefault = false,
    this.enabled = true,
  });

  final String id;
  final String code;
  final String name;
  final String? address;
  final bool isDefault;
  final bool enabled;

  factory Warehouse.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return Warehouse(
      id: asJsonString(map['id']),
      code: asJsonString(map['code']),
      name: asJsonString(map['name']),
      address: asJsonStringOrNull(map['address']),
      isDefault: asJsonBool(map['is_default']),
      enabled: asJsonBool(map['enabled'], fallback: true),
    );
  }
}

/// `GET /api/v1/partners` item (customer / supplier / both).
class Partner {
  const Partner({
    required this.id,
    required this.code,
    required this.name,
    required this.partnerType,
    this.enabled = true,
    this.contact,
    this.phone,
    this.address,
    this.taxNo,
    this.bankName,
    this.bankAccount,
    this.creditLimit,
    this.paymentDays = 0,
  });

  final String id;
  final String code;
  final String name;
  final String partnerType;
  final bool enabled;
  final String? contact;
  final String? phone;
  final String? address;
  final String? taxNo;
  final String? bankName;
  final String? bankAccount;
  final String? creditLimit;
  final int paymentDays;

  bool get isSupplier => partnerType == 'SUPPLIER' || partnerType == 'BOTH';
  bool get isCustomer => partnerType == 'CUSTOMER' || partnerType == 'BOTH';

  String get typeLabel => switch (partnerType) {
    'SUPPLIER' => '供应商',
    'CUSTOMER' => '客户',
    'BOTH' => '客户/供应商',
    _ => partnerType,
  };

  factory Partner.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return Partner(
      id: asJsonString(map['id']),
      code: asJsonString(map['code']),
      name: asJsonString(map['name']),
      partnerType: asJsonString(map['partner_type']),
      enabled: asJsonBool(map['enabled'], fallback: true),
      contact: asJsonStringOrNull(map['contact']),
      phone: asJsonStringOrNull(map['phone']),
      address: asJsonStringOrNull(map['address']),
      taxNo: asJsonStringOrNull(map['tax_no']),
      bankName: asJsonStringOrNull(map['bank_name']),
      bankAccount: asJsonStringOrNull(map['bank_account']),
      creditLimit: asJsonStringOrNull(map['credit_limit']),
      paymentDays: asJsonInt(map['payment_days']),
    );
  }
}

/// `GET /api/v1/products` / `/products/search` item.
class UnitConversion {
  const UnitConversion({
    required this.unitId,
    required this.unitName,
    required this.ratioToBase,
  });

  final String unitId;
  final String unitName;
  final String ratioToBase;

  factory UnitConversion.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return UnitConversion(
      unitId: asJsonString(map['unit_id']),
      unitName: asJsonString(map['unit_name']),
      ratioToBase: asJsonString(map['ratio_to_base']),
    );
  }
}

class Product {
  const Product({
    required this.id,
    required this.code,
    required this.name,
    this.categoryId,
    this.categoryName,
    this.productType = '',
    this.baseUnitId = '',
    this.baseUnitName = '',
    this.brand,
    this.model,
    this.spec,
    this.detailNote,
    this.barcodeDefault,
    this.trackBatch = false,
    this.trackSerial = false,
    this.shelfLifeDays,
    this.lowSafeStock,
    this.highSafeStock,
    this.enabled = true,
    this.defaultSkuId = '',
    this.purchasePrice,
    this.retailPrice,
    this.wholesalePrice,
    this.minPrice,
    this.unitConversions = const <UnitConversion>[],
    this.primaryImageUrl,
  });

  final String id;
  final String code;
  final String name;
  final String? categoryId;
  final String? categoryName;
  final String productType;
  final String baseUnitId;
  final String baseUnitName;
  final String? brand;
  final String? model;
  final String? spec;
  final String? detailNote;
  final String? barcodeDefault;
  final bool trackBatch;
  final bool trackSerial;
  final int? shelfLifeDays;
  final String? lowSafeStock;
  final String? highSafeStock;
  final bool enabled;
  final String defaultSkuId;
  final String? purchasePrice;
  final String? retailPrice;
  final String? wholesalePrice;
  final String? minPrice;
  final List<UnitConversion> unitConversions;

  /// Signed, server-relative primary image URL; null when there is no image.
  final String? primaryImageUrl;

  String get typeLabel => switch (productType) {
    'RAW' => '原材料',
    'SEMI' => '半成品',
    'FINISHED' => '成品',
    'SERVICE' => '服务',
    _ => productType.isEmpty ? '未分类' : productType,
  };

  bool get hasBatchTracking => trackBatch;

  factory Product.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return Product(
      id: asJsonString(map['id']),
      code: asJsonString(map['code']),
      name: asJsonString(map['name']),
      categoryId: asJsonStringOrNull(map['category_id']),
      categoryName: asJsonStringOrNull(map['category_name']),
      productType: asJsonString(map['product_type']),
      baseUnitId: asJsonString(map['base_unit_id']),
      baseUnitName: asJsonString(map['base_unit_name']),
      brand: asJsonStringOrNull(map['brand']),
      model: asJsonStringOrNull(map['model']),
      spec: asJsonStringOrNull(map['spec']),
      detailNote: asJsonStringOrNull(map['detail_note']),
      barcodeDefault: asJsonStringOrNull(map['barcode_default']),
      trackBatch: asJsonBool(map['track_batch']),
      trackSerial: asJsonBool(map['track_serial']),
      shelfLifeDays: asJsonIntOrNull(map['shelf_life_days']),
      lowSafeStock: asJsonStringOrNull(map['low_safe_stock']),
      highSafeStock: asJsonStringOrNull(map['high_safe_stock']),
      enabled: asJsonBool(map['enabled'], fallback: true),
      defaultSkuId: asJsonString(map['default_sku_id']),
      purchasePrice: asJsonStringOrNull(map['purchase_price']),
      retailPrice: asJsonStringOrNull(map['retail_price']),
      wholesalePrice: asJsonStringOrNull(map['wholesale_price']),
      minPrice: asJsonStringOrNull(map['min_price']),
      unitConversions: List<UnitConversion>.unmodifiable(
        asJsonList(map['unit_conversions']).map(UnitConversion.fromJson),
      ),
      primaryImageUrl: asJsonStringOrNull(map['primary_image_url']),
    );
  }
}

/// One BOM component line in the product detail payload.
class ProductComponent {
  const ProductComponent({
    required this.productId,
    required this.code,
    required this.name,
    this.spec,
    required this.unit,
    required this.qtyPer,
    required this.scrapRate,
    this.isOptional = false,
    this.remark,
  });

  final String productId;
  final String code;
  final String name;
  final String? spec;
  final String unit;
  final String qtyPer;
  final String scrapRate;
  final bool isOptional;
  final String? remark;

  factory ProductComponent.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return ProductComponent(
      productId: asJsonString(map['product_id']),
      code: asJsonString(map['code']),
      name: asJsonString(map['name']),
      spec: asJsonStringOrNull(map['spec']),
      unit: asJsonString(map['unit']),
      qtyPer: asJsonString(map['qty_per']),
      scrapRate: asJsonString(map['scrap_rate']),
      isOptional: asJsonBool(map['is_optional']),
      remark: asJsonStringOrNull(map['remark']),
    );
  }
}

/// One approved sales line in the product detail payload.
class ProductRecentSale {
  const ProductRecentSale({
    required this.documentId,
    required this.docNo,
    required this.docType,
    required this.docDate,
    required this.partnerName,
    required this.quantity,
    required this.unit,
    required this.unitPrice,
    required this.amount,
  });

  final String documentId;
  final String docNo;
  final String docType;
  final String docDate;
  final String partnerName;
  final String quantity;
  final String unit;
  final String unitPrice;
  final String amount;

  factory ProductRecentSale.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return ProductRecentSale(
      documentId: asJsonString(map['document_id']),
      docNo: asJsonString(map['doc_no']),
      docType: asJsonString(map['doc_type']),
      docDate: asJsonString(map['doc_date']),
      partnerName: asJsonString(map['partner_name']),
      quantity: asJsonString(map['quantity']),
      unit: asJsonString(map['unit']),
      unitPrice: asJsonString(map['unit_price']),
      amount: asJsonString(map['amount']),
    );
  }
}

/// Aggregated on-hand quantity of a product in one warehouse (all SKUs).
class ProductStockRow {
  const ProductStockRow({
    required this.warehouseId,
    required this.warehouseName,
    required this.quantity,
  });

  final String warehouseId;
  final String warehouseName;
  final String quantity;

  factory ProductStockRow.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return ProductStockRow(
      warehouseId: asJsonString(map['warehouse_id']),
      warehouseName: asJsonString(map['warehouse_name']),
      quantity: asJsonString(map['quantity']),
    );
  }
}

/// `GET /api/v1/products/{id}/detail` payload.
class ProductDetail {
  const ProductDetail({
    required this.product,
    this.components = const <ProductComponent>[],
    this.recentSales = const <ProductRecentSale>[],
    this.stockByWarehouse = const <ProductStockRow>[],
    this.stockTotal = '0',
    this.stockUnit = '',
    this.stockVisible = true,
    this.stockScopeLimited = false,
    this.mediaCount = 0,
    this.attachmentCount = 0,
  });

  final Product product;
  final List<ProductComponent> components;
  final List<ProductRecentSale> recentSales;
  final List<ProductStockRow> stockByWarehouse;
  final String stockTotal;
  final String stockUnit;

  /// False when the account may not see stock at all.
  final bool stockVisible;

  /// True when only part of the warehouse scope is visible.
  final bool stockScopeLimited;
  final int mediaCount;
  final int attachmentCount;

  factory ProductDetail.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return ProductDetail(
      product: Product.fromJson(map['product']),
      components: List<ProductComponent>.unmodifiable(
        asJsonList(map['components']).map(ProductComponent.fromJson),
      ),
      recentSales: List<ProductRecentSale>.unmodifiable(
        asJsonList(map['recent_sales']).map(ProductRecentSale.fromJson),
      ),
      stockByWarehouse: List<ProductStockRow>.unmodifiable(
        asJsonList(map['stock_by_warehouse']).map(ProductStockRow.fromJson),
      ),
      stockTotal: asJsonString(map['stock_total'], fallback: '0'),
      stockUnit: asJsonString(map['stock_unit']),
      stockVisible: asJsonBool(map['stock_visible'], fallback: true),
      stockScopeLimited: asJsonBool(map['stock_scope_limited']),
      mediaCount: asJsonInt(map['media_count']),
      attachmentCount: asJsonInt(map['attachment_count']),
    );
  }
}
