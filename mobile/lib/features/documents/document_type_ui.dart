import 'package:flutter/material.dart';

import '../../data/models/capabilities.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/document_status.dart';

/// Presentation helpers for the shared document types.
abstract final class DocumentTypeUi {
  static IconData iconFor(String code) {
    return switch (code) {
      DocumentTypes.salesOrder => Icons.request_quote_outlined,
      DocumentTypes.salesDelivery => Icons.local_shipping_outlined,
      DocumentTypes.salesReturn => Icons.assignment_return_outlined,
      DocumentTypes.retailSale => Icons.point_of_sale_outlined,
      DocumentTypes.retailReturn => Icons.currency_exchange_outlined,
      DocumentTypes.purchaseReceipt => Icons.move_to_inbox_outlined,
      DocumentTypes.purchaseReturn => Icons.outbox_outlined,
      DocumentTypes.transfer => Icons.swap_horiz,
      DocumentTypes.stocktakeEntry => Icons.fact_check_outlined,
      DocumentTypes.stocktakeAdjust => Icons.tune_outlined,
      _ => Icons.receipt_long_outlined,
    };
  }

  static IconData selectedIconFor(String code) {
    return switch (code) {
      DocumentTypes.salesOrder => Icons.request_quote,
      DocumentTypes.salesDelivery => Icons.local_shipping,
      DocumentTypes.salesReturn => Icons.assignment_return,
      DocumentTypes.retailSale => Icons.point_of_sale,
      DocumentTypes.retailReturn => Icons.currency_exchange,
      DocumentTypes.purchaseReceipt => Icons.move_to_inbox,
      DocumentTypes.purchaseReturn => Icons.outbox,
      DocumentTypes.transfer => Icons.swap_horizontal_circle,
      DocumentTypes.stocktakeEntry => Icons.fact_check,
      DocumentTypes.stocktakeAdjust => Icons.tune,
      _ => Icons.receipt_long,
    };
  }

  static String groupOf(String code) {
    return switch (code) {
      DocumentTypes.salesOrder ||
      DocumentTypes.salesDelivery ||
      DocumentTypes.salesReturn => '销售',
      DocumentTypes.retailSale || DocumentTypes.retailReturn => '零售',
      DocumentTypes.purchaseReceipt || DocumentTypes.purchaseReturn => '采购',
      _ => '库存',
    };
  }

  static List<DocumentTypeSpec> visibleSpecs(Capabilities? capabilities) {
    if (capabilities == null) return const <DocumentTypeSpec>[];
    return DocumentTypes.navigation
        .where((spec) => capabilities.can(spec.viewPermission))
        .toList(growable: false);
  }

  static bool canView(Capabilities? capabilities, DocumentTypeSpec spec) {
    return capabilities?.can(spec.viewPermission) ?? false;
  }

  static bool canCreate(Capabilities? capabilities, DocumentTypeSpec spec) {
    return capabilities?.can(spec.createPermission) ?? false;
  }

  static bool canEdit(Capabilities? capabilities, DocumentTypeSpec spec) {
    return capabilities?.can(spec.editPermission) ?? false;
  }

  static Color statusColor(String status, ColorScheme scheme) {
    return switch (status) {
      DocumentStatus.draft => scheme.onSurfaceVariant,
      DocumentStatus.submitted => scheme.tertiary,
      DocumentStatus.approved => scheme.primary,
      DocumentStatus.voided => scheme.error,
      _ => scheme.onSurfaceVariant,
    };
  }

  static Color fulfillmentColor(String status, ColorScheme scheme) {
    return switch (status) {
      'COMPLETE' => scheme.primary,
      'PARTIAL' => scheme.tertiary,
      _ => scheme.onSurfaceVariant,
    };
  }
}
