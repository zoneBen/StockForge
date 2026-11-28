import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/permissions/capabilities.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/finance.dart';
import 'package:stockforge_mobile/data/repositories/finance_repository.dart';
import 'package:stockforge_mobile/features/finance/arap/arap_page.dart';

import '../support/finance_fixtures.dart';
import '../support/fixtures.dart';

void main() {
  Future<void> pumpArap(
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
          home: const Scaffold(body: ArapPage()),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('renders AR bill fields, totals and aging buckets', (
    tester,
  ) async {
    final repository = FakeFinanceRepository();
    await pumpArap(
      tester,
      repository: repository,
      permissions: <String>{Perm.financeARAPView},
    );

    expect(find.text('应收合计'), findsOneWidget);
    expect(find.text('单据总额'), findsOneWidget);
    expect(find.text('已收'), findsOneWidget);
    expect(find.text('未结'), findsWidgets);
    expect(find.text('XSCK-202611-00001'), findsOneWidget);
    expect(find.text('销售出库'), findsOneWidget);
    expect(find.text('已审核'), findsOneWidget);
    expect(find.text('2026-11-20 → 到期 2026-12-20'), findsOneWidget);
    expect(find.text('账龄分析'), findsOneWidget);
    expect(find.text('0-30天'), findsOneWidget);
    expect(find.text('31-60天'), findsOneWidget);
    expect(find.text('61-90天'), findsOneWidget);
    expect(find.text('90天以上'), findsOneWidget);
    expect(find.text('截至 2026-11-28 · 未结 80.00'), findsOneWidget);
    expect(repository.arapTypeQueries.first, FinanceFamilies.ar);
  });

  testWidgets('switching to AP changes the list and aging query', (
    tester,
  ) async {
    final repository = FakeFinanceRepository();
    await pumpArap(
      tester,
      repository: repository,
      permissions: <String>{Perm.financeARAPView},
    );

    await tester.tap(find.text('应付'));
    await tester.pumpAndSettle();

    expect(repository.arapTypeQueries.last, FinanceFamilies.ap);
    expect(find.text('应付合计'), findsOneWidget);
    expect(find.text('已付'), findsOneWidget);
  });

  testWidgets('masks AR/AP amounts through the field policy', (tester) async {
    final repository = FakeFinanceRepository(
      arap: fixtureArap(
        rows: <FinanceBill>[
          fixtureBill(totalAmount: null, paidAmount: null, openDebt: null),
        ],
      ),
    );
    await pumpArap(
      tester,
      repository: repository,
      permissions: <String>{Perm.financeARAPView},
      fieldPolicies: <String, Map<String, FieldPolicy>>{
        'finance.ar_ap': <String, FieldPolicy>{
          'total_amount': FieldPolicy.masked,
          'paid_amount': FieldPolicy.masked,
          'open_debt': FieldPolicy.masked,
        },
      },
    );

    expect(find.text('••••'), findsWidgets);
    expect(find.text('¥120.00'), findsNothing);
    expect(find.text('¥40.00'), findsNothing);
    expect(find.text('¥80.00'), findsNothing);
  });

  testWidgets('shows a permission empty state without AR/AP view', (
    tester,
  ) async {
    await pumpArap(
      tester,
      repository: FakeFinanceRepository(),
      permissions: const <String>{},
    );
    expect(find.text('没有应收应付查看权限'), findsOneWidget);
  });
}
