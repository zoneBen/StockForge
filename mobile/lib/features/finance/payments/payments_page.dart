import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../core/auth/capabilities_provider.dart';
import '../../../core/permissions/capabilities.dart';
import '../../../core/permissions/permissions.dart';
import '../../../data/models/capabilities.dart';
import '../../../data/models/finance.dart';
import '../../../shared/widgets/empty_state.dart';
import '../../../shared/widgets/money_text.dart';
import '../finance_ui.dart';
import 'payments_controller.dart';

/// 收付款 list with 收款 / 付款 / 转账 tabs and status/search filters.
class PaymentsPage extends ConsumerStatefulWidget {
  const PaymentsPage({super.key});

  @override
  ConsumerState<PaymentsPage> createState() => _PaymentsPageState();
}

class _PaymentsPageState extends ConsumerState<PaymentsPage> {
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
      ref.read(paymentsControllerProvider.notifier).setQuery(value);
    });
  }

  bool _canCreate(Capabilities? capabilities, String type) {
    if (capabilities == null) return false;
    return capabilities.can(
      type == FinanceTypes.transfer
          ? Perm.financeTransferCreate
          : Perm.financePaymentCreate,
    );
  }

  Future<void> _openCreate(String type) async {
    await context.push('/finance/payments/new?type=$type');
    if (mounted) {
      await ref.read(paymentsControllerProvider.notifier).refresh();
    }
  }

  Future<void> _openDetail(String id) async {
    await context.push('/finance/payments/$id/edit');
    if (mounted) {
      await ref.read(paymentsControllerProvider.notifier).refresh();
    }
  }

  @override
  Widget build(BuildContext context) {
    final canView = ref.watch(canProvider(Perm.financePaymentView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有收付款查看权限',
        message: '需要 finance.payment.view。',
      );
    }
    final state = ref.watch(paymentsControllerProvider);
    final controller = ref.read(paymentsControllerProvider.notifier);
    final capabilities = ref.watch(capabilitiesProvider);
    final canCreate = _canCreate(capabilities, state.paymentType);
    final amountPolicy = fieldPolicyOf(
      capabilities,
      FinanceUi.paymentPolicy,
      'amount',
    );

    return Column(
      children: [
        _PaymentsHeader(
          state: state,
          searchController: _search,
          canCreate: canCreate,
          onSearchChanged: _onSearchChanged,
          onTypeChanged: controller.setType,
          onStatusChanged: controller.setStatus,
          onRefresh: controller.refresh,
          onCreate: () => _openCreate(state.paymentType),
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: controller.refresh,
            child: _PaymentsBody(
              state: state,
              amountPolicy: amountPolicy,
              canCreate: canCreate,
              onRetry: controller.refresh,
              onLoadMore: controller.loadMore,
              onOpen: _openDetail,
              onCreate: () => _openCreate(state.paymentType),
            ),
          ),
        ),
      ],
    );
  }
}

class _PaymentsHeader extends StatelessWidget {
  const _PaymentsHeader({
    required this.state,
    required this.searchController,
    required this.canCreate,
    required this.onSearchChanged,
    required this.onTypeChanged,
    required this.onStatusChanged,
    required this.onRefresh,
    required this.onCreate,
  });

  final PaymentsState state;
  final TextEditingController searchController;
  final bool canCreate;
  final ValueChanged<String> onSearchChanged;
  final ValueChanged<String> onTypeChanged;
  final ValueChanged<String> onStatusChanged;
  final Future<void> Function() onRefresh;
  final VoidCallback onCreate;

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
                child: TextField(
                  key: const ValueKey('payment_search'),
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
                  key: const ValueKey('payment_new'),
                  tooltip: '新建${FinanceTypes.label(state.paymentType)}',
                  onPressed: onCreate,
                  icon: const Icon(Icons.add),
                ),
              ],
            ],
          ),
          const SizedBox(height: 8),
          SegmentedButton<String>(
            key: const ValueKey('payment_type_tabs'),
            segments: [
              for (final type in FinanceTypes.all)
                ButtonSegment<String>(
                  value: type,
                  label: Text(FinanceTypes.label(type)),
                  icon: Icon(FinanceUi.paymentIcon(type), size: 16),
                ),
            ],
            selected: <String>{state.paymentType},
            showSelectedIcon: false,
            onSelectionChanged: (selection) {
              if (selection.isNotEmpty) onTypeChanged(selection.first);
            },
          ),
          const SizedBox(height: 8),
          SizedBox(
            height: 38,
            child: ListView(
              scrollDirection: Axis.horizontal,
              children: [
                _StatusChip(
                  label: '全部',
                  selected: state.status.isEmpty,
                  onTap: () => onStatusChanged(''),
                ),
                for (final status in FinanceStatuses.all)
                  _StatusChip(
                    label: FinanceStatuses.label(status),
                    selected: state.status == status,
                    onTap: () => onStatusChanged(status),
                  ),
              ],
            ),
          ),
          const SizedBox(height: 2),
          Row(
            children: [
              Text(
                '共 ${state.total} 单 · ${FinanceTypes.label(state.paymentType)}',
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
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(right: 8),
      child: FilterChip(
        label: Text(label),
        selected: selected,
        showCheckmark: false,
        onSelected: (_) => onTap(),
      ),
    );
  }
}

class _PaymentsBody extends StatelessWidget {
  const _PaymentsBody({
    required this.state,
    required this.amountPolicy,
    required this.canCreate,
    required this.onRetry,
    required this.onLoadMore,
    required this.onOpen,
    required this.onCreate,
  });

  final PaymentsState state;
  final FieldPolicy amountPolicy;
  final bool canCreate;
  final Future<void> Function() onRetry;
  final Future<void> Function() onLoadMore;
  final ValueChanged<String> onOpen;
  final VoidCallback onCreate;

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
              title: '无法加载收付款',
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
            height: 360,
            child: EmptyState(
              icon: Icons.payments_outlined,
              title: '暂无${FinanceTypes.label(state.paymentType)}单据',
              message: canCreate ? '点击右上角 + 新建第一张单据。' : '当前筛选条件下没有单据。',
              actionLabel: canCreate ? '新建单据' : null,
              onAction: canCreate ? onCreate : null,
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
        final item = state.items[index];
        return _PaymentCard(
          item: item,
          amountPolicy: amountPolicy,
          onTap: () => onOpen(item.id),
        );
      },
    );
  }
}

class _PaymentCard extends StatelessWidget {
  const _PaymentCard({
    required this.item,
    required this.amountPolicy,
    required this.onTap,
  });

  final FinancePaymentSummary item;
  final FieldPolicy amountPolicy;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final statusColor = FinanceUi.statusColor(item.status, scheme);
    final subtitle = item.isTransfer
        ? '${item.account?.name ?? '—'} → ${item.targetAccount?.name ?? '—'}'
        : item.partner?.name ?? '未指定往来单位';
    return Card(
      key: ValueKey('finance_payment_${item.id}'),
      child: InkWell(
        onTap: onTap,
        child: IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Container(width: 4, color: statusColor),
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(12, 11, 10, 11),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Icon(
                            FinanceUi.paymentIcon(item.paymentType),
                            size: 16,
                            color: scheme.primary,
                          ),
                          const SizedBox(width: 5),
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
                          FinanceStatusPill(status: item.status),
                        ],
                      ),
                      const SizedBox(height: 5),
                      Row(
                        children: [
                          Icon(
                            Icons.business_outlined,
                            size: 14,
                            color: scheme.onSurfaceVariant,
                          ),
                          const SizedBox(width: 4),
                          Expanded(
                            child: Text(
                              subtitle,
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
                          FinancePill(
                            label: item.typeLabel,
                            color: scheme.tertiary,
                          ),
                          const Spacer(),
                          MoneyText(
                            item.amount,
                            policy: amountPolicy,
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
