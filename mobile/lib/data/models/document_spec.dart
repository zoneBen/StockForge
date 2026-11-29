/// Partner kind accepted by a document type (`docs/03 §12`).
enum DocumentPartnerKind { none, customer, supplier }

/// Client-side mirror of the server document-type rules
/// (`server/internal/modules/purchasing/doctypes.go`).
///
/// The UI uses this for labels, pickers and validation hints. The server
/// remains authoritative for every limit and permission.
class DocumentTypeSpec {
  const DocumentTypeSpec({
    required this.code,
    required this.label,
    required this.shortLabel,
    required this.policyResource,
    this.partnerKind = DocumentPartnerKind.none,
    this.sourceType = '',
    this.nextWarehouse = false,
    this.counted = false,
    this.priced = true,
    this.fulfillmentTracked = false,
    this.description = '',
  });

  final String code;
  final String label;
  final String shortLabel;
  final String policyResource;
  final DocumentPartnerKind partnerKind;

  /// Upstream document type this type may reference, or empty.
  final String sourceType;
  final bool nextWarehouse;
  final bool counted;
  final bool priced;
  final bool fulfillmentTracked;
  final String description;

  bool get hasPartner => partnerKind != DocumentPartnerKind.none;
  bool get hasSource => sourceType.isNotEmpty;
  bool get isReturn =>
      code == DocumentTypes.salesReturn ||
      code == DocumentTypes.purchaseReturn ||
      code == DocumentTypes.retailReturn;

  bool get isRetail =>
      code == DocumentTypes.retailSale || code == DocumentTypes.retailReturn;

  String get viewPermission => '$policyResource.view';
  String get createPermission => '$policyResource.create';
  String get editPermission => '$policyResource.edit';
  String get approvePermission => '$policyResource.approve';
  String get voidPermission => '$policyResource.void';

  /// Partner wire value expected by `GET /api/v1/partners`.
  String get partnerType => switch (partnerKind) {
    DocumentPartnerKind.customer => 'CUSTOMER',
    DocumentPartnerKind.supplier => 'SUPPLIER',
    DocumentPartnerKind.none => '',
  };

  String get partnerTitle => switch (partnerKind) {
    DocumentPartnerKind.customer => '选择客户',
    DocumentPartnerKind.supplier => '选择供应商',
    DocumentPartnerKind.none => '往来单位',
  };

  String get partnerFieldLabel => switch (partnerKind) {
    DocumentPartnerKind.customer => '客户',
    DocumentPartnerKind.supplier => '供应商',
    DocumentPartnerKind.none => '往来单位',
  };

  String get warehouseFieldLabel =>
      nextWarehouse ? '调出仓库' : (counted ? '盘点仓库' : '仓库');

  String permissionFor(String action, {required bool isNew}) {
    return switch (action) {
      'save_draft' || 'submit' => isNew ? createPermission : editPermission,
      'approve' || 'unapprove' => approvePermission,
      'void' => voidPermission,
      _ => viewPermission,
    };
  }
}

/// Registry of the document types implemented by M2-A.
abstract final class DocumentTypes {
  static const String purchaseReceipt = 'PURCHASE_RECEIPT';
  static const String purchaseReturn = 'PURCHASE_RETURN';
  static const String salesOrder = 'SALES_ORDER';
  static const String salesDelivery = 'SALES_DELIVERY';
  static const String salesReturn = 'SALES_RETURN';
  static const String retailSale = 'RETAIL_SALE';
  static const String retailReturn = 'RETAIL_RETURN';
  static const String transfer = 'TRANSFER';
  static const String stocktakeEntry = 'STOCKTAKE_ENTRY';
  static const String stocktakeAdjust = 'STOCKTAKE_ADJUST';

  static const DocumentTypeSpec purchaseReceiptSpec = DocumentTypeSpec(
    code: purchaseReceipt,
    label: '采购入库',
    shortLabel: '采购入库',
    policyResource: 'purchasing.purchase_receipt',
    partnerKind: DocumentPartnerKind.supplier,
    description: '供应商到货入库',
  );

  static const DocumentTypeSpec purchaseReturnSpec = DocumentTypeSpec(
    code: purchaseReturn,
    label: '采购退货',
    shortLabel: '采购退货',
    policyResource: 'purchasing.purchase_return',
    partnerKind: DocumentPartnerKind.supplier,
    sourceType: purchaseReceipt,
    description: '按原入库单退货出库',
  );

  static const DocumentTypeSpec salesOrderSpec = DocumentTypeSpec(
    code: salesOrder,
    label: '销售订单',
    shortLabel: '销售订单',
    policyResource: 'sales.sales_order',
    partnerKind: DocumentPartnerKind.customer,
    fulfillmentTracked: true,
    description: '客户订单与履约进度',
  );

  static const DocumentTypeSpec salesDeliverySpec = DocumentTypeSpec(
    code: salesDelivery,
    label: '销售出库',
    shortLabel: '销售出库',
    policyResource: 'sales.sales_delivery',
    partnerKind: DocumentPartnerKind.customer,
    sourceType: salesOrder,
    description: '按订单出库并回写履约',
  );

  static const DocumentTypeSpec salesReturnSpec = DocumentTypeSpec(
    code: salesReturn,
    label: '销售退货',
    shortLabel: '销售退货',
    policyResource: 'sales.sales_return',
    partnerKind: DocumentPartnerKind.customer,
    sourceType: salesDelivery,
    description: '按原出库单退货入库',
  );

  /// Retail counter sale. Created from the cashier page, but registered here
  /// so the generic detail/editor route can render saved documents.
  static const DocumentTypeSpec retailSaleSpec = DocumentTypeSpec(
    code: retailSale,
    label: '零售出库',
    shortLabel: '零售',
    policyResource: 'sales.retail_sale',
    description: '门店收银，审核即扣库存',
  );

  /// Retail return references an approved retail sale. The generic metadata
  /// editor can create one by choosing that source document.
  static const DocumentTypeSpec retailReturnSpec = DocumentTypeSpec(
    code: retailReturn,
    label: '零售退货',
    shortLabel: '零售退货',
    policyResource: 'sales.retail_return',
    sourceType: retailSale,
    description: '按原零售单退货退款',
  );

  static const DocumentTypeSpec transferSpec = DocumentTypeSpec(
    code: transfer,
    label: '调拨单',
    shortLabel: '调拨',
    policyResource: 'inventory.transfer',
    nextWarehouse: true,
    priced: false,
    description: '仓库之间调拨，逐行选调入仓',
  );

  static const DocumentTypeSpec stocktakeEntrySpec = DocumentTypeSpec(
    code: stocktakeEntry,
    label: '盘点录入',
    shortLabel: '盘点录入',
    policyResource: 'inventory.stocktake',
    counted: true,
    priced: false,
    description: '只记录实盘数，不影响库存',
  );

  static const DocumentTypeSpec stocktakeAdjustSpec = DocumentTypeSpec(
    code: stocktakeAdjust,
    label: '盘点复盘',
    shortLabel: '盘点复盘',
    policyResource: 'inventory.stocktake',
    counted: true,
    priced: false,
    description: '按实盘差异生成调整流水',
  );

  static const List<DocumentTypeSpec> all = <DocumentTypeSpec>[
    salesOrderSpec,
    salesDeliverySpec,
    salesReturnSpec,
    retailSaleSpec,
    retailReturnSpec,
    purchaseReceiptSpec,
    purchaseReturnSpec,
    transferSpec,
    stocktakeEntrySpec,
    stocktakeAdjustSpec,
  ];

  /// Retail types, surfaced by the dedicated 零售 shell destination.
  static const List<DocumentTypeSpec> retail = <DocumentTypeSpec>[
    retailSaleSpec,
    retailReturnSpec,
  ];

  /// Document types shown as shell navigation entries (盘点是录入 + 复盘).
  static const List<DocumentTypeSpec> navigation = <DocumentTypeSpec>[
    salesOrderSpec,
    salesDeliverySpec,
    salesReturnSpec,
    purchaseReceiptSpec,
    purchaseReturnSpec,
    transferSpec,
    stocktakeEntrySpec,
    stocktakeAdjustSpec,
  ];

  static DocumentTypeSpec of(String code) {
    return tryOf(code) ?? purchaseReceiptSpec;
  }

  static DocumentTypeSpec? tryOf(String? code) {
    final normalized = code?.trim().toUpperCase() ?? '';
    for (final spec in all) {
      if (spec.code == normalized) return spec;
    }
    return null;
  }

  static bool isKnown(String? code) => tryOf(code) != null;

  /// Source picker document type for [docType], or empty when unsupported.
  static String sourceTypeFor(String docType) => of(docType).sourceType;

  /// Inventory effect of a document type: `IN`, `OUT` or `NONE`.
  ///
  /// Mirrors the server posting rules: orders, transfers and plain stocktake
  /// entry do not move stock; stocktake adjust posts both directions.
  static String inventoryEffectOf(String? docType) {
    return switch (docType?.trim().toUpperCase()) {
      'PURCHASE_RECEIPT' ||
      'SALES_RETURN' ||
      'RETAIL_RETURN' ||
      'PRODUCTION_RECEIPT' ||
      'PRODUCTION_RETURN' ||
      'OTHER_IN' ||
      'STOCKTAKE_ADJUST' => 'IN',
      'SALES_DELIVERY' ||
      'RETAIL_SALE' ||
      'PURCHASE_RETURN' ||
      'PRODUCTION_ISSUE' ||
      'OTHER_OUT' => 'OUT',
      _ => 'NONE',
    };
  }

  /// True when a document affects inventory and therefore has a lineage.
  static bool hasInventoryEffect(String? docType) =>
      inventoryEffectOf(docType) != 'NONE';
}
