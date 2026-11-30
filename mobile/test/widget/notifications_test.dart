import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/session_controller.dart';
import 'package:stockforge_mobile/core/config/app_config.dart';
import 'package:stockforge_mobile/data/models/notification_item.dart';
import 'package:stockforge_mobile/data/repositories/notification_repository.dart';
import 'package:stockforge_mobile/features/notifications/notification_bell.dart';
import 'package:stockforge_mobile/features/notifications/notifications_page.dart';

import '../support/fixtures.dart';
import '../support/notification_fixtures.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late SharedPreferences prefs;

  setUp(() async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    prefs = await SharedPreferences.getInstance();
  });

  Future<void> pumpBell(
    WidgetTester tester, {
    required FakeNotificationRepository repository,
    required FakeSessionController session,
  }) async {
    final router = GoRouter(
      initialLocation: '/',
      routes: <RouteBase>[
        GoRoute(
          path: '/',
          builder: (context, state) => Scaffold(
            appBar: AppBar(actions: const <Widget>[NotificationBell()]),
            body: const Text('home'),
          ),
        ),
        GoRoute(
          path: '/notifications',
          builder: (context, state) =>
              const Scaffold(body: Text('notification-route')),
        ),
      ],
    );
    addTearDown(router.dispose);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          sharedPreferencesProvider.overrideWithValue(prefs),
          sessionControllerProvider.overrideWith(() => session),
          notificationRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp.router(
          theme: stockForgeLightTheme(),
          routerConfig: router,
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  Future<void> pumpNotificationsPage(
    WidgetTester tester, {
    required FakeNotificationRepository repository,
    required FakeSessionController session,
  }) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          sharedPreferencesProvider.overrideWithValue(prefs),
          sessionControllerProvider.overrideWith(() => session),
          notificationRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(body: NotificationsPage()),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  group('NotificationBell', () {
    testWidgets('shows the unread badge and opens the notification centre', (
      tester,
    ) async {
      final repository = FakeNotificationRepository(unread: 3);
      await pumpBell(
        tester,
        repository: repository,
        session: FakeSessionController(),
      );

      expect(find.byKey(const ValueKey('notification_bell')), findsOneWidget);
      expect(find.text('3'), findsOneWidget);

      await tester.tap(find.byKey(const ValueKey('notification_bell')));
      await tester.pumpAndSettle();

      expect(find.text('notification-route'), findsOneWidget);
    });

    testWidgets('is hidden without the notification permission', (
      tester,
    ) async {
      await pumpBell(
        tester,
        repository: FakeNotificationRepository(),
        session: FakeSessionController(capabilities: fixtureCapabilities()),
      );

      expect(find.byKey(const ValueKey('notification_bell')), findsNothing);
    });
  });

  group('NotificationsPage', () {
    testWidgets('renders cards and marks one read on tap', (tester) async {
      final repository = FakeNotificationRepository(
        items: <NotificationItem>[
          fixtureNotification(
            id: 'n1',
            title: '采购入库已审核',
            body: '单号：CG-202611-00001',
          ),
          fixtureNotification(
            id: 'n2',
            title: '系统维护通知',
            body: '今晚 23:00 维护',
            severity: 'INFO',
            unread: false,
          ),
        ],
        unread: 1,
      );
      await pumpNotificationsPage(
        tester,
        repository: repository,
        session: FakeSessionController(),
      );

      expect(find.text('采购入库已审核'), findsOneWidget);
      expect(find.text('系统维护通知'), findsOneWidget);
      expect(
        find.byKey(const ValueKey('notification_unread_dot_n1')),
        findsOneWidget,
      );
      expect(
        find.byKey(const ValueKey('notification_unread_dot_n2')),
        findsNothing,
      );

      await tester.tap(find.byKey(const ValueKey('notification_item_n1')));
      await tester.pumpAndSettle();

      expect(repository.markedRead, <String>['n1']);
      expect(
        find.byKey(const ValueKey('notification_unread_dot_n1')),
        findsNothing,
      );
    });

    testWidgets('filters unread and marks all read', (tester) async {
      final repository = FakeNotificationRepository(
        items: <NotificationItem>[
          fixtureNotification(id: 'n1', title: '未读一'),
          fixtureNotification(id: 'n2', title: '未读二'),
          fixtureNotification(id: 'n3', title: '已读三', unread: false),
        ],
        unread: 2,
      );
      await pumpNotificationsPage(
        tester,
        repository: repository,
        session: FakeSessionController(),
      );

      expect(find.text('未读二'), findsOneWidget);
      expect(find.text('已读三'), findsOneWidget);

      await tester.tap(
        find.byKey(const ValueKey('notification_filter_unread')),
      );
      await tester.pumpAndSettle();

      expect(repository.listRequests.last.unreadOnly, isTrue);
      expect(find.text('未读一'), findsOneWidget);
      expect(find.text('已读三'), findsNothing);

      await tester.tap(
        find.byKey(const ValueKey('notification_mark_all_read')),
      );
      await tester.pumpAndSettle();

      expect(repository.markAllCalls, 1);
      expect(find.text('未读一'), findsNothing);
      expect(find.text('未读二'), findsNothing);
    });

    testWidgets('shows an empty state when there are no notifications', (
      tester,
    ) async {
      await pumpNotificationsPage(
        tester,
        repository: FakeNotificationRepository(),
        session: FakeSessionController(),
      );

      expect(find.text('暂无通知'), findsOneWidget);
      expect(find.text('新的业务提醒会显示在这里。'), findsOneWidget);
    });
  });
}
