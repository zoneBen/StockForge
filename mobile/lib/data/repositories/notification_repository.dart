import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/json_utils.dart';
import '../models/notification_item.dart';
import '../models/paged_result.dart';

/// Read/acknowledge APIs for the notification centre.
///
/// Notification rules and channel management are intentionally absent: they
/// are desktop-admin only.
class NotificationRepository {
  const NotificationRepository(this._api);

  final ApiClient _api;

  Future<PageResult<NotificationItem>> list({
    int page = 1,
    int pageSize = 20,
    bool unreadOnly = false,
  }) async {
    final envelope = await _api.get<List<NotificationItem>>(
      '/api/v1/notifications',
      query: <String, dynamic>{
        'page': page,
        'page_size': pageSize,
        if (unreadOnly) 'unread': 'true',
      },
      decode: (data) => decodeJsonList(data, NotificationItem.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }

  Future<int> unreadCount() async {
    final envelope = await _api.get<int>(
      '/api/v1/notifications/unread-count',
      decode: (data) => asJsonInt(asJsonMap(data)?['count']),
    );
    return envelope.data;
  }

  Future<void> markRead(String id) async {
    await _api.post<Object?>(
      '/api/v1/notifications/${Uri.encodeComponent(id)}/read',
      decode: (data) => data,
    );
  }

  /// Returns the number of notifications the server changed to read.
  Future<int> markAllRead() async {
    final envelope = await _api.post<int>(
      '/api/v1/notifications/read-all',
      decode: (data) => asJsonInt(asJsonMap(data)?['updated']),
    );
    return envelope.data;
  }

  Future<WsTicket> wsTicket() async {
    final envelope = await _api.post<WsTicket>(
      '/api/v1/ws-ticket',
      decode: WsTicket.fromJson,
    );
    return envelope.data;
  }
}

final notificationRepositoryProvider = Provider<NotificationRepository>(
  (ref) => NotificationRepository(ref.watch(apiClientProvider)),
);
