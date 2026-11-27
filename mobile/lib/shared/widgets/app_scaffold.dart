import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/session_controller.dart';
import '../../app/theme.dart';

/// Shell scaffold with the primary navigation destinations.
class AppScaffold extends ConsumerWidget {
  const AppScaffold({super.key, required this.location, required this.child});

  final String location;
  final Widget child;

  static const List<_NavItem> _items = <_NavItem>[
    _NavItem(
      path: '/',
      label: '工作台',
      icon: Icons.space_dashboard_outlined,
      selectedIcon: Icons.space_dashboard,
    ),
    _NavItem(
      path: '/documents',
      label: '单据',
      icon: Icons.receipt_long_outlined,
      selectedIcon: Icons.receipt_long,
    ),
    _NavItem(
      path: '/inventory',
      label: '库存',
      icon: Icons.inventory_2_outlined,
      selectedIcon: Icons.inventory_2,
    ),
    _NavItem(
      path: '/settings',
      label: '设置',
      icon: Icons.tune_outlined,
      selectedIcon: Icons.tune,
    ),
  ];

  int get _index {
    if (location.startsWith('/documents')) return 1;
    if (location.startsWith('/inventory')) return 2;
    if (location.startsWith('/settings')) return 3;
    return 0;
  }

  bool get _showBack => location.startsWith('/documents/');

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(sessionControllerProvider);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final initial = session.displayName.isEmpty
        ? '?'
        : String.fromCharCodes(session.displayName.runes.take(1));

    return Scaffold(
      appBar: AppBar(
        leading: _showBack
            ? IconButton(
                tooltip: '返回',
                onPressed: () {
                  if (context.canPop()) {
                    context.pop();
                  } else {
                    context.go('/documents');
                  }
                },
                icon: const Icon(Icons.arrow_back),
              )
            : null,
        title: Row(
          children: [
            Container(
              width: 10,
              height: 10,
              decoration: const BoxDecoration(
                color: ForgeColors.forgeOrange,
                shape: BoxShape.circle,
              ),
            ),
            const SizedBox(width: 10),
            Text(_items[_index].label),
          ],
        ),
        actions: [
          Padding(
            padding: const EdgeInsets.only(right: 16),
            child: CircleAvatar(
              radius: 16,
              backgroundColor: scheme.secondaryContainer,
              child: Text(
                initial,
                style: TextStyle(
                  fontSize: 13,
                  fontWeight: FontWeight.w700,
                  color: scheme.onSecondaryContainer,
                ),
              ),
            ),
          ),
        ],
      ),
      body: SafeArea(child: child),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _index,
        onDestinationSelected: (index) {
          final path = _items[index].path;
          if (path != location) context.go(path);
        },
        destinations: [
          for (final item in _items)
            NavigationDestination(
              icon: Icon(item.icon),
              selectedIcon: Icon(item.selectedIcon),
              label: item.label,
            ),
        ],
      ),
    );
  }
}

class _NavItem {
  const _NavItem({
    required this.path,
    required this.label,
    required this.icon,
    required this.selectedIcon,
  });

  final String path;
  final String label;
  final IconData icon;
  final IconData selectedIcon;
}
