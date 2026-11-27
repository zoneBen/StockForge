import '../../core/permissions/permissions.dart';
import 'document_spec.dart';

/// Document lifecycle states and their UI affordances.
abstract final class DocumentStatus {
  static const String draft = 'DRAFT';
  static const String submitted = 'SUBMITTED';
  static const String approved = 'APPROVED';
  static const String voided = 'VOID';

  static const List<String> purchaseReceiptStatuses = <String>[
    draft,
    submitted,
    approved,
    voided,
  ];

  /// Status filter options shared by every M2-A document type.
  static const List<String> statuses = <String>[
    draft,
    submitted,
    approved,
    voided,
  ];

  static String label(String? status) {
    return switch (status) {
      draft => '草稿',
      submitted => '待审核',
      approved => '已审核',
      voided => '已作废',
      'COMPLETED' => '已完成',
      'PARTIALLY_COMPLETED' => '部分完成',
      _ => status == null || status.isEmpty ? '未知' : status,
    };
  }

  static String fulfillmentLabel(String? status) {
    return switch (status) {
      'PARTIAL' => '部分履约',
      'COMPLETE' => '全部履约',
      'NONE' => '未履约',
      _ => status == null || status.isEmpty ? '' : status,
    };
  }

  static bool isEditable(String? status) => status == draft;

  /// State-machine actions for the current status, before permission checks.
  static List<String> actionsFor(String? status) {
    return switch (status) {
      draft => const <String>['save_draft', 'submit', 'void'],
      submitted => const <String>['approve', 'void'],
      approved => const <String>['unapprove', 'void'],
      _ => const <String>[],
    };
  }

  /// Maps a state action to the permission required by the server.
  static String permissionFor(String action) {
    return switch (action) {
      'save_draft' => Perm.purchaseReceiptEdit,
      'submit' => Perm.purchaseReceiptEdit,
      'approve' || 'unapprove' => Perm.purchaseReceiptApprove,
      'void' => Perm.purchaseReceiptVoid,
      _ => Perm.purchaseReceiptView,
    };
  }

  /// Maps a state action to the doc-type permission, honouring new-vs-edit.
  static String permissionForDoc(
    String docType,
    String action, {
    required bool isNew,
  }) {
    return DocumentTypes.of(docType).permissionFor(action, isNew: isNew);
  }

  static String actionLabel(String action) {
    return switch (action) {
      'save_draft' => '保存草稿',
      'submit' => '提交',
      'approve' => '审核',
      'unapprove' => '反审核',
      'void' => '作废',
      'print' => '打印',
      _ => action,
    };
  }
}
