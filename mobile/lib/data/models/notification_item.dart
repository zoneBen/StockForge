import 'json_utils.dart';

/// One notification returned by `GET /api/v1/notifications` or pushed over the
/// WebSocket as `{"type":"notification","data":{...}}`.
class NotificationItem {
  const NotificationItem({
    required this.id,
    required this.kind,
    required this.title,
    required this.body,
    required this.severity,
    required this.createdAt,
    required this.unread,
    this.eventId,
    this.link,
    this.deliveredAt,
    this.readAt,
  });

  final String id;
  final String? eventId;
  final String kind;
  final String title;
  final String body;
  final String? link;
  final String severity;
  final String createdAt;
  final String? deliveredAt;
  final String? readAt;
  final bool unread;

  /// Maps the server severity to an i18n key; null for unknown values.
  String? get severityI18nKey => switch (severity) {
    'INFO' => 'notifications.severity.info',
    'SUCCESS' => 'notifications.severity.success',
    'WARNING' => 'notifications.severity.warning',
    'ERROR' => 'notifications.severity.error',
    'CRITICAL' => 'notifications.severity.critical',
    _ => null,
  };

  factory NotificationItem.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) {
      throw const FormatException('通知数据格式不正确');
    }
    final id = asJsonString(map['id']);
    if (id.isEmpty) {
      throw const FormatException('通知数据缺少 id');
    }
    final readAt = asJsonStringOrNull(map['read_at'] ?? map['readAt']);
    final rawUnread = map['unread'];
    final unread = rawUnread == null ? readAt == null : asJsonBool(rawUnread);
    return NotificationItem(
      id: id,
      eventId: asJsonStringOrNull(map['event_id'] ?? map['eventId']),
      kind: asJsonString(map['kind']),
      title: asJsonString(map['title']),
      body: asJsonString(map['body']),
      link: asJsonStringOrNull(map['link']),
      severity: asJsonString(map['severity'], fallback: 'INFO').toUpperCase(),
      createdAt: asJsonString(map['created_at'] ?? map['createdAt']),
      deliveredAt: asJsonStringOrNull(
        map['delivered_at'] ?? map['deliveredAt'],
      ),
      readAt: readAt,
      unread: unread,
    );
  }

  NotificationItem asRead({DateTime? at}) {
    return copyWith(
      unread: false,
      readAt: (at ?? DateTime.now().toUtc()).toIso8601String(),
    );
  }

  NotificationItem copyWith({
    String? id,
    String? eventId,
    String? kind,
    String? title,
    String? body,
    String? link,
    String? severity,
    String? createdAt,
    String? deliveredAt,
    String? readAt,
    bool? unread,
  }) {
    return NotificationItem(
      id: id ?? this.id,
      eventId: eventId ?? this.eventId,
      kind: kind ?? this.kind,
      title: title ?? this.title,
      body: body ?? this.body,
      link: link ?? this.link,
      severity: severity ?? this.severity,
      createdAt: createdAt ?? this.createdAt,
      deliveredAt: deliveredAt ?? this.deliveredAt,
      readAt: readAt ?? this.readAt,
      unread: unread ?? this.unread,
    );
  }
}

/// `POST /api/v1/ws-ticket` payload. Short-lived and safe to place in a query
/// string, unlike the access token.
class WsTicket {
  const WsTicket({
    required this.ticket,
    required this.expiresAt,
    required this.expiresIn,
  });

  final String ticket;
  final String expiresAt;
  final int expiresIn;

  factory WsTicket.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    final ticket = asJsonString(map['ticket']);
    if (ticket.isEmpty) {
      throw const FormatException('WebSocket 票据响应缺少 ticket');
    }
    return WsTicket(
      ticket: ticket,
      expiresAt: asJsonString(map['expires_at'] ?? map['expiresAt']),
      expiresIn: asJsonInt(map['expires_in'] ?? map['expiresIn']),
    );
  }
}
