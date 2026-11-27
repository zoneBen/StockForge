import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/permissions/capabilities.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/repositories/documents_repository.dart';
import 'package:stockforge_mobile/features/purchasing/purchase_receipt_editor_page.dart';

import '../support/fixtures.dart';

void main() {
  Future<void> pumpEditor(
    WidgetTester tester, {
    required FakeDocumentsRepository repository,
    required bool masked,
  }) async {
    final capabilities = fixtureCapabilities(
      permissions: masked
          ? <String>{
              Perm.purchaseReceiptView,
              Perm.purchaseReceiptCreate,
              Perm.purchaseReceiptEdit,
            }
          : <String>{
              Perm.purchaseReceiptView,
              Perm.purchaseReceiptCreate,
              Perm.purchaseReceiptEdit,
              Perm.purchaseReceiptApprove,
              Perm.purchaseReceiptVoid,
            },
      fieldPolicies: masked
          ? <String, Map<String, FieldPolicy>>{
              'purchasing.purchase_receipt': <String, FieldPolicy>{
                'unit_price': FieldPolicy.masked,
                'amount': FieldPolicy.masked,
                'total_amount': FieldPolicy.masked,
              },
            }
          : const <String, Map<String, FieldPolicy>>{},
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(capabilities),
          documentsRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(
            body: PurchaseReceiptEditorPage(documentId: '100'),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('renders receipt header, lines and draft actions', (
    tester,
  ) async {
    await pumpEditor(
      tester,
      repository: FakeDocumentsRepository(detail: fixtureDetail()),
      masked: false,
    );

    expect(find.text('CG-202611-00001'), findsOneWidget);
    expect(find.text('示例供应商'), findsOneWidget);
    expect(find.text('主仓'), findsOneWidget);
    expect(find.text('标准标签'), findsOneWidget);
    expect(find.text('草稿'), findsOneWidget);

    expect(find.byKey(const ValueKey('action_save_draft')), findsOneWidget);
    expect(find.byKey(const ValueKey('action_submit')), findsOneWidget);
    expect(find.byKey(const ValueKey('action_void')), findsOneWidget);
    expect(find.byKey(const ValueKey('action_approve')), findsNothing);
    expect(find.byKey(const ValueKey('add_line')), findsOneWidget);

    expect(find.text('¥4.10'), findsOneWidget);
    expect(find.text('¥12.30'), findsNWidgets(2));
  });

  testWidgets('masks prices and hides approval for warehouse accounts', (
    tester,
  ) async {
    await pumpEditor(
      tester,
      repository: FakeDocumentsRepository(
        detail: fixtureDetail(unitPrice: null, amount: null, totalAmount: null),
      ),
      masked: true,
    );

    expect(find.text('••••'), findsNWidgets(3));
    expect(find.byKey(const ValueKey('action_submit')), findsOneWidget);
    expect(find.byKey(const ValueKey('action_void')), findsNothing);
    expect(find.byKey(const ValueKey('action_approve')), findsNothing);
  });
}
