import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:printing/printing.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/document.dart';
import '../../data/repositories/manufacturing_repository.dart';
import '../../data/repositories/printing_repository.dart';
import '../../shared/widgets/empty_state.dart';
import '../documents/document_people_line.dart';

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
  final Set<String> _selected = <String>{};
  bool _loading = true;
  bool _batchBusy = false;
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
    final canPrint = capabilities?.can(Perm.printingPrintExecute) ?? false;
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
              children: [_statusChip('', '全部'), _statusChip('APPROVED', '已审核')],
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
                          title:
                              '没有${productionDocLabels[widget.docType] ?? '生产'}单据',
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
                          leading: canPrint
                              ? Checkbox(
                                  value: _selected.contains(doc.id),
                                  onChanged: (_) => setState(() {
                                    if (!_selected.remove(doc.id)) {
                                      _selected.add(doc.id);
                                    }
                                  }),
                                )
                              : null,
                          title: Text(
                            doc.docNo,
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontFamily: 'monospace',
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                          subtitle: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                '${doc.docDate} · ${doc.warehouse?.name ?? '—'}'
                                '${doc.sourceDocNo.isEmpty ? '' : ' · 源单 ${doc.sourceDocNo}'}',
                                style: theme.textTheme.bodySmall?.copyWith(
                                  color: scheme.onSurfaceVariant,
                                ),
                              ),
                              if (DocumentPeopleLine(item: doc).hasPeople)
                                Padding(
                                  padding: const EdgeInsets.only(top: 2),
                                  child: DocumentPeopleLine(item: doc),
                                ),
                            ],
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
        if (canPrint && _selected.isNotEmpty)
          SafeArea(
            top: false,
            child: Container(
              padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
              decoration: BoxDecoration(
                color: scheme.surfaceContainerLowest,
                border: Border(top: BorderSide(color: scheme.outlineVariant)),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: OutlinedButton.icon(
                      onPressed: _batchBusy ? null : () => _batch(share: false),
                      icon: const Icon(Icons.dns_outlined, size: 18),
                      label: Text(
                        _batchBusy ? '提交中…' : '服务器打印（${_selected.length}）',
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: FilledButton.icon(
                      onPressed: _batchBusy ? null : () => _batch(share: true),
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

  Future<void> _batch({required bool share}) async {
    if (_batchBusy || _selected.isEmpty) return;
    setState(() => _batchBusy = true);
    try {
      final repository = ref.read(printingRepositoryProvider);
      final docIds = _selected.toList(growable: false);
      if (share) {
        final result = await repository.renderBatch(
          docType: widget.docType,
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
            (docId) =>
                repository.createJob(docType: widget.docType, docId: docId),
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
