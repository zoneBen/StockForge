import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/permissions/capabilities.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/repositories/finance_repository.dart';
import 'package:stockforge_mobile/features/finance/accounts/accounts_page.dart';

import '../support/finance_fixtures.dart';
import '../support/fixtures.dart';

void main() {
  Future<void> pumpAccounts(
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
          home: const Scaffold(body: AccountsPage()),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('renders account name, type and balance', (tester) async {
    final repository = FakeFinanceRepository();
    await pumpAccounts(
      tester,
      repository: repository,
      permissions: <String>{Perm.financeAccountView},
    );

    expect(find.text('现金账户'), findsOneWidget);
    expect(find.text('银行账户'), findsOneWidget);
    // One type filter chip plus one account type pill each.
    expect(find.text('现金'), findsNWidgets(2));
    expect(find.text('银行'), findsNWidgets(2));
    expect(find.text('¥1,000.00'), findsOneWidget);
    expect(find.text('¥500.00'), findsOneWidget);
    expect(find.text('共 2 个账户'), findsOneWidget);
    expect(find.byKey(const ValueKey('account_new')), findsNothing);
  });

  testWidgets('masks balance through the field policy', (tester) async {
    final repository = FakeFinanceRepository();
    await pumpAccounts(
      tester,
      repository: repository,
      permissions: <String>{Perm.financeAccountView},
      fieldPolicies: <String, Map<String, FieldPolicy>>{
        'finance.account': <String, FieldPolicy>{'balance': FieldPolicy.masked},
      },
    );

    expect(find.text('••••'), findsNWidgets(2));
    expect(find.text('¥1,000.00'), findsNothing);
    expect(find.text('¥500.00'), findsNothing);
  });

  testWidgets('shows the create action only with create permission', (
    tester,
  ) async {
    final repository = FakeFinanceRepository();
    await pumpAccounts(
      tester,
      repository: repository,
      permissions: <String>{Perm.financeAccountView, Perm.financeAccountCreate},
    );

    expect(find.byKey(const ValueKey('account_new')), findsOneWidget);
  });

  testWidgets('shows a permission empty state without account view', (
    tester,
  ) async {
    await pumpAccounts(
      tester,
      repository: FakeFinanceRepository(),
      permissions: const <String>{},
    );

    expect(find.text('没有资金账户查看权限'), findsOneWidget);
    expect(find.text('现金账户'), findsNothing);
  });
}
