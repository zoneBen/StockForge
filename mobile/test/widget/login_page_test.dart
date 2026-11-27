import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/config/app_config.dart';
import 'package:stockforge_mobile/features/auth/login_page.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late SharedPreferences prefs;

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    prefs = await SharedPreferences.getInstance();
  });

  Future<void> pumpLoginPage(WidgetTester tester) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [sharedPreferencesProvider.overrideWithValue(prefs)],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const LoginPage(),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('renders brand, server, username and password fields', (
    tester,
  ) async {
    await pumpLoginPage(tester);

    expect(find.text('StockForge'), findsOneWidget);
    expect(find.text('登录工作台'), findsOneWidget);
    expect(find.text('服务器地址'), findsOneWidget);
    expect(find.text('用户名'), findsOneWidget);
    expect(find.text('密码'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, '登录'), findsOneWidget);
  });

  testWidgets('shows validation errors for empty input', (tester) async {
    await pumpLoginPage(tester);

    await tester.enterText(find.byKey(const ValueKey('login_server_url')), '');
    await tester.enterText(find.byKey(const ValueKey('login_username')), '');
    await tester.enterText(find.byKey(const ValueKey('login_password')), '');
    await tester.tap(find.byKey(const ValueKey('login_submit')));
    await tester.pumpAndSettle();

    expect(find.text('请填写服务器地址'), findsOneWidget);
    expect(find.text('请输入用户名'), findsOneWidget);
    expect(find.text('请输入密码'), findsOneWidget);
  });

  testWidgets('rejects a server URL without a scheme', (tester) async {
    await pumpLoginPage(tester);

    await tester.enterText(
      find.byKey(const ValueKey('login_server_url')),
      'localhost:8080',
    );
    await tester.tap(find.byKey(const ValueKey('login_submit')));
    await tester.pumpAndSettle();

    expect(find.text('请输入 http(s):// 开头的有效地址'), findsOneWidget);
  });
}
