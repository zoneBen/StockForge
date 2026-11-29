import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../data/models/account_adjustment.dart';
import '../../../data/models/finance.dart';
import '../../../shared/widgets/empty_state.dart';
import '../../../shared/widgets/money_text.dart';
import '../finance_ui.dart';
import 'account_adjustment_sheet.dart';
import 'account_adjustments_controller.dart';
import 'account_ledger_controller.dart';

/// Lists immutable balance corrections for one account and allows reversal.
/// Returns true when at least one adjustment changed.
Future<bool> showAccountAdjustmentsSheet(
  BuildContext context, {
  required FinanceAccount account,
  required bool canAdjust,
}) async {
  final changed = await showModalBottomSheet<bool>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) =>
        _AccountAdjustmentsSheet(account: account, canAdjust: canAdjust),
  );
  return changed ?? false;
}

class _AccountAdjustmentsSheet extends ConsumerStatefulWidget {
  const _AccountAdjustmentsSheet({
    required this.account,
    required this.canAdjust,
  });

  final FinanceAccount account;
  final bool canAdjust;

  @override
  ConsumerState<_AccountAdjustmentsSheet> createState() =>
      _AccountAdjustmentsSheetState();
}

class _AccountAdjustmentsSheetState
    extends ConsumerState<_AccountAdjustmentsSheet> {
  bool _changed = false;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final provider = accountAdjustmentsControllerProvider(widget.account.id);
    final state = ref.watch(provider);
    final controller = ref.read(provider.notifier);
    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.85,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 16, 10, 6),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('调整记录', style: theme.textTheme.titleLarge),
                      const SizedBox(height: 2),
                      Text(
                        '${widget.account.name} · 共 ${state.total} 条',
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                IconButton(
                  tooltip: '刷新',
                  onPressed: controller.refresh,
                  icon: const Icon(Icons.refresh),
                ),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.of(context).pop(_changed),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
          ),
          Divider(height: 1, color: theme.colorScheme.outlineVariant),
          Expanded(child: _body(context, state, controller)),
        ],
      ),
    );
  }

  Widget _body(
    BuildContext context,
    AccountAdjustmentsState state,
    AccountAdjustmentsController controller,
  ) {
    if (state.items.isEmpty && state.loading) {
      return const Center(child: CircularProgressIndicator());
    }
    if (state.items.isEmpty && state.error != null) {
      return EmptyState(
        icon: Icons.cloud_off_outlined,
        title: '无法加载调整记录',
        message: state.error,
        actionLabel: '重试',
        onAction: controller.refresh,
      );
    }
    if (state.items.isEmpty) {
      return const EmptyState(
        icon: Icons.tune_outlined,
        title: '暂无余额调整',
        message: '该账户还没有手工余额调整记录。',
      );
    }
    return ListView.separated(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 20),
      itemCount: state.items.length + (state.hasMore ? 1 : 0),
      separatorBuilder: (_, _) => const SizedBox(height: 8),
      itemBuilder: (context, index) {
        if (index >= state.items.length) {
          return Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: OutlinedButton(
              onPressed: state.loadingMore ? null : controller.loadMore,
              child: state.loadingMore
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : Text('加载更多（${state.items.length}/${state.total}）'),
            ),
          );
        }
        final adjustment = state.items[index];
        return _AdjustmentCard(
          adjustment: adjustment,
          canReverse:
              widget.canAdjust &&
              !adjustment.isReversed &&
              !adjustment.isReversal,
          onReverse: () async {
            final reversed = await showAdjustmentReverseSheet(
              context,
              adjustment: adjustment,
            );
            if (!reversed) return;
            _changed = true;
            ref.invalidate(accountLedgerControllerProvider(widget.account.id));
            await controller.refresh();
          },
        );
      },
    );
  }
}

class _AdjustmentCard extends StatelessWidget {
  const _AdjustmentCard({
    required this.adjustment,
    required this.canReverse,
    required this.onReverse,
  });

  final AccountAdjustment adjustment;
  final bool canReverse;
  final VoidCallback onReverse;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final color = adjustment.isIn ? scheme.primary : scheme.error;
    final statusColor = adjustment.isReversed
        ? scheme.onSurfaceVariant
        : scheme.primary;
    return Container(
      key: ValueKey('account_adjustment_${adjustment.id}'),
      padding: const EdgeInsets.fromLTRB(12, 10, 8, 10),
      decoration: BoxDecoration(
        color: scheme.surface,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  adjustment.docNo.isEmpty ? '（未编号）' : adjustment.docNo,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              FinancePill(label: adjustment.statusLabel, color: statusColor),
            ],
          ),
          const SizedBox(height: 4),
          Row(
            children: [
              FinancePill(label: adjustment.isIn ? '增加' : '减少', color: color),
              const SizedBox(width: 8),
              MoneyText(
                adjustment.amount,
                symbol: adjustment.isIn ? '+¥' : '-¥',
                style: theme.textTheme.titleSmall?.copyWith(
                  color: color,
                  fontWeight: FontWeight.w800,
                  fontFeatures: const [FontFeature.tabularFigures()],
                ),
              ),
              const Spacer(),
              if (canReverse)
                TextButton.icon(
                  onPressed: onReverse,
                  icon: const Icon(Icons.undo, size: 16),
                  label: const Text('冲正'),
                ),
            ],
          ),
          const SizedBox(height: 4),
          Text(
            adjustment.reason,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.bodySmall?.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 6),
          Row(
            children: [
              _BalancePair(label: '发生前', value: adjustment.balanceBefore),
              const SizedBox(width: 16),
              _BalancePair(
                label: '发生后',
                value: adjustment.balanceAfter,
                emphasized: true,
              ),
              const Spacer(),
              Text(
                adjustment.createdAt,
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _BalancePair extends StatelessWidget {
  const _BalancePair({
    required this.label,
    required this.value,
    this.emphasized = false,
  });

  final String label;
  final String value;
  final bool emphasized;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          '$label ',
          style: theme.textTheme.labelSmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        MoneyText(
          value,
          symbol: '¥',
          style: theme.textTheme.labelMedium?.copyWith(
            fontWeight: emphasized ? FontWeight.w800 : FontWeight.w600,
            fontFeatures: const [FontFeature.tabularFigures()],
          ),
        ),
      ],
    );
  }
}
