import 'package:stockforge_mobile/core/auth/session_controller.dart';
import 'package:stockforge_mobile/core/network/api_client.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/capabilities.dart';
import 'package:stockforge_mobile/data/models/notification_item.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/repositories/notification_repository.dart';

import 'fixtures.dart';

/// Session stub for notification tests; avoids login, secure storage and HTTP.
class FakeSessionController extends SessionController {
  FakeSessionController({
    Capabilities? capabilities,
    String? accessToken = 'test-access-token',
    bool authenticated = true,
  }) : _initial = SessionState(
         status: authenticated
             ? SessionStatus.authenticated
             : SessionStatus.unauthenticated,
         serverUrl: 'http://localhost:8080',
         capabilities: authenticated
             ? capabilities ??
                   fixtureCapabilities(
                     permissions: <String>{Perm.notificationView},
                   )
             : null,
         accessToken: authenticated ? accessToken : null,
       );

  final SessionState _initial;

  @override
  SessionState build() => _initial;

  /// Emits a new session state, exercising ref.listen handlers.
  void emit(SessionState next) {
    state = next;
  }
}

NotificationItem fixtureNotification({
  String id = 'n1',
  String? eventId,
  String kind = 'biz_document.APPROVE',
  String title = '采购入库已审核',
  String body = '单号：CG-202611-00001',
  String? link,
  String severity = 'SUCCESS',
  String createdAt = '2026-11-30T10:00:00Z',
  String? deliveredAt,
  String? readAt,
  bool unread = true,
}) {
  return NotificationItem(
    id: id,
    eventId: eventId,
    kind: kind,
    title: title,
    body: body,
    link: link,
    severity: severity,
    createdAt: createdAt,
    deliveredAt: deliveredAt,
    readAt: readAt,
    unread: unread,
  );
}

class FakeNotificationRepository extends NotificationRepository {
  FakeNotificationRepository({
    List<NotificationItem>? items,
    this.unread = 0,
    this.pages = const <int, List<NotificationItem>>{},
    this.total,
  }) : items = items ?? const <NotificationItem>[],
       super(ApiClient(baseUrl: 'http://localhost:8080'));

  final List<NotificationItem> items;
  final Map<int, List<NotificationItem>> pages;
  final int? total;
  int unread;
  int listCalls = 0;
  int markAllCalls = 0;
  final List<String> markedRead = <String>[];
  final List<({int page, int pageSize, bool unreadOnly})> listRequests =
      <({int page, int pageSize, bool unreadOnly})>[];
  WsTicket ticket = const WsTicket(
    ticket: 'ticket-1',
    expiresAt: '2026-11-30T10:01:00Z',
    expiresIn: 60,
  );

  @override
  Future<PageResult<NotificationItem>> list({
    int page = 1,
    int pageSize = 20,
    bool unreadOnly = false,
  }) async {
    listCalls++;
    listRequests.add((page: page, pageSize: pageSize, unreadOnly: unreadOnly));
    final source =
        pages[page] ?? (page == 1 ? items : const <NotificationItem>[]);
    final visible = unreadOnly
        ? source.where((item) => item.unread).toList(growable: false)
        : source;
    return PageResult<NotificationItem>(
      items: List<NotificationItem>.unmodifiable(visible),
      page: page,
      pageSize: pageSize,
      total: total ?? items.length,
    );
  }

  @override
  Future<int> unreadCount() async => unread;

  @override
  Future<void> markRead(String id) async {
    markedRead.add(id);
  }

  @override
  Future<int> markAllRead() async {
    markAllCalls++;
    final updated = unread;
    unread = 0;
    return updated;
  }

  @override
  Future<WsTicket> wsTicket() async => ticket;
}
