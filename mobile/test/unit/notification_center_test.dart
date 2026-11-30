import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/auth/session_controller.dart';
import 'package:stockforge_mobile/data/models/notification_item.dart';
import 'package:stockforge_mobile/data/repositories/notification_repository.dart';
import 'package:stockforge_mobile/features/notifications/notification_center_controller.dart';

import '../support/notification_fixtures.dart';

void main() {
  group('helpers', () {
    test('prependNotificationItem moves the item first and de-duplicates', () {
      final first = fixtureNotification(id: '1');
      final second = fixtureNotification(id: '2', unread: false);
      final replacement = fixtureNotification(id: '1', title: '更新');

      final merged = prependNotificationItem(<NotificationItem>[
        first,
        second,
      ], replacement);

      expect(merged, hasLength(2));
      expect(merged.first.id, '1');
      expect(merged.first.title, '更新');
      expect(merged.last.id, '2');
    });

    test('countUnreadNotifications counts only unread rows', () {
      expect(
        countUnreadNotifications(<NotificationItem>[
          fixtureNotification(id: '1'),
          fixtureNotification(id: '2', unread: false),
          fixtureNotification(id: '3'),
        ]),
        2,
      );
    });
  });

  group('NotificationCenterController', () {
    ProviderContainer createContainer({
      required FakeNotificationRepository repository,
      required FakeSessionController session,
    }) {
      final container = ProviderContainer(
        overrides: [
          sessionControllerProvider.overrideWith(() => session),
          notificationRepositoryProvider.overrideWithValue(repository),
        ],
      );
      addTearDown(container.dispose);
      return container;
    }

    test('refresh loads page one and the unread count', () async {
      final repository = FakeNotificationRepository(
        items: <NotificationItem>[
          fixtureNotification(id: '1'),
          fixtureNotification(id: '2', unread: false),
        ],
        unread: 1,
      );
      final container = createContainer(
        repository: repository,
        session: FakeSessionController(),
      );
      final controller = container.read(notificationCenterProvider.notifier);

      await controller.refresh();

      final state = container.read(notificationCenterProvider);
      expect(state.items, hasLength(2));
      expect(state.unreadCount, 1);
      expect(state.loading, isFalse);
      expect(state.error, isNull);
      expect(state.total, 2);
      expect(repository.listRequests.first.page, 1);
    });

    test('markRead calls the API and decrements unread', () async {
      final repository = FakeNotificationRepository(
        items: <NotificationItem>[fixtureNotification(id: '1')],
        unread: 1,
      );
      final container = createContainer(
        repository: repository,
        session: FakeSessionController(),
      );
      final controller = container.read(notificationCenterProvider.notifier);
      await controller.refresh();

      await controller.markRead('1');

      final state = container.read(notificationCenterProvider);
      expect(repository.markedRead, <String>['1']);
      expect(state.items.single.unread, isFalse);
      expect(state.unreadCount, 0);
    });

    test('markAllRead clears all unread flags', () async {
      final repository = FakeNotificationRepository(
        items: <NotificationItem>[
          fixtureNotification(id: '1'),
          fixtureNotification(id: '2'),
        ],
        unread: 2,
      );
      final container = createContainer(
        repository: repository,
        session: FakeSessionController(),
      );
      final controller = container.read(notificationCenterProvider.notifier);
      await controller.refresh();

      await controller.markAllRead();

      final state = container.read(notificationCenterProvider);
      expect(repository.markAllCalls, 1);
      expect(state.unreadCount, 0);
      expect(state.items.every((item) => !item.unread), isTrue);
    });

    test('prepend de-duplicates by id and adjusts unread once', () async {
      final repository = FakeNotificationRepository(
        items: <NotificationItem>[fixtureNotification(id: '1')],
        unread: 1,
      );
      final container = createContainer(
        repository: repository,
        session: FakeSessionController(),
      );
      final controller = container.read(notificationCenterProvider.notifier);
      await controller.refresh();

      controller.prepend(fixtureNotification(id: '1', title: '更新后的标题'));
      var state = container.read(notificationCenterProvider);
      expect(state.items, hasLength(1));
      expect(state.items.single.title, '更新后的标题');
      expect(state.unreadCount, 1);

      controller.prepend(fixtureNotification(id: '2'));
      state = container.read(notificationCenterProvider);
      expect(state.items, hasLength(2));
      expect(state.items.first.id, '2');
      expect(state.unreadCount, 2);

      controller.prepend(fixtureNotification(id: '2', unread: false));
      state = container.read(notificationCenterProvider);
      expect(state.items, hasLength(2));
      expect(state.unreadCount, 1);
    });

    test('loadMore appends the next page without duplicate ids', () async {
      final repository = FakeNotificationRepository(
        items: <NotificationItem>[fixtureNotification(id: '1')],
        pages: <int, List<NotificationItem>>{
          2: <NotificationItem>[
            fixtureNotification(id: '1'),
            fixtureNotification(id: '2'),
          ],
        },
        total: 2,
      );
      final container = createContainer(
        repository: repository,
        session: FakeSessionController(),
      );
      final controller = container.read(notificationCenterProvider.notifier);
      await controller.refresh();

      expect(container.read(notificationCenterProvider).hasMore, isTrue);
      await controller.loadMore();

      final state = container.read(notificationCenterProvider);
      expect(state.items.map((item) => item.id), <String>['1', '2']);
      expect(state.page, 2);
      expect(state.loadingMore, isFalse);
      expect(repository.listRequests.last.page, 2);
    });

    test('setUnreadOnly refetches with the filter and replaces rows', () async {
      final repository = FakeNotificationRepository(
        items: <NotificationItem>[
          fixtureNotification(id: '1'),
          fixtureNotification(id: '2', unread: false),
        ],
        unread: 1,
      );
      final container = createContainer(
        repository: repository,
        session: FakeSessionController(),
      );
      final controller = container.read(notificationCenterProvider.notifier);
      await controller.refresh();

      await controller.setUnreadOnly(true);

      var state = container.read(notificationCenterProvider);
      expect(state.unreadOnly, isTrue);
      expect(state.items, hasLength(1));
      expect(state.items.single.id, '1');
      expect(repository.listRequests.last.unreadOnly, isTrue);

      await controller.setUnreadOnly(false);
      state = container.read(notificationCenterProvider);
      expect(state.unreadOnly, isFalse);
      expect(state.items, hasLength(2));
    });

    test('logout resets the centre', () async {
      final repository = FakeNotificationRepository(
        items: <NotificationItem>[fixtureNotification(id: '1')],
        unread: 1,
      );
      final session = FakeSessionController();
      final container = createContainer(
        repository: repository,
        session: session,
      );
      final controller = container.read(notificationCenterProvider.notifier);
      await controller.refresh();
      expect(container.read(notificationCenterProvider).items, isNotEmpty);

      session.emit(
        const SessionState(
          status: SessionStatus.unauthenticated,
          serverUrl: 'http://localhost:8080',
        ),
      );
      await Future<void>.delayed(Duration.zero);

      final state = container.read(notificationCenterProvider);
      expect(state.items, isEmpty);
      expect(state.unreadCount, 0);
    });
  });
}
