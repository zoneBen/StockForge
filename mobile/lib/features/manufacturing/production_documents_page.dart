import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/document.dart';
import '../../data/repositories/manufacturing_repository.dart';
import '../../shared/widgets/empty_state.dart';

const Map<String, String> productionDocLabels = <String, String>{
  'PRODUCTION_ISSUE': '生产领料',
  'PRODUCTION_RETURN': '生产退料',
  'PRODUCTION_RECEIPT': '完工入库',
};

/// Read-only production documents inside the mobile document center.
class ProductionDocumentsPage extends ConsumerStatefulWidget {
  const ProductionDocumentsPage({super.key, required this.docType});

  final String docType;

  @override
  ConsumerState<ProductionDocumentsPage> createState() =>
      _ProductionDocumentsPageState();
}

class _ProductionDocumentsPageState
    extends ConsumerState<ProductionDocumentsPage> {
  String _status = '';
  List<DocumentSummary> _items = const <DocumentSummary>[];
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
      final result = await ref
          .read(manufacturingRepositoryProvider)
          .listProductionDocuments(
            docType: widget.docType,
            status: _status.isEmpty ? null : _status,
          );
      if (!mounted) return;
      setState(() => _items = result.items);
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
        padding: const EdgeInsets.all(16),
        children: const [
          SizedBox(
            height: 400,
            child: EmptyState(
              icon: Icons.lock_outline,
              title: '没有生产单据权限',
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
                _statusChip('APPROVED', '已审核'),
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
                          title: '生产单据加载失败',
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
                    children: [
                      SizedBox(
                        height: 400,
                        child: EmptyState(
                          icon: Icons.receipt_long_outlined,
                          title: '没有${productionDocLabels[widget.docType] ?? '生产'}单据',
                          message: '生产单据由工作单领料、退料或完工自动生成。',
                        ),
                      ),
                    ],
                  )
                : ListView.separated(
                    padding: const EdgeInsets.fromLTRB(16, 12, 16, 28),
                    itemCount: _items.length,
                    separatorBuilder: (_, _) => const SizedBox(height: 8),
                    itemBuilder: (context, index) {
                      final doc = _items[index];
                      return Card(
                        key: ValueKey('prod_doc_${doc.id}'),
                        child: ListTile(
                          title: Text(
                            doc.docNo,
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontFamily: 'monospace',
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                          subtitle: Text(
                            '${doc.docDate} · ${doc.warehouse?.name ?? '—'}'
                            '${doc.sourceDocNo.isEmpty ? '' : ' · 源单 ${doc.sourceDocNo}'}',
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                          ),
                          trailing: Column(
                            mainAxisAlignment: MainAxisAlignment.center,
                            crossAxisAlignment: CrossAxisAlignment.end,
                            children: [
                              Text(
                                doc.totalQty ?? '0',
                                style: theme.textTheme.bodySmall?.copyWith(
                                  fontFamily: 'monospace',
                                ),
                              ),
                              Text(
                                '已审核',
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: scheme.primary,
                                ),
                              ),
                            ],
                          ),
                          onTap: () async {
                            await context.push(
                              '/documents/production/${doc.id}'
                              '?doc_type=${widget.docType}',
                            );
                            await _load();
                          },
                        ),
                      );
                    },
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
