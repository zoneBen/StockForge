import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/permissions/capabilities.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/finance.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/repositories/finance_repository.dart';
import 'package:stockforge_mobile/features/finance/payments/payments_page.dart';

import '../support/finance_fixtures.dart';
import '../support/fixtures.dart';

void main() {
  Future<void> pumpPayments(
    WidgetTester tester, {
    required FakeFinanceRepository repository,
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
          financeRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(body: PaymentsPage()),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('renders receipt rows and queries the RECEIPT tab', (
    tester,
  ) async {
    final repository = FakeFinanceRepository();
    await pumpPayments(
      tester,
      repository: repository,
      permissions: <String>{Perm.financePaymentView},
    );

    expect(find.text('SK-202611-00001'), findsOneWidget);
    expect(find.text('示例客户'), findsOneWidget);
    expect(find.text('¥60.00'), findsOneWidget);
    expect(find.text('草稿'), findsWidgets);
    expect(find.text('共 1 单 · 收款'), findsOneWidget);
    expect(repository.paymentTypeQueries.first, FinanceTypes.receipt);
  });

  testWidgets('switching to the payment tab changes the list query', (
    tester,
  ) async {
    final repository = FakeFinanceRepository(
      payments: PageResult<FinancePaymentSummary>(
        items: <FinancePaymentSummary>[
          fixturePaymentSummary(
            id: '2002',
            docNo: 'FK-202611-00003',
            paymentType: FinanceTypes.payment,
            amount: '30.0000',
            partnerName: '示例供应商',
          ),
        ],
        page: 1,
        pageSize: 20,
        total: 1,
      ),
    );
    await pumpPayments(
      tester,
      repository: repository,
      permissions: <String>{Perm.financePaymentView},
    );

    await tester.tap(
      find.descendant(
        of: find.byKey(const ValueKey('payment_type_tabs')),
        matching: find.text('付款'),
      ),
    );
    await tester.pumpAndSettle();

    expect(repository.paymentTypeQueries.last, FinanceTypes.payment);
    expect(find.text('FK-202611-00003'), findsOneWidget);
    expect(find.text('示例供应商'), findsOneWidget);
  });

  testWidgets('masks payment amounts through the field policy', (tester) async {
    final repository = FakeFinanceRepository(
      payments: PageResult<FinancePaymentSummary>(
        items: <FinancePaymentSummary>[fixturePaymentSummary(amount: null)],
        page: 1,
        pageSize: 20,
        total: 1,
      ),
    );
    await pumpPayments(
      tester,
      repository: repository,
      permissions: <String>{Perm.financePaymentView},
      fieldPolicies: <String, Map<String, FieldPolicy>>{
        'finance.payment': <String, FieldPolicy>{'amount': FieldPolicy.masked},
      },
    );

    expect(find.text('••••'), findsOneWidget);
    expect(find.text('¥60.00'), findsNothing);
  });

  testWidgets('create action follows the per-type permission', (tester) async {
    final repository = FakeFinanceRepository();
    await pumpPayments(
      tester,
      repository: repository,
      permissions: <String>{Perm.financePaymentView, Perm.financePaymentCreate},
    );
    expect(find.byKey(const ValueKey('payment_new')), findsOneWidget);

    await tester.tap(
      find.descendant(
        of: find.byKey(const ValueKey('payment_type_tabs')),
        matching: find.text('转账'),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('payment_new')), findsNothing);

    await tester.tap(
      find.descendant(
        of: find.byKey(const ValueKey('payment_type_tabs')),
        matching: find.text('付款'),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('payment_new')), findsOneWidget);
  });

  testWidgets('shows a permission empty state without payment view', (
    tester,
  ) async {
    await pumpPayments(
      tester,
      repository: FakeFinanceRepository(),
      permissions: const <String>{},
    );
    expect(find.text('没有收付款查看权限'), findsOneWidget);
  });
}
