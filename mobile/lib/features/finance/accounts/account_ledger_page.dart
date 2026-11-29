import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/auth/capabilities_provider.dart';
import '../../../core/permissions/capabilities.dart';
import '../../../core/permissions/permissions.dart';
import '../../../core/utils/decimal_math.dart';
import '../../../core/utils/money.dart';
import '../../../data/models/finance.dart';
import '../../../shared/widgets/empty_state.dart';
import '../../../shared/widgets/money_text.dart';
import '../finance_ui.dart';
import 'account_adjustment_sheet.dart';
import 'account_adjustments_sheet.dart';
import 'account_ledger_controller.dart';

/// Approved receipt/payment/transfer rows touching one account.
class AccountLedgerPage extends ConsumerWidget {
  const AccountLedgerPage({super.key, required this.accountId});

  final String accountId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final canView = ref.watch(canProvider(Perm.financeAccountView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有资金账户查看权限',
        message: '需要 finance.account.view。',
      );
    }
    final provider = accountLedgerControllerProvider(accountId);
    final state = ref.watch(provider);
    final controller = ref.read(provider.notifier);
    final capabilities = ref.watch(capabilitiesProvider);
    final balancePolicy = fieldPolicyOf(
      capabilities,
      FinanceUi.accountPolicy,
      'balance',
    );
    final amountPolicy = fieldPolicyOf(
      capabilities,
      FinanceUi.accountPolicy,
      'amount',
    );
    final canAdjust = capabilities?.can(Perm.financeAccountAdjust) ?? false;

    return Column(
      children: [
        _LedgerHeader(
          state: state,
          balancePolicy: balancePolicy,
          canAdjust: canAdjust,
          onAdjust: () async {
            final account = state.account;
            if (account == null) return;
            final saved = await showAccountAdjustmentSheet(
              context,
              account: account,
            );
            if (!saved) return;
            await controller.refresh();
          },
          onHistory: () async {
            final account = state.account;
            if (account == null) return;
            final changed = await showAccountAdjustmentsSheet(
              context,
              account: account,
              canAdjust: canAdjust,
            );
            if (!changed) return;
            await controller.refresh();
          },
          onPickFrom: () async {
            final picked = await FinanceUi.pickDate(
              context,
              initial: FinanceUi.parseDate(state.from),
              helpText: '选择开始日期',
            );
            if (picked != null) {
              await controller.setRange(
                from: FinanceUi.formatDate(picked),
                to: state.to,
              );
            }
          },
          onPickTo: () async {
            final picked = await FinanceUi.pickDate(
              context,
              initial: FinanceUi.parseDate(state.to),
              helpText: '选择结束日期',
            );
            if (picked != null) {
              await controller.setRange(
                from: state.from,
                to: FinanceUi.formatDate(picked),
              );
            }
          },
          onClearFrom: () => controller.setRange(from: null, to: state.to),
          onClearTo: () => controller.setRange(from: state.from, to: null),
          onRefresh: controller.refresh,
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: controller.refresh,
            child: _LedgerBody(
              state: state,
              amountPolicy: amountPolicy,
              balancePolicy: balancePolicy,
              onRetry: controller.refresh,
              onLoadMore: controller.loadMore,
            ),
          ),
        ),
      ],
    );
  }
}

class _LedgerHeader extends StatelessWidget {
  const _LedgerHeader({
    required this.state,
    required this.balancePolicy,
    required this.canAdjust,
    required this.onAdjust,
    required this.onHistory,
    required this.onPickFrom,
    required this.onPickTo,
    required this.onClearFrom,
    required this.onClearTo,
    required this.onRefresh,
  });

  final AccountLedgerState state;
  final FieldPolicy balancePolicy;
  final bool canAdjust;
  final VoidCallback onAdjust;
  final VoidCallback onHistory;
  final VoidCallback onPickFrom;
  final VoidCallback onPickTo;
  final VoidCallback onClearFrom;
  final VoidCallback onClearTo;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final account = state.account;
    final totalIn = DecimalMath.sum(
      state.items.where((row) => row.isIn).map((row) => row.amount),
    );
    final totalOut = DecimalMath.sum(
      state.items.where((row) => !row.isIn).map((row) => row.amount),
    );
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (account != null)
            Card(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
                child: Row(
                  children: [
                    Container(
                      width: 42,
                      height: 42,
                      decoration: BoxDecoration(
                        color: scheme.primary.withValues(alpha: 0.1),
                        borderRadius: BorderRadius.circular(12),
                      ),
                      child: Icon(
                        FinanceUi.accountIcon(account.accountType),
                        color: scheme.primary,
                      ),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            account.name,
                            style: theme.textTheme.titleMedium,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                          const SizedBox(height: 3),
                          Row(
                            children: [
                              FinancePill(
                                label: account.typeLabel,
                                color: scheme.tertiary,
                              ),
                              const SizedBox(width: 6),
                              if (!account.enabled)
                                FinancePill(label: '停用', color: scheme.error),
                            ],
                          ),
                        ],
                      ),
                    ),
                    Column(
                      crossAxisAlignment: CrossAxisAlignment.end,
                      children: [
                        Text(
                          '当前余额',
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                        MoneyText(
                          account.balance,
                          policy: balancePolicy,
                          symbol: '¥',
                          style: theme.textTheme.titleMedium?.copyWith(
                            fontWeight: FontWeight.w800,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              FinanceDateButton(
                label: '开始日期',
                value: state.from,
                onPick: onPickFrom,
                onClear: state.from == null ? null : onClearFrom,
              ),
              FinanceDateButton(
                label: '结束日期',
                value: state.to,
                onPick: onPickTo,
                onClear: state.to == null ? null : onClearTo,
              ),
              TextButton.icon(
                onPressed: onRefresh,
                icon: const Icon(Icons.refresh, size: 16),
                label: const Text('刷新'),
              ),
              if (account != null)
                TextButton.icon(
                  key: const ValueKey('account_adjustment_history'),
                  onPressed: onHistory,
                  icon: const Icon(Icons.history, size: 16),
                  label: const Text('调整记录'),
                ),
              if (account != null && canAdjust)
                FilledButton.tonalIcon(
                  key: const ValueKey('account_adjustment_new'),
                  onPressed: onAdjust,
                  icon: const Icon(Icons.tune, size: 16),
                  label: const Text('余额调整'),
                ),
            ],
          ),
          const SizedBox(height: 6),
          Row(
            children: [
              Text(
                '本页收入 ¥${_format(totalIn)}',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.primary,
                  fontWeight: FontWeight.w700,
                ),
              ),
              const SizedBox(width: 12),
              Text(
                '本页支出 ¥${_format(totalOut)}',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.error,
                  fontWeight: FontWeight.w700,
                ),
              ),
              const Spacer(),
              Text(
                '共 ${state.total} 条',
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

  static String _format(String raw) => Money.format(raw);
}

class _LedgerBody extends StatelessWidget {
  const _LedgerBody({
    required this.state,
    required this.amountPolicy,
    required this.balancePolicy,
    required this.onRetry,
    required this.onLoadMore,
  });

  final AccountLedgerState state;
  final FieldPolicy amountPolicy;
  final FieldPolicy balancePolicy;
  final Future<void> Function() onRetry;
  final Future<void> Function() onLoadMore;

  @override
  Widget build(BuildContext context) {
    if (state.items.isEmpty && state.loading) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          SizedBox(height: 140),
          Center(child: CircularProgressIndicator()),
        ],
      );
    }
    if (state.items.isEmpty && state.error != null) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          SizedBox(
            height: 360,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载账户台账',
              message: state.traceId == null
                  ? state.error!
                  : '${state.error!}\nTrace: ${state.traceId}',
              actionLabel: '重试',
              onAction: onRetry,
            ),
          ),
        ],
      );
    }
    if (state.items.isEmpty) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          SizedBox(
            height: 360,
            child: EmptyState(
              icon: Icons.receipt_long_outlined,
              title: '暂无台账流水',
              message: '该账户在所选期间内没有已审核的收付款或转账。',
            ),
          ),
        ],
      );
    }
    return ListView.separated(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(12, 2, 12, 20),
      itemCount: state.items.length + (state.hasMore ? 1 : 0),
      separatorBuilder: (_, _) => const SizedBox(height: 8),
      itemBuilder: (context, index) {
        if (index >= state.items.length) {
          return Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: OutlinedButton(
              onPressed: state.loadingMore ? null : onLoadMore,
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
        return _LedgerRowCard(
          row: state.items[index],
          amountPolicy: amountPolicy,
          balancePolicy: balancePolicy,
        );
      },
    );
  }
}

class _LedgerRowCard extends StatelessWidget {
  const _LedgerRowCard({
    required this.row,
    required this.amountPolicy,
    required this.balancePolicy,
  });

  final FinanceLedgerRow row;
  final FieldPolicy amountPolicy;
  final FieldPolicy balancePolicy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final color = row.isIn ? scheme.primary : scheme.error;
    return Card(
      key: ValueKey('ledger_row_${row.id}'),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
        child: Row(
          children: [
            Container(
              width: 34,
              height: 34,
              decoration: BoxDecoration(
                color: color.withValues(alpha: 0.12),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Icon(
                row.isIn ? Icons.south_west : Icons.north_east,
                size: 18,
                color: color,
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          row.docNo.isEmpty ? '（未编号）' : row.docNo,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                      FinancePill(
                        label: FinanceUi.signedLabel(row.direction),
                        color: color,
                      ),
                    ],
                  ),
                  const SizedBox(height: 4),
                  Text(
                    <String>[
                      row.typeLabel,
                      if (row.partner != null) row.partner!.name,
                      row.docDate,
                    ].join(' · '),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                  if (row.balanceBefore != null ||
                      row.balanceAfter != null) ...[
                    const SizedBox(height: 5),
                    Row(
                      children: [
                        Text(
                          '发生前 ',
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                        Flexible(
                          child: MoneyText(
                            row.balanceBefore,
                            policy: balancePolicy,
                            symbol: '¥',
                            style: theme.textTheme.labelSmall?.copyWith(
                              fontFeatures: const [
                                FontFeature.tabularFigures(),
                              ],
                            ),
                          ),
                        ),
                        Text(
                          ' → 发生后 ',
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                        Flexible(
                          child: MoneyText(
                            row.balanceAfter,
                            policy: balancePolicy,
                            symbol: '¥',
                            style: theme.textTheme.labelSmall?.copyWith(
                              fontWeight: FontWeight.w700,
                              fontFeatures: const [
                                FontFeature.tabularFigures(),
                              ],
                            ),
                          ),
                        ),
                      ],
                    ),
                  ],
                ],
              ),
            ),
            const SizedBox(width: 8),
            MoneyText(
              row.signedAmount,
              policy: amountPolicy,
              symbol: row.isIn ? '+' : '',
              style: theme.textTheme.titleSmall?.copyWith(
                color: color,
                fontWeight: FontWeight.w800,
                fontFeatures: const [FontFeature.tabularFigures()],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
