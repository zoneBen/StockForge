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

  static const String productView = 'masterdata.product.view';
  static const String partnerView = 'masterdata.partner.view';
  static const String warehouseView = 'masterdata.warehouse.view';
  static const String unitView = 'masterdata.unit.view';
  static const String categoryView = 'masterdata.category.view';

  static const String stockView = 'inventory.stock.view';
  static const String ledgerView = 'inventory.ledger.view';

  static const String metaDocumentTypeView = 'meta.document_type.view';

  static const List<String> masterDataView = <String>[
    productView,
    partnerView,
    warehouseView,
  ];
}
