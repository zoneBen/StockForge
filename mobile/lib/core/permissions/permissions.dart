/// Permission codes mirrored from the server capability catalog.
///
/// These are used for UI affordances only; the server remains authoritative.
abstract final class Perm {
  static const String purchaseReceiptView = 'purchasing.purchase_receipt.view';
  static const String purchaseReceiptCreate =
      'purchasing.purchase_receipt.create';
  static const String purchaseReceiptEdit = 'purchasing.purchase_receipt.edit';
  static const String purchaseReceiptApprove =
      'purchasing.purchase_receipt.approve';
  static const String purchaseReceiptVoid = 'purchasing.purchase_receipt.void';

  static const String purchaseReturnView = 'purchasing.purchase_return.view';
  static const String purchaseReturnCreate =
      'purchasing.purchase_return.create';
  static const String purchaseReturnEdit = 'purchasing.purchase_return.edit';
  static const String purchaseReturnApprove =
      'purchasing.purchase_return.approve';
  static const String purchaseReturnVoid = 'purchasing.purchase_return.void';

  static const String salesOrderView = 'sales.sales_order.view';
  static const String salesOrderCreate = 'sales.sales_order.create';
  static const String salesOrderEdit = 'sales.sales_order.edit';
  static const String salesOrderApprove = 'sales.sales_order.approve';
  static const String salesOrderVoid = 'sales.sales_order.void';

  static const String salesDeliveryView = 'sales.sales_delivery.view';
  static const String salesDeliveryCreate = 'sales.sales_delivery.create';
  static const String salesDeliveryEdit = 'sales.sales_delivery.edit';
  static const String salesDeliveryApprove = 'sales.sales_delivery.approve';
  static const String salesDeliveryVoid = 'sales.sales_delivery.void';

  // M4-A retail counter (docs/09 零售).
  static const String retailSaleView = 'sales.retail_sale.view';
  static const String retailSaleCreate = 'sales.retail_sale.create';
  static const String retailSaleEdit = 'sales.retail_sale.edit';
  static const String retailSaleApprove = 'sales.retail_sale.approve';
  static const String retailSaleVoid = 'sales.retail_sale.void';

  static const String retailReturnView = 'sales.retail_return.view';
  static const String retailReturnCreate = 'sales.retail_return.create';
  static const String retailReturnEdit = 'sales.retail_return.edit';
  static const String retailReturnApprove = 'sales.retail_return.approve';
  static const String retailReturnVoid = 'sales.retail_return.void';

  static const String otherInView = 'inventory.other_in.view';
  static const String otherInCreate = 'inventory.other_in.create';
  static const String otherInApprove = 'inventory.other_in.approve';
  static const String otherOutView = 'inventory.other_out.view';
  static const String otherOutCreate = 'inventory.other_out.create';
  static const String otherOutApprove = 'inventory.other_out.approve';

  static const String salesReturnView = 'sales.sales_return.view';
  static const String salesReturnCreate = 'sales.sales_return.create';
  static const String salesReturnEdit = 'sales.sales_return.edit';
  static const String salesReturnApprove = 'sales.sales_return.approve';
  static const String salesReturnVoid = 'sales.sales_return.void';

  static const String transferView = 'inventory.transfer.view';
  static const String transferCreate = 'inventory.transfer.create';
  static const String transferEdit = 'inventory.transfer.edit';
  static const String transferApprove = 'inventory.transfer.approve';
  static const String transferVoid = 'inventory.transfer.void';

  static const String stocktakeView = 'inventory.stocktake.view';
  static const String stocktakeCreate = 'inventory.stocktake.create';
  static const String stocktakeEdit = 'inventory.stocktake.edit';
  static const String stocktakeApprove = 'inventory.stocktake.approve';
  static const String stocktakeVoid = 'inventory.stocktake.void';

  static const String productView = 'masterdata.product.view';
  static const String masterdataProductEdit = 'masterdata.product.edit';
  static const String partnerView = 'masterdata.partner.view';
  static const String warehouseView = 'masterdata.warehouse.view';
  static const String unitView = 'masterdata.unit.view';
  static const String categoryView = 'masterdata.category.view';

  static const String stockView = 'inventory.stock.view';
  static const String ledgerView = 'inventory.ledger.view';

  static const String metaDocumentTypeView = 'meta.document_type.view';

  // System company profile.
  static const String companyView = 'system.company.view';
  static const String companyManage = 'system.company.manage';

  // Notification centre (docs/10 通知中心). Rules and channels are managed by
  // the desktop admin; mobile only reads and acknowledges notifications.
  static const String notificationView = 'system.notification.view';

  // M2-C printing (docs/05 打印, docs/08 §8).
  static const String printingTemplateView = 'printing.template.view';
  static const String printingTemplateEdit = 'printing.template.edit';
  static const String printingPrintExecute = 'printing.print.execute';

  // M3 manufacturing (docs/06).
  static const String manufacturingBomView = 'manufacturing.bom.view';
  static const String manufacturingBomViewCost = 'manufacturing.bom.view_cost';
  static const String manufacturingWorkOrderView =
      'manufacturing.work_order.view';
  static const String manufacturingWorkOrderCreate =
      'manufacturing.work_order.create';
  static const String manufacturingWorkOrderRelease =
      'manufacturing.work_order.release';
  static const String manufacturingWorkOrderIssue =
      'manufacturing.work_order.issue';
  static const String manufacturingWorkOrderReport =
      'manufacturing.work_order.report';
  static const String manufacturingWorkOrderComplete =
      'manufacturing.work_order.complete';
  static const String manufacturingWorkOrderClose =
      'manufacturing.work_order.close';

  // M2-B finance (docs/01 财务管理).
  static const String financeAccountView = 'finance.account.view';
  static const String financeAccountCreate = 'finance.account.create';
  static const String financeAccountEdit = 'finance.account.edit';
  static const String financeAccountAdjust = 'finance.account.adjust';

  static const String financePaymentView = 'finance.payment.view';
  static const String financePaymentCreate = 'finance.payment.create';
  static const String financePaymentEdit = 'finance.payment.edit';
  static const String financePaymentApprove = 'finance.payment.approve';
  static const String financePaymentVoid = 'finance.payment.void';

  static const String financeTransferCreate = 'finance.transfer.create';
  static const String financeTransferApprove = 'finance.transfer.approve';

  static const String financeARAPView = 'finance.ar_ap.view';
  static const String financePartnerStatementApprove =
      'finance.partner_statement.approve';

  // M4-B dashboard / todo center.
  static const String reportingDashboardView = 'reporting.dashboard.view';
  static const String reportingSalesView = 'reporting.sales.view';
  static const String reportingPurchaseView = 'reporting.purchase.view';
  static const String reportingStockView = 'reporting.stock.view';

  static const List<String> financeView = <String>[
    financeAccountView,
    financePaymentView,
    financeARAPView,
  ];

  static const List<String> masterDataView = <String>[
    productView,
    partnerView,
    warehouseView,
  ];

  /// View permissions for every document type exposed by the M2-A mobile UI.
  static const List<String> documentView = <String>[
    purchaseReceiptView,
    purchaseReturnView,
    salesOrderView,
    salesDeliveryView,
    salesReturnView,
    transferView,
    stocktakeView,
  ];
}
