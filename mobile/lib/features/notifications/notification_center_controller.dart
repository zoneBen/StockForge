import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/session_controller.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/notification_item.dart';
import '../../data/models/paged_result.dart';
import '../../data/repositories/notification_repository.dart';

/// Places [item] at the front, replacing any existing item with the same id.
/// The result is unmodifiable so callers can store it directly in state.
List<NotificationItem> prependNotificationItem(
  List<NotificationItem> items,
  NotificationItem item,
) {
  final next = <NotificationItem>[item];
  for (final existing in items) {
    if (existing.id == item.id) continue;
    next.add(existing);
  }
  return List<NotificationItem>.unmodifiable(next);
}

/// Number of unread notifications in [items]. Used for local helpers/tests;
/// the authoritative badge count comes from the unread-count endpoint.
int countUnreadNotifications(Iterable<NotificationItem> items) {
  return items.where((item) => item.unread).length;
}

@immutable
class NotificationCenterState {
  const NotificationCenterState({
    this.items = const <NotificationItem>[],
    this.unreadCount = 0,
    this.loading = false,
    this.loadingMore = false,
    this.error,
    this.page = 1,
    this.pageSize = 20,
    this.total = 0,
    this.unreadOnly = false,
    this.wsConnected = false,
    this.traceId,
  });

  final List<NotificationItem> items;
  final int unreadCount;
  final bool loading;
  final bool loadingMore;
  final String? error;
  final int page;
  final int pageSize;
  final int total;
  final bool unreadOnly;
  final bool wsConnected;
  final String? traceId;

  bool get hasMore => items.length < total;
  bool get isEmpty => items.isEmpty;

  NotificationCenterState copyWith({
    List<NotificationItem>? items,
    int? unreadCount,
    bool? loading,
    bool? loadingMore,
    String? error,
    int? page,
    int? pageSize,
    int? total,
    bool? unreadOnly,
    bool? wsConnected,
    String? traceId,
    bool clearError = false,
  }) {
    return NotificationCenterState(
      items: items ?? this.items,
      unreadCount: unreadCount ?? this.unreadCount,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      error: clearError ? null : error ?? this.error,
      page: page ?? this.page,
      pageSize: pageSize ?? this.pageSize,
      total: total ?? this.total,
      unreadOnly: unreadOnly ?? this.unreadOnly,
      wsConnected: wsConnected ?? this.wsConnected,
      traceId: traceId ?? this.traceId,
    );
  }
}

/// Owns the notification list, unread badge and pagination. Realtime pushes
/// arrive through [prepend]; logout clears everything.
class NotificationCenterController extends Notifier<NotificationCenterState> {
  bool _disposed = false;
  Future<void>? _refreshFuture;
  int _epoch = 0;

  NotificationRepository get _repository =>
      ref.read(notificationRepositoryProvider);

  @override
  NotificationCenterState build() {
    ref.onDispose(() => _disposed = true);
    ref.listen<SessionState>(sessionControllerProvider, (previous, next) {
      _onSessionChanged(previous, next);
    });

    final session = ref.read(sessionControllerProvider);
    final enabled =
        session.isAuthenticated && session.can(Perm.notificationView);
    if (enabled) {
      Future<void>.microtask(() {
        if (_disposed) return;
        unawaited(ensureLoaded());
      });
    }
    return NotificationCenterState(loading: enabled);
  }

  void _onSessionChanged(SessionState? previous, SessionState next) {
    if (_disposed) return;
    final wasEnabled =
        (previous?.isAuthenticated ?? false) &&
        (previous?.can(Perm.notificationView) ?? false);
    final isEnabled = next.isAuthenticated && next.can(Perm.notificationView);
    if (!isEnabled) {
      if (wasEnabled) {
        reset();
      } else if (state.items.isNotEmpty || state.unreadCount != 0) {
        reset();
      }
      return;
    }
    if (!wasEnabled) {
      unawaited(refresh());
    }
  }

  /// Loads the first page unless data is already present or a request is
  /// already in flight.
  Future<void> ensureLoaded() {
    if (_disposed || state.items.isNotEmpty || _refreshFuture != null) {
      return Future<void>.value();
    }
    return refresh();
  }

  /// Reloads page one and the authoritative unread count. Concurrent callers
  /// share one in-flight request.
  Future<void> refresh() {
    final current = _refreshFuture;
    if (current != null) return current;
    late Future<void> future;
    future = _doRefresh().whenComplete(() {
      if (identical(_refreshFuture, future)) _refreshFuture = null;
    });
    _refreshFuture = future;
    return future;
  }

  Future<void> _doRefresh() async {
    if (_disposed) return;
    final epoch = _epoch;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final results = await Future.wait<Object?>([
        _repository.list(
          page: 1,
          pageSize: state.pageSize,
          unreadOnly: state.unreadOnly,
        ),
        _repository.unreadCount(),
      ]);
      if (_disposed || epoch != _epoch) return;
      final page = results[0] as PageResult<NotificationItem>;
      final unread = results[1] as int;
      state = state.copyWith(
        items: List<NotificationItem>.unmodifiable(page.items),
        page: page.page,
        total: page.total,
        unreadCount: unread,
        loading: false,
        loadingMore: false,
        clearError: true,
      );
    } on ApiException catch (error) {
      if (_disposed || epoch != _epoch) return;
      state = state.copyWith(
        loading: false,
        loadingMore: false,
        error: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (_disposed || epoch != _epoch) return;
      state = state.copyWith(
        loading: false,
        loadingMore: false,
        error: error.toString(),
      );
    }
  }

  Future<void> loadMore() async {
    if (_disposed || state.loading || state.loadingMore || !state.hasMore) {
      return;
    }
    final epoch = _epoch;
    state = state.copyWith(loadingMore: true, clearError: true);
    try {
      final page = await _repository.list(
        page: state.page + 1,
        pageSize: state.pageSize,
        unreadOnly: state.unreadOnly,
      );
      if (_disposed || epoch != _epoch) return;
      final merged = <NotificationItem>[...state.items];
      final seen = state.items.map((item) => item.id).toSet();
      for (final item in page.items) {
        if (seen.add(item.id)) merged.add(item);
      }
      state = state.copyWith(
        items: List<NotificationItem>.unmodifiable(merged),
        page: page.page,
        total: page.total,
        loadingMore: false,
      );
    } on ApiException catch (error) {
      if (_disposed || epoch != _epoch) return;
      state = state.copyWith(
        loadingMore: false,
        error: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (_disposed || epoch != _epoch) return;
      state = state.copyWith(loadingMore: false, error: error.toString());
    }
  }

  Future<void> setUnreadOnly(bool value) async {
    if (_disposed || state.unreadOnly == value) return;
    state = state.copyWith(
      unreadOnly: value,
      items: const <NotificationItem>[],
      page: 1,
      total: 0,
      clearError: true,
    );
    await refresh();
  }

  Future<void> markRead(String id) async {
    if (_disposed) return;
    NotificationItem? target;
    for (final item in state.items) {
      if (item.id == id) {
        target = item;
        break;
      }
    }
    if (target == null || !target.unread) return;

    final epoch = _epoch;
    final updated = state.items
        .map((item) => item.id == id ? item.asRead() : item)
        .toList(growable: false);
    final visible = state.unreadOnly
        ? updated.where((item) => item.unread).toList(growable: false)
        : updated;
    state = state.copyWith(
      items: List<NotificationItem>.unmodifiable(visible),
      unreadCount: state.unreadCount > 0 ? state.unreadCount - 1 : 0,
    );
    try {
      await _repository.markRead(id);
    } on ApiException catch (error) {
      if (_disposed || epoch != _epoch) return;
      state = state.copyWith(error: error.message, traceId: error.traceId);
      unawaited(refresh());
    } on Exception catch (error) {
      if (_disposed || epoch != _epoch) return;
      state = state.copyWith(error: error.toString());
      unawaited(refresh());
    }
  }

  Future<void> markAllRead() async {
    if (_disposed) return;
    final hasUnread =
        state.unreadCount > 0 || state.items.any((item) => item.unread);
    if (!hasUnread) return;

    final epoch = _epoch;
    final updated = state.unreadOnly
        ? const <NotificationItem>[]
        : state.items
              .map((item) => item.unread ? item.asRead() : item)
              .toList(growable: false);
    state = state.copyWith(
      items: List<NotificationItem>.unmodifiable(updated),
      unreadCount: 0,
    );
    try {
      await _repository.markAllRead();
    } on ApiException catch (error) {
      if (_disposed || epoch != _epoch) return;
      state = state.copyWith(error: error.message, traceId: error.traceId);
      unawaited(refresh());
    } on Exception catch (error) {
      if (_disposed || epoch != _epoch) return;
      state = state.copyWith(error: error.toString());
      unawaited(refresh());
    }
  }

  /// Inserts a realtime notification, de-duplicating by id and updating the
  /// unread badge by the difference between the old and new row.
  void prepend(NotificationItem item) {
    if (_disposed) return;
    NotificationItem? existing;
    for (final current in state.items) {
      if (current.id == item.id) {
        existing = current;
        break;
      }
    }

    var delta = 0;
    if (existing == null) {
      if (item.unread) delta = 1;
      if (state.unreadOnly && !item.unread) return;
    } else {
      if (!existing.unread && item.unread) delta = 1;
      if (existing.unread && !item.unread) delta = -1;
      if (state.unreadOnly && !item.unread) {
        final visible = state.items
            .where((current) => current.id != item.id)
            .toList(growable: false);
        state = state.copyWith(
          items: List<NotificationItem>.unmodifiable(visible),
          unreadCount: _clampUnread(state.unreadCount + delta),
        );
        return;
      }
    }

    final items = prependNotificationItem(state.items, item);
    state = state.copyWith(
      items: items,
      unreadCount: _clampUnread(state.unreadCount + delta),
      total: existing == null ? state.total + 1 : state.total,
    );
  }

  void setWsConnected(bool connected) {
    if (_disposed || state.wsConnected == connected) return;
    state = state.copyWith(wsConnected: connected);
  }

  void reset() {
    if (_disposed) return;
    _epoch++;
    _refreshFuture = null;
    state = const NotificationCenterState();
  }

  static int _clampUnread(int value) => value < 0 ? 0 : value;
}

final notificationCenterProvider =
    NotifierProvider<NotificationCenterController, NotificationCenterState>(
      NotificationCenterController.new,
    );
