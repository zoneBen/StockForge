import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/i18n/i18n.dart';
import '../../core/permissions/permissions.dart';
import 'notification_center_controller.dart';

/// App-bar bell with an unread badge. Renders nothing without permission.
class NotificationBell extends ConsumerWidget {
  const NotificationBell({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final capabilities = ref.watch(capabilitiesProvider);
    if (!(capabilities?.can(Perm.notificationView) ?? false)) {
      return const SizedBox.shrink();
    }
    final unread = ref.watch(
      notificationCenterProvider.select((state) => state.unreadCount),
    );
    final strings = ref.watch(stringsProvider);
    return IconButton(
      key: const ValueKey('notification_bell'),
      tooltip: strings('notifications.title'),
      onPressed: () => context.go('/notifications'),
      icon: Badge(
        isLabelVisible: unread > 0,
        label: Text(unread > 99 ? '99+' : '$unread'),
        child: const Icon(Icons.notifications_outlined),
      ),
    );
  }
}
