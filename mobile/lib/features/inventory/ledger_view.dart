import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/date_utils.dart';
import '../../core/utils/money.dart';
import '../../data/models/stock.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import 'inventory_controllers.dart';
import 'inventory_widgets.dart';

class LedgerView extends ConsumerWidget {
  const LedgerView({super.key});

  static const String policyResource = 'inventory.ledger';

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final canView = ref.watch(canProvider(Perm.ledgerView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有台账查看权限',
        message: '需要 inventory.ledger.view。',
      );
    }

    final state = ref.watch(ledgerListControllerProvider);
    final controller = ref.read(ledgerListControllerProvider.notifier);
    final capabilities = ref.watch(capabilitiesProvider);
    final costPolicy = fieldPolicyOf(capabilities, policyResource, 'unit_cost');
    final amountPolicy = fieldPolicyOf(capabilities, policyResource, 'amount');
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return RefreshIndicator(
      onRefresh: controller.refresh,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: EdgeInsets.zero,
        children: [
          InventoryFilterBar(
            filter: state.filter,
            onChanged: controller.setFilter,
            onRefresh: controller.refresh,
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
            child: Row(
              children: [
                Text('出入库台账', style: theme.textTheme.titleSmall),
                const SizedBox(width: 8),
                Text(
                  '${state.total} 条',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                const Spacer(),
                if (costPolicy != FieldPolicy.visible)
                  Row(
                    children: [
                      Icon(
                        Icons.visibility_off_outlined,
                        size: 13,
                        color: scheme.error,
                      ),
                      const SizedBox(width: 3),
                      Text(
                        '成本已脱敏',
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.error,
                        ),
                      ),
                    ],
                  ),
              ],
            ),
          ),
          if (state.items.isEmpty && state.loading)
            const SizedBox(
              height: 220,
              child: Center(child: CircularProgressIndicator()),
            )
          else if (state.items.isEmpty && state.error != null)
            InventoryErrorState(
              title: '无法加载台账',
              error: state.error!,
              traceId: state.traceId,
              onRetry: controller.refresh,
            )
          else if (state.items.isEmpty)
            const InventoryEmptyState(
              icon: Icons.history_outlined,
              title: '暂无台账流水',
              message: '审核入库/出库单后，这里显示库存变化明细。',
            )
          else
            for (final entry in state.items)
              Padding(
                padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
                child: _LedgerCard(
                  entry: entry,
                  costPolicy: costPolicy,
                  amountPolicy: amountPolicy,
                ),
              ),
          if (state.hasMore)
            LoadMoreButton(
              loading: state.loadingMore,
              loaded: state.items.length,
              total: state.total,
              onPressed: controller.loadMore,
            ),
        ],
      ),
    );
  }
}

class _LedgerCard extends StatelessWidget {
  const _LedgerCard({
    required this.entry,
    required this.costPolicy,
    required this.amountPolicy,
  });

  final LedgerEntry entry;
  final FieldPolicy costPolicy;
  final FieldPolicy amountPolicy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final accent = entry.isInbound ? scheme.tertiary : scheme.primary;

    return Card(
      key: ValueKey('ledger_${entry.id}'),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 11, 12, 11),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Container(
                  width: 30,
                  height: 30,
                  decoration: BoxDecoration(
                    color: accent.withValues(alpha: 0.14),
                    borderRadius: BorderRadius.circular(9),
                  ),
                  child: Icon(
                    entry.isInbound ? Icons.south_west : Icons.north_east,
                    size: 17,
                    color: accent,
                  ),
                ),
                const SizedBox(width: 9),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        entry.docNo.isEmpty ? entry.bizType : entry.docNo,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.titleSmall?.copyWith(
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      Text(
                        <String>[
                          entry.productCode,
                          entry.productName,
                          entry.warehouseName,
                          if (entry.batchNo.isNotEmpty) '批次 ${entry.batchNo}',
                        ].join(' · '),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                _DirectionPill(
                  label: entry.directionLabel,
                  isInbound: entry.isInbound,
                ),
                const SizedBox(width: 6),
                Text(
                  DateFmt.formatDateTimeShort(entry.occurredAt),
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Row(
              children: [
                Text(
                  '数量 ',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                Text(
                  Money.formatQuantity(entry.quantity),
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontWeight: FontWeight.w800,
                    color: accent,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
                const Spacer(),
                Text(
                  '单位成本 ',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                MoneyText(
                  entry.unitCost,
                  policy: costPolicy,
                  symbol: '¥',
                  style: theme.textTheme.labelSmall?.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(width: 10),
                Text(
                  '金额 ',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                MoneyText(
                  entry.amount,
                  policy: amountPolicy,
                  symbol: '¥',
                  style: theme.textTheme.labelSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _DirectionPill extends StatelessWidget {
  const _DirectionPill({required this.label, required this.isInbound});

  final String label;
  final bool isInbound;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final color = isInbound ? scheme.tertiary : scheme.primary;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Text(
        label,
        style: theme.textTheme.labelSmall?.copyWith(
          color: color,
          fontWeight: FontWeight.w800,
        ),
      ),
    );
  }
}
