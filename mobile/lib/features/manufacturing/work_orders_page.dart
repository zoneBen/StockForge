import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/manufacturing.dart';
import '../../data/repositories/manufacturing_repository.dart';
import '../../shared/widgets/empty_state.dart';

/// Work-order list for production staff and warehouse users.
class WorkOrdersPage extends ConsumerStatefulWidget {
  const WorkOrdersPage({super.key});

  @override
  ConsumerState<WorkOrdersPage> createState() => _WorkOrdersPageState();
}

class _WorkOrdersPageState extends ConsumerState<WorkOrdersPage> {
  String _status = '';
  List<WorkOrderSummary> _items = const <WorkOrderSummary>[];
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final items = await ref
          .read(manufacturingRepositoryProvider)
          .listWorkOrders(status: _status.isEmpty ? null : _status);
      if (!mounted) return;
      setState(() => _items = items);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _error = error.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final capabilities = ref.watch(capabilitiesProvider);
    final canView = capabilities?.can(Perm.manufacturingWorkOrderView) ?? false;
    if (!canView) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: const [
          SizedBox(
            height: 420,
            child: EmptyState(
              icon: Icons.lock_outline,
              title: '没有工作单权限',
              message: '需要 manufacturing.work_order.view。',
            ),
          ),
        ],
      );
    }

    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Column(
      children: [
        Container(
          padding: const EdgeInsets.fromLTRB(12, 6, 12, 6),
          decoration: BoxDecoration(
            color: scheme.surfaceContainerLowest,
            border: Border(bottom: BorderSide(color: scheme.outlineVariant)),
          ),
          child: SizedBox(
            height: 38,
            child: ListView(
              scrollDirection: Axis.horizontal,
              children: [
                _statusChip('', '全部'),
                for (final status in WorkOrderStatuses.all)
                  _statusChip(status, WorkOrderStatuses.label(status)),
              ],
            ),
          ),
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: _load,
            child: _loading && _items.isEmpty
                ? ListView(
                    children: const [
                      SizedBox(
                        height: 360,
                        child: Center(child: CircularProgressIndicator()),
                      ),
                    ],
                  )
                : _error != null && _items.isEmpty
                ? ListView(
                    padding: const EdgeInsets.all(16),
                    children: [
                      SizedBox(
                        height: 400,
                        child: EmptyState(
                          icon: Icons.cloud_off_outlined,
                          title: '工作单加载失败',
                          message: _error!,
                          actionLabel: '重新加载',
                          onAction: _load,
                        ),
                      ),
                    ],
                  )
                : _items.isEmpty
                ? ListView(
                    padding: const EdgeInsets.all(16),
                    children: const [
                      SizedBox(
                        height: 400,
                        child: EmptyState(
                          icon: Icons.precision_manufacturing_outlined,
                          title: '当前筛选没有工作单',
                          message: '工作单在桌面端或销售订单中创建，下达后可领料与报工。',
                        ),
                      ),
                    ],
                  )
                : ListView.separated(
                    padding: const EdgeInsets.fromLTRB(16, 12, 16, 28),
                    itemCount: _items.length,
                    separatorBuilder: (_, _) => const SizedBox(height: 8),
                    itemBuilder: (context, index) =>
                        _WorkOrderCard(order: _items[index], onChanged: _load),
                  ),
          ),
        ),
      ],
    );
  }

  Widget _statusChip(String value, String label) {
    return Padding(
      padding: const EdgeInsets.only(right: 7),
      child: ChoiceChip(
        key: ValueKey('wo_status_${value.isEmpty ? 'all' : value}'),
        label: Text(label),
        selected: _status == value,
        showCheckmark: false,
        onSelected: (_) {
          if (_status == value) return;
          setState(() => _status = value);
          _load();
        },
      ),
    );
  }
}

class _WorkOrderCard extends ConsumerWidget {
  const _WorkOrderCard({required this.order, required this.onChanged});

  final WorkOrderSummary order;
  final Future<void> Function() onChanged;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final percent = _percent(order.completedQty, order.plannedQty);
    return Card(
      key: ValueKey('wo_${order.id}'),
      child: InkWell(
        onTap: () async {
          await context.push('/manufacturing/work-orders/${order.id}');
          await onChanged();
        },
        borderRadius: BorderRadius.circular(14),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 12, 12, 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          order.docNo,
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontFamily: 'monospace',
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          '${order.productCode} · ${order.productName}',
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                      ],
                    ),
                  ),
                  _StatusBadge(status: order.status),
                ],
              ),
              const SizedBox(height: 10),
              ClipRRect(
                borderRadius: BorderRadius.circular(99),
                child: LinearProgressIndicator(
                  value: percent,
                  minHeight: 5,
                  backgroundColor: scheme.surfaceContainerHigh,
                ),
              ),
              const SizedBox(height: 7),
              Row(
                children: [
                  Text(
                    '${order.completedQty} / ${order.plannedQty}',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                      fontFamily: 'monospace',
                    ),
                  ),
                  const Spacer(),
                  if (order.bomVersion.isNotEmpty)
                    Text(
                      'BOM ${order.bomVersion}',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  if (order.plannedEnd != null) ...[
                    const SizedBox(width: 10),
                    Text(
                      order.plannedEnd!,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }

  double _percent(String completed, String planned) {
    final plannedValue = double.tryParse(planned);
    final completedValue = double.tryParse(completed);
    if (plannedValue == null || plannedValue <= 0 || completedValue == null) {
      return 0;
    }
    return (completedValue / plannedValue).clamp(0, 1).toDouble();
  }
}

class _StatusBadge extends StatelessWidget {
  const _StatusBadge({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final (background, foreground) = switch (status) {
      WorkOrderStatuses.inProgress => (
        scheme.tertiaryContainer,
        scheme.onTertiaryContainer,
      ),
      WorkOrderStatuses.released => (
        scheme.secondaryContainer,
        scheme.onSecondaryContainer,
      ),
      WorkOrderStatuses.completed => (
        scheme.primaryContainer,
        scheme.onPrimaryContainer,
      ),
      WorkOrderStatuses.closed => (
        scheme.surfaceContainerHigh,
        scheme.onSurfaceVariant,
      ),
      _ => (scheme.surfaceContainerHigh, scheme.onSurfaceVariant),
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 4),
      decoration: BoxDecoration(
        color: background,
        borderRadius: BorderRadius.circular(99),
      ),
      child: Text(
        WorkOrderStatuses.label(status),
        style: Theme.of(context).textTheme.labelSmall?.copyWith(
          color: foreground,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
  }
}
