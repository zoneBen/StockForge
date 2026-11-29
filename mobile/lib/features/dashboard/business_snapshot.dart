import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/session_controller.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/dashboard.dart';
import '../../data/repositories/dashboard_repository.dart';
import '../../data/repositories/finance_repository.dart';
import 'dashboard_ui.dart';

/// M4-B business snapshot shown on the mobile workbench.
class BusinessSnapshot extends ConsumerStatefulWidget {
  const BusinessSnapshot({super.key});

  @override
  ConsumerState<BusinessSnapshot> createState() => _BusinessSnapshotState();
}

class _BusinessSnapshotState extends ConsumerState<BusinessSnapshot> {
  static const List<({String label, int days})> _ranges = [
    (label: '近 7 天', days: 7),
    (label: '近 14 天', days: 14),
    (label: '近 30 天', days: 30),
    (label: '本月', days: 0),
  ];

  int _rangeDays = 14;

  int get _activeDays => _rangeDays == 0 ? DateTime.now().day : _rangeDays;

  @override
  void initState() {
    super.initState();
    final session = ref.read(sessionControllerProvider);
    if (session.can(Perm.financeARAPView)) {
      // Monthly statements backfill from the previous month on the first app
      // open; the server endpoint is idempotent.
      unawaited(
        ref
            .read(financeRepositoryProvider)
            .ensurePartnerStatements()
            .then<void>((_) {})
            .catchError((Object _) {}),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final session = ref.watch(sessionControllerProvider);
    if (!session.can(Perm.reportingDashboardView)) {
      return const SizedBox.shrink();
    }
    final summary = ref.watch(dashboardSummaryProvider(_activeDays));
    final todos = ref.watch(dashboardTodosProvider);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Expanded(
              child: _SectionHeader(
                title: '经营快照',
                caption: _periodCaption(summary.asData?.value),
              ),
            ),
            IconButton(
              tooltip: '刷新看板',
              onPressed: () {
                ref.invalidate(dashboardSummaryProvider(_activeDays));
                ref.invalidate(dashboardTodosProvider);
              },
              icon: const Icon(Icons.refresh, size: 20),
            ),
          ],
        ),
        const SizedBox(height: 6),
        Wrap(
          spacing: 8,
          children: [
            for (final range in _ranges)
              ChoiceChip(
                label: Text(range.label),
                selected: _rangeDays == range.days,
                onSelected: (_) {
                  setState(() => _rangeDays = range.days);
                },
              ),
          ],
        ),
        const SizedBox(height: 10),
        summary.when(
          loading: () => const _SnapshotLoading(),
          error: (error, _) => _SnapshotError(
            message: error.toString(),
            onRetry: () =>
                ref.invalidate(dashboardSummaryProvider(_activeDays)),
          ),
          data: (data) => _MetricStrip(metrics: buildSnapshotMetrics(data)),
        ),
        const SizedBox(height: 16),
        todos.when(
          loading: () => const SizedBox.shrink(),
          error: (error, _) => _SnapshotError(
            message: error.toString(),
            onRetry: () => ref.invalidate(dashboardTodosProvider),
          ),
          data: (data) =>
              _TodoPreview(todos: data, onOpenAll: () => context.go('/todos')),
        ),
        const SizedBox(height: 6),
        Text(
          '金额与待办均由服务端按权限与数据范围计算',
          style: theme.textTheme.labelSmall?.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}

String _periodCaption(DashboardSummary? summary) {
  if (summary == null) {
    return '读取中…';
  }
  return '${summary.period.from} — ${summary.period.to}';
}

class _SectionHeader extends StatelessWidget {
  const _SectionHeader({required this.title, required this.caption});

  final String title;
  final String caption;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.baseline,
      textBaseline: TextBaseline.alphabetic,
      children: [
        Text(
          title,
          style: theme.textTheme.titleMedium?.copyWith(
            fontWeight: FontWeight.w700,
            letterSpacing: -0.2,
          ),
        ),
        const SizedBox(width: 10),
        Expanded(
          child: Text(
            caption,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.labelSmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      ],
    );
  }
}

class _MetricStrip extends StatelessWidget {
  const _MetricStrip({required this.metrics});

  final List<SnapshotMetric> metrics;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 116,
      child: ListView.separated(
        scrollDirection: Axis.horizontal,
        itemCount: metrics.length,
        separatorBuilder: (_, _) => const SizedBox(width: 10),
        itemBuilder: (context, index) => _MetricCard(metric: metrics[index]),
      ),
    );
  }
}

class _MetricCard extends StatelessWidget {
  const _MetricCard({required this.metric});

  final SnapshotMetric metric;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final accent = metricColor(metric.tone, scheme);
    final route = metric.route;
    return Card(
      elevation: 0,
      color: scheme.surface,
      margin: EdgeInsets.zero,
      clipBehavior: Clip.antiAlias,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(18),
        side: BorderSide(
          color: metric.locked
              ? scheme.outlineVariant.withValues(alpha: 0.5)
              : accent.withValues(alpha: 0.35),
        ),
      ),
      child: InkWell(
        key: ValueKey('snapshot_metric_${metric.tone}'),
        onTap: route == null ? null : () => context.push(route),
        child: SizedBox(
          width: 150,
          child: Padding(
            padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      width: 7,
                      height: 7,
                      decoration: BoxDecoration(
                        color: accent,
                        shape: BoxShape.circle,
                      ),
                    ),
                    const SizedBox(width: 7),
                    Expanded(
                      child: Text(
                        metric.label,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    ),
                    if (route != null)
                      Icon(
                        Icons.chevron_right,
                        size: 15,
                        color: scheme.outline,
                      ),
                  ],
                ),
                const Spacer(),
                Text(
                  metric.value,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.titleLarge?.copyWith(
                    fontWeight: FontWeight.w700,
                    color: metric.locked
                        ? scheme.onSurfaceVariant
                        : scheme.onSurface,
                    letterSpacing: -0.4,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  metric.detail,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _TodoPreview extends StatelessWidget {
  const _TodoPreview({required this.todos, required this.onOpenAll});

  final DashboardTodos todos;
  final VoidCallback onOpenAll;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final open = todos.items.where((item) => item.count > 0).toList();
    final visible = open.take(4).toList(growable: false);
    return Card(
      clipBehavior: Clip.antiAlias,
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 8, 4),
            child: Row(
              children: [
                Icon(Icons.task_alt_outlined, size: 18, color: scheme.primary),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    open.isEmpty ? '待办已清零' : '${open.length} 类待办',
                    style: theme.textTheme.titleSmall?.copyWith(
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                TextButton(onPressed: onOpenAll, child: const Text('全部')),
              ],
            ),
          ),
          if (visible.isEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 16, 16),
              child: Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  '当前没有待审核、库存预警或逾期事项。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ),
            )
          else
            for (final todo in visible)
              InkWell(
                onTap: () => context.go(todoRoute(todo)),
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(16, 9, 16, 9),
                  child: Row(
                    children: [
                      Container(
                        width: 8,
                        height: 8,
                        decoration: BoxDecoration(
                          color: severityColor(todo.severity, scheme),
                          shape: BoxShape.circle,
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              todo.title,
                              style: theme.textTheme.bodyMedium?.copyWith(
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                            if (todo.amount != null)
                              Text(
                                formatSnapshotMoney(todo.amount),
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: scheme.onSurfaceVariant,
                                ),
                              ),
                          ],
                        ),
                      ),
                      Text(
                        '${todo.count}',
                        style: theme.textTheme.titleMedium?.copyWith(
                          fontWeight: FontWeight.w700,
                          color: todo.count == 0
                              ? scheme.onSurfaceVariant
                              : scheme.onSurface,
                        ),
                      ),
                      const SizedBox(width: 4),
                      Icon(
                        Icons.chevron_right,
                        size: 18,
                        color: scheme.onSurfaceVariant,
                      ),
                    ],
                  ),
                ),
              ),
        ],
      ),
    );
  }
}

class _SnapshotLoading extends StatelessWidget {
  const _SnapshotLoading();

  @override
  Widget build(BuildContext context) {
    return const SizedBox(
      height: 116,
      child: Card(
        child: Center(child: CircularProgressIndicator(strokeWidth: 2)),
      ),
    );
  }
}

class _SnapshotError extends StatelessWidget {
  const _SnapshotError({required this.message, required this.onRetry});

  final String message;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.fromLTRB(14, 12, 8, 12),
      decoration: BoxDecoration(
        color: scheme.errorContainer.withValues(alpha: 0.5),
        borderRadius: BorderRadius.circular(16),
      ),
      child: Row(
        children: [
          Icon(Icons.cloud_off_outlined, size: 18, color: scheme.error),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              message,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: Theme.of(
                context,
              ).textTheme.bodySmall?.copyWith(color: scheme.onErrorContainer),
            ),
          ),
          TextButton(onPressed: onRetry, child: const Text('重试')),
        ],
      ),
    );
  }
}

Color metricColor(String tone, ColorScheme scheme) {
  return switch (tone) {
    'sales' => scheme.primary,
    'purchase' => scheme.tertiary,
    'receivable' => scheme.error,
    'stock' => const Color(0xFFC9861A),
    'workorder' => const Color(0xFF3C6E91),
    'cash' => const Color(0xFF4F7A4A),
    _ => scheme.outline,
  };
}

Color severityColor(String severity, ColorScheme scheme) {
  return switch (severity) {
    'danger' => scheme.error,
    'warning' => const Color(0xFFC9861A),
    _ => scheme.tertiary,
  };
}
