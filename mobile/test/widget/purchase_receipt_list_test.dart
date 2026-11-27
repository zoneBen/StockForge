import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/permissions/capabilities.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/document.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/repositories/documents_repository.dart';
import 'package:stockforge_mobile/features/purchasing/purchase_receipt_list_page.dart';

import '../support/fixtures.dart';

void main() {
  Future<void> pumpList(
    WidgetTester tester, {
    required FakeDocumentsRepository repository,
    required Set<String> permissions,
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
          home: const Scaffold(body: PurchaseReceiptListPage()),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('renders receipt rows, totals and create action', (tester) async {
    final repository = FakeDocumentsRepository(
      page: PageResult<DocumentSummary>(
        items: <DocumentSummary>[fixtureSummary()],
        page: 1,
        pageSize: 20,
        total: 1,
      ),
    );

    await pumpList(
      tester,
      repository: repository,
      permissions: <String>{
        Perm.purchaseReceiptView,
        Perm.purchaseReceiptCreate,
      },
    );

    expect(find.text('CG-202611-00001'), findsOneWidget);
    expect(find.text('示例供应商'), findsOneWidget);
    expect(find.text('草稿'), findsNWidgets(2));
    expect(find.text('¥12.50'), findsOneWidget);
    expect(find.text('共 1 单'), findsOneWidget);
    expect(find.byKey(const ValueKey('new_receipt')), findsOneWidget);
    expect(repository.listCalls, 1);
  });

  testWidgets('masks totals and hides create without permission', (
    tester,
  ) async {
    final repository = FakeDocumentsRepository(
      page: PageResult<DocumentSummary>(
        items: <DocumentSummary>[fixtureSummary(totalAmount: null)],
        page: 1,
        pageSize: 20,
        total: 1,
      ),
    );

    await pumpList(
      tester,
      repository: repository,
      permissions: <String>{Perm.purchaseReceiptView},
      fieldPolicies: <String, Map<String, FieldPolicy>>{
        'purchasing.purchase_receipt': <String, FieldPolicy>{
          'total_amount': FieldPolicy.masked,
        },
      },
    );

    expect(find.text('••••'), findsOneWidget);
    expect(find.byKey(const ValueKey('new_receipt')), findsNothing);
  });

  testWidgets('shows the permission empty state', (tester) async {
    await pumpList(
      tester,
      repository: FakeDocumentsRepository(),
      permissions: const <String>{},
    );

    expect(find.text('没有采购入库查看权限'), findsOneWidget);
    expect(find.byKey(const ValueKey('receipt_search')), findsNothing);
  });
}
