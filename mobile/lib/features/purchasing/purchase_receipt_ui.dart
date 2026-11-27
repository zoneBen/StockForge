import '../../data/models/document_type.dart';

/// UI constants shared by the purchase receipt screens.
///
/// Field *labels* are read from the server metadata when the account can view
/// it. These fallbacks exist because warehouse accounts may create receipts
/// without `meta.document_type.view`; they are labels only, not a form schema.
abstract final class PurchaseReceiptUi {
  static const String docType = 'PURCHASE_RECEIPT';
  static const String policyResource = 'purchasing.purchase_receipt';

  static const Map<String, String> _headerFallback = <String, String>{
    'doc_date': '单据日期',
    'partner_id': '供应商',
    'warehouse_id': '仓库',
    'remark': '备注',
  };

  static const Map<String, String> _lineFallback = <String, String>{
    'product_id': '商品',
    'quantity': '数量',
    'unit_id': '单位',
    'unit_price': '单价',
    'amount': '金额',
    'batch_no': '批次',
  };

  static const List<String> fallbackActions = <String>[
    'save_draft',
    'submit',
    'approve',
    'unapprove',
    'void',
  ];

  static String headerLabel(DocumentType? meta, String key) {
    return _label(meta?.headerFields, key, _headerFallback[key] ?? key);
  }

  static String lineLabel(DocumentType? meta, String key) {
    return _label(meta?.lineFields, key, _lineFallback[key] ?? key);
  }

  static List<String> actions(DocumentType? meta) {
    final actions = meta?.actions ?? const <String>[];
    return actions.isEmpty ? fallbackActions : actions;
  }

  static bool metaAllows(DocumentType? meta, String action) {
    return actions(meta).contains(action);
  }

  static String _label(
    List<DocumentField>? fields,
    String key,
    String fallback,
  ) {
    if (fields != null) {
      for (final field in fields) {
        if (field.key == key && field.label.isNotEmpty) return field.label;
      }
    }
    return fallback;
  }
}
