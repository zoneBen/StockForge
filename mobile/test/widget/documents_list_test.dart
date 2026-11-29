import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/permissions/capabilities.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/document.dart';
import 'package:stockforge_mobile/data/models/document_spec.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/repositories/documents_repository.dart';
import 'package:stockforge_mobile/features/documents/documents_list_page.dart';

import '../support/fixtures.dart';

void main() {
  Future<void> pumpList(
    WidgetTester tester, {
    required FakeDocumentsRepository repository,
    required Set<String> permissions,
    String docType = DocumentTypes.salesDelivery,
    Map<String, Map<String, FieldPolicy>> fieldPolicies =
        const <String, Map<String, FieldPolicy>>{},
  }) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(
              permissions: permissions,
              fieldPolicies: fieldPolicies,
            ),
          ),
          documentsRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: Scaffold(body: DocumentsListPage(docType: docType)),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('renders source, fulfillment and masked debt columns', (
    tester,
  ) async {
    final repository = FakeDocumentsRepository(
      pagesByType: <String, PageResult<DocumentSummary>>{
        DocumentTypes.salesDelivery: PageResult<DocumentSummary>(
          items: <DocumentSummary>[
            fixtureDocSummary(
              id: '501',
              docType: DocumentTypes.salesDelivery,
              docNo: 'XSCK-202611-00001',
              sourceDocId: '900',
              sourceDocNo: 'XS-202611-00009',
              fulfillmentStatus: 'PARTIAL',
              debtAmount: '88.00',
              createdByName: '张三',
              approvedByName: '李四',
              salesperson: const NameRef(id: '2', name: '王五'),
              handler: const NameRef(id: '3', name: '赵六'),
            ),
          ],
          page: 1,
          pageSize: 20,
          total: 1,
        ),
      },
    );

    await pumpList(
      tester,
      repository: repository,
      permissions: <String>{Perm.salesDeliveryView, Perm.salesDeliveryCreate},
      fieldPolicies: <String, Map<String, FieldPolicy>>{
        'sales.sales_delivery': <String, FieldPolicy>{
          'total_amount': FieldPolicy.visible,
          'debt_amount': FieldPolicy.masked,
        },
      },
    );

    expect(find.text('XSCK-202611-00001'), findsOneWidget);
    expect(find.text('示例客户'), findsOneWidget);
    // One filter chip plus one status pill on the card.
    expect(find.text('已审核'), findsNWidgets(2));
    expect(find.text('部分履约'), findsOneWidget);
    expect(find.text('源单 XS-202611-00009'), findsOneWidget);
    expect(find.text('制单 张三 · 审核 李四'), findsOneWidget);
    expect(find.text('销售 王五 · 出库 赵六'), findsOneWidget);
    expect(find.text('••••'), findsOneWidget);
    expect(find.text('¥120.00'), findsOneWidget);
    expect(find.text('共 1 单 · 销售出库'), findsOneWidget);
    expect(
      find.byKey(const ValueKey('doc_create_SALES_DELIVERY')),
      findsOneWidget,
    );
    expect(repository.listQueries.single.docType, DocumentTypes.salesDelivery);
  });

  testWidgets('uses the generic status filter and doc type query', (
    tester,
  ) async {
    final repository = FakeDocumentsRepository();
    await pumpList(
      tester,
      repository: repository,
      permissions: <String>{Perm.salesDeliveryView},
      docType: DocumentTypes.salesDelivery,
    );

    expect(repository.listQueries.first.docType, DocumentTypes.salesDelivery);
    await tester.tap(find.text('待审核'));
    await tester.pumpAndSettle();
    expect(repository.listQueries.last.status, 'SUBMITTED');
    expect(
      find.byKey(const ValueKey('doc_create_SALES_DELIVERY')),
      findsNothing,
    );
  });

  testWidgets('shows permission empty state without view', (tester) async {
    await pumpList(
      tester,
      repository: FakeDocumentsRepository(),
      permissions: const <String>{},
      docType: DocumentTypes.salesReturn,
    );

    expect(find.text('没有销售退货查看权限'), findsOneWidget);
    expect(find.byKey(const ValueKey('doc_search_SALES_RETURN')), findsNothing);
  });
}
