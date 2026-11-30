import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../app/theme.dart';
import '../../core/auth/capabilities_provider.dart';
import '../../core/auth/session_controller.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/capabilities.dart';
import '../../data/models/document_spec.dart';
import '../../core/i18n/i18n.dart';
import '../../features/notifications/notification_bell.dart';
import '../../features/notifications/notification_realtime_controller.dart';

/// Shell scaffold with permission-filtered primary navigation.
class AppScaffold extends ConsumerWidget {
  const AppScaffold({super.key, required this.location, required this.child});

  final String location;
  final Widget child;

  static const List<_NavItem> _allItems = <_NavItem>[
    _NavItem(
      path: '/',
      labelKey: 'nav.dashboard',
      icon: Icons.space_dashboard_outlined,
      selectedIcon: Icons.space_dashboard,
    ),
    _NavItem(
      path: '/documents',
      labelKey: 'nav.documents',
      icon: Icons.description_outlined,
      selectedIcon: Icons.description,
      anyPermission: Perm.documentView,
    ),
    _NavItem(
      path: '/retail',
      labelKey: 'nav.retail',
      icon: Icons.point_of_sale_outlined,
      selectedIcon: Icons.point_of_sale,
      anyPermission: <String>[Perm.retailSaleView, Perm.retailReturnView],
    ),
    _NavItem(
      path: '/inventory',
      labelKey: 'nav.inventory',
      icon: Icons.inventory_2_outlined,
      selectedIcon: Icons.inventory_2,
      anyPermission: <String>[Perm.stockView, Perm.ledgerView],
    ),
    _NavItem(
      path: '/finance',
      labelKey: 'nav.finance',
      icon: Icons.account_balance_wallet_outlined,
      selectedIcon: Icons.account_balance_wallet,
      anyPermission: Perm.financeView,
    ),
    _NavItem(
      path: '/manufacturing/work-orders',
      labelKey: 'nav.production',
      icon: Icons.precision_manufacturing_outlined,
      selectedIcon: Icons.precision_manufacturing,
      anyPermission: <String>[Perm.manufacturingWorkOrderView],
    ),
    _NavItem(
      path: '/masterdata',
      labelKey: 'nav.masterData',
      icon: Icons.dataset_outlined,
      selectedIcon: Icons.dataset,
      anyPermission: Perm.masterDataView,
    ),
    _NavItem(
      path: '/settings',
      labelKey: 'nav.settings',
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
    if (location.startsWith('/products/')) {
      final masterData = items.indexWhere((item) => item.path == '/masterdata');
      if (masterData >= 0) return masterData;
    }
    return 0;
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(sessionControllerProvider);
    // Keep the realtime notification subscription alive for the authenticated
    // shell. Its failures are retried in the background and never block UI.
    ref.watch(notificationRealtimeProvider);
    final items = _visibleItems(session.capabilities);
    final strings = ref.watch(stringsProvider);
    final index = _indexFor(items);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final initial = session.displayName.isEmpty
        ? '?'
        : String.fromCharCodes(session.displayName.runes.take(1));
    final showBack =
        location.startsWith('/documents/') ||
        location.startsWith('/retail/') ||
        location.startsWith('/products/') ||
        location.startsWith('/todos') ||
        location.startsWith('/notifications') ||
        _isFinanceDetail(location) ||
        _isDashboardDetail(location) ||
        _isManufacturingDetail(location);
    final documentCode = _documentCodeFor(location);
    final documentSpec = DocumentTypes.tryOf(documentCode);
    final title = location.startsWith('/todos')
        ? '待办中心'
        : documentSpec?.label ??
              _productionDocumentTitle(location) ??
              (location.startsWith('/notifications')
                  ? strings('notifications.title')
                  : null) ??
              _manufacturingTitleFor(location) ??
              _retailTitleFor(location) ??
              _dashboardTitleFor(location) ??
              _financeTitleFor(location) ??
              _productTitleFor(location) ??
              (items.isEmpty ? 'StockForge' : strings(items[index].labelKey));

    return Scaffold(
      appBar: AppBar(
        leading: showBack
            ? IconButton(
                tooltip: '返回',
                onPressed: () {
                  if (context.canPop()) {
                    context.pop();
                  } else if (location.startsWith('/finance/accounts')) {
                    context.go('/finance/accounts');
                  } else if (location.startsWith('/finance/payments')) {
                    context.go('/finance/payments');
                  } else if (location.startsWith('/manufacturing/')) {
                    context.go('/manufacturing/work-orders');
                  } else if (location.startsWith('/retail/')) {
                    context.go('/retail');
                  } else if (location.startsWith('/todos') ||
                      location.startsWith('/notifications') ||
                      location.startsWith('/dashboard/')) {
                    context.go('/');
                  } else if (location.startsWith('/finance/partner-')) {
                    context.go('/finance');
                  } else if (location.startsWith('/products/')) {
                    context.go('/masterdata');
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
          if (session.can(Perm.notificationView)) const NotificationBell(),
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
            if (location.startsWith('/retail'))
              _RetailNavBar(location: location),
            if (location.startsWith('/finance'))
              _FinanceNavBar(location: location),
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
              label: strings(item.labelKey),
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

String? _productionDocumentTitle(String location) {
  if (location.startsWith('/documents/production')) return '生产单据';
  return null;
}

bool _isManufacturingDetail(String location) {
  return RegExp(r'^/manufacturing/work-orders/[^/]+$').hasMatch(location);
}

String? _manufacturingTitleFor(String location) {
  if (location.startsWith('/manufacturing/work-orders/')) return '工作单详情';
  if (location.startsWith('/manufacturing/work-orders')) return '工作单';
  return null;
}

String? _retailTitleFor(String location) {
  if (location == '/retail') return '零售收银';
  if (location.startsWith('/retail/documents')) return '零售单据';
  if (location.startsWith('/retail/daily-close')) return '零售日结';
  return null;
}

bool _isFinanceDetail(String location) {
  return location.startsWith('/finance/payments/') ||
      location.startsWith('/finance/partner-') ||
      RegExp(r'^/finance/accounts/[^/]+/ledger$').hasMatch(location);
}

bool _isDashboardDetail(String location) {
  return location.startsWith('/dashboard/');
}

String? _dashboardTitleFor(String location) {
  return switch (location) {
    '/dashboard/sales-documents' => '销售单据',
    '/dashboard/purchase-documents' => '采购单据',
    '/dashboard/receivables' => '应收未收',
    '/dashboard/stock-alerts' => '库存预警',
    '/dashboard/work-orders' => '在制工作单',
    '/dashboard/cash-accounts' => '资金余额',
    _ => location.startsWith('/dashboard/') ? '经营明细' : null,
  };
}

String? _productTitleFor(String location) {
  if (location.startsWith('/products/')) return '商品详情';
  return null;
}

String? _financeTitleFor(String location) {
  if (location == '/finance') return '财务';
  if (location.startsWith('/finance/partner-ledger')) return '往来流水';
  if (location.startsWith('/finance/partner-statements')) return '月度对账单';
  if (location.startsWith('/finance/accounts/')) return '账户台账';
  if (location.startsWith('/finance/accounts')) return '资金账户';
  if (location.startsWith('/finance/payments/new')) return '新建收付款';
  if (location.startsWith('/finance/payments/')) return '收付款详情';
  if (location.startsWith('/finance/payments')) return '收付款';
  if (location.startsWith('/finance/arap')) return '应收应付';
  return null;
}

/// Secondary finance navigation: one entry per permitted destination.
class _FinanceNavBar extends ConsumerWidget {
  const _FinanceNavBar({required this.location});

  final String location;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final capabilities = ref.watch(capabilitiesProvider);
    if (capabilities == null) return const SizedBox.shrink();
    final items =
        <({String path, String label, String permission})>[
              (
                path: '/finance/accounts',
                label: '资金账户',
                permission: Perm.financeAccountView,
              ),
              (
                path: '/finance/payments',
                label: '收付款',
                permission: Perm.financePaymentView,
              ),
              (
                path: '/finance/arap',
                label: '应收应付',
                permission: Perm.financeARAPView,
              ),
              (
                path: '/finance/partner-ledger',
                label: '往来流水',
                permission: Perm.financeARAPView,
              ),
              (
                path: '/finance/partner-statements',
                label: '月度对账单',
                permission: Perm.financeARAPView,
              ),
            ]
            .where((item) => capabilities.can(item.permission))
            .toList(growable: false);
    if (items.isEmpty) return const SizedBox.shrink();

    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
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
            for (final item in items)
              Padding(
                padding: const EdgeInsets.only(right: 7),
                child: ChoiceChip(
                  key: ValueKey('finance_nav_${item.path}'),
                  label: Text(item.label),
                  selected:
                      location == item.path ||
                      location.startsWith('${item.path}/'),
                  showCheckmark: false,
                  onSelected: (_) => context.go(item.path),
                ),
              ),
          ],
        ),
      ),
    );
  }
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

/// Secondary retail navigation: cashier, documents and daily close.
class _RetailNavBar extends ConsumerWidget {
  const _RetailNavBar({required this.location});

  final String location;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final capabilities = ref.watch(capabilitiesProvider);
    if (capabilities == null) return const SizedBox.shrink();
    final items =
        <({String path, String label, List<String> permissions})>[
              (
                path: '/retail',
                label: '收银',
                permissions: const <String>[Perm.retailSaleView],
              ),
              (
                path: '/retail/documents',
                label: '零售单据',
                permissions: const <String>[
                  Perm.retailSaleView,
                  Perm.retailReturnView,
                ],
              ),
              (
                path: '/retail/daily-close',
                label: '日结',
                permissions: const <String>[Perm.retailSaleView],
              ),
            ]
            .where((item) => item.permissions.any(capabilities.can))
            .toList(growable: false);
    if (items.isEmpty) return const SizedBox.shrink();

    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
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
            for (final item in items)
              Padding(
                padding: const EdgeInsets.only(right: 7),
                child: ChoiceChip(
                  key: ValueKey('retail_nav_${item.path}'),
                  label: Text(item.label),
                  selected:
                      location == item.path ||
                      (item.path != '/retail' &&
                          location.startsWith('${item.path}/')),
                  showCheckmark: false,
                  onSelected: (_) => context.go(item.path),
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
    required this.labelKey,
    required this.icon,
    required this.selectedIcon,
    this.anyPermission = const <String>[],
  });

  final String path;
  final String labelKey;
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
