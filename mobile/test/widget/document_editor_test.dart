import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/document.dart';
import 'package:stockforge_mobile/data/models/document_spec.dart';
import 'package:stockforge_mobile/data/repositories/documents_repository.dart';
import 'package:stockforge_mobile/features/documents/document_editor_page.dart';

import '../support/fixtures.dart';

void main() {
  Future<void> pumpEditor(
    WidgetTester tester, {
    required FakeDocumentsRepository repository,
    required Set<String> permissions,
    required String docType,
    String documentId = '',
  }) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(permissions: permissions),
          ),
          documentsRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: Scaffold(
            body: DocumentEditorPage(docType: docType, documentId: documentId),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets(
    'transfer hides partner and shows source warehouse + target line',
    (tester) async {
      await pumpEditor(
        tester,
        repository: FakeDocumentsRepository(),
        permissions: <String>{
          Perm.transferView,
          Perm.transferCreate,
          Perm.transferEdit,
        },
        docType: DocumentTypes.transfer,
      );

      expect(find.text('新建调拨单'), findsOneWidget);
      expect(find.text('调出仓库'), findsOneWidget);
      expect(find.text('供应商'), findsNothing);
      expect(find.text('客户'), findsNothing);
      expect(find.text('单据明细'), findsOneWidget);
      expect(find.byKey(const ValueKey('doc_add_line')), findsOneWidget);
      expect(find.byKey(const ValueKey('action_save_draft')), findsOneWidget);
      expect(find.byKey(const ValueKey('source_doc_field')), findsNothing);
    },
  );

  testWidgets('stocktake shows counted quantity and hides price totals', (
    tester,
  ) async {
    final detail = fixtureDocDetail(
      id: '800',
      docType: DocumentTypes.stocktakeEntry,
      docNo: 'PD-202611-00001',
      status: 'DRAFT',
      partner: null,
      lines: <DocumentLine>[
        fixtureDocLine(
          id: '801',
          countedQuantity: '5',
          quantity: '5',
          fulfilledQuantity: '0',
          sourceLineId: null,
        ),
      ],
    );
    await pumpEditor(
      tester,
      repository: FakeDocumentsRepository(
        detail: detail,
        documentsById: <String, DocumentDetail>{'800': detail},
      ),
      permissions: <String>{Perm.stocktakeView, Perm.stocktakeEdit},
      docType: DocumentTypes.stocktakeEntry,
      documentId: '800',
    );

    expect(find.text('PD-202611-00001'), findsOneWidget);
    expect(find.text('盘点明细'), findsOneWidget);
    expect(find.text('实盘 5 件'), findsOneWidget);
    expect(find.text('合计实盘'), findsOneWidget);
    expect(find.text('合计金额'), findsNothing);
    expect(find.byKey(const ValueKey('source_doc_field')), findsNothing);
  });

  testWidgets('read-only account sees no document actions', (tester) async {
    final detail = fixtureDocDetail(
      id: '500',
      docType: DocumentTypes.salesOrder,
      status: 'DRAFT',
    );
    await pumpEditor(
      tester,
      repository: FakeDocumentsRepository(
        detail: detail,
        documentsById: <String, DocumentDetail>{'500': detail},
      ),
      permissions: <String>{Perm.salesOrderView},
      docType: DocumentTypes.salesOrder,
      documentId: '500',
    );

    expect(find.text('当前账号没有可执行动作'), findsOneWidget);
    expect(find.byKey(const ValueKey('action_save_draft')), findsNothing);
    expect(find.byKey(const ValueKey('action_submit')), findsNothing);
    expect(find.byKey(const ValueKey('doc_add_line')), findsNothing);
  });

  testWidgets('hides unapprove when the server blocks it', (tester) async {
    final detail = fixtureDocDetail(
      id: '500',
      docType: DocumentTypes.salesOrder,
      status: 'APPROVED',
      canUnapprove: false,
      unapproveBlockedReason: 'INVENTORY',
    );
    await pumpEditor(
      tester,
      repository: FakeDocumentsRepository(
        detail: detail,
        documentsById: <String, DocumentDetail>{'500': detail},
      ),
      permissions: <String>{
        Perm.salesOrderView,
        Perm.salesOrderApprove,
        Perm.salesOrderVoid,
      },
      docType: DocumentTypes.salesOrder,
      documentId: '500',
    );

    expect(find.byKey(const ValueKey('action_unapprove')), findsNothing);
    expect(find.byKey(const ValueKey('action_void')), findsOneWidget);
    expect(find.textContaining('库存批次已被下游耗用'), findsOneWidget);
  });

  testWidgets('shows unapprove when the server allows it', (tester) async {
    final detail = fixtureDocDetail(
      id: '500',
      docType: DocumentTypes.salesOrder,
      status: 'APPROVED',
      canUnapprove: true,
    );
    await pumpEditor(
      tester,
      repository: FakeDocumentsRepository(
        detail: detail,
        documentsById: <String, DocumentDetail>{'500': detail},
      ),
      permissions: <String>{
        Perm.salesOrderView,
        Perm.salesOrderApprove,
        Perm.salesOrderVoid,
      },
      docType: DocumentTypes.salesOrder,
      documentId: '500',
    );

    expect(find.byKey(const ValueKey('action_unapprove')), findsOneWidget);
  });

  testWidgets('renders document people and the sales contract action', (
    tester,
  ) async {
    final detail = fixtureDocDetail(
      id: '500',
      docType: DocumentTypes.salesOrder,
      status: 'DRAFT',
      createdByName: '张三',
      approvedByName: '李四',
      salesperson: const NameRef(id: '2', name: '王五'),
      handler: const NameRef(id: '3', name: '赵六'),
    );
    await pumpEditor(
      tester,
      repository: FakeDocumentsRepository(
        detail: detail,
        documentsById: <String, DocumentDetail>{'500': detail},
      ),
      permissions: <String>{
        Perm.salesOrderView,
        Perm.salesOrderEdit,
        Perm.printingPrintExecute,
      },
      docType: DocumentTypes.salesOrder,
      documentId: '500',
    );

    expect(find.text('单据人员'), findsOneWidget);
    expect(find.text('操作人'), findsOneWidget);
    expect(find.text('审核人'), findsOneWidget);
    expect(find.text('销售人员'), findsOneWidget);
    expect(find.text('出库人员'), findsOneWidget);
    expect(find.text('张三'), findsOneWidget);
    expect(find.text('李四'), findsOneWidget);
    expect(find.text('王五'), findsOneWidget);
    expect(find.text('赵六'), findsOneWidget);
    expect(find.byKey(const ValueKey('action_sales_contract')), findsOneWidget);
  });

  testWidgets('delivery editor loads source remaining and prefill warnings', (
    tester,
  ) async {
    final delivery = fixtureDocDetail(
      id: '700',
      docType: DocumentTypes.salesDelivery,
      docNo: 'XSCK-202611-00001',
      status: 'DRAFT',
      sourceDocId: '900',
      sourceDocNo: 'XS-202611-00009',
      lines: <DocumentLine>[
        fixtureDocLine(
          id: '701',
          sourceLineId: '901',
          quantity: '6',
          fulfilledQuantity: '0',
        ),
      ],
    );
    final order = fixtureDocDetail(
      id: '900',
      docType: DocumentTypes.salesOrder,
      docNo: 'XS-202611-00009',
      status: 'APPROVED',
      fulfillmentStatus: 'PARTIAL',
      lines: <DocumentLine>[
        fixtureDocLine(
          id: '901',
          quantity: '10',
          baseQuantity: '10',
          fulfilledQuantity: '4',
        ),
      ],
    );
    await pumpEditor(
      tester,
      repository: FakeDocumentsRepository(
        detail: delivery,
        documentsById: <String, DocumentDetail>{'700': delivery, '900': order},
      ),
      permissions: <String>{Perm.salesDeliveryView, Perm.salesDeliveryEdit},
      docType: DocumentTypes.salesDelivery,
      documentId: '700',
    );

    expect(find.text('XSCK-202611-00001'), findsOneWidget);
    expect(find.text('源单 XS-202611-00009'), findsOneWidget);
    expect(find.text('剩余 6'), findsOneWidget);
    expect(find.text('已履约 4'), findsOneWidget);
    expect(find.text('源单 10'), findsOneWidget);
  });
}
