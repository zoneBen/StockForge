import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/data/models/notification_item.dart';

void main() {
  group('NotificationItem', () {
    test('parses a notification DTO and helpers', () {
      final item = NotificationItem.fromJson(<String, Object?>{
        'id': '10',
        'event_id': '5',
        'kind': 'biz_document.APPROVE',
        'title': '采购入库已审核',
        'body': '单号：CG-1；金额：12.50',
        'link': '/documents/100',
        'severity': 'success',
        'created_at': '2026-11-30T10:00:00Z',
        'delivered_at': '2026-11-30T10:00:01Z',
        'read_at': null,
        'unread': true,
      });

      expect(item.id, '10');
      expect(item.eventId, '5');
      expect(item.kind, 'biz_document.APPROVE');
      expect(item.title, '采购入库已审核');
      expect(item.body, contains('CG-1'));
      expect(item.link, '/documents/100');
      expect(item.severity, 'SUCCESS');
      expect(item.severityI18nKey, 'notifications.severity.success');
      expect(item.createdAt, '2026-11-30T10:00:00Z');
      expect(item.deliveredAt, '2026-11-30T10:00:01Z');
      expect(item.readAt, isNull);
      expect(item.unread, isTrue);
    });

    test('derives unread from read_at when the flag is absent', () {
      final unread = NotificationItem.fromJson(<String, Object?>{
        'id': '1',
        'kind': 'system',
        'title': '未读',
        'body': '',
        'severity': 'INFO',
        'created_at': '2026-11-30T10:00:00Z',
      });
      expect(unread.unread, isTrue);

      final read = NotificationItem.fromJson(<String, Object?>{
        'id': '2',
        'kind': 'system',
        'title': '已读',
        'body': '',
        'severity': 'INFO',
        'created_at': '2026-11-30T10:00:00Z',
        'read_at': '2026-11-30T11:00:00Z',
      });
      expect(read.unread, isFalse);
      expect(read.readAt, '2026-11-30T11:00:00Z');
    });

    test('asRead clears the unread flag and stamps read_at', () {
      final item = NotificationItem.fromJson(<String, Object?>{
        'id': '3',
        'kind': 'system',
        'title': '提醒',
        'body': '',
        'severity': 'WARNING',
        'created_at': '2026-11-30T10:00:00Z',
        'unread': true,
      });
      final read = item.asRead(at: DateTime.utc(2026, 11, 30, 12));
      expect(read.unread, isFalse);
      expect(read.readAt, startsWith('2026-11-30T12:00:00'));
      expect(item.unread, isTrue);
    });

    test('rejects a payload without an id', () {
      expect(
        () => NotificationItem.fromJson(<String, Object?>{'title': 'x'}),
        throwsFormatException,
      );
      expect(() => NotificationItem.fromJson(null), throwsFormatException);
    });
  });

  group('WsTicket', () {
    test('parses ticket fields', () {
      final ticket = WsTicket.fromJson(<String, Object?>{
        'ticket': 'abc.def',
        'expires_at': '2026-11-30T10:01:00Z',
        'expires_in': 60,
      });
      expect(ticket.ticket, 'abc.def');
      expect(ticket.expiresAt, '2026-11-30T10:01:00Z');
      expect(ticket.expiresIn, 60);
    });

    test('rejects an empty ticket', () {
      expect(
        () => WsTicket.fromJson(<String, Object?>{'ticket': ''}),
        throwsFormatException,
      );
    });
  });
}
