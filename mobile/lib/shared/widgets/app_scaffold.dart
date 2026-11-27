import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../app/theme.dart';
import '../../core/auth/capabilities_provider.dart';
import '../../core/auth/session_controller.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/capabilities.dart';
import '../../data/models/document_spec.dart';

/// Shell scaffold with permission-filtered primary navigation.
class AppScaffold extends ConsumerWidget {
  const AppScaffold({super.key, required this.location, required this.child});

  final String location;
  final Widget child;

  static const List<_NavItem> _allItems = <_NavItem>[
    _NavItem(
      path: '/',
      label: '工作台',
      icon: Icons.space_dashboard_outlined,
      selectedIcon: Icons.space_dashboard,
    ),
    _NavItem(
      path: '/documents',
      label: '单据',
      icon: Icons.description_outlined,
      selectedIcon: Icons.description,
      anyPermission: Perm.documentView,
    ),
    _NavItem(
      path: '/inventory',
      label: '库存',
      icon: Icons.inventory_2_outlined,
      selectedIcon: Icons.inventory_2,
      anyPermission: <String>[Perm.stockView, Perm.ledgerView],
    ),
    _NavItem(
      path: '/masterdata',
      label: '主数据',
      icon: Icons.dataset_outlined,
      selectedIcon: Icons.dataset,
      anyPermission: Perm.masterDataView,
    ),
    _NavItem(
      path: '/settings',
      label: '设置',
      icon: Icons.tune_outlined,
      selectedIcon: Icons.tune,
    ),
  ];

  static List<_NavItem> _visibleItems(Capabilities? capabilities) {
    return _allItems
        .where((item) => item.isVisible(capabilities))
        .toList(growable: false);
  }

  int _indexFor(List<_NavItem> items) {
    for (var index = 0; index < items.length; index++) {
      final path = items[index].path;
      if (path == '/') continue;
      if (location == path || location.startsWith('$path/')) return index;
    }
    return 0;
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(sessionControllerProvider);
    final items = _visibleItems(session.capabilities);
    final index = _indexFor(items);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final initial = session.displayName.isEmpty
        ? '?'
        : String.fromCharCodes(session.displayName.runes.take(1));
    final showBack = location.startsWith('/documents/');
    final documentCode = _documentCodeFor(location);
    final documentSpec = DocumentTypes.tryOf(documentCode);
    final title =
        documentSpec?.label ??
        (items.isEmpty ? 'StockForge' : items[index].label);

    return Scaffold(
      appBar: AppBar(
        leading: showBack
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
            Text(title),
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
      body: SafeArea(
        child: Column(
          children: [
            if (location.startsWith('/documents'))
              _DocumentNavBar(location: location),
            Expanded(child: child),
          ],
        ),
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: items.isEmpty ? 0 : index,
        onDestinationSelected: (selected) {
          if (items.isEmpty || selected < 0 || selected >= items.length) {
            return;
          }
          final path = items[selected].path;
          if (path != location) context.go(path);
        },
        destinations: [
          for (final item in items)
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

String? _documentCodeFor(String location) {
  final parts = location.split('/').where((part) => part.isNotEmpty).toList();
  if (parts.length >= 2 && parts.first == 'documents') {
    return parts[1].toUpperCase();
  }
  return null;
}

/// Secondary shell navigation: one entry per permitted document type.
class _DocumentNavBar extends ConsumerWidget {
  const _DocumentNavBar({required this.location});

  final String location;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final capabilities = ref.watch(capabilitiesProvider);
    if (capabilities == null) return const SizedBox.shrink();
    final specs = DocumentTypes.navigation
        .where((spec) => capabilities.can(spec.viewPermission))
        .toList(growable: false);
    if (specs.isEmpty) return const SizedBox.shrink();

    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final active = _documentCodeFor(location);
    return Container(
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLowest,
        border: Border(bottom: BorderSide(color: scheme.outlineVariant)),
      ),
      padding: const EdgeInsets.fromLTRB(10, 6, 10, 6),
      child: SizedBox(
        height: 36,
        child: ListView(
          scrollDirection: Axis.horizontal,
          children: [
            for (final spec in specs)
              Padding(
                padding: const EdgeInsets.only(right: 7),
                child: ChoiceChip(
                  key: ValueKey('doc_nav_${spec.code}'),
                  label: Text(spec.shortLabel),
                  selected: active == spec.code,
                  showCheckmark: false,
                  onSelected: (_) => context.go('/documents/${spec.code}'),
                ),
              ),
          ],
        ),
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
    this.anyPermission = const <String>[],
  });

  final String path;
  final String label;
  final IconData icon;
  final IconData selectedIcon;

  /// Visible when the account has at least one of these permissions.
  final List<String> anyPermission;

  bool isVisible(Capabilities? capabilities) {
    if (anyPermission.isEmpty) return true;
    if (capabilities == null) return false;
    return anyPermission.any(capabilities.can);
  }
}
