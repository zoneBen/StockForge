import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/permissions.dart';
import '../../shared/widgets/empty_state.dart';
import 'ledger_view.dart';
import 'stock_view.dart';

class InventoryPage extends ConsumerStatefulWidget {
  const InventoryPage({super.key});

  @override
  ConsumerState<InventoryPage> createState() => _InventoryPageState();
}

class _InventoryPageState extends ConsumerState<InventoryPage>
    with SingleTickerProviderStateMixin {
  late final TabController _tabs = TabController(length: 2, vsync: this);

  @override
  void dispose() {
    _tabs.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final capabilities = ref.watch(capabilitiesProvider);
    final canStock = capabilities?.can(Perm.stockView) ?? false;
    final canLedger = capabilities?.can(Perm.ledgerView) ?? false;
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    if (!canStock && !canLedger) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: const [
          SizedBox(
            height: 420,
            child: EmptyState(
              icon: Icons.lock_outline,
              title: '没有库存权限',
              message: '需要 inventory.stock.view 或 inventory.ledger.view。',
            ),
          ),
        ],
      );
    }

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 10),
          child: Container(
            padding: const EdgeInsets.all(16),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(22),
              gradient: LinearGradient(
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
                colors: [scheme.tertiaryContainer, scheme.surfaceContainerLow],
              ),
              border: Border.all(
                color: scheme.tertiary.withValues(alpha: 0.16),
              ),
            ),
            child: Row(
              children: [
                Container(
                  width: 46,
                  height: 46,
                  decoration: BoxDecoration(
                    color: scheme.tertiary,
                    borderRadius: BorderRadius.circular(13),
                  ),
                  child: Icon(
                    Icons.warehouse_outlined,
                    color: scheme.onTertiary,
                  ),
                ),
                const SizedBox(width: 13),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '库存中心',
                        style: theme.textTheme.titleLarge?.copyWith(
                          color: scheme.onTertiaryContainer,
                        ),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        '按商品与仓库查看余额，成本与金额按权限脱敏。',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onTertiaryContainer.withValues(
                            alpha: 0.8,
                          ),
                          height: 1.4,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
        Container(
          margin: const EdgeInsets.symmetric(horizontal: 16),
          decoration: BoxDecoration(
            color: scheme.surfaceContainerLow,
            borderRadius: BorderRadius.circular(16),
            border: Border.all(color: scheme.outlineVariant),
          ),
          child: TabBar(
            controller: _tabs,
            dividerColor: Colors.transparent,
            labelColor: scheme.primary,
            unselectedLabelColor: scheme.onSurfaceVariant,
            indicatorSize: TabBarIndicatorSize.tab,
            indicator: BoxDecoration(
              color: scheme.primaryContainer,
              borderRadius: BorderRadius.circular(12),
            ),
            indicatorPadding: const EdgeInsets.all(4),
            tabs: [
              Tab(text: canStock ? '库存余额' : '库存余额（无权限）'),
              Tab(text: canLedger ? '台账流水' : '台账（无权限）'),
            ],
          ),
        ),
        const SizedBox(height: 4),
        Expanded(
          child: TabBarView(
            controller: _tabs,
            children: const [StockView(), LedgerView()],
          ),
        ),
      ],
    );
  }
}
