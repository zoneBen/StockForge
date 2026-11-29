import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/auth/capabilities_provider.dart';
import '../../../core/permissions/capabilities.dart';
import '../../../core/permissions/permissions.dart';
import '../../../core/utils/money.dart';
import '../../../data/models/document_status.dart';
import '../../../data/models/finance.dart';
import '../../../data/models/finance_allocation.dart';
import '../../../shared/widgets/empty_state.dart';
import '../../../shared/widgets/money_text.dart';
import '../../masterdata/pickers.dart';
import '../finance_ui.dart';
import 'arap_controller.dart';

/// 应收应付 bills, totals and aging buckets.
class ArapPage extends ConsumerStatefulWidget {
  const ArapPage({super.key, this.initialFamily});

  /// Optional `AR` / `AP` from the dashboard todo deep link.
  final String? initialFamily;

  @override
  ConsumerState<ArapPage> createState() => _ArapPageState();
}

class _ArapPageState extends ConsumerState<ArapPage> {
  bool _familyApplied = false;

  @override
  Widget build(BuildContext context) {
    if (!_familyApplied && widget.initialFamily != null) {
      _familyApplied = true;
      final initial = widget.initialFamily!;
      Future<void>.microtask(
        () => ref.read(arapControllerProvider.notifier).setFamily(initial),
      );
    }
    final canView = ref.watch(canProvider(Perm.financeARAPView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有应收应付查看权限',
        message: '需要 finance.ar_ap.view。',
      );
    }
    final state = ref.watch(arapControllerProvider);
    final controller = ref.read(arapControllerProvider.notifier);
    final caps = ref.watch(capabilitiesProvider);

    FieldPolicy field(String name) =>
        fieldPolicyOf(caps, FinanceUi.arapPolicy, name);

    return Column(
      children: [
        _ArapHeader(
          state: state,
          onFamilyChanged: controller.setFamily,
          onPickPartner: () async {
            final partner = await pickPartner(
              context,
              ref,
              type: state.family == FinanceFamilies.ar
                  ? 'CUSTOMER'
                  : 'SUPPLIER',
              title: state.family == FinanceFamilies.ar ? '选择应收客户' : '选择应付供应商',
            );
            if (partner != null) {
              controller.setPartner(
                FinanceRef(id: partner.id, name: partner.name),
              );
            }
          },
          onClearPartner: () => controller.setPartner(null),
          onPickFrom: () async {
            final picked = await FinanceUi.pickDate(
              context,
              initial: FinanceUi.parseDate(state.from),
              helpText: '选择开始日期',
            );
            if (picked != null) {
              controller.setRange(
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
              controller.setRange(
                from: state.from,
                to: FinanceUi.formatDate(picked),
              );
            }
          },
          onClearFrom: () => controller.setRange(from: null, to: state.to),
          onClearTo: () => controller.setRange(from: state.from, to: null),
          onRefresh: controller.refreshAll,
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: controller.refreshAll,
            child: _ArapBody(
              state: state,
              fieldPolicy: field,
              onRetry: controller.refreshAll,
              onLoadMore: controller.loadMore,
            ),
          ),
        ),
      ],
    );
  }
}

class _ArapHeader extends StatelessWidget {
  const _ArapHeader({
    required this.state,
    required this.onFamilyChanged,
    required this.onPickPartner,
    required this.onClearPartner,
    required this.onPickFrom,
    required this.onPickTo,
    required this.onClearFrom,
    required this.onClearTo,
    required this.onRefresh,
  });

  final ArapState state;
  final ValueChanged<String> onFamilyChanged;
  final VoidCallback onPickPartner;
  final VoidCallback onClearPartner;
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
          SegmentedButton<String>(
            key: const ValueKey('arap_family_tabs'),
            segments: const [
              ButtonSegment<String>(
                value: FinanceFamilies.ar,
                label: Text('应收'),
                icon: Icon(Icons.call_received, size: 16),
              ),
              ButtonSegment<String>(
                value: FinanceFamilies.ap,
                label: Text('应付'),
                icon: Icon(Icons.call_made, size: 16),
              ),
            ],
            selected: <String>{state.family},
            showSelectedIcon: false,
            onSelectionChanged: (selection) {
              if (selection.isNotEmpty) onFamilyChanged(selection.first);
            },
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              ActionChip(
                key: const ValueKey('arap_partner_filter'),
                avatar: const Icon(Icons.business_outlined, size: 16),
                label: Text(state.partner?.name ?? '全部往来单位'),
                onPressed: onPickPartner,
              ),
              if (state.partner != null)
                IconButton(
                  tooltip: '清除往来单位',
                  onPressed: onClearPartner,
                  icon: const Icon(Icons.close, size: 18),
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
              TextButton.icon(
                onPressed: onRefresh,
                icon: const Icon(Icons.refresh, size: 16),
                label: const Text('刷新'),
              ),
            ],
          ),
          const SizedBox(height: 2),
          Row(
            children: [
              Text(
                '共 ${state.total} 张${FinanceFamilies.label(state.family)}单据',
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

class _ArapBody extends StatelessWidget {
  const _ArapBody({
    required this.state,
    required this.fieldPolicy,
    required this.onRetry,
    required this.onLoadMore,
  });

  final ArapState state;
  final FieldPolicy Function(String field) fieldPolicy;
  final Future<void> Function() onRetry;
  final Future<void> Function() onLoadMore;

  @override
  Widget build(BuildContext context) {
    if (state.bills.isEmpty && state.loading) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          SizedBox(height: 140),
          Center(child: CircularProgressIndicator()),
        ],
      );
    }
    if (state.bills.isEmpty && state.error != null) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          SizedBox(
            height: 360,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载应收应付',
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
    final items = <Widget>[
      _TotalsCard(state: state, fieldPolicy: fieldPolicy),
      const SizedBox(height: 10),
      _AgingCard(state: state, fieldPolicy: fieldPolicy),
      const SizedBox(height: 10),
    ];
    if (state.bills.isEmpty) {
      items.add(
        SizedBox(
          height: 320,
          child: EmptyState(
            icon: Icons.receipt_long_outlined,
            title: '暂无${FinanceFamilies.label(state.family)}单据',
            message: '当前筛选条件下没有已审核的应收应付单据。',
          ),
        ),
      );
    } else {
      for (final bill in state.bills) {
        items.add(
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: _BillCard(bill: bill, fieldPolicy: fieldPolicy),
          ),
        );
      }
      if (state.hasMore) {
        items.add(
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: OutlinedButton(
              onPressed: state.loadingMore ? null : onLoadMore,
              child: state.loadingMore
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : Text('加载更多（${state.bills.length}/${state.total}）'),
            ),
          ),
        );
      }
    }

    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(12, 2, 12, 22),
      children: items,
    );
  }
}

class _TotalsCard extends StatelessWidget {
  const _TotalsCard({required this.state, required this.fieldPolicy});

  final ArapState state;
  final FieldPolicy Function(String field) fieldPolicy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final totals = state.totals;
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(Icons.summarize_outlined, size: 18, color: scheme.primary),
                const SizedBox(width: 6),
                Text(
                  '${FinanceFamilies.label(state.family)}合计',
                  style: theme.textTheme.titleSmall,
                ),
                const Spacer(),
                Text(
                  '筛选范围全部单据',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(
                  child: FinanceMetric(
                    label: '单据总额',
                    value: MoneyText(
                      totals.totalAmount,
                      policy: fieldPolicy('total_amount'),
                      symbol: '¥',
                    ),
                  ),
                ),
                Expanded(
                  child: FinanceMetric(
                    label: state.family == FinanceFamilies.ar ? '已收' : '已付',
                    value: MoneyText(
                      totals.paidAmount,
                      policy: fieldPolicy('paid_amount'),
                      symbol: '¥',
                    ),
                  ),
                ),
                Expanded(
                  child: FinanceMetric(
                    label: '未结',
                    value: MoneyText(
                      totals.openDebt,
                      policy: fieldPolicy('open_debt'),
                      symbol: '¥',
                      style: theme.textTheme.titleSmall?.copyWith(
                        color: scheme.primary,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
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

class _AgingCard extends StatelessWidget {
  const _AgingCard({required this.state, required this.fieldPolicy});

  final ArapState state;
  final FieldPolicy Function(String field) fieldPolicy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final aging = state.aging;
    return Card(
      clipBehavior: Clip.antiAlias,
      child: ExpansionTile(
        key: const ValueKey('arap_aging'),
        initiallyExpanded: true,
        leading: Icon(Icons.hourglass_bottom_outlined, color: scheme.primary),
        title: Text('账龄分析', style: theme.textTheme.titleSmall),
        subtitle: Text(
          aging == null
              ? (state.agingLoading ? '加载中…' : '暂无数据')
              : '截至 ${aging.asOf} · 未结 '
                    '${aging.totals.total == null ? '已脱敏' : Money.format(aging.totals.total)}',
          style: theme.textTheme.labelSmall?.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
        children: [
          if (state.agingLoading && aging == null)
            const Padding(
              padding: EdgeInsets.all(16),
              child: Center(child: CircularProgressIndicator()),
            )
          else if (aging == null)
            const Padding(padding: EdgeInsets.all(16), child: Text('暂无账龄数据'))
          else ...[
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: DataTable(
                headingRowHeight: 36,
                dataRowMinHeight: 36,
                dataRowMaxHeight: 44,
                columnSpacing: 18,
                columns: const [
                  DataColumn(label: Text('往来单位')),
                  DataColumn(label: Text('0-30天'), numeric: true),
                  DataColumn(label: Text('31-60天'), numeric: true),
                  DataColumn(label: Text('61-90天'), numeric: true),
                  DataColumn(label: Text('90天以上'), numeric: true),
                  DataColumn(label: Text('合计'), numeric: true),
                ],
                rows: [
                  _agingRow('合计', aging.totals, fieldPolicy, theme, bold: true),
                  for (final partner in aging.partners)
                    _agingRow(
                      partner.partner?.name ?? '未指定',
                      partner.buckets,
                      fieldPolicy,
                      theme,
                    ),
                ],
              ),
            ),
            if (aging.partners.isEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  '当前没有未结账单。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ),
          ],
        ],
      ),
    );
  }

  DataRow _agingRow(
    String label,
    FinanceAgingBuckets buckets,
    FieldPolicy Function(String field) policy,
    ThemeData theme, {
    bool bold = false,
  }) {
    Widget cell(String key, String? amount) => MoneyText(
      amount,
      policy: policy(key),
      style: theme.textTheme.labelSmall?.copyWith(
        fontWeight: bold ? FontWeight.w800 : FontWeight.w500,
      ),
    );
    return DataRow(
      cells: [
        DataCell(
          Text(
            label,
            style: theme.textTheme.labelSmall?.copyWith(
              fontWeight: bold ? FontWeight.w800 : FontWeight.w500,
            ),
          ),
        ),
        for (final row in agingBucketRows(buckets))
          DataCell(cell(row.key, row.amount)),
        DataCell(cell('total', buckets.total)),
      ],
    );
  }
}

class _BillCard extends StatelessWidget {
  const _BillCard({required this.bill, required this.fieldPolicy});

  final FinanceBill bill;
  final FieldPolicy Function(String field) fieldPolicy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      key: ValueKey('arap_bill_${bill.id}'),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 11, 14, 11),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    bill.docNo.isEmpty ? '（未编号）' : bill.docNo,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.titleSmall?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                FinancePill(
                  label: DocumentStatus.label(bill.status),
                  color: scheme.tertiary,
                ),
              ],
            ),
            const SizedBox(height: 4),
            Row(
              children: [
                FinancePill(label: bill.typeLabel, color: scheme.secondary),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    bill.partner?.name ?? '未指定往来单位',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 6),
            Row(
              children: [
                Icon(
                  Icons.event_outlined,
                  size: 13,
                  color: scheme.onSurfaceVariant,
                ),
                const SizedBox(width: 3),
                Text(
                  '${bill.docDate} → 到期 ${bill.dueDate}',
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
                Expanded(
                  child: FinanceMetric(
                    label: '总额',
                    value: MoneyText(
                      bill.totalAmount,
                      policy: fieldPolicy('total_amount'),
                      symbol: '¥',
                    ),
                  ),
                ),
                Expanded(
                  child: FinanceMetric(
                    label: '已结',
                    value: MoneyText(
                      bill.paidAmount,
                      policy: fieldPolicy('paid_amount'),
                      symbol: '¥',
                    ),
                  ),
                ),
                Expanded(
                  child: FinanceMetric(
                    label: '未结',
                    value: MoneyText(
                      bill.openDebt,
                      policy: fieldPolicy('open_debt'),
                      symbol: '¥',
                      style: theme.textTheme.titleSmall?.copyWith(
                        color: scheme.primary,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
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
