import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/document_status.dart';

void main() {
  test('status labels are localized', () {
    expect(DocumentStatus.label(DocumentStatus.draft), '草稿');
    expect(DocumentStatus.label(DocumentStatus.submitted), '待审核');
    expect(DocumentStatus.label(DocumentStatus.approved), '已审核');
    expect(DocumentStatus.label(DocumentStatus.voided), '已作废');
    expect(DocumentStatus.label(null), '未知');
  });

  test('only drafts are editable', () {
    expect(DocumentStatus.isEditable(DocumentStatus.draft), isTrue);
    expect(DocumentStatus.isEditable(DocumentStatus.submitted), isFalse);
    expect(DocumentStatus.isEditable(DocumentStatus.approved), isFalse);
  });

  test('state machine exposes the expected actions', () {
    expect(DocumentStatus.actionsFor(DocumentStatus.draft), <String>[
      'save_draft',
      'submit',
      'void',
    ]);
    expect(DocumentStatus.actionsFor(DocumentStatus.submitted), <String>[
      'approve',
      'void',
    ]);
    expect(DocumentStatus.actionsFor(DocumentStatus.approved), <String>[
      'unapprove',
      'void',
    ]);
    expect(DocumentStatus.actionsFor(DocumentStatus.voided), isEmpty);
  });

  test('actions map to server permissions', () {
    expect(
      DocumentStatus.permissionFor('approve'),
      Perm.purchaseReceiptApprove,
    );
    expect(
      DocumentStatus.permissionFor('unapprove'),
      Perm.purchaseReceiptApprove,
    );
    expect(DocumentStatus.permissionFor('void'), Perm.purchaseReceiptVoid);
    expect(DocumentStatus.permissionFor('submit'), Perm.purchaseReceiptEdit);
  });
}
