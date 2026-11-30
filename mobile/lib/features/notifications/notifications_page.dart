import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/i18n/i18n.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/date_utils.dart';
import '../../data/models/notification_item.dart';
import '../../shared/widgets/empty_state.dart';
import 'notification_center_controller.dart';
import 'notification_link.dart';

const Color _successColor = Color(0xFF2E7D32);
const Color _warningColor = Color(0xFFB26A00);

/// Notification centre: unread filter, paginated list, mark-read actions and
/// deep-link follow-up.
class NotificationsPage extends ConsumerStatefulWidget {
  const NotificationsPage({super.key});

  @override
  ConsumerState<NotificationsPage> createState() => _NotificationsPageState();
}

class _NotificationsPageState extends ConsumerState<NotificationsPage> {
  final ScrollController _scroll = ScrollController();

  @override
  void initState() {
    super.initState();
    _scroll.addListener(_onScroll);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      unawaited(ref.read(notificationCenterProvider.notifier).ensureLoaded());
    });
  }

  @override
  void dispose() {
    _scroll.removeListener(_onScroll);
    _scroll.dispose();
    super.dispose();
  }

  void _onScroll() {
    if (!_scroll.hasClients) return;
    final position = _scroll.position;
    if (position.pixels >= position.maxScrollExtent - 240) {
      unawaited(ref.read(notificationCenterProvider.notifier).loadMore());
    }
  }

  Future<void> _open(NotificationItem item) async {
    final capabilities = ref.read(capabilitiesProvider);
    final route = notificationRouteFor(item.link, capabilities);
    await ref.read(notificationCenterProvider.notifier).markRead(item.id);
    if (!mounted || route == null) return;
    unawaited(context.push(route));
  }

  @override
  Widget build(BuildContext context) {
    final capabilities = ref.watch(capabilitiesProvider);
    if (!(capabilities?.can(Perm.notificationView) ?? false)) {
      return EmptyState(
        icon: Icons.lock_outline,
        title: '没有通知查看权限',
        message: '需要 ${Perm.notificationView}。',
      );
    }

    final state = ref.watch(notificationCenterProvider);
    final strings = ref.watch(stringsProvider);
    final controller = ref.read(notificationCenterProvider.notifier);
    return Column(
      children: [
        _NotificationsToolbar(
          state: state,
          strings: strings,
          onUnreadOnlyChanged: (value) =>
              unawaited(controller.setUnreadOnly(value)),
          onMarkAllRead: () => unawaited(controller.markAllRead()),
        ),
        Expanded(child: _buildBody(state, strings)),
      ],
    );
  }

  Widget _buildBody(NotificationCenterState state, AppStrings strings) {
    if (state.loading && state.items.isEmpty) {
      return const Center(child: CircularProgressIndicator());
    }
    if (state.error != null && state.items.isEmpty) {
      return EmptyState(
        icon: Icons.cloud_off_outlined,
        title: strings('notifications.loadFailed'),
        message: state.error,
        actionLabel: strings('common.retry'),
        onAction: () =>
            unawaited(ref.read(notificationCenterProvider.notifier).refresh()),
      );
    }
    if (state.items.isEmpty) {
      return EmptyState(
        icon: Icons.notifications_none_outlined,
        title: state.unreadOnly
            ? strings('notifications.emptyUnread')
            : strings('notifications.empty'),
        message: strings('notifications.emptyHint'),
      );
    }

    final showBanner = state.error != null;
    final itemCount =
        state.items.length + (showBanner ? 1 : 0) + (state.loadingMore ? 1 : 0);
    return RefreshIndicator(
      onRefresh: () => ref.read(notificationCenterProvider.notifier).refresh(),
      child: ListView.builder(
        controller: _scroll,
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        itemCount: itemCount,
        itemBuilder: (context, index) {
          var cursor = index;
          if (showBanner) {
            if (cursor == 0) {
              return _ErrorBanner(
                message: state.error!,
                retryLabel: strings('common.retry'),
                onRetry: () => unawaited(
                  ref.read(notificationCenterProvider.notifier).refresh(),
                ),
              );
            }
            cursor -= 1;
          }
          if (cursor < state.items.length) {
            final item = state.items[cursor];
            return Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: _NotificationCard(
                item: item,
                strings: strings,
                onTap: () => unawaited(_open(item)),
              ),
            );
          }
          return const Padding(
            padding: EdgeInsets.symmetric(vertical: 16),
            child: Center(
              child: SizedBox(
                width: 22,
                height: 22,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
            ),
          );
        },
      ),
    );
  }
}

class _NotificationsToolbar extends StatelessWidget {
  const _NotificationsToolbar({
    required this.state,
    required this.strings,
    required this.onUnreadOnlyChanged,
    required this.onMarkAllRead,
  });

  final NotificationCenterState state;
  final AppStrings strings;
  final ValueChanged<bool> onUnreadOnlyChanged;
  final VoidCallback onMarkAllRead;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final unreadLabel = state.unreadCount > 0
        ? '${strings('notifications.unread')} ${state.unreadCount}'
        : strings('notifications.unread');
    return Container(
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLowest,
        border: Border(bottom: BorderSide(color: scheme.outlineVariant)),
      ),
      padding: const EdgeInsets.fromLTRB(16, 10, 12, 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 8,
            runSpacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              ChoiceChip(
                key: const ValueKey('notification_filter_all'),
                label: Text(strings('notifications.all')),
                selected: !state.unreadOnly,
                showCheckmark: false,
                onSelected: (_) => onUnreadOnlyChanged(false),
              ),
              ChoiceChip(
                key: const ValueKey('notification_filter_unread'),
                label: Text(unreadLabel),
                selected: state.unreadOnly,
                showCheckmark: false,
                onSelected: (_) => onUnreadOnlyChanged(true),
              ),
              TextButton.icon(
                key: const ValueKey('notification_mark_all_read'),
                onPressed: state.unreadCount > 0 ? onMarkAllRead : null,
                icon: const Icon(Icons.done_all, size: 18),
                label: Text(strings('notifications.markAllRead')),
              ),
            ],
          ),
          const SizedBox(height: 2),
          Row(
            children: [
              Icon(
                Icons.circle,
                size: 8,
                color: state.wsConnected ? _successColor : scheme.outline,
              ),
              const SizedBox(width: 6),
              Text(
                state.wsConnected
                    ? strings('notifications.realtimeOn')
                    : strings('notifications.realtimeOff'),
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
              if (state.loading) ...[
                const SizedBox(width: 10),
                const SizedBox(
                  width: 12,
                  height: 12,
                  child: CircularProgressIndicator(strokeWidth: 1.6),
                ),
              ],
            ],
          ),
        ],
      ),
    );
  }
}

class _NotificationCard extends StatelessWidget {
  const _NotificationCard({
    required this.item,
    required this.strings,
    required this.onTap,
  });

  final NotificationItem item;
  final AppStrings strings;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final tone = _severityColor(item.severity, scheme);
    final severityKey = item.severityI18nKey;
    final severityLabel = severityKey == null
        ? item.severity
        : strings(severityKey);
    final title = item.title.isEmpty ? severityLabel : item.title;

    return Card(
      child: InkWell(
        key: ValueKey('notification_item_${item.id}'),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Container(
                width: 40,
                height: 40,
                decoration: BoxDecoration(
                  color: tone.withValues(alpha: 0.12),
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  _severityIcon(item.severity),
                  size: 20,
                  color: tone,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Expanded(
                          child: Text(
                            title,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: item.unread
                                  ? FontWeight.w700
                                  : FontWeight.w600,
                            ),
                          ),
                        ),
                        if (item.unread) ...[
                          const SizedBox(width: 8),
                          Container(
                            key: ValueKey('notification_unread_dot_${item.id}'),
                            width: 8,
                            height: 8,
                            margin: const EdgeInsets.only(top: 4),
                            decoration: BoxDecoration(
                              color: scheme.primary,
                              shape: BoxShape.circle,
                            ),
                          ),
                        ],
                      ],
                    ),
                    if (item.body.isNotEmpty) ...[
                      const SizedBox(height: 4),
                      Text(
                        item.body,
                        maxLines: 3,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.bodyMedium?.copyWith(
                          color: scheme.onSurfaceVariant,
                          height: 1.4,
                        ),
                      ),
                    ],
                    const SizedBox(height: 8),
                    Row(
                      children: [
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 7,
                            vertical: 2,
                          ),
                          decoration: BoxDecoration(
                            color: tone.withValues(alpha: 0.10),
                            borderRadius: BorderRadius.circular(4),
                          ),
                          child: Text(
                            severityLabel,
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: tone,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            DateFmt.formatDateTimeShort(item.createdAt),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                          ),
                        ),
                        if (item.link?.isNotEmpty ?? false)
                          Icon(
                            Icons.chevron_right,
                            size: 18,
                            color: scheme.onSurfaceVariant,
                          ),
                      ],
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ErrorBanner extends StatelessWidget {
  const _ErrorBanner({
    required this.message,
    required this.retryLabel,
    required this.onRetry,
  });

  final String message;
  final String retryLabel;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.fromLTRB(12, 8, 8, 8),
      decoration: BoxDecoration(
        color: scheme.errorContainer.withValues(alpha: 0.5),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Row(
        children: [
          Icon(Icons.error_outline, size: 18, color: scheme.error),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              message,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onErrorContainer,
              ),
            ),
          ),
          TextButton(onPressed: onRetry, child: Text(retryLabel)),
        ],
      ),
    );
  }
}

Color _severityColor(String severity, ColorScheme scheme) {
  return switch (severity) {
    'SUCCESS' => _successColor,
    'WARNING' => _warningColor,
    'ERROR' || 'CRITICAL' => scheme.error,
    _ => scheme.primary,
  };
}

IconData _severityIcon(String severity) {
  return switch (severity) {
    'SUCCESS' => Icons.check_circle_outline,
    'WARNING' => Icons.warning_amber_outlined,
    'ERROR' => Icons.error_outline,
    'CRITICAL' => Icons.report_problem_outlined,
    _ => Icons.info_outline,
  };
}
