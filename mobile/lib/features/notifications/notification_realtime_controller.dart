import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:web_socket_channel/web_socket_channel.dart';

import '../../core/auth/session_controller.dart';
import '../../core/config/app_config.dart';
import '../../core/network/api_client.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/json_utils.dart';
import '../../data/models/notification_item.dart';
import '../../data/repositories/notification_repository.dart';
import 'notification_center_controller.dart';

/// Thin abstraction over the WebSocket so tests can inject a fake stream.
abstract interface class NotificationSocket {
  Stream<dynamic> get stream;
  void send(String data);
  Future<void> close();
}

class WebSocketNotificationSocket implements NotificationSocket {
  WebSocketNotificationSocket(this._channel);

  final WebSocketChannel _channel;

  @override
  Stream<dynamic> get stream => _channel.stream;

  @override
  void send(String data) => _channel.sink.add(data);

  @override
  Future<void> close() async {
    try {
      await _channel.sink.close();
    } on Object {
      // The peer may already be gone; closing is best effort.
    }
  }
}

typedef NotificationSocketFactory =
    Future<NotificationSocket> Function(Uri uri);

Future<NotificationSocket> connectNotificationSocket(Uri uri) async {
  final channel = WebSocketChannel.connect(uri);
  await channel.ready;
  return WebSocketNotificationSocket(channel);
}

final notificationSocketFactoryProvider = Provider<NotificationSocketFactory>(
  (ref) => connectNotificationSocket,
);

/// Builds `ws(s)://host/api/v1/ws?ticket=...` from the configured HTTP server
/// URL. Throws [FormatException] for a non-http(s) or host-less address.
Uri notificationWebSocketUri(String serverUrl, String ticket) {
  final base = Uri.tryParse(AppConfig.normalizeServerUrl(serverUrl));
  if (base == null || base.host.isEmpty) {
    throw const FormatException('服务器地址无效，无法建立实时连接');
  }
  final scheme = switch (base.scheme) {
    'https' => 'wss',
    'http' => 'ws',
    _ => throw const FormatException('实时连接仅支持 http(s) 服务器地址'),
  };
  final prefix = base.path.replaceAll(RegExp(r'/+$'), '');
  return base.replace(
    scheme: scheme,
    path: '$prefix/api/v1/ws',
    queryParameters: <String, String>{'ticket': ticket},
  );
}

/// Decodes one text frame. Returns null for pong/unknown frames and malformed
/// notification payloads so a bad frame never tears down the connection.
NotificationItem? parseNotificationSocketPayload(Object? message) {
  if (message is! String || message.isEmpty) return null;
  Object? decoded;
  try {
    decoded = jsonDecode(message);
  } on FormatException {
    return null;
  }
  final map = asJsonMap(decoded);
  if (map == null || map['type'] != 'notification') return null;
  final data = asJsonMap(map['data']);
  if (data == null) return null;
  try {
    return NotificationItem.fromJson(data);
  } on FormatException {
    return null;
  }
}

/// Reconnect delays: 1s, 2s, 4s, 8s, 16s, then a 30s cap.
Duration notificationReconnectDelay(int attempt) {
  final safe = attempt < 0 ? 0 : attempt;
  final seconds = 1 << (safe > 5 ? 5 : safe);
  return Duration(seconds: seconds > 30 ? 30 : seconds);
}

@immutable
class NotificationRealtimeState {
  const NotificationRealtimeState({
    this.connected = false,
    this.connecting = false,
    this.attempt = 0,
    this.error,
  });

  final bool connected;
  final bool connecting;
  final int attempt;
  final String? error;

  NotificationRealtimeState copyWith({
    bool? connected,
    bool? connecting,
    int? attempt,
    String? error,
    bool clearError = false,
  }) {
    return NotificationRealtimeState(
      connected: connected ?? this.connected,
      connecting: connecting ?? this.connecting,
      attempt: attempt ?? this.attempt,
      error: clearError ? null : error ?? this.error,
    );
  }
}

/// Opens the notification WebSocket once the session is authenticated and the
/// user can view notifications. Failures are retried in the background and
/// never block app startup or navigation.
class NotificationRealtimeController
    extends Notifier<NotificationRealtimeState> {
  static const Duration _keepaliveInterval = Duration(seconds: 25);
  static const Duration _keepaliveTimeout = Duration(seconds: 75);

  NotificationSocket? _socket;
  StreamSubscription<dynamic>? _subscription;
  Timer? _keepalive;
  Timer? _reconnect;
  DateTime? _lastMessageAt;
  int _attempt = 0;
  bool _connecting = false;
  bool _disposed = false;

  @override
  NotificationRealtimeState build() {
    ref.onDispose(() {
      _disposed = true;
      _closeSocket();
    });
    ref.listen<SessionState>(sessionControllerProvider, (previous, next) {
      _syncSession(next);
    });
    Future<void>.microtask(() {
      if (_disposed) return;
      _syncSession(ref.read(sessionControllerProvider));
    });
    return const NotificationRealtimeState();
  }

  bool _sessionAllows(SessionState session) {
    return session.isAuthenticated &&
        (session.accessToken?.isNotEmpty ?? false) &&
        session.can(Perm.notificationView);
  }

  /// True when the session still belongs to the token that started this
  /// connection attempt and the user may still receive notifications.
  bool _canAdoptSocket(String? token) {
    if (_disposed || token == null || token.isEmpty) return false;
    final session = ref.read(sessionControllerProvider);
    return session.accessToken == token && _sessionAllows(session);
  }

  void _syncSession(SessionState session) {
    if (_disposed) return;
    final allowed = _sessionAllows(session);
    if (!allowed) {
      _attempt = 0;
      _closeSocket();
      _setState(const NotificationRealtimeState());
      return;
    }
    if (_socket != null || _connecting || (_reconnect?.isActive ?? false)) {
      return;
    }
    unawaited(_connect());
  }

  Future<void> _connect() async {
    if (_disposed || _socket != null || _connecting) return;
    final token = ref.read(sessionControllerProvider).accessToken;
    _connecting = true;
    _setState(state.copyWith(connecting: true, error: null, attempt: _attempt));
    try {
      final ticket = await ref.read(notificationRepositoryProvider).wsTicket();
      if (!_canAdoptSocket(token)) return;
      final uri = notificationWebSocketUri(
        ref.read(apiClientProvider).baseUrl,
        ticket.ticket,
      );
      final socket = await ref.read(notificationSocketFactoryProvider)(uri);
      // Logout, a permission change or an account switch may have happened
      // while connecting, so never adopt a socket for a stale session.
      if (!_canAdoptSocket(token)) {
        unawaited(socket.close());
        return;
      }
      _socket = socket;
      _attempt = 0;
      _lastMessageAt = DateTime.now();
      _subscription = socket.stream.listen(
        _onMessage,
        onError: (Object error, StackTrace stack) {
          if (identical(_socket, socket)) _handleDisconnect(error);
        },
        onDone: () {
          if (identical(_socket, socket)) _handleDisconnect();
        },
        cancelOnError: true,
      );
      _startKeepalive();
      _setState(const NotificationRealtimeState(connected: true));
      _setCenterConnected(true);
    } on ApiException catch (error) {
      _scheduleReconnect(error.message);
    } on Exception catch (error) {
      _scheduleReconnect(error.toString());
    } finally {
      _connecting = false;
      // No socket and no retry means the attempt was aborted by a session
      // change while awaiting the ticket/socket. Re-evaluate the latest
      // session so a re-login is not missed.
      if (!_disposed && _socket == null && !(_reconnect?.isActive ?? false)) {
        Future<void>.microtask(() {
          if (!_disposed) _syncSession(ref.read(sessionControllerProvider));
        });
      }
    }
  }

  void _onMessage(Object? message) {
    _lastMessageAt = DateTime.now();
    if (_disposed) return;
    final item = parseNotificationSocketPayload(message);
    if (item == null) return;
    ref.read(notificationCenterProvider.notifier).prepend(item);
  }

  void _handleDisconnect([Object? error]) {
    if (_disposed) return;
    final subscription = _subscription;
    _subscription = null;
    final socket = _socket;
    _socket = null;
    _keepalive?.cancel();
    _keepalive = null;
    if (subscription != null) unawaited(subscription.cancel());
    if (socket != null) unawaited(socket.close());
    _setCenterConnected(false);
    _scheduleReconnect(error?.toString());
  }

  void _scheduleReconnect(String? error) {
    if (_disposed) return;
    _setState(
      NotificationRealtimeState(
        attempt: _attempt,
        error: error,
        connecting: false,
      ),
    );
    _setCenterConnected(false);
    if (_reconnect?.isActive ?? false) return;
    final delay = notificationReconnectDelay(_attempt);
    if (_attempt < 6) _attempt += 1;
    _reconnect = Timer(delay, () {
      _reconnect = null;
      if (_disposed) return;
      _syncSession(ref.read(sessionControllerProvider));
    });
  }

  void _startKeepalive() {
    _keepalive?.cancel();
    _keepalive = Timer.periodic(_keepaliveInterval, (_) {
      final socket = _socket;
      if (socket == null) return;
      final last = _lastMessageAt;
      if (last != null && DateTime.now().difference(last) > _keepaliveTimeout) {
        _handleDisconnect('实时连接心跳超时');
        return;
      }
      try {
        socket.send('{"type":"ping"}');
      } on Object catch (error) {
        _handleDisconnect(error);
      }
    });
  }

  void _closeSocket() {
    _reconnect?.cancel();
    _reconnect = null;
    _keepalive?.cancel();
    _keepalive = null;
    final subscription = _subscription;
    _subscription = null;
    final socket = _socket;
    _socket = null;
    if (subscription != null) unawaited(subscription.cancel());
    if (socket != null) unawaited(socket.close());
    _connecting = false;
    _setCenterConnected(false);
  }

  void _setState(NotificationRealtimeState next) {
    if (_disposed) return;
    state = next;
  }

  void _setCenterConnected(bool connected) {
    if (_disposed) return;
    ref.read(notificationCenterProvider.notifier).setWsConnected(connected);
  }
}

final notificationRealtimeProvider =
    NotifierProvider<NotificationRealtimeController, NotificationRealtimeState>(
      NotificationRealtimeController.new,
    );
