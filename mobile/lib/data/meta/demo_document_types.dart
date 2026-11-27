import '../models/document_type.dart';

/// Offline preview metadata for the M0 skeleton. Real metadata always comes
/// from `GET /api/v1/meta/document-types`; nothing here is hardcoded into the
/// editor widget tree.
abstract final class DemoDocumentTypes {
  static const DocumentType purchaseReceipt = DocumentType(
    schemaVersion: 1,
    docType: 'PURCHASE_RECEIPT',
    name: '采购入库',
    inventoryEffect: 'IN',
    permissions: <String, String>{
      'view': 'purchasing.purchase_receipt.view',
      'create': 'purchasing.purchase_receipt.create',
      'edit': 'purchasing.purchase_receipt.edit',
      'approve': 'purchasing.purchase_receipt.approve',
      'void': 'purchasing.purchase_receipt.void',
    },
    headerFields: <DocumentField>[
      DocumentField(
        key: 'doc_date',
        label: '单据日期',
        type: 'date',
        required: true,
      ),
      DocumentField(
        key: 'partner_id',
        label: '供应商',
        type: 'partner',
        partnerType: 'SUPPLIER',
        required: true,
      ),
      DocumentField(
        key: 'warehouse_id',
        label: '仓库',
        type: 'warehouse',
        required: true,
      ),
      DocumentField(key: 'remark', label: '备注', type: 'text', maxLength: 1000),
    ],
    lineFields: <DocumentField>[
      DocumentField(
        key: 'product_id',
        label: '商品',
        type: 'product',
        required: true,
      ),
      DocumentField(
        key: 'sku_id',
        label: 'SKU',
        type: 'sku',
        dependsOn: 'product_id',
      ),
      DocumentField(
        key: 'quantity',
        label: '数量',
        type: 'decimal',
        required: true,
        min: '0.000001',
      ),
      DocumentField(
        key: 'unit_id',
        label: '单位',
        type: 'unit',
        dependsOn: 'product_id',
      ),
      DocumentField(
        key: 'unit_price',
        label: '单价',
        type: 'decimal',
        fieldPolicy: 'purchase_price',
      ),
      DocumentField(
        key: 'amount',
        label: '金额',
        type: 'decimal',
        computed: 'quantity*unit_price',
      ),
      DocumentField(
        key: 'batch_no',
        label: '批次',
        type: 'batch',
        visibleWhen: 'product.track_batch',
      ),
    ],
    actions: <String>[
      'save_draft',
      'submit',
      'approve',
      'unapprove',
      'void',
      'print',
    ],
    defaults: <String, Object?>{'warehouse_id': '1'},
    printTemplateDocType: 'PURCHASE_RECEIPT',
  );

  static const DocumentType salesDelivery = DocumentType(
    schemaVersion: 1,
    docType: 'SALES_DELIVERY',
    name: '销售出库',
    inventoryEffect: 'OUT',
    permissions: <String, String>{
      'view': 'sales.sales_delivery.view',
      'create': 'sales.sales_delivery.create',
      'edit': 'sales.sales_delivery.edit',
      'approve': 'sales.sales_delivery.approve',
      'void': 'sales.sales_delivery.void',
    },
    headerFields: <DocumentField>[
      DocumentField(
        key: 'doc_date',
        label: '单据日期',
        type: 'date',
        required: true,
      ),
      DocumentField(
        key: 'partner_id',
        label: '客户',
        type: 'partner',
        partnerType: 'CUSTOMER',
        required: true,
      ),
      DocumentField(
        key: 'warehouse_id',
        label: '仓库',
        type: 'warehouse',
        required: true,
      ),
      DocumentField(key: 'remark', label: '备注', type: 'text', maxLength: 1000),
    ],
    lineFields: <DocumentField>[
      DocumentField(
        key: 'product_id',
        label: '商品',
        type: 'product',
        required: true,
      ),
      DocumentField(
        key: 'quantity',
        label: '数量',
        type: 'decimal',
        required: true,
        min: '0.000001',
      ),
      DocumentField(
        key: 'unit_id',
        label: '单位',
        type: 'unit',
        dependsOn: 'product_id',
      ),
      DocumentField(
        key: 'unit_price',
        label: '单价',
        type: 'decimal',
        fieldPolicy: 'sale_price',
      ),
      DocumentField(
        key: 'amount',
        label: '金额',
        type: 'decimal',
        computed: 'quantity*unit_price',
      ),
      DocumentField(
        key: 'batch_no',
        label: '批次',
        type: 'batch',
        visibleWhen: 'product.track_batch',
      ),
    ],
    actions: <String>['save_draft', 'submit', 'approve', 'print'],
    defaults: <String, Object?>{'warehouse_id': '1'},
    printTemplateDocType: 'SALES_DELIVERY',
  );

  static const DocumentType retailSale = DocumentType(
    schemaVersion: 1,
    docType: 'RETAIL_SALE',
    name: '零售单',
    inventoryEffect: 'OUT',
    permissions: <String, String>{
      'view': 'retail.retail_sale.view',
      'create': 'retail.retail_sale.create',
      'void': 'retail.retail_sale.void',
    },
    headerFields: <DocumentField>[
      DocumentField(
        key: 'doc_date',
        label: '业务日期',
        type: 'date',
        required: true,
      ),
      DocumentField(
        key: 'warehouse_id',
        label: '门店仓库',
        type: 'warehouse',
        required: true,
      ),
      DocumentField(
        key: 'payment_method',
        label: '支付方式',
        type: 'select',
        options: <String>['CASH', 'WECHAT', 'ALIPAY', 'CARD'],
      ),
      DocumentField(key: 'remark', label: '备注', type: 'text'),
    ],
    lineFields: <DocumentField>[
      DocumentField(
        key: 'product_id',
        label: '商品',
        type: 'product',
        required: true,
      ),
      DocumentField(
        key: 'quantity',
        label: '数量',
        type: 'decimal',
        required: true,
        min: '0.000001',
      ),
      DocumentField(
        key: 'unit_price',
        label: '单价',
        type: 'decimal',
        fieldPolicy: 'sale_price',
      ),
      DocumentField(key: 'discount', label: '折扣', type: 'decimal'),
      DocumentField(
        key: 'amount',
        label: '金额',
        type: 'decimal',
        computed: 'quantity*unit_price-discount',
      ),
    ],
    actions: <String>['save_draft', 'submit', 'print'],
  );

  static const List<DocumentType> all = <DocumentType>[
    purchaseReceipt,
    salesDelivery,
    retailSale,
  ];

  static DocumentType? byCode(String docType) {
    for (final type in all) {
      if (type.docType == docType) return type;
    }
    return null;
  }
}
