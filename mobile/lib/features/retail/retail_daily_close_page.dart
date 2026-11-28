import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:stockforge_mobile/features/masterdata/master_data_providers.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/date_utils.dart';
import '../../core/utils/money.dart';
import '../../data/models/retail.dart';
import '../../shared/widgets/empty_state.dart';
import 'retail_daily_close_controller.dart';
import 'retail_ui.dart';

/// `/retail/daily-close` — cashier reconciliation by payment method.
class RetailDailyClosePage extends ConsumerStatefulWidget {
  const RetailDailyClosePage({super.key});

  @override
  ConsumerState<RetailDailyClosePage> createState() =>
      _RetailDailyClosePageState();
}

class _RetailDailyClosePageState extends ConsumerState<RetailDailyClosePage> {
  DateTime _date = DateTime.now();
  String _warehouseId = '';

  Future<void> _pickDate() async {
    final now = DateTime.now();
    final picked = await showDatePicker(
      context: context,
      initialDate: _date,
      firstDate: DateTime(now.year - 2),
      lastDate: DateTime(now.year + 1, 12, 31),
    );
    if (picked == null || !mounted) return;
    setState(() => _date = DateTime(picked.year, picked.month, picked.day));
  }

  @override
  Widget build(BuildContext context) {
    final capabilities = ref.watch(capabilitiesProvider);
    final canView = capabilities?.can(Perm.retailSaleView) ?? false;
    if (!canView) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: const [
          SizedBox(
            height: 420,
            child: EmptyState(
              icon: Icons.lock_outline,
              title: '没有零售日结权限',
              message: '需要 sales.retail_sale.view。',
            ),
          ),
        ],
      );
    }

    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final dateText = DateFmt.formatDocDate(_date);
    final args = (date: dateText, warehouseId: _warehouseId);
    final report = ref.watch(retailDailyCloseProvider(args));
    final warehouses = ref.watch(warehousesProvider);

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 4),
          child: Row(
            children: [
              ActionChip(
                key: const ValueKey('retail_close_date'),
                avatar: const Icon(Icons.calendar_month_outlined, size: 18),
                label: Text(dateText),
                onPressed: _pickDate,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: DropdownButtonFormField<String>(
                  key: const ValueKey('retail_close_warehouse'),
                  initialValue: _warehouseId,
                  isExpanded: true,
                  decoration: const InputDecoration(
                    isDense: true,
                    prefixIcon: Icon(Icons.warehouse_outlined, size: 20),
                    labelText: '仓库',
                  ),
                  items: [
                    const DropdownMenuItem(value: '', child: Text('全部仓库')),
                    ...warehouses.maybeWhen(
                      data: (items) => items
                          .where((warehouse) => warehouse.enabled)
                          .map(
                            (warehouse) => DropdownMenuItem(
                              value: warehouse.id,
                              child: Text(
                                warehouse.name,
                                overflow: TextOverflow.ellipsis,
                              ),
                            ),
                          )
                          .toList(growable: false),
                      orElse: () => const <DropdownMenuItem<String>>[],
                    ),
                  ],
                  onChanged: (value) {
                    if (value == null) return;
                    setState(() => _warehouseId = value);
                  },
                ),
              ),
              IconButton(
                tooltip: '刷新',
                onPressed: () => ref.invalidate(retailDailyCloseProvider(args)),
                icon: const Icon(Icons.refresh),
              ),
            ],
          ),
        ),
        Expanded(
          child: report.when(
            loading: () => const Center(child: CircularProgressIndicator()),
            error: (error, _) => ListView(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
              children: [
                SizedBox(
                  height: 360,
                  child: EmptyState(
                    icon: Icons.cloud_off_outlined,
                    title: '无法加载日结报表',
                    message: error.toString(),
                    actionLabel: '重试',
                    onAction: () =>
                        ref.invalidate(retailDailyCloseProvider(args)),
                  ),
                ),
              ],
            ),
            data: (data) => RefreshIndicator(
              onRefresh: () async {
                ref.invalidate(retailDailyCloseProvider(args));
                await ref.read(retailDailyCloseProvider(args).future);
              },
              child: _ReportBody(data: data, scheme: scheme, theme: theme),
            ),
          ),
        ),
      ],
    );
  }
}

class _ReportBody extends StatelessWidget {
  const _ReportBody({
    required this.data,
    required this.scheme,
    required this.theme,
  });

  final RetailDailyClose data;
  final ColorScheme scheme;
  final ThemeData theme;

  @override
  Widget build(BuildContext context) {
    final totals = data.totals;
    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 28),
      children: [
        Container(
          padding: const EdgeInsets.fromLTRB(18, 16, 18, 16),
          decoration: BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.topLeft,
              end: Alignment.bottomRight,
              colors: <Color>[
                scheme.primaryContainer,
                Color.lerp(
                  scheme.primaryContainer,
                  scheme.tertiaryContainer,
                  0.6,
                )!,
              ],
            ),
            borderRadius: BorderRadius.circular(20),
          ),
          child: Row(
            children: [
              Container(
                width: 44,
                height: 44,
                decoration: BoxDecoration(
                  color: scheme.surface.withValues(alpha: 0.6),
                  borderRadius: BorderRadius.circular(13),
                ),
                child: Icon(
                  Icons.point_of_sale_outlined,
                  color: scheme.onPrimaryContainer,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '现金应缴',
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onPrimaryContainer.withValues(
                          alpha: 0.75,
                        ),
                      ),
                    ),
                    Text(
                      '¥${Money.format(totals.cashExpected)}',
                      key: const ValueKey('retail_cash_expected'),
                      style: theme.textTheme.headlineMedium?.copyWith(
                        color: scheme.onPrimaryContainer,
                        fontWeight: FontWeight.w900,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ],
                ),
              ),
              Column(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  Text(
                    data.date,
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onPrimaryContainer.withValues(alpha: 0.75),
                    ),
                  ),
                  Text(
                    '${totals.saleCount} 卖 / ${totals.returnCount} 退',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onPrimaryContainer.withValues(alpha: 0.75),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
        const SizedBox(height: 14),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            _Metric(
              label: '销售笔数',
              value: '${totals.saleCount}',
              theme: theme,
              scheme: scheme,
            ),
            _Metric(
              label: '销售金额',
              value: '¥${Money.format(totals.salesAmount)}',
              theme: theme,
              scheme: scheme,
            ),
            _Metric(
              label: '退货笔数',
              value: '${totals.returnCount}',
              theme: theme,
              scheme: scheme,
            ),
            _Metric(
              label: '退货金额',
              value: '¥${Money.format(totals.returnAmount)}',
              theme: theme,
              scheme: scheme,
            ),
            _Metric(
              label: '净额',
              value: '¥${Money.format(totals.netAmount)}',
              theme: theme,
              scheme: scheme,
            ),
          ],
        ),
        const SizedBox(height: 18),
        Row(
          children: [
            Text('支付方式汇总', style: theme.textTheme.titleMedium),
            const SizedBox(width: 8),
            Text(
              data.warehouseId == null ? '全部仓库' : '指定仓库',
              style: theme.textTheme.labelSmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
        const SizedBox(height: 8),
        if (data.methods.isEmpty)
          Card(
            child: Padding(
              padding: const EdgeInsets.all(18),
              child: Row(
                children: [
                  Icon(
                    Icons.receipt_long_outlined,
                    color: scheme.onSurfaceVariant,
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Text(
                      '当日没有已审核的零售单据。',
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          )
        else
          for (final method in data.methods)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: _MethodCard(method: method, scheme: scheme, theme: theme),
            ),
      ],
    );
  }
}

class _MethodCard extends StatelessWidget {
  const _MethodCard({
    required this.method,
    required this.scheme,
    required this.theme,
  });

  final RetailPaymentMethodTotal method;
  final ColorScheme scheme;
  final ThemeData theme;

  @override
  Widget build(BuildContext context) {
    final color = RetailUi.paymentColor(method.paymentMethod, scheme);
    return Card(
      key: ValueKey('retail_method_${method.paymentMethod}'),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Container(
                  width: 34,
                  height: 34,
                  decoration: BoxDecoration(
                    color: color.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(10),
                  ),
                  child: Icon(
                    RetailUi.paymentIcon(method.paymentMethod),
                    size: 19,
                    color: color,
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    method.label,
                    style: theme.textTheme.titleSmall?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                Text(
                  '¥${Money.format(method.netAmount)}',
                  style: theme.textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w800,
                    color: color,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 6),
            Text(
              '销售 ${method.saleCount} 笔 · ¥${Money.format(method.salesAmount)}'
              '    退货 ${method.returnCount} 笔 · ¥${Money.format(method.returnAmount)}',
              style: theme.textTheme.labelSmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _Metric extends StatelessWidget {
  const _Metric({
    required this.label,
    required this.value,
    required this.theme,
    required this.scheme,
  });

  final String label;
  final String value;
  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 104,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            value,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w800,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
          const SizedBox(height: 2),
          Text(
            label,
            style: theme.textTheme.labelSmall?.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}
