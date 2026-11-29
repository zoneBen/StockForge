import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/finance.dart';
import 'package:stockforge_mobile/data/repositories/finance_repository.dart';
import 'package:stockforge_mobile/features/finance/accounts/account_ledger_page.dart';

import '../support/finance_fixtures.dart';
import '../support/fixtures.dart';

void main() {
  Future<void> pumpLedger(
    WidgetTester tester, {
    required FakeFinanceRepository repository,
    required Set<String> permissions,
  }) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(permissions: permissions),
          ),
          financeRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(body: AccountLedgerPage(accountId: '1001')),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('renders adjustment labels and balance before/after', (
    tester,
  ) async {
    final repository = FakeFinanceRepository(
      ledgerRows: <FinanceLedgerRow>[
        fixtureLedgerRow(
          sourceKind: 'ADJUSTMENT',
          paymentType: 'ADJUSTMENT',
          docNo: 'TZ-202611-00001',
        ),
      ],
    );
    await pumpLedger(
      tester,
      repository: repository,
      permissions: <String>{Perm.financeAccountView, Perm.financeAccountAdjust},
    );

    expect(find.text('余额调整'), findsWidgets);
    expect(find.textContaining('发生前'), findsOneWidget);
    expect(find.textContaining('发生后'), findsOneWidget);
    expect(find.byKey(const ValueKey('account_adjustment_history')), findsOne);
    expect(find.byKey(const ValueKey('account_adjustment_new')), findsOne);
  });

  testWidgets('history sheet reverses an approved adjustment', (tester) async {
    final repository = FakeFinanceRepository();
    await pumpLedger(
      tester,
      repository: repository,
      permissions: <String>{Perm.financeAccountView, Perm.financeAccountAdjust},
    );

    await tester.tap(find.byKey(const ValueKey('account_adjustment_history')));
    await tester.pumpAndSettle();
    expect(find.text('调整记录'), findsWidgets);
    expect(find.text('冲正'), findsOneWidget);

    await tester.tap(find.text('冲正'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byKey(const ValueKey('adjustment_reverse_reason')),
      '输入错误冲正',
    );
    await tester.tap(find.byKey(const ValueKey('adjustment_reverse_submit')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    expect(repository.reverseRequests, hasLength(1));
    expect(repository.reverseRequests.single.id, '8001');
    expect(repository.reverseRequests.single.reason, '输入错误冲正');
  });
}
