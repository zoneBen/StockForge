import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/auth/session_controller.dart';
import 'package:stockforge_mobile/core/network/api_client.dart';
import 'package:stockforge_mobile/data/repositories/notification_repository.dart';
import 'package:stockforge_mobile/features/notifications/notification_center_controller.dart';
import 'package:stockforge_mobile/features/notifications/notification_realtime_controller.dart';

import '../support/notification_fixtures.dart';

class _FakeNotificationSocket implements NotificationSocket {
  final StreamController<dynamic> controller =
      StreamController<dynamic>.broadcast();
  final List<String> sent = <String>[];
  bool closed = false;

  @override
  Stream<dynamic> get stream => controller.stream;

  @override
  void send(String data) => sent.add(data);

  @override
  Future<void> close() async {
    closed = true;
    if (!controller.isClosed) await controller.close();
  }
}

Future<void> _waitFor(
  bool Function() predicate, {
  Duration timeout = const Duration(seconds: 2),
}) async {
  final deadline = DateTime.now().add(timeout);
  while (!predicate()) {
    if (DateTime.now().isAfter(deadline)) {
      fail('condition not met within $timeout');
    }
    await Future<void>.delayed(const Duration(milliseconds: 10));
  }
}

String _frame(Map<String, Object?> data) {
  return jsonEncode(<String, Object?>{'type': 'notification', 'data': data});
}

void main() {
  group('notificationWebSocketUri', () {
    test('maps http to ws and appends the ticket', () {
      final uri = notificationWebSocketUri(
        'http://stock.example.com/',
        'signed.ticket',
      );
      expect(uri.scheme, 'ws');
      expect(uri.host, 'stock.example.com');
      expect(uri.path, '/api/v1/ws');
      expect(uri.queryParameters['ticket'], 'signed.ticket');
    });

    test('maps https to wss and keeps a path prefix', () {
      final uri = notificationWebSocketUri(
        'https://stock.example.com/sf/',
        't',
      );
      expect(uri.scheme, 'wss');
      expect(uri.path, '/sf/api/v1/ws');
    });

    test('rejects non-http addresses', () {
      expect(
        () => notificationWebSocketUri('ftp://stock.example.com', 't'),
        throwsFormatException,
      );
      expect(
        () => notificationWebSocketUri('not a url', 't'),
        throwsFormatException,
      );
    });
  });

  group('parseNotificationSocketPayload', () {
    test('decodes notification frames and ignores keepalive frames', () {
      final item = parseNotificationSocketPayload(
        _frame(<String, Object?>{
          'id': '42',
          'kind': 'biz_document.APPROVE',
          'title': '标题',
          'body': '内容',
          'severity': 'SUCCESS',
          'created_at': '2026-11-30T10:00:00Z',
          'unread': true,
        }),
      );
      expect(item?.id, '42');
      expect(item?.title, '标题');

      expect(parseNotificationSocketPayload('{"type":"pong"}'), isNull);
      expect(parseNotificationSocketPayload('not json'), isNull);
      expect(parseNotificationSocketPayload(null), isNull);
      expect(
        parseNotificationSocketPayload(
          jsonEncode(<String, Object?>{
            'type': 'notification',
            'data': <String, Object?>{'title': '缺少 id'},
          }),
        ),
        isNull,
      );
    });
  });

  test('reconnect delays use exponential backoff with a cap', () {
    expect(
      <int>[0, 1, 2, 3, 4, 5, 6, 7]
          .map(notificationReconnectDelay)
          .map((delay) => delay.inSeconds)
          .toList(),
      <int>[1, 2, 4, 8, 16, 30, 30, 30],
    );
  });

  test('realtime connects, prepends frames and closes on logout', () async {
    final repository = FakeNotificationRepository();
    final session = FakeSessionController();
    final socket = _FakeNotificationSocket();
    Uri? connectedUri;
    final container = ProviderContainer(
      overrides: [
        sessionControllerProvider.overrideWith(() => session),
        apiClientProvider.overrideWithValue(
          ApiClient(baseUrl: 'http://localhost:8080'),
        ),
        notificationRepositoryProvider.overrideWithValue(repository),
        notificationSocketFactoryProvider.overrideWithValue((uri) async {
          connectedUri = uri;
          return socket;
        }),
      ],
    );
    addTearDown(container.dispose);

    container.read(notificationRealtimeProvider);
    await _waitFor(
      () => container.read(notificationRealtimeProvider).connected,
    );

    expect(connectedUri?.scheme, 'ws');
    expect(connectedUri?.path, '/api/v1/ws');
    expect(connectedUri?.queryParameters['ticket'], 'ticket-1');

    // Load the centre first so its initial refresh cannot overwrite the push.
    await container.read(notificationCenterProvider.notifier).refresh();

    socket.controller.add('{"type":"pong"}');
    socket.controller.add(
      _frame(<String, Object?>{
        'id': 'n9',
        'kind': 'biz_document.APPROVE',
        'title': '实时通知',
        'body': '单号 CG-9',
        'severity': 'SUCCESS',
        'created_at': '2026-11-30T10:00:00Z',
        'unread': true,
      }),
    );
    await Future<void>.delayed(Duration.zero);

    final center = container.read(notificationCenterProvider);
    expect(center.items.single.id, 'n9');
    expect(center.unreadCount, 1);
    expect(center.wsConnected, isTrue);

    session.emit(
      const SessionState(
        status: SessionStatus.unauthenticated,
        serverUrl: 'http://localhost:8080',
      ),
    );
    await _waitFor(
      () => !container.read(notificationRealtimeProvider).connected,
    );

    expect(socket.closed, isTrue);
    expect(container.read(notificationCenterProvider).wsConnected, isFalse);
  });
}
