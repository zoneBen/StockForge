import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/network/api_error.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/finance.dart';
import 'package:stockforge_mobile/data/repositories/finance_repository.dart';
import 'package:stockforge_mobile/features/finance/payments/payment_editor_page.dart';

import '../support/finance_fixtures.dart';
import '../support/fixtures.dart';

void main() {
  Future<void> pumpEditor(
    WidgetTester tester, {
    required FakeFinanceRepository repository,
    required Set<String> permissions,
    String paymentId = '',
    String paymentType = FinanceTypes.receipt,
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
          home: Scaffold(
            body: PaymentEditorPage(
              paymentId: paymentId,
              paymentType: paymentType,
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('validates required header fields on a new receipt', (
    tester,
  ) async {
    await pumpEditor(
      tester,
      repository: FakeFinanceRepository(),
      permissions: <String>{Perm.financePaymentView, Perm.financePaymentCreate},
    );

    expect(find.byKey(const ValueKey('payment_save')), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('payment_save')));
    await tester.pumpAndSettle();

    expect(find.text('请选择收款客户'), findsOneWidget);
    expect(find.byKey(const ValueKey('payment_editor_error')), findsOneWidget);
  });

  testWidgets('loads a draft and shows permitted actions', (tester) async {
    final repository = FakeFinanceRepository(
      paymentDetail: fixturePaymentDetail(
        summary: fixturePaymentSummary(version: 2),
      ),
    );
    await pumpEditor(
      tester,
      repository: repository,
      permissions: <String>{
        Perm.financePaymentView,
        Perm.financePaymentEdit,
        Perm.financePaymentApprove,
        Perm.financePaymentVoid,
      },
      paymentId: '2001',
    );

    expect(find.text('SK-202611-00001'), findsOneWidget);
    expect(find.text('收款客户'), findsOneWidget);
    expect(find.text('现金账户'), findsOneWidget);
    expect(find.text('60.0000'), findsOneWidget);
    expect(find.byKey(const ValueKey('payment_save')), findsOneWidget);
    expect(find.byKey(const ValueKey('payment_approve')), findsOneWidget);
    expect(find.byKey(const ValueKey('payment_void')), findsOneWidget);
  });

  testWidgets('hides approve/void without the matching permissions', (
    tester,
  ) async {
    await pumpEditor(
      tester,
      repository: FakeFinanceRepository(
        paymentDetail: fixturePaymentDetail(
          summary: fixturePaymentSummary(version: 2),
        ),
      ),
      permissions: <String>{Perm.financePaymentView, Perm.financePaymentEdit},
      paymentId: '2001',
    );

    expect(find.byKey(const ValueKey('payment_save')), findsOneWidget);
    expect(find.byKey(const ValueKey('payment_approve')), findsNothing);
    expect(find.byKey(const ValueKey('payment_void')), findsNothing);
  });

  testWidgets('shows the 409 conflict dialog on approve', (tester) async {
    final repository = FakeFinanceRepository(
      paymentDetail: fixturePaymentDetail(
        summary: fixturePaymentSummary(version: 2),
      ),
      transitionFailure: const ApiException(
        message: '单据状态已变化',
        statusCode: 409,
        traceId: 'trace-409',
      ),
    );
    await pumpEditor(
      tester,
      repository: repository,
      permissions: <String>{
        Perm.financePaymentView,
        Perm.financePaymentEdit,
        Perm.financePaymentApprove,
      },
      paymentId: '2001',
    );

    await tester.tap(find.byKey(const ValueKey('payment_approve')));
    await tester.pumpAndSettle();
    expect(find.text('审核确认'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, '确认'));
    await tester.pumpAndSettle();

    expect(repository.transitions, <String>['approve']);
    expect(find.text('数据已被修改'), findsOneWidget);
    expect(find.text('单据状态已变化'), findsOneWidget);
  });

  testWidgets('shows a permission empty state without payment view', (
    tester,
  ) async {
    await pumpEditor(
      tester,
      repository: FakeFinanceRepository(),
      permissions: const <String>{},
    );
    expect(find.text('没有收付款查看权限'), findsOneWidget);
  });
}
