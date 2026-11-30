import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/network/api_client.dart';
import 'package:stockforge_mobile/data/models/envelope.dart';
import 'package:stockforge_mobile/data/repositories/notification_repository.dart';

class _FakeApiClient extends ApiClient {
  _FakeApiClient() : super(baseUrl: 'http://localhost:8080');

  Object? getData;
  Map<String, dynamic>? getMeta;
  Object? postData;
  String? lastGetPath;
  String? lastPostPath;
  Map<String, dynamic>? lastQuery;
  Object? lastBody;

  @override
  Future<Envelope<T>> get<T>(
    String path, {
    required JsonDecoder<T> decode,
    Map<String, dynamic>? query,
    CancelToken? cancelToken,
  }) async {
    lastGetPath = path;
    lastQuery = query;
    return Envelope<T>(
      data: decode(getData),
      meta: EnvelopeMeta.fromJson(getMeta),
    );
  }

  @override
  Future<Envelope<T>> post<T>(
    String path, {
    required JsonDecoder<T> decode,
    Object? body,
    Map<String, dynamic>? query,
    CancelToken? cancelToken,
    bool skipAuthRefresh = false,
    String? idempotencyKey,
  }) async {
    lastPostPath = path;
    lastBody = body;
    return Envelope<T>(data: decode(postData));
  }
}

void main() {
  late _FakeApiClient api;
  late NotificationRepository repository;

  setUp(() {
    api = _FakeApiClient();
    repository = NotificationRepository(api);
  });

  test('list decodes pagination and sends the unread filter', () async {
    api.getData = <Object?>[
      <String, Object?>{
        'id': '1',
        'kind': 'biz_document.APPROVE',
        'title': '采购入库已审核',
        'body': '单号 CG-1',
        'severity': 'SUCCESS',
        'created_at': '2026-11-30T10:00:00Z',
        'unread': true,
      },
      <String, Object?>{
        'id': '2',
        'kind': 'system',
        'title': '系统通知',
        'body': '',
        'severity': 'INFO',
        'created_at': '2026-11-30T09:00:00Z',
        'unread': false,
        'read_at': '2026-11-30T09:30:00Z',
      },
    ];
    api.getMeta = <String, dynamic>{
      'page': 1,
      'page_size': 20,
      'total': 2,
      'trace_id': 'trace-1',
    };

    final page = await repository.list(unreadOnly: true, pageSize: 50);

    expect(api.lastGetPath, '/api/v1/notifications');
    expect(api.lastQuery, <String, dynamic>{
      'page': 1,
      'page_size': 50,
      'unread': 'true',
    });
    expect(page.items, hasLength(2));
    expect(page.items.first.id, '1');
    expect(page.items.first.unread, isTrue);
    expect(page.items.last.unread, isFalse);
    expect(page.page, 1);
    expect(page.total, 2);
    expect(page.traceId, 'trace-1');
  });

  test('unreadCount decodes the count field', () async {
    api.getData = <String, Object?>{'count': 7};

    expect(await repository.unreadCount(), 7);
    expect(api.lastGetPath, '/api/v1/notifications/unread-count');
  });

  test('markRead posts to the encoded id path', () async {
    api.postData = <String, Object?>{'ok': true};

    await repository.markRead('a/b');

    expect(api.lastPostPath, '/api/v1/notifications/a%2Fb/read');
    expect(api.lastBody, isNull);
  });

  test('markAllRead decodes the updated count', () async {
    api.postData = <String, Object?>{'updated': 3};

    expect(await repository.markAllRead(), 3);
    expect(api.lastPostPath, '/api/v1/notifications/read-all');
  });

  test('wsTicket decodes the ticket payload', () async {
    api.postData = <String, Object?>{
      'ticket': 'signed.ticket',
      'expires_at': '2026-11-30T10:01:00Z',
      'expires_in': 60,
    };

    final ticket = await repository.wsTicket();

    expect(api.lastPostPath, '/api/v1/ws-ticket');
    expect(ticket.ticket, 'signed.ticket');
    expect(ticket.expiresIn, 60);
  });
}
