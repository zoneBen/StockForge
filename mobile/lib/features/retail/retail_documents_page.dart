import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:stockforge_mobile/features/documents/document_people_line.dart';
import 'package:stockforge_mobile/features/documents/document_type_ui.dart';
import 'package:stockforge_mobile/features/documents/documents_list_controller.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/utils/decimal_math.dart';
import '../../core/utils/money.dart';
import '../../data/models/capabilities.dart';
import '../../data/models/document.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/document_status.dart';
import '../../data/models/retail.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import 'retail_ui.dart';

/// `/retail/documents` — retail sale / return browsing.
class RetailDocumentsPage extends ConsumerStatefulWidget {
  const RetailDocumentsPage({super.key});

  @override
  ConsumerState<RetailDocumentsPage> createState() =>
      _RetailDocumentsPageState();
}

class _RetailDocumentsPageState extends ConsumerState<RetailDocumentsPage> {
  final TextEditingController _search = TextEditingController();
  Timer? _debounce;
  String _docType = DocumentTypes.retailSale;

  @override
  void dispose() {
    _debounce?.cancel();
    _search.dispose();
    super.dispose();
  }

  List<DocumentTypeSpec> _allowed(Capabilities? capabilities) {
    if (capabilities == null) return const <DocumentTypeSpec>[];
    return DocumentTypes.retail
        .where((spec) => capabilities.can(spec.viewPermission))
        .toList(growable: false);
  }

  void _onSearchChanged(String value) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 320), () {
      if (!mounted) return;
      final allowed = _allowed(ref.read(capabilitiesProvider));
      final type = _effectiveType(allowed);
      ref.read(documentListControllerProvider(type).notifier).setQuery(value);
    });
  }

  String _effectiveType(List<DocumentTypeSpec> allowed) {
    if (allowed.any((spec) => spec.code == _docType)) return _docType;
    return allowed.isEmpty ? _docType : allowed.first.code;
  }

  @override
  Widget build(BuildContext context) {
    final capabilities = ref.watch(capabilitiesProvider);
    final allowed = _allowed(capabilities);
    if (allowed.isEmpty) {
      return const _RetailEmpty(
        title: '没有零售单据权限',
        message: '需要 sales.retail_sale.view 或 sales.retail_return.view。',
      );
    }
    final effectiveType = _effectiveType(allowed);
    final spec = DocumentTypes.of(effectiveType);
    final canCreate = capabilities?.can(spec.createPermission) ?? false;
    final provider = documentListControllerProvider(effectiveType);
    final state = ref.watch(provider);
    final controller = ref.read(provider.notifier);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final totalPolicy = fieldPolicyOf(
      capabilities,
      spec.policyResource,
      'total_amount',
    );
    final paidPolicy = fieldPolicyOf(
      capabilities,
      spec.policyResource,
      'paid_amount',
    );

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 4),
          child: Row(
            children: [
              for (final item in allowed)
                Padding(
                  padding: const EdgeInsets.only(right: 8),
                  child: ChoiceChip(
                    key: ValueKey('retail_doc_type_${item.code}'),
                    label: Text(item.label),
                    selected: effectiveType == item.code,
                    showCheckmark: false,
                    onSelected: (_) {
                      if (_docType == item.code) return;
                      _debounce?.cancel();
                      _search.clear();
                      setState(() => _docType = item.code);
                    },
                  ),
                ),
              const Spacer(),
              if (canCreate)
                IconButton.filled(
                  key: const ValueKey('retail_doc_create'),
                  tooltip: effectiveType == DocumentTypes.retailSale
                      ? '打开收银台'
                      : '新建${spec.label}',
                  onPressed: () {
                    if (effectiveType == DocumentTypes.retailSale) {
                      context.go('/retail');
                    } else {
                      context.push('/documents/${spec.code}/new');
                    }
                  },
                  icon: Icon(
                    effectiveType == DocumentTypes.retailSale
                        ? Icons.point_of_sale
                        : Icons.add,
                  ),
                ),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
          child: TextField(
            key: ValueKey('retail_doc_search_$effectiveType'),
            controller: _search,
            textInputAction: TextInputAction.search,
            onChanged: _onSearchChanged,
            onSubmitted: (value) => controller.setQuery(value),
            decoration: InputDecoration(
              hintText: '搜索单号 / 源单 / 备注',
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
        SizedBox(
          height: 36,
          child: ListView(
            scrollDirection: Axis.horizontal,
            padding: const EdgeInsets.symmetric(horizontal: 12),
            children: [
              _StatusChip(
                label: '全部',
                selected: state.status.isEmpty,
                onTap: () => controller.setStatus(''),
              ),
              for (final status in DocumentStatus.statuses)
                _StatusChip(
                  label: DocumentStatus.label(status),
                  selected: state.status == status,
                  onTap: () => controller.setStatus(status),
                ),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 12, 0),
          child: Row(
            children: [
              Text(
                '共 ${state.total} 单 · ${spec.label}',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
              const Spacer(),
              TextButton.icon(
                onPressed: controller.refresh,
                icon: const Icon(Icons.refresh, size: 16),
                label: const Text('刷新'),
              ),
            ],
          ),
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: controller.refresh,
            child: _RetailListBody(
              spec: spec,
              state: state,
              totalPolicy: totalPolicy,
              paidPolicy: paidPolicy,
              canCreate: canCreate,
              onRetry: controller.refresh,
              onLoadMore: controller.loadMore,
              onOpenCashier: () => context.go('/retail'),
            ),
          ),
        ),
      ],
    );
  }
}

class _RetailListBody extends StatelessWidget {
  const _RetailListBody({
    required this.spec,
    required this.state,
    required this.totalPolicy,
    required this.paidPolicy,
    required this.canCreate,
    required this.onRetry,
    required this.onLoadMore,
    required this.onOpenCashier,
  });

  final DocumentTypeSpec spec;
  final DocumentListState state;
  final FieldPolicy totalPolicy;
  final FieldPolicy paidPolicy;
  final bool canCreate;
  final Future<void> Function() onRetry;
  final Future<void> Function() onLoadMore;
  final VoidCallback onOpenCashier;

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
            height: 360,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载零售单据',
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
              icon: Icons.point_of_sale_outlined,
              title: '暂无${spec.label}',
              message: canCreate
                  ? (spec.code == DocumentTypes.retailSale
                        ? '点击右上角进入收银台完成第一笔零售。'
                        : '新建零售退货时选择原零售单，退货会按原支付方式退款。')
                  : '当前筛选条件下没有单据。',
              actionLabel: canCreate
                  ? (spec.code == DocumentTypes.retailSale
                        ? '打开收银台'
                        : '新建${spec.label}')
                  : null,
              onAction: canCreate
                  ? () {
                      if (spec.code == DocumentTypes.retailSale) {
                        onOpenCashier();
                      } else {
                        context.push('/documents/${spec.code}/new');
                      }
                    }
                  : null,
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
        return _RetailDocumentCard(
          item: item,
          spec: spec,
          totalPolicy: totalPolicy,
          paidPolicy: paidPolicy,
        );
      },
    );
  }
}

class _RetailDocumentCard extends StatelessWidget {
  const _RetailDocumentCard({
    required this.item,
    required this.spec,
    required this.totalPolicy,
    required this.paidPolicy,
  });

  final DocumentSummary item;
  final DocumentTypeSpec spec;
  final FieldPolicy totalPolicy;
  final FieldPolicy paidPolicy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final accent = DocumentTypeUi.statusColor(item.status, scheme);
    final showPaid =
        (item.paidAmount ?? '').isNotEmpty &&
        !DecimalMath.isZero(item.paidAmount);

    return Card(
      key: ValueKey('retail_doc_${item.id}'),
      child: InkWell(
        onTap: () => context.push(
          '/documents/${item.docType}/${Uri.encodeComponent(item.id)}/edit',
        ),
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
                          _Pill(
                            label: DocumentStatus.label(item.status),
                            color: accent,
                          ),
                        ],
                      ),
                      const SizedBox(height: 5),
                      Row(
                        children: [
                          Icon(
                            Icons.storefront_outlined,
                            size: 15,
                            color: scheme.onSurfaceVariant,
                          ),
                          const SizedBox(width: 5),
                          Expanded(
                            child: Text(
                              item.warehouse?.name ?? '未指定仓库',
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
                      if (item.paymentMethod.isNotEmpty) ...[
                        const SizedBox(height: 5),
                        Row(
                          children: [
                            Icon(
                              RetailUi.paymentIcon(item.paymentMethod),
                              size: 14,
                              color: RetailUi.paymentColor(
                                item.paymentMethod,
                                scheme,
                              ),
                            ),
                            const SizedBox(width: 4),
                            Text(
                              RetailPaymentMethods.labelOf(item.paymentMethod),
                              style: theme.textTheme.labelSmall?.copyWith(
                                color: RetailUi.paymentColor(
                                  item.paymentMethod,
                                  scheme,
                                ),
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ],
                        ),
                      ],
                      if (item.accountName.isNotEmpty) ...[
                        const SizedBox(height: 4),
                        Row(
                          children: [
                            Icon(
                              Icons.account_balance_wallet_outlined,
                              size: 14,
                              color: scheme.onSurfaceVariant,
                            ),
                            const SizedBox(width: 4),
                            Expanded(
                              child: Text(
                                '收款账户 ${item.accountName}',
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: scheme.onSurfaceVariant,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ],
                      if (item.hasSource) ...[
                        const SizedBox(height: 4),
                        Row(
                          children: [
                            Icon(Icons.link, size: 14, color: scheme.tertiary),
                            const SizedBox(width: 4),
                            Expanded(
                              child: Text(
                                '源单 ${item.sourceDocNo.isEmpty ? item.sourceDocId : item.sourceDocNo}',
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: scheme.tertiary,
                                ),
                              ),
                            ),
                          ],
                        ),
                      ],
                      if (DocumentPeopleLine(item: item).hasPeople) ...[
                        const SizedBox(height: 4),
                        DocumentPeopleLine(item: item),
                      ],
                      const SizedBox(height: 7),
                      Row(
                        children: [
                          Expanded(
                            child: showPaid
                                ? Row(
                                    mainAxisSize: MainAxisSize.min,
                                    children: [
                                      Text(
                                        '已收',
                                        style: theme.textTheme.labelSmall
                                            ?.copyWith(
                                              color: scheme.onSurfaceVariant,
                                            ),
                                      ),
                                      const SizedBox(width: 3),
                                      MoneyText(
                                        item.paidAmount,
                                        policy: paidPolicy,
                                        symbol: '¥',
                                        style: theme.textTheme.labelSmall
                                            ?.copyWith(
                                              color: scheme.onSurfaceVariant,
                                            ),
                                      ),
                                    ],
                                  )
                                : Text(
                                    '数量 ${Money.formatQuantity(item.totalQty)}',
                                    style: theme.textTheme.labelSmall?.copyWith(
                                      color: scheme.onSurfaceVariant,
                                    ),
                                  ),
                          ),
                          ConstrainedBox(
                            constraints: const BoxConstraints(maxWidth: 150),
                            child: MoneyText(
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

class _Pill extends StatelessWidget {
  const _Pill({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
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

class _RetailEmpty extends StatelessWidget {
  const _RetailEmpty({required this.title, required this.message});

  final String title;
  final String message;

  @override
  Widget build(BuildContext context) {
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
      children: [
        SizedBox(
          height: 420,
          child: EmptyState(
            icon: Icons.lock_outline,
            title: title,
            message: message,
          ),
        ),
      ],
    );
  }
}
