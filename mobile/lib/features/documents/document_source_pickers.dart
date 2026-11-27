import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/network/api_error.dart';
import '../../core/utils/money.dart';
import '../../data/models/document.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/document_status.dart';
import '../../data/repositories/documents_repository.dart';
import '../../shared/widgets/money_text.dart';
import 'document_editor_models.dart';
import 'document_source_models.dart';

/// Bottom sheet listing approved upstream documents for a source link.
Future<DocumentSummary?> showSourceDocumentPicker(
  BuildContext context, {
  required DocumentTypeSpec spec,
  String? partnerId,
  String? warehouseId,
}) {
  return showModalBottomSheet<DocumentSummary>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (_) => _SourceDocumentPicker(
      spec: spec,
      partnerId: partnerId ?? '',
      warehouseId: warehouseId ?? '',
    ),
  );
}

class _SourceDocumentPicker extends ConsumerStatefulWidget {
  const _SourceDocumentPicker({
    required this.spec,
    required this.partnerId,
    required this.warehouseId,
  });

  final DocumentTypeSpec spec;
  final String partnerId;
  final String warehouseId;

  @override
  ConsumerState<_SourceDocumentPicker> createState() =>
      _SourceDocumentPickerState();
}

class _SourceDocumentPickerState extends ConsumerState<_SourceDocumentPicker> {
  final TextEditingController _search = TextEditingController();
  Timer? _debounce;
  List<DocumentSummary> _items = const <DocumentSummary>[];
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    Future<void>.microtask(_load);
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _search.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final page = await ref
          .read(documentsRepositoryProvider)
          .listDocuments(
            docType: widget.spec.sourceType,
            status: DocumentStatus.approved,
            q: _search.text,
            partnerId: widget.partnerId.isEmpty ? null : widget.partnerId,
            warehouseId:
                widget.spec.code == DocumentTypes.salesDelivery &&
                    widget.warehouseId.isNotEmpty
                ? widget.warehouseId
                : null,
            pageSize: 50,
          );
      if (!mounted) return;
      setState(() {
        _items = page.items;
        _loading = false;
      });
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = error.message;
      });
    } on Exception catch (error) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = error.toString();
      });
    }
  }

  void _onSearch(String value) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 320), _load);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final sourceSpec = DocumentTypes.of(widget.spec.sourceType);
    final totalPolicy = fieldPolicyOf(
      ref.watch(capabilitiesProvider),
      sourceSpec.policyResource,
      'total_amount',
    );

    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.82,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 14, 12, 8),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '选择${sourceSpec.label}',
                        style: theme.textTheme.titleLarge,
                      ),
                      Text(
                        '仅显示已审核来源单据，选择后自动预填剩余数量。',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: TextField(
              key: const ValueKey('source_search'),
              controller: _search,
              textInputAction: TextInputAction.search,
              onChanged: _onSearch,
              onSubmitted: (_) => _load(),
              decoration: const InputDecoration(
                hintText: '搜索源单号 / 备注',
                prefixIcon: Icon(Icons.search),
              ),
            ),
          ),
          const SizedBox(height: 8),
          Expanded(child: _body(totalPolicy, theme, scheme)),
        ],
      ),
    );
  }

  Widget _body(FieldPolicy totalPolicy, ThemeData theme, ColorScheme scheme) {
    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_error != null) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(Icons.cloud_off_outlined, color: scheme.error, size: 32),
              const SizedBox(height: 8),
              Text(_error!, textAlign: TextAlign.center),
              const SizedBox(height: 10),
              OutlinedButton(onPressed: _load, child: const Text('重试')),
            ],
          ),
        ),
      );
    }
    if (_items.isEmpty) {
      return Center(
        child: Text(
          '没有可用的已审核${DocumentTypes.of(widget.spec.sourceType).label}',
          style: theme.textTheme.bodyMedium?.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
      );
    }
    return ListView.separated(
      padding: const EdgeInsets.fromLTRB(12, 2, 12, 20),
      itemCount: _items.length,
      separatorBuilder: (_, _) => const SizedBox(height: 8),
      itemBuilder: (context, index) {
        final item = _items[index];
        return Card(
          child: InkWell(
            key: ValueKey('source_candidate_${item.id}'),
            onTap: () => Navigator.of(context).pop(item),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(14, 12, 12, 12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          item.docNo,
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                      Text(
                        item.docDate,
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 4),
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          '${item.partner?.name ?? '未指定往来单位'} · '
                          '${item.warehouse?.name ?? '未指定仓库'}',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                      ),
                      if (item.fulfillmentStatus.isNotEmpty)
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 7,
                            vertical: 2,
                          ),
                          decoration: BoxDecoration(
                            color: scheme.secondaryContainer,
                            borderRadius: BorderRadius.circular(999),
                          ),
                          child: Text(
                            DocumentStatus.fulfillmentLabel(
                              item.fulfillmentStatus,
                            ),
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: scheme.onSecondaryContainer,
                            ),
                          ),
                        ),
                    ],
                  ),
                  const SizedBox(height: 5),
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
                        style: theme.textTheme.labelSmall,
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        );
      },
    );
  }
}

/// Bottom sheet listing source lines with fulfilled/returned/remaining.
Future<SourceLineOption?> showSourceLinePicker(
  BuildContext context, {
  required SourceDocInfo source,
  required Set<String> existingSourceLineIds,
  required bool priced,
  required FieldPolicy pricePolicy,
}) {
  return showModalBottomSheet<SourceLineOption>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (_) => _SourceLinePicker(
      source: source,
      existingSourceLineIds: existingSourceLineIds,
      priced: priced,
      pricePolicy: pricePolicy,
    ),
  );
}

class _SourceLinePicker extends StatefulWidget {
  const _SourceLinePicker({
    required this.source,
    required this.existingSourceLineIds,
    required this.priced,
    required this.pricePolicy,
  });

  final SourceDocInfo source;
  final Set<String> existingSourceLineIds;
  final bool priced;
  final FieldPolicy pricePolicy;

  @override
  State<_SourceLinePicker> createState() => _SourceLinePickerState();
}

class _SourceLinePickerState extends State<_SourceLinePicker> {
  final TextEditingController _search = TextEditingController();

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final query = _search.text.trim().toLowerCase();
    final options = widget.source.lines
        .where((line) {
          if (query.isEmpty) return true;
          return line.productName.toLowerCase().contains(query) ||
              line.productCode.toLowerCase().contains(query);
        })
        .toList(growable: false);

    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.82,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 14, 12, 8),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '源单 ${widget.source.docNo}',
                        style: theme.textTheme.titleLarge,
                      ),
                      Text(
                        '显示源单数量、已履约/已退货与剩余可处理数量。',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: TextField(
              key: const ValueKey('source_line_search'),
              controller: _search,
              onChanged: (_) => setState(() {}),
              decoration: const InputDecoration(
                hintText: '搜索源单商品',
                prefixIcon: Icon(Icons.search),
              ),
            ),
          ),
          const SizedBox(height: 8),
          Expanded(
            child: options.isEmpty
                ? Center(
                    child: Text(
                      '源单没有明细',
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  )
                : ListView.separated(
                    padding: const EdgeInsets.fromLTRB(12, 2, 12, 20),
                    itemCount: options.length,
                    separatorBuilder: (_, _) => const SizedBox(height: 8),
                    itemBuilder: (context, index) {
                      final option = options[index];
                      final added = widget.existingSourceLineIds.contains(
                        option.id,
                      );
                      final disabled = added || !option.hasRemaining;
                      return Card(
                        child: Opacity(
                          opacity: disabled ? 0.55 : 1,
                          child: ListTile(
                            key: ValueKey('source_line_${option.id}'),
                            enabled: !disabled,
                            title: Text(
                              option.productName,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                            subtitle: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  '${option.productCode} · ${option.unitName}',
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                ),
                                const SizedBox(height: 3),
                                Text(
                                  '源单 ${Money.formatQuantity(option.quantity)}'
                                  ' · 已履约 ${Money.formatQuantity(option.fulfilledQuantity)}'
                                  ' · 已退货 ${Money.formatQuantity(option.returnedQuantity)}',
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: scheme.onSurfaceVariant,
                                  ),
                                ),
                                Text(
                                  added
                                      ? '已添加'
                                      : '剩余 ${Money.formatQuantity(option.remainingQuantity)} ${option.unitName}',
                                  style: theme.textTheme.labelSmall?.copyWith(
                                    color: disabled
                                        ? scheme.error
                                        : scheme.primary,
                                    fontWeight: FontWeight.w700,
                                  ),
                                ),
                              ],
                            ),
                            trailing: widget.priced
                                ? MoneyText(
                                    option.unitPrice,
                                    policy: widget.pricePolicy,
                                    symbol: '¥',
                                    style: theme.textTheme.bodySmall,
                                  )
                                : const Icon(Icons.add_circle_outline),
                            onTap: disabled
                                ? null
                                : () => Navigator.of(context).pop(option),
                          ),
                        ),
                      );
                    },
                  ),
          ),
        ],
      ),
    );
  }
}
