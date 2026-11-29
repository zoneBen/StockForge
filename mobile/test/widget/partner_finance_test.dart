import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/repositories/finance_repository.dart';
import 'package:stockforge_mobile/features/finance/partner/partner_ledger_page.dart';
import 'package:stockforge_mobile/features/finance/partner/partner_statements_page.dart';

import '../support/finance_fixtures.dart';
import '../support/fixtures.dart';

void main() {
  Widget app({
    required FakeFinanceRepository repository,
    required Widget page,
    Set<String> permissions = const <String>{Perm.financeARAPView},
  }) {
    return ProviderScope(
      overrides: [
        capabilitiesProvider.overrideWithValue(
          fixtureCapabilities(permissions: permissions),
        ),
        financeRepositoryProvider.overrideWithValue(repository),
      ],
      child: MaterialApp(
        theme: stockForgeLightTheme(),
        home: Scaffold(body: page),
      ),
    );
  }

  testWidgets('partner ledger renders opening/closing and running rows', (
    tester,
  ) async {
    final repository = FakeFinanceRepository();
    await tester.pumpWidget(
      app(
        repository: repository,
        page: const PartnerLedgerPage(partnerId: '3001'),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('往来流水'), findsOneWidget);
    expect(find.text('示例客户'), findsOneWidget);
    expect(find.text('期初余额'), findsOneWidget);
    expect(find.text('本期增加'), findsOneWidget);
    expect(find.text('本期减少'), findsOneWidget);
    expect(find.text('期末余额'), findsOneWidget);
    expect(find.text('XSCK-202611-00001'), findsOneWidget);
    expect(find.text('SK-202611-00001'), findsOneWidget);
    expect(find.text('¥100.00'), findsWidgets);
  });

  testWidgets('partner ledger requires AR/AP view permission', (tester) async {
    await tester.pumpWidget(
      app(
        repository: FakeFinanceRepository(),
        page: const PartnerLedgerPage(partnerId: '3001'),
        permissions: const <String>{},
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('没有往来流水查看权限'), findsOneWidget);
  });

  testWidgets('statements auto-ensure and approve with permission', (
    tester,
  ) async {
    final repository = FakeFinanceRepository();
    await tester.pumpWidget(
      app(
        repository: repository,
        page: const PartnerStatementsPage(),
        permissions: <String>{
          Perm.financeARAPView,
          Perm.financePartnerStatementApprove,
        },
      ),
    );
    await tester.pumpAndSettle();

    expect(repository.ensureCalls, 1);
    expect(find.text('月度对账单'), findsOneWidget);
    expect(find.text('示例客户'), findsOneWidget);
    expect(find.text('2026-10 · 2 笔 · 客户'), findsOneWidget);
    expect(find.text('待审核'), findsWidgets);

    await tester.tap(find.byKey(const ValueKey('partner_statement_7001')));
    await tester.pumpAndSettle();

    expect(find.text('快照明细（生成后不可修改）'), findsOneWidget);
    expect(find.text('XSCK-202610-00001'), findsOneWidget);
    expect(find.byKey(const ValueKey('statement_approve')), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('statement_approve')));
    await tester.pumpAndSettle();

    expect(repository.approvedStatementIds, contains('7001'));
  });

  testWidgets('statement approve button is gated by permission', (
    tester,
  ) async {
    final repository = FakeFinanceRepository();
    await tester.pumpWidget(
      app(repository: repository, page: const PartnerStatementsPage()),
    );
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('statement_print_7001')), findsNothing);

    await tester.tap(find.byKey(const ValueKey('partner_statement_7001')));
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('statement_approve')), findsNothing);
    expect(find.byKey(const ValueKey('statement_print')), findsNothing);
  });

  testWidgets('statement print actions follow the print permission', (
    tester,
  ) async {
    final repository = FakeFinanceRepository();
    await tester.pumpWidget(
      app(
        repository: repository,
        page: const PartnerStatementsPage(),
        permissions: <String>{
          Perm.financeARAPView,
          Perm.printingPrintExecute,
          Perm.financePartnerStatementApprove,
        },
      ),
    );
    await tester.pumpAndSettle();

    // List tile exposes a compact quick-print affordance.
    expect(find.byKey(const ValueKey('statement_print_7001')), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('partner_statement_7001')));
    await tester.pumpAndSettle();

    // The detail sheet still keeps the approve flow and adds print/share.
    expect(find.byKey(const ValueKey('statement_print')), findsOneWidget);
    expect(find.byKey(const ValueKey('statement_approve')), findsOneWidget);
  });
}
