import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:printing/printing.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/money.dart';
import '../../data/models/document.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/document_status.dart';
import '../../data/repositories/printing_repository.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import 'document_people_line.dart';
import 'document_type_ui.dart';
import 'documents_list_controller.dart';

/// Generic list for one document type (`/documents/:docType`).
class DocumentsListPage extends ConsumerStatefulWidget {
  const DocumentsListPage({super.key, required this.docType});

  final String docType;

  @override
  ConsumerState<DocumentsListPage> createState() => _DocumentsListPageState();
}

class _DocumentsListPageState extends ConsumerState<DocumentsListPage> {
  final TextEditingController _search = TextEditingController();
  Timer? _debounce;
  late final String _docType =
      DocumentTypes.tryOf(widget.docType)?.code ?? widget.docType;
  late final provider = documentListControllerProvider(_docType);
  final Set<String> _selected = <String>{};
  bool _batchBusy = false;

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
    final spec = DocumentTypes.tryOf(_docType);
    if (spec == null) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: const [
          SizedBox(
            height: 420,
            child: EmptyState(
              icon: Icons.help_outline,
              title: '未知单据类型',
              message: '请从单据中心进入有效单据。',
            ),
          ),
        ],
      );
    }
    final capabilities = ref.watch(capabilitiesProvider);
    if (!DocumentTypeUi.canView(capabilities, spec)) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          SizedBox(
            height: 420,
            child: EmptyState(
              icon: Icons.lock_outline,
              title: '没有${spec.label}查看权限',
              message: '需要 ${spec.viewPermission}。',
            ),
          ),
        ],
      );
    }

    final state = ref.watch(provider);
    final controller = ref.read(provider.notifier);
    final canCreate = DocumentTypeUi.canCreate(capabilities, spec);
    final totalPolicy = fieldPolicyOf(
      capabilities,
      spec.policyResource,
      'total_amount',
    );
    final debtPolicy = fieldPolicyOf(
      capabilities,
      spec.policyResource,
      'debt_amount',
    );
    final canBatch =
        (capabilities?.can(Perm.printingPrintExecute) ?? false) &&
        DocumentTypeUi.canView(capabilities, spec);

    return Column(
      children: [
        _FilterHeader(
          spec: spec,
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
              spec: spec,
              state: state,
              totalPolicy: totalPolicy,
              debtPolicy: debtPolicy,
              canCreate: canCreate,
              canBatch: canBatch,
              selected: _selected,
              onToggle: _toggle,
              onRetry: controller.refresh,
              onLoadMore: controller.loadMore,
            ),
          ),
        ),
        if (canBatch && _selected.isNotEmpty)
          SafeArea(
            top: false,
            child: Container(
              padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
              decoration: BoxDecoration(
                color: Theme.of(context).colorScheme.surfaceContainerLowest,
                border: Border(
                  top: BorderSide(
                    color: Theme.of(context).colorScheme.outlineVariant,
                  ),
                ),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: OutlinedButton.icon(
                      onPressed: _batchBusy
                          ? null
                          : () => _batchDocuments(share: false),
                      icon: const Icon(Icons.dns_outlined, size: 18),
                      label: Text(
                        _batchBusy ? '提交中…' : '服务器打印（${_selected.length}）',
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: FilledButton.icon(
                      onPressed: _batchBusy
                          ? null
                          : () => _batchDocuments(share: true),
                      icon: const Icon(Icons.ios_share_outlined, size: 18),
                      label: Text(
                        _batchBusy ? '合并中…' : '合并分享（${_selected.length}）',
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
      ],
    );
  }

  void _toggle(String id) {
    setState(() {
      if (!_selected.remove(id)) {
        _selected.add(id);
      }
    });
  }

  Future<void> _batchDocuments({required bool share}) async {
    if (_batchBusy || _selected.isEmpty) return;
    setState(() => _batchBusy = true);
    try {
      final repository = ref.read(printingRepositoryProvider);
      final docIds = _selected.toList(growable: false);
      if (share) {
        final result = await repository.renderBatch(
          docType: _docType,
          docIds: docIds,
        );
        if (!mounted) return;
        await Printing.sharePdf(
          bytes: result.pdfBytes,
          filename: result.fileName,
        );
      } else {
        // Printing always goes through the server queue: one job per document.
        await Future.wait(
          docIds.map(
            (docId) => repository.createJob(docType: _docType, docId: docId),
          ),
        );
        if (!mounted) return;
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('已提交 ${docIds.length} 个打印任务到服务器')),
        );
      }
      if (!mounted) return;
      setState(() => _selected.clear());
    } on ApiException catch (error) {
      if (!mounted) return;
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(error.message)));
    } on Exception catch (error) {
      if (!mounted) return;
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text('批量打印失败：$error')));
    } finally {
      if (mounted) setState(() => _batchBusy = false);
    }
  }
}

class _FilterHeader extends StatelessWidget {
  const _FilterHeader({
    required this.spec,
    required this.state,
    required this.searchController,
    required this.onSearchChanged,
    required this.canCreate,
    required this.onStatusChanged,
    required this.onRefresh,
  });

  final DocumentTypeSpec spec;
  final DocumentListState state;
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
                  key: ValueKey('doc_search_${spec.code}'),
                  controller: searchController,
                  textInputAction: TextInputAction.search,
                  onChanged: onSearchChanged,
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
              if (canCreate) ...[
                const SizedBox(width: 8),
                IconButton.filled(
                  key: ValueKey('doc_create_${spec.code}'),
                  tooltip: '新建${spec.label}',
                  onPressed: () => context.push('/documents/${spec.code}/new'),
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
                for (final status in DocumentStatus.statuses)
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
                '共 ${state.total} 单 · ${spec.label}',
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
    required this.spec,
    required this.state,
    required this.totalPolicy,
    required this.debtPolicy,
    required this.canCreate,
    required this.canBatch,
    required this.selected,
    required this.onToggle,
    required this.onRetry,
    required this.onLoadMore,
  });

  final DocumentTypeSpec spec;
  final DocumentListState state;
  final FieldPolicy totalPolicy;
  final FieldPolicy debtPolicy;
  final bool canCreate;
  final bool canBatch;
  final Set<String> selected;
  final ValueChanged<String> onToggle;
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
              icon: DocumentTypeUi.iconFor(spec.code),
              title: '暂无${spec.label}',
              message: canCreate
                  ? '点击右上角 + 新建第一张${spec.label}。'
                  : '当前筛选条件下没有单据。',
              actionLabel: canCreate ? '新建${spec.label}' : null,
              onAction: canCreate
                  ? () => context.push('/documents/${spec.code}/new')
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
        return _DocumentCard(
          item: state.items[index],
          spec: spec,
          totalPolicy: totalPolicy,
          debtPolicy: debtPolicy,
          selectable: canBatch,
          selected: selected.contains(state.items[index].id),
          onToggle: () => onToggle(state.items[index].id),
        );
      },
    );
  }
}

class _DocumentCard extends StatelessWidget {
  const _DocumentCard({
    required this.item,
    required this.spec,
    required this.totalPolicy,
    required this.debtPolicy,
    required this.selectable,
    required this.selected,
    required this.onToggle,
  });

  final DocumentSummary item;
  final DocumentTypeSpec spec;
  final FieldPolicy totalPolicy;
  final FieldPolicy debtPolicy;
  final bool selectable;
  final bool selected;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final accent = DocumentTypeUi.statusColor(item.status, scheme);
    final showDebt = spec.priced;

    return Card(
      key: ValueKey('doc_${spec.code}_${item.id}'),
      child: InkWell(
        onTap: () => context.push(
          '/documents/${spec.code}/${Uri.encodeComponent(item.id)}/edit',
        ),
        child: IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Container(width: 4, color: accent),
              if (selectable)
                Padding(
                  padding: const EdgeInsets.only(left: 4),
                  child: Checkbox(
                    value: selected,
                    onChanged: (_) => onToggle(),
                  ),
                ),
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
                          if (spec.fulfillmentTracked &&
                                  item.fulfillmentStatus.isNotEmpty ||
                              item.fulfillmentStatus == 'PARTIAL' ||
                              item.fulfillmentStatus == 'COMPLETE') ...[
                            const SizedBox(width: 5),
                            _FulfillmentPill(status: item.fulfillmentStatus),
                          ],
                        ],
                      ),
                      const SizedBox(height: 5),
                      Row(
                        children: [
                          Icon(
                            spec.hasPartner
                                ? (spec.partnerKind ==
                                          DocumentPartnerKind.customer
                                      ? Icons.storefront_outlined
                                      : Icons.local_shipping_outlined)
                                : Icons.warehouse_outlined,
                            size: 15,
                            color: scheme.onSurfaceVariant,
                          ),
                          const SizedBox(width: 5),
                          Expanded(
                            child: Text(
                              item.partner?.name ??
                                  item.warehouse?.name ??
                                  '未指定往来单位',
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
                            child: Wrap(
                              spacing: 10,
                              runSpacing: 2,
                              crossAxisAlignment: WrapCrossAlignment.center,
                              children: [
                                Text(
                                  '数量 ${Money.formatQuantity(item.totalQty)}',
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: scheme.onSurfaceVariant,
                                  ),
                                ),
                                if (showDebt)
                                  Row(
                                    mainAxisSize: MainAxisSize.min,
                                    children: [
                                      Text(
                                        '欠款',
                                        style: theme.textTheme.labelSmall
                                            ?.copyWith(
                                              color: scheme.onSurfaceVariant,
                                            ),
                                      ),
                                      const SizedBox(width: 3),
                                      MoneyText(
                                        item.debtAmount,
                                        policy: debtPolicy,
                                        symbol: '¥',
                                        style: theme.textTheme.labelSmall
                                            ?.copyWith(
                                              color: scheme.onSurfaceVariant,
                                            ),
                                      ),
                                    ],
                                  ),
                              ],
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

class _StatusPill extends StatelessWidget {
  const _StatusPill({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final color = DocumentTypeUi.statusColor(status, scheme);
    return _Pill(label: DocumentStatus.label(status), color: color);
  }
}

class _FulfillmentPill extends StatelessWidget {
  const _FulfillmentPill({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final color = DocumentTypeUi.fulfillmentColor(status, scheme);
    return _Pill(label: DocumentStatus.fulfillmentLabel(status), color: color);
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
