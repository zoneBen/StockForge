import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/document.dart';
import '../../data/models/document_spec.dart';
import '../../data/repositories/manufacturing_repository.dart';
import '../../data/repositories/product_assets_repository.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import '../../shared/widgets/product_thumbnail.dart';
import '../documents/document_lineage.dart';
import '../printing/print_document_sheet.dart';
import 'production_documents_page.dart';

/// Read-only production document detail with print/share.
class ProductionDocumentPage extends ConsumerStatefulWidget {
  const ProductionDocumentPage({
    super.key,
    required this.documentId,
    required this.docType,
  });

  final String documentId;
  final String docType;

  @override
  ConsumerState<ProductionDocumentPage> createState() =>
      _ProductionDocumentPageState();
}

class _ProductionDocumentPageState
    extends ConsumerState<ProductionDocumentPage> {
  DocumentDetail? _detail;
  Map<String, String> _imageUrls = const <String, String>{};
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
      final detail = await ref
          .read(manufacturingRepositoryProvider)
          .getProductionDocument(widget.documentId, widget.docType);
      if (!mounted) return;
      setState(() => _detail = detail);
      unawaited(_loadImages(detail.lines));
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _error = error.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  /// Thumbnails are decorative: a failed batch request is ignored and the
  /// placeholder icon stays in place.
  Future<void> _loadImages(List<DocumentLine> lines) async {
    final ids = <String>{
      for (final line in lines)
        if (line.productId.isNotEmpty) line.productId,
    }.toList(growable: false);
    if (ids.isEmpty) return;
    try {
      final urls = await ref
          .read(productAssetsRepositoryProvider)
          .primaryImageUrls(ids);
      if (!mounted) return;
      setState(() => _imageUrls = urls);
    } on Exception {
      // Keep the placeholder fallback; never fail the document view.
    }
  }

  @override
  Widget build(BuildContext context) {
    final capabilities = ref.watch(capabilitiesProvider);
    final detail = _detail;
    if (_loading && detail == null) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_error != null && detail == null) {
      return ListView(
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
      );
    }
    if (detail == null) return const SizedBox.shrink();

    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final canPrint = capabilities?.can(Perm.printingPrintExecute) ?? false;
    final unitPricePolicy = fieldPolicyOf(
      capabilities,
      'manufacturing.work_order',
      'unit_price',
    );
    final amountPolicy = fieldPolicyOf(
      capabilities,
      'manufacturing.work_order',
      'amount',
    );
    final totalPolicy = fieldPolicyOf(
      capabilities,
      'manufacturing.work_order',
      'total_amount',
    );

    return Column(
      children: [
        Expanded(
          child: RefreshIndicator(
            onRefresh: _load,
            child: ListView(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
              children: [
                Container(
                  padding: const EdgeInsets.all(16),
                  decoration: BoxDecoration(
                    gradient: LinearGradient(
                      begin: Alignment.topLeft,
                      end: Alignment.bottomRight,
                      colors: [
                        scheme.secondary,
                        Color.lerp(scheme.secondary, scheme.tertiary, 0.5)!,
                      ],
                    ),
                    borderRadius: BorderRadius.circular(20),
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        productionDocLabels[detail.docType] ?? detail.docType,
                        style: theme.textTheme.titleMedium?.copyWith(
                          color: Colors.white,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Text(
                        detail.docNo,
                        style: theme.textTheme.bodyMedium?.copyWith(
                          color: Colors.white.withValues(alpha: 0.85),
                          fontFamily: 'monospace',
                        ),
                      ),
                      const SizedBox(height: 8),
                      Text(
                        '${detail.docDate} · 仓库 ${detail.warehouse?.name ?? '—'}'
                        '${detail.sourceDocNo.isEmpty ? '' : ' · 源单 ${detail.sourceDocNo}'}',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: Colors.white.withValues(alpha: 0.75),
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(height: 12),
                Card(
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(14, 12, 14, 10),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Text(
                          '单据人员',
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        const SizedBox(height: 4),
                        _ProductionPersonRow(
                          icon: Icons.person_outline,
                          label: '操作人',
                          value: detail.createdByName,
                        ),
                        _ProductionPersonRow(
                          icon: Icons.verified_outlined,
                          label: '审核人',
                          value: detail.approvedByName,
                        ),
                        _ProductionPersonRow(
                          icon: Icons.badge_outlined,
                          label: '销售人员',
                          value: detail.salesperson?.name ?? '',
                        ),
                        _ProductionPersonRow(
                          icon: Icons.local_shipping_outlined,
                          label: '出库人员',
                          value: detail.handler?.name ?? '',
                        ),
                      ],
                    ),
                  ),
                ),
                const SizedBox(height: 16),
                Text('明细', style: theme.textTheme.titleSmall),
                const SizedBox(height: 8),
                for (final line in detail.lines)
                  Card(
                    margin: const EdgeInsets.only(bottom: 6),
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
                      child: Row(
                        children: [
                          ProductThumbnail(
                            imageUrl: _imageUrls[line.productId],
                            size: 44,
                          ),
                          const SizedBox(width: 10),
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  line.productName,
                                  style: theme.textTheme.bodyMedium?.copyWith(
                                    fontWeight: FontWeight.w600,
                                  ),
                                ),
                                Text(
                                  '${line.productCode} · ${line.quantity} ${line.unitName}'
                                  '${line.batchNo.isEmpty ? '' : ' · 批次 ${line.batchNo}'}',
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: scheme.onSurfaceVariant,
                                  ),
                                ),
                              ],
                            ),
                          ),
                          Column(
                            crossAxisAlignment: CrossAxisAlignment.end,
                            children: [
                              MoneyText(
                                line.unitPrice,
                                policy: unitPricePolicy,
                                fractionDigits: 4,
                                style: theme.textTheme.labelSmall,
                              ),
                              MoneyText(
                                line.amount,
                                policy: amountPolicy,
                                style: theme.textTheme.bodySmall,
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  ),
                const SizedBox(height: 8),
                Card(
                  child: Padding(
                    padding: const EdgeInsets.all(14),
                    child: Row(
                      children: [
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                '数量合计',
                                style: theme.textTheme.labelSmall?.copyWith(
                                  color: scheme.onSurfaceVariant,
                                ),
                              ),
                              Text(
                                detail.totalQty ?? '0',
                                style: theme.textTheme.titleSmall?.copyWith(
                                  fontFamily: 'monospace',
                                ),
                              ),
                            ],
                          ),
                        ),
                        Column(
                          crossAxisAlignment: CrossAxisAlignment.end,
                          children: [
                            Text(
                              '金额合计',
                              style: theme.textTheme.labelSmall?.copyWith(
                                color: scheme.onSurfaceVariant,
                              ),
                            ),
                            MoneyText(
                              detail.totalAmount,
                              policy: totalPolicy,
                              style: theme.textTheme.titleSmall,
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),
                if (DocumentTypes.hasInventoryEffect(detail.docType)) ...[
                  const SizedBox(height: 12),
                  DocumentLineageSection(
                    documentId: detail.id,
                    docType: detail.docType,
                  ),
                ],
                const SizedBox(height: 12),
                Text(
                  '生产单据由工作单自动生成，只读；领料、退料与完工请回到工作单执行。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                    height: 1.5,
                  ),
                ),
              ],
            ),
          ),
        ),
        if (canPrint)
          SafeArea(
            top: false,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
              child: SizedBox(
                width: double.infinity,
                child: FilledButton.icon(
                  key: const ValueKey('production_document_print'),
                  onPressed: () => showPrintDocumentSheet(
                    context,
                    docType: detail.docType,
                    docId: detail.id,
                    docNo: detail.docNo,
                  ),
                  icon: const Icon(Icons.print_outlined, size: 18),
                  label: const Text('打印 / 分享 PDF'),
                ),
              ),
            ),
          ),
      ],
    );
  }
}

class _ProductionPersonRow extends StatelessWidget {
  const _ProductionPersonRow({
    required this.icon,
    required this.label,
    required this.value,
  });

  final IconData icon;
  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 5),
      child: Row(
        children: [
          Icon(icon, size: 17, color: scheme.onSurfaceVariant),
          const SizedBox(width: 8),
          SizedBox(
            width: 64,
            child: Text(
              label,
              style: theme.textTheme.labelSmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
          Expanded(
            child: Text(
              value.trim().isEmpty ? '—' : value,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.bodySmall?.copyWith(
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
