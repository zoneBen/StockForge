import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../data/models/capabilities.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import '../masterdata/pickers.dart';
import 'dashboard_drilldown_controller.dart';

/// Generic dashboard KPI drill-down page shared by all six detail routes.
class DashboardDrilldownPage extends ConsumerStatefulWidget {
  const DashboardDrilldownPage({
    super.key,
    required this.kind,
    this.from,
    this.to,
    this.warehouseId,
  });

  final DashboardDrilldownKind kind;
  final String? from;
  final String? to;
  final String? warehouseId;

  @override
  ConsumerState<DashboardDrilldownPage> createState() =>
      _DashboardDrilldownPageState();
}

class _DashboardDrilldownPageState
    extends ConsumerState<DashboardDrilldownPage> {
  late final DashboardDrilldownArgs _args = DashboardDrilldownArgs(
    kind: widget.kind,
    from: widget.from,
    to: widget.to,
    warehouseId: widget.warehouseId,
  );
  late final provider = dashboardDrilldownControllerProvider(_args);
  final TextEditingController _search = TextEditingController();
  Timer? _debounce;

  @override
  void dispose() {
    _debounce?.cancel();
    _search.dispose();
    super.dispose();
  }

  void _onSearchChanged(String value) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 320), () {
      if (!mounted) return;
      ref.read(provider.notifier).setQuery(value);
    });
  }

  @override
  Widget build(BuildContext context) {
    final capabilities = ref.watch(capabilitiesProvider);
    final canView = capabilities?.can(widget.kind.permission) ?? false;
    if (!canView) {
      return EmptyState(
        icon: Icons.lock_outline,
        title: '没有${widget.kind.title}查看权限',
        message: '需要 ${widget.kind.permission}。',
      );
    }

    final state = ref.watch(provider);
    final controller = ref.read(provider.notifier);
    return Column(
      children: [
        _DrilldownHeader(
          state: state,
          searchController: _search,
          onSearchChanged: _onSearchChanged,
          onRefresh: controller.refresh,
          onPickWarehouse: () async {
            final warehouse = await pickWarehouse(context, ref);
            if (warehouse == null) return;
            await controller.setWarehouse(warehouse.id, name: warehouse.name);
          },
          onClearWarehouse: () => controller.setWarehouse(null),
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: controller.refresh,
            child: _DrilldownBody(
              state: state,
              capabilities: capabilities,
              onRetry: controller.refresh,
              onLoadMore: controller.loadMore,
              onOpen: (entry) {
                final route = entry.route;
                if (route == null) return;
                final permission = entry.routePermission;
                if (permission != null &&
                    !(capabilities?.can(permission) ?? false)) {
                  ScaffoldMessenger.of(
                    context,
                  ).showSnackBar(const SnackBar(content: Text('没有查看源单据的权限')));
                  return;
                }
                unawaited(context.push(route));
              },
            ),
          ),
        ),
      ],
    );
  }
}

class _DrilldownHeader extends StatelessWidget {
  const _DrilldownHeader({
    required this.state,
    required this.searchController,
    required this.onSearchChanged,
    required this.onRefresh,
    required this.onPickWarehouse,
    required this.onClearWarehouse,
  });

  final DashboardDrilldownState state;
  final TextEditingController searchController;
  final ValueChanged<String> onSearchChanged;
  final Future<void> Function() onRefresh;
  final VoidCallback onPickWarehouse;
  final VoidCallback onClearWarehouse;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final kind = state.kind;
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
                      kind.title,
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      state.caption.isEmpty ? '按当前权限与数据范围' : state.caption,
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
          if (kind.supportsSearch) ...[
            const SizedBox(height: 8),
            TextField(
              key: const ValueKey('dashboard_drilldown_search'),
              controller: searchController,
              textInputAction: TextInputAction.search,
              onChanged: onSearchChanged,
              decoration: InputDecoration(
                hintText: kind.searchHint,
                prefixIcon: const Icon(Icons.search),
                suffixIcon: state.loading
                    ? const Padding(
                        padding: EdgeInsets.all(14),
                        child: SizedBox(
                          width: 18,
                          height: 18,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        ),
                      )
                    : null,
              ),
            ),
          ],
          if (kind == DashboardDrilldownKind.stockAlerts) ...[
            const SizedBox(height: 8),
            Row(
              children: [
                ActionChip(
                  key: const ValueKey('dashboard_stock_warehouse'),
                  avatar: const Icon(Icons.warehouse_outlined, size: 16),
                  label: Text(
                    state.warehouseName ??
                        (state.warehouseId == null ? '全部仓库' : '已选仓库'),
                  ),
                  onPressed: onPickWarehouse,
                ),
                if (state.warehouseId != null)
                  IconButton(
                    tooltip: '清除仓库筛选',
                    onPressed: onClearWarehouse,
                    icon: const Icon(Icons.close, size: 18),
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
        ],
      ),
    );
  }
}

class _DrilldownBody extends StatelessWidget {
  const _DrilldownBody({
    required this.state,
    required this.capabilities,
    required this.onRetry,
    required this.onLoadMore,
    required this.onOpen,
  });

  final DashboardDrilldownState state;
  final Capabilities? capabilities;
  final Future<void> Function() onRetry;
  final Future<void> Function() onLoadMore;
  final ValueChanged<DrilldownEntry> onOpen;

  @override
  Widget build(BuildContext context) {
    if (state.kind == DashboardDrilldownKind.stockAlerts) {
      return _buildStockBody(context);
    }
    if (state.entries.isEmpty && state.loading) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          SizedBox(height: 180),
          Center(child: CircularProgressIndicator()),
        ],
      );
    }
    if (state.entries.isEmpty && state.error != null) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          SizedBox(
            height: 380,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载${state.kind.title}',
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
    if (state.entries.isEmpty) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          SizedBox(
            height: 380,
            child: EmptyState(
              icon: Icons.inbox_outlined,
              title: state.kind.emptyMessage,
              message: '可调整搜索条件或期间后重试。',
            ),
          ),
        ],
      );
    }

    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(12, 2, 12, 20),
      children: [
        if (state.metrics.isNotEmpty) ...[
          _MetricGrid(metrics: state.metrics),
          const SizedBox(height: 10),
        ],
        for (final entry in state.entries) ...[
          _EntryCard(
            entry: entry,
            canOpen:
                entry.route != null &&
                (entry.routePermission == null ||
                    (capabilities?.can(entry.routePermission!) ?? false)),
            onTap: () => onOpen(entry),
          ),
          const SizedBox(height: 8),
        ],
        if (state.hasMore)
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
                  : Text('加载更多（${state.entries.length}/${state.total}）'),
            ),
          ),
        if (!state.kind.isCash)
          Padding(
            padding: const EdgeInsets.only(top: 6),
            child: Text(
              '共 ${state.total} 条 · 金额与范围由服务端计算',
              style: Theme.of(context).textTheme.labelSmall?.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),
      ],
    );
  }

  Widget _buildStockBody(BuildContext context) {
    // The shortage header only appears while loading, on error, or when there
    // is at least one positive shortage row. An empty result hides the whole
    // section instead of leaving an empty header/table behind.
    final showShortage =
        state.shortageVisible &&
        (state.shortageLoading ||
            state.shortageError != null ||
            state.shortageEntries.isNotEmpty);
    final stockSettledEmpty =
        state.entries.isEmpty && !state.loading && state.error == null;
    final bothEmpty =
        state.shortageVisible &&
        !state.shortageLoading &&
        state.shortageError == null &&
        state.shortageEntries.isEmpty &&
        stockSettledEmpty;

    return ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(12, 2, 12, 20),
      children: [
        if (bothEmpty)
          const _InlineEmpty(text: '当前没有工单缺料，也没有低于安全库存的商品。')
        else ...[
          if (showShortage) ...[
            _SectionHeader(
              key: const ValueKey('dashboard_shortage_header'),
              icon: Icons.warning_amber_rounded,
              title: '工单缺料分析',
              summary: '共 ${state.shortageTotal} 种物料缺料',
              tone: 'danger',
            ),
            const SizedBox(height: 8),
            ..._shortageContent(context),
            const SizedBox(height: 14),
          ],
          _SectionHeader(
            key: const ValueKey('dashboard_safety_stock_header'),
            icon: Icons.inventory_2_outlined,
            title: '安全库存预警',
            summary: state.loading && state.entries.isEmpty
                ? '读取中…'
                : '共 ${state.total} 个预警商品',
            tone: 'warning',
          ),
          const SizedBox(height: 8),
          ..._stockContent(context),
          if (state.entries.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Text(
                '共 ${state.total} 条 · 金额与范围由服务端计算',
                style: Theme.of(context).textTheme.labelSmall?.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ),
        ],
      ],
    );
  }

  List<Widget> _shortageContent(BuildContext context) {
    if (state.shortageLoading) {
      return const <Widget>[_InlineLoading(label: '正在读取工单缺料…')];
    }
    if (state.shortageError != null) {
      return <Widget>[
        _InlineNotice(
          title: '缺料分析加载失败',
          message: state.shortageError!,
          onRetry: onRetry,
        ),
      ];
    }
    if (state.shortageEntries.isEmpty) {
      return const <Widget>[_InlineEmpty(text: '暂无缺料')];
    }
    return <Widget>[
      for (final entry in state.shortageEntries) ...[
        _EntryCard(
          entry: entry,
          canOpen:
              entry.route != null &&
              (entry.routePermission == null ||
                  (capabilities?.can(entry.routePermission!) ?? false)),
          onTap: () => onOpen(entry),
        ),
        const SizedBox(height: 8),
      ],
    ];
  }

  List<Widget> _stockContent(BuildContext context) {
    if (state.entries.isEmpty && state.loading) {
      return const <Widget>[_InlineLoading(label: '正在读取库存预警…')];
    }
    if (state.entries.isEmpty && state.error != null) {
      return <Widget>[
        _InlineNotice(
          title: '无法加载${state.kind.title}',
          message: state.traceId == null
              ? state.error!
              : '${state.error!}\nTrace: ${state.traceId}',
          onRetry: onRetry,
        ),
      ];
    }
    if (state.entries.isEmpty) {
      return <Widget>[_InlineEmpty(text: state.kind.emptyMessage)];
    }
    return <Widget>[
      if (state.metrics.isNotEmpty) ...[
        _MetricGrid(metrics: state.metrics),
        const SizedBox(height: 10),
      ],
      for (final entry in state.entries) ...[
        _EntryCard(
          entry: entry,
          canOpen:
              entry.route != null &&
              (entry.routePermission == null ||
                  (capabilities?.can(entry.routePermission!) ?? false)),
          onTap: () => onOpen(entry),
        ),
        const SizedBox(height: 8),
      ],
      if (state.hasMore)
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
                : Text('加载更多（${state.entries.length}/${state.total}）'),
          ),
        ),
    ];
  }
}

class _SectionHeader extends StatelessWidget {
  const _SectionHeader({
    super.key,
    required this.icon,
    required this.title,
    required this.summary,
    required this.tone,
  });

  final IconData icon;
  final String title;
  final String summary;
  final String tone;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final color = _toneColor(tone, scheme);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: color.withValues(alpha: 0.28)),
      ),
      child: Row(
        children: [
          Icon(icon, size: 18, color: color),
          const SizedBox(width: 7),
          Text(
            title,
            style: theme.textTheme.titleSmall?.copyWith(
              fontWeight: FontWeight.w800,
              color: color,
            ),
          ),
          const Spacer(),
          Text(
            summary,
            style: theme.textTheme.labelSmall?.copyWith(
              color: scheme.onSurfaceVariant,
              fontWeight: FontWeight.w700,
            ),
          ),
        ],
      ),
    );
  }
}

class _InlineLoading extends StatelessWidget {
  const _InlineLoading({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 22),
      child: Column(
        children: [
          const SizedBox(
            width: 20,
            height: 20,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
          const SizedBox(height: 8),
          Text(
            label,
            style: theme.textTheme.labelSmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

class _InlineEmpty extends StatelessWidget {
  const _InlineEmpty({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 18),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest.withValues(alpha: 0.4),
        borderRadius: BorderRadius.circular(14),
      ),
      child: Text(
        text,
        textAlign: TextAlign.center,
        style: theme.textTheme.bodySmall?.copyWith(
          color: theme.colorScheme.onSurfaceVariant,
        ),
      ),
    );
  }
}

class _InlineNotice extends StatelessWidget {
  const _InlineNotice({
    required this.title,
    required this.message,
    required this.onRetry,
  });

  final String title;
  final String message;
  final Future<void> Function() onRetry;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: scheme.errorContainer.withValues(alpha: 0.35),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: scheme.error.withValues(alpha: 0.3)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.cloud_off_outlined, size: 18, color: scheme.error),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: theme.textTheme.labelLarge?.copyWith(
                    fontWeight: FontWeight.w700,
                    color: scheme.error,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  message,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          TextButton(onPressed: () => onRetry(), child: const Text('重试')),
        ],
      ),
    );
  }
}

class _MetricGrid extends StatelessWidget {
  const _MetricGrid({required this.metrics});

  final List<DrilldownMetric> metrics;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        for (final metric in metrics)
          Container(
            constraints: const BoxConstraints(minWidth: 104),
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
            decoration: BoxDecoration(
              color: scheme.surface,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: scheme.outlineVariant),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  metric.label,
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 3),
                _MetricValue(metric: metric),
              ],
            ),
          ),
      ],
    );
  }
}

class _MetricValue extends StatelessWidget {
  const _MetricValue({required this.metric});

  final DrilldownMetric metric;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final color = _toneColor(metric.tone, theme.colorScheme);
    final style = theme.textTheme.titleMedium?.copyWith(
      fontWeight: FontWeight.w800,
      color: color,
      fontFeatures: const [FontFeature.tabularFigures()],
    );
    if (metric.isMoney) {
      if (metric.value.isEmpty) {
        return Text('—', style: style);
      }
      return MoneyText(metric.value, symbol: '¥', style: style);
    }
    return Text(metric.value.isEmpty ? '—' : metric.value, style: style);
  }
}

class _EntryCard extends StatelessWidget {
  const _EntryCard({
    required this.entry,
    required this.canOpen,
    required this.onTap,
  });

  final DrilldownEntry entry;
  final bool canOpen;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      key: ValueKey('dashboard_drilldown_${entry.key}'),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: canOpen ? onTap : null,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 11, 10, 11),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            entry.title,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                        if (entry.badge != null) ...[
                          const SizedBox(width: 6),
                          _EntryBadge(
                            label: entry.badge!,
                            tone: entry.badgeTone,
                          ),
                        ],
                      ],
                    ),
                    if (entry.subtitle.isNotEmpty) ...[
                      const SizedBox(height: 3),
                      Text(
                        entry.subtitle,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                    if (entry.meta.isNotEmpty) ...[
                      const SizedBox(height: 2),
                      Text(
                        entry.meta,
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              const SizedBox(width: 8),
              Column(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  if (entry.amount != null && entry.amount!.isNotEmpty)
                    MoneyText(
                      entry.amount,
                      symbol: '¥',
                      style: theme.textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w800,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  if (entry.trailing != null) ...[
                    const SizedBox(height: 3),
                    Text(
                      entry.trailing!,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: entry.badgeTone == 'danger'
                            ? scheme.error
                            : scheme.onSurfaceVariant,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ],
                ],
              ),
              if (canOpen) ...[
                const SizedBox(width: 2),
                Icon(Icons.chevron_right, size: 18, color: scheme.outline),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _EntryBadge extends StatelessWidget {
  const _EntryBadge({required this.label, required this.tone});

  final String label;
  final String tone;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final color = _toneColor(tone, theme.colorScheme);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        label,
        style: theme.textTheme.labelSmall?.copyWith(
          color: color,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
  }
}

Color _toneColor(String tone, ColorScheme scheme) {
  return switch (tone) {
    'primary' => scheme.primary,
    'danger' => scheme.error,
    'warning' => const Color(0xFFC9861A),
    _ => scheme.onSurface,
  };
}
