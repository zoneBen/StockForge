import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/money.dart';
import '../../data/models/document.dart';
import '../../data/models/document_status.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import 'purchase_receipt_list_controller.dart';
import 'purchase_receipt_ui.dart';

/// Functional purchase receipt list. The document type is fixed in M1, so the
/// `/documents` shell entry opens this filtered list.
class PurchaseReceiptListPage extends ConsumerStatefulWidget {
  const PurchaseReceiptListPage({super.key});

  @override
  ConsumerState<PurchaseReceiptListPage> createState() =>
      _PurchaseReceiptListPageState();
}

class _PurchaseReceiptListPageState
    extends ConsumerState<PurchaseReceiptListPage> {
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
      ref.read(purchaseReceiptListControllerProvider.notifier).setQuery(value);
    });
  }

  @override
  Widget build(BuildContext context) {
    final canView = ref.watch(canProvider(Perm.purchaseReceiptView));
    if (!canView) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: const [
          SizedBox(
            height: 420,
            child: EmptyState(
              icon: Icons.lock_outline,
              title: '没有采购入库查看权限',
              message: '需要 purchasing.purchase_receipt.view。',
            ),
          ),
        ],
      );
    }

    final state = ref.watch(purchaseReceiptListControllerProvider);
    final controller = ref.read(purchaseReceiptListControllerProvider.notifier);
    final capabilities = ref.watch(capabilitiesProvider);
    final canCreate = capabilities?.can(Perm.purchaseReceiptCreate) ?? false;
    final totalPolicy = fieldPolicyOf(
      capabilities,
      PurchaseReceiptUi.policyResource,
      'total_amount',
    );

    return Column(
      children: [
        _FilterHeader(
          state: state,
          searchController: _search,
          onSearchChanged: _onSearchChanged,
          canCreate: canCreate,
          onStatusChanged: controller.setStatus,
          onRefresh: controller.refresh,
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: controller.refresh,
            child: _ListBody(
              state: state,
              totalPolicy: totalPolicy,
              canCreate: canCreate,
              onRetry: controller.refresh,
              onLoadMore: controller.loadMore,
            ),
          ),
        ),
      ],
    );
  }
}

class _FilterHeader extends StatelessWidget {
  const _FilterHeader({
    required this.state,
    required this.searchController,
    required this.onSearchChanged,
    required this.canCreate,
    required this.onStatusChanged,
    required this.onRefresh,
  });

  final PurchaseReceiptListState state;
  final TextEditingController searchController;
  final ValueChanged<String> onSearchChanged;
  final bool canCreate;
  final ValueChanged<String> onStatusChanged;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: TextField(
                  key: const ValueKey('receipt_search'),
                  controller: searchController,
                  textInputAction: TextInputAction.search,
                  onChanged: onSearchChanged,
                  decoration: InputDecoration(
                    hintText: '搜索单号 / 备注',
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
              ),
              if (canCreate) ...[
                const SizedBox(width: 8),
                IconButton.filled(
                  key: const ValueKey('new_receipt'),
                  tooltip: '新建采购入库',
                  onPressed: () => context.push('/documents/new'),
                  icon: const Icon(Icons.add),
                ),
              ],
            ],
          ),
          const SizedBox(height: 8),
          SizedBox(
            height: 38,
            child: ListView(
              scrollDirection: Axis.horizontal,
              children: [
                _StatusChip(
                  label: '全部',
                  status: '',
                  selected: state.status.isEmpty,
                  onTap: () => onStatusChanged(''),
                ),
                for (final status in DocumentStatus.purchaseReceiptStatuses)
                  _StatusChip(
                    label: DocumentStatus.label(status),
                    status: status,
                    selected: state.status == status,
                    onTap: () => onStatusChanged(status),
                  ),
              ],
            ),
          ),
          const SizedBox(height: 4),
          Row(
            children: [
              Text(
                '共 ${state.total} 单',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
              const Spacer(),
              TextButton.icon(
                onPressed: onRefresh,
                icon: const Icon(Icons.refresh, size: 16),
                label: const Text('刷新'),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _StatusChip extends StatelessWidget {
  const _StatusChip({
    required this.label,
    required this.status,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final String status;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(right: 8),
      child: FilterChip(
        key: ValueKey('status_filter_${status.isEmpty ? 'all' : status}'),
        label: Text(label),
        selected: selected,
        showCheckmark: false,
        onSelected: (_) => onTap(),
      ),
    );
  }
}

class _ListBody extends StatelessWidget {
  const _ListBody({
    required this.state,
    required this.totalPolicy,
    required this.canCreate,
    required this.onRetry,
    required this.onLoadMore,
  });

  final PurchaseReceiptListState state;
  final FieldPolicy totalPolicy;
  final bool canCreate;
  final Future<void> Function() onRetry;
  final Future<void> Function() onLoadMore;

  @override
  Widget build(BuildContext context) {
    if (state.items.isEmpty && state.loading) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          SizedBox(height: 180),
          Center(child: CircularProgressIndicator()),
        ],
      );
    }
    if (state.items.isEmpty && state.error != null) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          SizedBox(
            height: 380,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载单据',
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
        children: [
          SizedBox(
            height: 380,
            child: EmptyState(
              icon: Icons.receipt_long_outlined,
              title: '暂无采购入库单',
              message: canCreate ? '点击右上角 + 新建第一张采购入库。' : '当前筛选条件下没有单据。',
              actionLabel: canCreate ? '新建采购入库' : null,
              onAction: canCreate ? () => context.push('/documents/new') : null,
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
        return _ReceiptCard(item: state.items[index], totalPolicy: totalPolicy);
      },
    );
  }
}

class _ReceiptCard extends StatelessWidget {
  const _ReceiptCard({required this.item, required this.totalPolicy});

  final DocumentSummary item;
  final FieldPolicy totalPolicy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final accent = switch (item.status) {
      DocumentStatus.draft => scheme.onSurfaceVariant,
      DocumentStatus.submitted => scheme.tertiary,
      DocumentStatus.approved => scheme.primary,
      DocumentStatus.voided => scheme.error,
      _ => scheme.onSurfaceVariant,
    };

    return Card(
      key: ValueKey('receipt_${item.id}'),
      child: InkWell(
        onTap: () =>
            context.push('/documents/${Uri.encodeComponent(item.id)}/edit'),
        child: IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Container(width: 4, color: accent),
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(14, 12, 12, 12),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Expanded(
                            child: Text(
                              item.docNo.isEmpty ? '（未编号）' : item.docNo,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.titleSmall?.copyWith(
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                          _StatusPill(status: item.status),
                        ],
                      ),
                      const SizedBox(height: 5),
                      Row(
                        children: [
                          Icon(
                            Icons.local_shipping_outlined,
                            size: 15,
                            color: scheme.onSurfaceVariant,
                          ),
                          const SizedBox(width: 5),
                          Expanded(
                            child: Text(
                              item.partner?.name ?? '未指定供应商',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: scheme.onSurfaceVariant,
                              ),
                            ),
                          ),
                          Text(
                            item.docDate,
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: scheme.onSurfaceVariant,
                              fontFeatures: const [
                                FontFeature.tabularFigures(),
                              ],
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 7),
                      Row(
                        children: [
                          Text(
                            '数量 ${Money.formatQuantity(item.totalQty)}',
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                          ),
                          const Spacer(),
                          MoneyText(
                            item.totalAmount,
                            policy: totalPolicy,
                            symbol: '¥',
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: FontWeight.w800,
                              fontFeatures: const [
                                FontFeature.tabularFigures(),
                              ],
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
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _StatusPill extends StatelessWidget {
  const _StatusPill({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final color = switch (status) {
      DocumentStatus.draft => scheme.onSurfaceVariant,
      DocumentStatus.submitted => scheme.tertiary,
      DocumentStatus.approved => scheme.primary,
      DocumentStatus.voided => scheme.error,
      _ => scheme.onSurfaceVariant,
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        DocumentStatus.label(status),
        style: theme.textTheme.labelSmall?.copyWith(
          color: color,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
  }
}
