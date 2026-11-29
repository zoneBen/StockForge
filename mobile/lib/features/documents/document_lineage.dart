import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/network/api_error.dart';
import '../../core/utils/money.dart';
import '../../data/models/document_trace.dart';
import '../../data/repositories/inventory_repository.dart';

/// Collapsible 来源追溯 section for one saved inventory document.
///
/// The lineage is fetched lazily the first time the section is expanded.
class DocumentLineageSection extends ConsumerStatefulWidget {
  const DocumentLineageSection({
    super.key,
    required this.documentId,
    required this.docType,
  });

  final String documentId;
  final String docType;

  @override
  ConsumerState<DocumentLineageSection> createState() =>
      _DocumentLineageSectionState();
}

class _DocumentLineageSectionState
    extends ConsumerState<DocumentLineageSection> {
  bool _expanded = false;
  bool _loading = false;
  bool _loaded = false;
  DocumentTrace? _trace;
  String? _error;

  Future<void> _ensureLoaded() async {
    if (_loaded || _loading) return;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final trace = await ref
          .read(inventoryRepositoryProvider)
          .getDocumentTrace(widget.documentId);
      if (!mounted) return;
      setState(() {
        _trace = trace;
        _loaded = true;
      });
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _error = error.message);
    } on Exception catch (error) {
      if (!mounted) return;
      setState(() => _error = error.toString());
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  void _onExpansionChanged(bool expanded) {
    setState(() => _expanded = expanded);
    if (expanded) unawaited(_ensureLoaded());
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final trace = _trace;
    return Card(
      key: const ValueKey('document_lineage'),
      clipBehavior: Clip.antiAlias,
      child: ExpansionTile(
        key: const ValueKey('document_lineage_tile'),
        initiallyExpanded: _expanded,
        onExpansionChanged: _onExpansionChanged,
        leading: Icon(Icons.account_tree_outlined, color: scheme.primary),
        title: Text('来源追溯', style: theme.textTheme.titleMedium),
        subtitle: Text(
          _subtitle(trace),
          style: theme.textTheme.labelSmall?.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        childrenPadding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
        expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (_loading)
            const Padding(
              padding: EdgeInsets.symmetric(vertical: 18),
              child: Center(child: CircularProgressIndicator()),
            )
          else if (_error != null)
            _TraceError(
              message: _error!,
              onRetry: () {
                setState(() => _loaded = false);
                unawaited(_ensureLoaded());
              },
            )
          else if (trace != null) ...[
            if (trace.truncated)
              Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Text(
                  '追溯结果已截断（节点 ${trace.nodeCount}），仅展示当前范围内链路。',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.error,
                  ),
                ),
              ),
            if (trace.lines.isEmpty)
              Text(
                '暂无追溯数据',
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              )
            else
              for (final line in trace.lines) _TraceLineCard(line: line),
          ],
        ],
      ),
    );
  }

  String _subtitle(DocumentTrace? trace) {
    if (_error != null) return '加载失败，展开可重试';
    if (trace == null) return '展开查看入库来源与出库去向';
    final count = trace.lines.length;
    return '${_directionLabel(trace.document.direction)} · $count 行';
  }
}

class _TraceLineCard extends StatelessWidget {
  const _TraceLineCard({required this.line});

  final TraceLine line;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      key: ValueKey('trace_line_${line.lineId}'),
      margin: const EdgeInsets.only(bottom: 8),
      child: ExpansionTile(
        tilePadding: const EdgeInsets.symmetric(horizontal: 10),
        childrenPadding: const EdgeInsets.fromLTRB(10, 0, 10, 10),
        title: Text(
          line.productName.isEmpty ? line.productCode : line.productName,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: theme.textTheme.bodyMedium?.copyWith(
            fontWeight: FontWeight.w600,
          ),
        ),
        subtitle: Text(
          <String>[
            if (line.productCode.isNotEmpty) line.productCode,
            '${Money.formatQuantity(line.quantity)} ${line.unitName}',
            if (line.batchNo.isNotEmpty) '批次 ${line.batchNo}',
          ].join(' · '),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: theme.textTheme.labelSmall?.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        children: [
          if (line.hasSources)
            for (final source in line.sources)
              _SourceRow(source: source, depth: 0)
          else if (!line.hasConsumers)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 4),
              child: Text(
                _emptyMessage(line.noSourceReason),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ),
          if (line.hasConsumers) ...[
            const SizedBox(height: 6),
            Text(
              '出库去向',
              style: theme.textTheme.labelSmall?.copyWith(
                color: scheme.onSurfaceVariant,
                fontWeight: FontWeight.w700,
              ),
            ),
            for (final consumer in line.consumedBy)
              _ConsumedByRow(consumer: consumer),
          ],
        ],
      ),
    );
  }
}

class _SourceRow extends StatelessWidget {
  const _SourceRow({required this.source, required this.depth});

  final TraceSource source;
  final int depth;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final doc = source.document;
    final indent = 10.0 + depth * 16.0;
    return Padding(
      padding: EdgeInsets.fromLTRB(indent, 4, 0, 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              if (depth > 0)
                Padding(
                  padding: const EdgeInsets.only(right: 4),
                  child: Text(
                    '↳',
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: scheme.tertiary,
                    ),
                  ),
                ),
              Icon(
                Icons.subdirectory_arrow_right,
                size: 15,
                color: scheme.tertiary,
              ),
              const SizedBox(width: 5),
              Expanded(
                child: InkWell(
                  onTap: doc == null ? null : () => _openDoc(context, doc),
                  child: Text(
                    doc?.docNo.isNotEmpty == true
                        ? doc!.docNo
                        : _originLabel(source.originType),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: doc == null ? scheme.onSurface : scheme.primary,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
              ),
              Text(
                Money.formatQuantity(source.quantity),
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                  fontFeatures: const [FontFeature.tabularFigures()],
                ),
              ),
            ],
          ),
          Padding(
            padding: const EdgeInsets.only(left: 20, top: 1),
            child: Text(
              _sourceMeta(source),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.labelSmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
          for (final upstream in source.upstream)
            _SourceRow(source: upstream, depth: depth + 1),
        ],
      ),
    );
  }

  String _sourceMeta(TraceSource source) {
    final parts = <String>[
      _originLabel(source.originType),
      if (source.batchNo.isNotEmpty) '批次 ${source.batchNo}',
      '成本 ${_value(source.unitCost)}',
      '金额 ${_value(source.amount)}',
      if (source.document?.docDate.isNotEmpty ?? false)
        source.document!.docDate,
    ];
    return parts.join(' · ');
  }
}

class _ConsumedByRow extends StatelessWidget {
  const _ConsumedByRow({required this.consumer});

  final TraceConsumedBy consumer;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final doc = consumer.document;
    return Padding(
      padding: const EdgeInsets.only(left: 10, top: 4),
      child: Row(
        children: [
          Icon(Icons.north_east, size: 15, color: scheme.primary),
          const SizedBox(width: 5),
          Expanded(
            child: InkWell(
              onTap: doc == null ? null : () => _openDoc(context, doc),
              child: Text(
                doc?.docNo.isNotEmpty == true ? doc!.docNo : '关联单据',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: doc == null ? scheme.onSurface : scheme.primary,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ),
          ),
          Text(
            <String>[
              Money.formatQuantity(consumer.quantity),
              if (consumer.amount != null) '金额 ${consumer.amount}',
              if (consumer.date.isNotEmpty) consumer.date,
            ].join(' · '),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.labelSmall?.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

class _TraceError extends StatelessWidget {
  const _TraceError({required this.message, required this.onRetry});

  final String message;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      children: [
        Icon(Icons.error_outline, size: 20, color: scheme.error),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            '无法加载追溯：$message',
            style: Theme.of(
              context,
            ).textTheme.bodySmall?.copyWith(color: scheme.error),
          ),
        ),
        TextButton(onPressed: onRetry, child: const Text('重试')),
      ],
    );
  }
}

String _value(String? value) {
  if (value == null || value.trim().isEmpty) return '脱敏';
  return value;
}

String _directionLabel(String direction) => switch (direction) {
  'IN' => '入库',
  'OUT' => '出库',
  'NONE' => '无库存影响',
  _ => direction,
};

String _originLabel(String originType) => switch (originType) {
  'PURCHASE_RECEIPT' => '采购入库',
  'SALES_RETURN' => '销售退货',
  'RETAIL_RETURN' => '零售退货',
  'PRODUCTION_RECEIPT' => '完工入库',
  'PRODUCTION_RETURN' => '生产退料',
  'TRANSFER' => '调拨',
  'OTHER_IN' => '其他入库',
  'STOCKTAKE_ADJUST' => '盘点调整',
  '' => '来源单据',
  _ => originType,
};

String _emptyMessage(String reason) => switch (reason) {
  'HISTORICAL' => '历史库存，无来源记录',
  'NOT_CONSUMED' => '尚未被领用或出库',
  'NO_INVENTORY_EFFECT' => '该单据不影响库存',
  _ => '暂无追溯数据',
};

void _openDoc(BuildContext context, TraceDocRef doc) {
  final docType = doc.docType.toUpperCase();
  if (docType.startsWith('PRODUCTION_')) {
    context.push('/documents/production/${doc.id}?doc_type=$docType');
    return;
  }
  if (docType.isEmpty) return;
  context.push('/documents/$docType/${Uri.encodeComponent(doc.id)}/edit');
}
