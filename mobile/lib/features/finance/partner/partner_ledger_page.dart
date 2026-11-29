import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/auth/capabilities_provider.dart';
import '../../../core/permissions/permissions.dart';
import '../../../data/models/partner_statement.dart';
import '../../../shared/widgets/empty_state.dart';
import '../../../shared/widgets/money_text.dart';
import '../../masterdata/partner_search_sheet.dart';
import '../finance_ui.dart';
import 'partner_ledger_controller.dart';

/// Partner running-balance ledger (`/finance/partner-ledger?partner_id=`).
class PartnerLedgerPage extends ConsumerWidget {
  const PartnerLedgerPage({super.key, this.partnerId = ''});

  final String partnerId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final canView = ref.watch(canProvider(Perm.financeARAPView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有往来流水查看权限',
        message: '需要 finance.ar_ap.view。',
      );
    }
    final provider = partnerLedgerControllerProvider(partnerId);
    final state = ref.watch(provider);
    final controller = ref.read(provider.notifier);

    Future<void> pickPartner() async {
      final partner = await showPartnerSearchSheet(context, title: '选择往来单位');
      if (partner == null) return;
      await controller.setPartner(partner.id);
    }

    return Column(
      children: [
        _LedgerHeader(
          state: state,
          onPickPartner: pickPartner,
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
              onPickPartner: pickPartner,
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
    required this.onPickPartner,
    required this.onPickFrom,
    required this.onPickTo,
    required this.onClearFrom,
    required this.onClearTo,
    required this.onRefresh,
  });

  final PartnerLedgerState state;
  final VoidCallback onPickPartner;
  final VoidCallback onPickFrom;
  final VoidCallback onPickTo;
  final VoidCallback onClearFrom;
  final VoidCallback onClearTo;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '往来流水',
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      state.partner?.typeLabel ?? '按已审核单据与收付款计算',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
              IconButton(
                tooltip: '刷新',
                onPressed: () => onRefresh(),
                icon: const Icon(Icons.refresh),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              ActionChip(
                key: const ValueKey('partner_ledger_pick'),
                avatar: const Icon(Icons.business_outlined, size: 16),
                label: Text(state.partner?.name ?? '选择往来单位'),
                onPressed: onPickPartner,
              ),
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
            ],
          ),
          if (state.hasPartner) ...[
            const SizedBox(height: 8),
            _LedgerSummary(state: state),
          ],
        ],
      ),
    );
  }
}

class _LedgerSummary extends StatelessWidget {
  const _LedgerSummary({required this.state});

  final PartnerLedgerState state;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: scheme.surface,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Wrap(
        spacing: 18,
        runSpacing: 8,
        children: [
          FinanceMetric(
            label: '期初余额',
            value: MoneyText(state.openingBalance, symbol: '¥'),
          ),
          FinanceMetric(
            label: '本期增加',
            value: MoneyText(
              state.increaseTotal,
              symbol: '¥',
              style: TextStyle(color: scheme.primary),
            ),
          ),
          FinanceMetric(
            label: '本期减少',
            value: MoneyText(
              state.decreaseTotal,
              symbol: '¥',
              style: TextStyle(color: scheme.error),
            ),
          ),
          FinanceMetric(
            label: '期末余额',
            value: MoneyText(
              state.closingBalance,
              symbol: '¥',
              style: TextStyle(color: scheme.onSurface),
            ),
          ),
        ],
      ),
    );
  }
}

class _LedgerBody extends StatelessWidget {
  const _LedgerBody({
    required this.state,
    required this.onPickPartner,
    required this.onRetry,
    required this.onLoadMore,
  });

  final PartnerLedgerState state;
  final VoidCallback onPickPartner;
  final Future<void> Function() onRetry;
  final Future<void> Function() onLoadMore;

  @override
  Widget build(BuildContext context) {
    if (!state.hasPartner) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          SizedBox(
            height: 380,
            child: EmptyState(
              icon: Icons.handshake_outlined,
              title: '选择往来单位查看流水',
              message: '流水按已审核单据与收付款计算，并显示每笔发生后的余额。',
              actionLabel: '选择往来单位',
              onAction: onPickPartner,
            ),
          ),
        ],
      );
    }
    if (state.rows.isEmpty && state.loading) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          SizedBox(height: 180),
          Center(child: CircularProgressIndicator()),
        ],
      );
    }
    if (state.rows.isEmpty && state.error != null) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          SizedBox(
            height: 360,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载往来流水',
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
    if (state.rows.isEmpty) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          SizedBox(
            height: 360,
            child: EmptyState(
              icon: Icons.receipt_long_outlined,
              title: '暂无往来流水',
              message: '所选往来单位与期间内没有已审核的单据或收付款。',
            ),
          ),
        ],
      );
    }
    return ListView.separated(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(12, 2, 12, 20),
      itemCount: state.rows.length + (state.hasMore ? 1 : 0),
      separatorBuilder: (_, _) => const SizedBox(height: 8),
      itemBuilder: (context, index) {
        if (index >= state.rows.length) {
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
                  : Text('加载更多（${state.rows.length}/${state.total}）'),
            ),
          );
        }
        return _LedgerRowCard(row: state.rows[index]);
      },
    );
  }
}

class _LedgerRowCard extends StatelessWidget {
  const _LedgerRowCard({required this.row});

  final PartnerLedgerRow row;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final increase = _positive(row.increase);
    final decrease = _positive(row.decrease);
    return Card(
      key: ValueKey('partner_ledger_row_${row.date}_${row.docNo}'),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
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
                  label: row.type.isEmpty ? row.sourceKind : row.type,
                  color: row.isDocument ? scheme.primary : scheme.tertiary,
                ),
              ],
            ),
            const SizedBox(height: 4),
            Text(
              <String>[
                row.date,
                if (row.summary.isNotEmpty) row.summary,
              ].join(' · '),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 6),
            Row(
              children: [
                if (increase) ...[
                  Text(
                    '+',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.primary,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  MoneyText(
                    row.increase,
                    symbol: '¥',
                    style: theme.textTheme.labelMedium?.copyWith(
                      color: scheme.primary,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ],
                if (decrease) ...[
                  Text(
                    '-',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.error,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  MoneyText(
                    row.decrease,
                    symbol: '¥',
                    style: theme.textTheme.labelMedium?.copyWith(
                      color: scheme.error,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ],
                if (!increase && !decrease)
                  Text(
                    '无发生额',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                const Spacer(),
                Text(
                  '余 ',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                MoneyText(
                  row.balance,
                  symbol: '¥',
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w800,
                    fontFeatures: const [FontFeature.tabularFigures()],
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

bool _positive(String raw) => RegExp(r'[1-9]').hasMatch(raw);
