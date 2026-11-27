import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/utils/decimal_math.dart';
import '../../core/utils/money.dart';
import '../../data/models/document.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/master_data.dart';
import '../../shared/widgets/money_text.dart';
import '../masterdata/pickers.dart';
import '../masterdata/product_search_panel.dart';
import 'document_editor_models.dart';

Future<void> showDocumentLineSheet(
  BuildContext context, {
  required DocumentTypeSpec spec,
  required String headerWarehouseId,
  required String Function(Product product) priceFor,
  DocLineDraft? initial,
  required ValueChanged<DocLineDraft> onSave,
}) {
  return showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (_) => _DocumentLineSheet(
      spec: spec,
      headerWarehouseId: headerWarehouseId,
      priceFor: priceFor,
      initial: initial,
      onSave: onSave,
    ),
  );
}

class _DocumentLineSheet extends ConsumerStatefulWidget {
  const _DocumentLineSheet({
    required this.spec,
    required this.headerWarehouseId,
    required this.priceFor,
    required this.onSave,
    this.initial,
  });

  final DocumentTypeSpec spec;
  final String headerWarehouseId;
  final String Function(Product product) priceFor;
  final DocLineDraft? initial;
  final ValueChanged<DocLineDraft> onSave;

  @override
  ConsumerState<_DocumentLineSheet> createState() => _DocumentLineSheetState();
}

class _DocumentLineSheetState extends ConsumerState<_DocumentLineSheet> {
  late final TextEditingController _quantity;
  late final TextEditingController _counted;
  late final TextEditingController _price;
  late final TextEditingController _batch;

  String _productId = '';
  String _productCode = '';
  String _productName = '';
  String? _spec;
  String _skuId = '';
  String _unitId = '';
  List<DocUnitChoice> _unitChoices = const <DocUnitChoice>[];
  String _sourceLineId = '';
  String _sourceOrdered = '';
  String _sourceFulfilled = '';
  String _sourceReturned = '';
  String _sourceRemaining = '';
  NameRef? _targetWarehouse;
  bool _trackBatch = false;
  bool _searching = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    final initial = widget.initial;
    _quantity = TextEditingController(text: initial?.quantity ?? '');
    _counted = TextEditingController(text: initial?.countedQuantity ?? '');
    _price = TextEditingController(text: initial?.unitPrice ?? '');
    _batch = TextEditingController(text: initial?.batchNo ?? '');
    _searching = initial == null || initial.productId.isEmpty;
    if (initial != null) {
      _productId = initial.productId;
      _productCode = initial.productCode;
      _productName = initial.productName;
      _spec = initial.spec;
      _skuId = initial.skuId;
      _unitId = initial.unitId;
      _unitChoices = initial.unitChoices;
      _sourceLineId = initial.sourceLineId;
      _sourceOrdered = initial.sourceOrdered;
      _sourceFulfilled = initial.sourceFulfilled;
      _sourceReturned = initial.sourceReturned;
      _sourceRemaining = initial.sourceRemaining;
      _targetWarehouse = initial.targetWarehouse;
      _trackBatch = initial.trackBatch;
    }
  }

  @override
  void dispose() {
    _quantity.dispose();
    _counted.dispose();
    _price.dispose();
    _batch.dispose();
    super.dispose();
  }

  void _selectProduct(Product product) {
    final price = widget.priceFor(product);
    setState(() {
      _productId = product.id;
      _productCode = product.code;
      _productName = product.name;
      _spec = product.spec;
      _skuId = product.defaultSkuId;
      _unitId = product.baseUnitId;
      _unitChoices = <DocUnitChoice>[
        DocUnitChoice(id: product.baseUnitId, name: product.baseUnitName),
        for (final conversion in product.unitConversions)
          DocUnitChoice(
            id: conversion.unitId,
            name: conversion.unitName,
            ratioToBase: conversion.ratioToBase,
          ),
      ];
      _trackBatch = product.trackBatch;
      _searching = false;
      if (_price.text.isEmpty && price.isNotEmpty) _price.text = price;
      _error = null;
    });
  }

  Future<void> _pickTargetWarehouse() async {
    final warehouse = await pickWarehouse(context, ref);
    if (warehouse == null) return;
    setState(() {
      _targetWarehouse = NameRef(id: warehouse.id, name: warehouse.name);
      _error = null;
    });
  }

  void _save() {
    if (_productId.isEmpty) {
      setState(() => _error = '请先选择商品');
      return;
    }
    if (widget.spec.counted) {
      if (!DecimalMath.isValid(_counted.text)) {
        setState(() => _error = '实盘数量格式不正确');
        return;
      }
      if (DecimalMath.isNegative(_counted.text)) {
        setState(() => _error = '实盘数量不能为负数');
        return;
      }
    } else if (!DecimalMath.isPositive(_quantity.text)) {
      setState(() => _error = '数量必须大于 0');
      return;
    }
    if (widget.spec.priced) {
      if (_price.text.trim().isNotEmpty && !DecimalMath.isValid(_price.text)) {
        setState(() => _error = '单价格式不正确');
        return;
      }
      if (DecimalMath.isNegative(_price.text)) {
        setState(() => _error = '单价不能为负数');
        return;
      }
    }
    if (widget.spec.nextWarehouse) {
      if (_targetWarehouse == null) {
        setState(() => _error = '请选择调入仓库');
        return;
      }
      if (_targetWarehouse!.id == widget.headerWarehouseId) {
        setState(() => _error = '调入仓库不能与调出仓库相同');
        return;
      }
    }
    if (_sourceRemaining.isNotEmpty) {
      final over = DecimalMath.compare(_quantity.text, _sourceRemaining);
      if (over != null && over > 0) {
        setState(
          () => _error = '数量超过源单剩余 ${Money.formatQuantity(_sourceRemaining)}',
        );
        return;
      }
    }

    String? unitName;
    for (final choice in _unitChoices) {
      if (choice.id == _unitId) {
        unitName = choice.name;
        break;
      }
    }
    final line = DocLineDraft(
      localKey: widget.initial?.localKey ?? '',
      sourceLineId: _sourceLineId,
      productId: _productId,
      productCode: _productCode,
      productName: _productName,
      spec: _spec,
      skuId: _skuId,
      unitId: _unitId,
      unitName: unitName ?? widget.initial?.unitName ?? '',
      unitChoices: _unitChoices,
      quantity: widget.spec.counted ? '' : _quantity.text.trim(),
      countedQuantity: widget.spec.counted ? _counted.text.trim() : '',
      unitPrice: widget.spec.priced ? _price.text.trim() : '',
      targetWarehouse: widget.spec.nextWarehouse ? _targetWarehouse : null,
      batchNo: _batch.text.trim(),
      trackBatch: _trackBatch,
      sourceOrdered: _sourceOrdered,
      sourceFulfilled: _sourceFulfilled,
      sourceReturned: _sourceReturned,
      sourceRemaining: _sourceRemaining,
    );
    widget.onSave(line);
    Navigator.of(context).pop();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final capabilities = ref.watch(capabilitiesProvider);
    final pricePolicy = fieldPolicyOf(
      capabilities,
      widget.spec.policyResource,
      'unit_price',
    );
    final amountPolicy = fieldPolicyOf(
      capabilities,
      widget.spec.policyResource,
      'amount',
    );
    final amount = DecimalMath.multiply(_quantity.text, _price.text);
    final viewInsets = MediaQuery.viewInsetsOf(context);
    final availableHeight =
        MediaQuery.sizeOf(context).height - viewInsets.bottom;

    return Padding(
      padding: EdgeInsets.only(
        left: 16,
        right: 16,
        top: 12,
        bottom: viewInsets.bottom + 16,
      ),
      child: SizedBox(
        height: availableHeight * 0.9,
        child: SingleChildScrollView(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Text(
                    widget.initial == null ? '添加明细' : '编辑明细',
                    style: theme.textTheme.titleLarge,
                  ),
                  const Spacer(),
                  IconButton(
                    tooltip: '关闭',
                    onPressed: () => Navigator.of(context).pop(),
                    icon: const Icon(Icons.close),
                  ),
                ],
              ),
              const SizedBox(height: 4),
              if (_searching)
                SizedBox(
                  height: 280,
                  child: ProductSearchPanel(
                    autoFocus: widget.initial == null,
                    onSelected: _selectProduct,
                  ),
                )
              else ...[
                _SelectedProductCard(
                  code: _productCode,
                  name: _productName,
                  spec: _spec,
                  onChange: _sourceLineId.isEmpty
                      ? () => setState(() => _searching = true)
                      : null,
                ),
                if (_sourceLineId.isNotEmpty) ...[
                  const SizedBox(height: 10),
                  _SourceLineSummary(
                    ordered: _sourceOrdered,
                    fulfilled: _sourceFulfilled,
                    returned: _sourceReturned,
                    remaining: _sourceRemaining,
                  ),
                ],
                const SizedBox(height: 14),
                if (widget.spec.counted)
                  TextField(
                    key: const ValueKey('line_counted_quantity'),
                    controller: _counted,
                    keyboardType: const TextInputType.numberWithOptions(
                      decimal: true,
                    ),
                    onChanged: (_) => setState(() {}),
                    decoration: const InputDecoration(
                      labelText: '实盘数量',
                      hintText: '0',
                    ),
                  )
                else
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        child: TextField(
                          key: const ValueKey('line_quantity'),
                          controller: _quantity,
                          keyboardType: const TextInputType.numberWithOptions(
                            decimal: true,
                          ),
                          onChanged: (_) => setState(() {}),
                          decoration: const InputDecoration(
                            labelText: '数量',
                            hintText: '0',
                          ),
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: _unitChoices.isEmpty
                            ? InputDecorator(
                                decoration: const InputDecoration(
                                  labelText: '单位',
                                ),
                                child: Text(widget.initial?.unitName ?? '—'),
                              )
                            : DropdownButtonFormField<String>(
                                initialValue:
                                    _unitChoices.any(
                                      (choice) => choice.id == _unitId,
                                    )
                                    ? _unitId
                                    : _unitChoices.first.id,
                                decoration: const InputDecoration(
                                  labelText: '单位',
                                ),
                                items: [
                                  for (final choice in _unitChoices)
                                    DropdownMenuItem(
                                      value: choice.id,
                                      child: Text(choice.name),
                                    ),
                                ],
                                onChanged: (value) {
                                  if (value == null) return;
                                  setState(() => _unitId = value);
                                },
                              ),
                      ),
                    ],
                  ),
                if (widget.spec.counted && _unitChoices.isNotEmpty) ...[
                  const SizedBox(height: 12),
                  DropdownButtonFormField<String>(
                    initialValue:
                        _unitChoices.any((choice) => choice.id == _unitId)
                        ? _unitId
                        : _unitChoices.first.id,
                    decoration: const InputDecoration(labelText: '单位'),
                    items: [
                      for (final choice in _unitChoices)
                        DropdownMenuItem(
                          value: choice.id,
                          child: Text(choice.name),
                        ),
                    ],
                    onChanged: (value) {
                      if (value == null) return;
                      setState(() => _unitId = value);
                    },
                  ),
                ],
                if (widget.spec.nextWarehouse) ...[
                  const SizedBox(height: 12),
                  InkWell(
                    key: const ValueKey('line_target_warehouse'),
                    onTap: _pickTargetWarehouse,
                    borderRadius: BorderRadius.circular(14),
                    child: InputDecorator(
                      decoration: const InputDecoration(
                        labelText: '调入仓库',
                        suffixIcon: Icon(Icons.expand_more),
                      ),
                      child: Text(_targetWarehouse?.name ?? '请选择调入仓库'),
                    ),
                  ),
                ],
                if (widget.spec.priced) ...[
                  const SizedBox(height: 12),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Expanded(
                        child: TextField(
                          key: const ValueKey('line_unit_price'),
                          controller: _price,
                          keyboardType: const TextInputType.numberWithOptions(
                            decimal: true,
                          ),
                          onChanged: (_) => setState(() {}),
                          decoration: InputDecoration(
                            labelText: '单价',
                            hintText: pricePolicy == FieldPolicy.masked
                                ? '价格已脱敏，可手动录入'
                                : '0.00',
                            prefixText: '¥ ',
                          ),
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: InputDecorator(
                          decoration: const InputDecoration(labelText: '金额'),
                          child: MoneyText(
                            amount.isEmpty ? '0' : amount,
                            policy: amountPolicy,
                            symbol: '¥',
                            style: theme.textTheme.titleMedium?.copyWith(
                              fontFeatures: const [
                                FontFeature.tabularFigures(),
                              ],
                            ),
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
                const SizedBox(height: 12),
                TextField(
                  key: const ValueKey('line_batch'),
                  controller: _batch,
                  decoration: InputDecoration(
                    labelText: _trackBatch ? '批次号（建议录入）' : '批次号（可选）',
                    hintText: '扫码或手输批次',
                    suffixIcon: const Icon(Icons.qr_code_scanner),
                  ),
                ),
                if (_error != null) ...[
                  const SizedBox(height: 10),
                  Text(
                    _error!,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: scheme.error,
                    ),
                  ),
                ],
                const SizedBox(height: 18),
                FilledButton.icon(
                  key: const ValueKey('line_save'),
                  onPressed: _save,
                  icon: const Icon(Icons.check),
                  label: const Text('确定'),
                ),
                const SizedBox(height: 6),
                Text(
                  widget.spec.hasSource
                      ? '数量上限受源单剩余数量约束，服务端会再次校验。'
                      : '同商品多批次请分多行录入；单位换算按商品默认换算率计算。',
                  textAlign: TextAlign.center,
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _SourceLineSummary extends StatelessWidget {
  const _SourceLineSummary({
    required this.ordered,
    required this.fulfilled,
    required this.returned,
    required this.remaining,
  });

  final String ordered;
  final String fulfilled;
  final String returned;
  final String remaining;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: scheme.tertiaryContainer.withValues(alpha: 0.55),
        borderRadius: BorderRadius.circular(12),
      ),
      child: Wrap(
        spacing: 12,
        runSpacing: 4,
        children: [
          Text(
            '源单 ${Money.formatQuantity(ordered)}',
            style: theme.textTheme.labelSmall,
          ),
          Text(
            '已履约 ${Money.formatQuantity(fulfilled)}',
            style: theme.textTheme.labelSmall,
          ),
          Text(
            '已退货 ${Money.formatQuantity(returned)}',
            style: theme.textTheme.labelSmall,
          ),
          Text(
            '剩余 ${Money.formatQuantity(remaining)}',
            style: theme.textTheme.labelSmall?.copyWith(
              color: scheme.primary,
              fontWeight: FontWeight.w700,
            ),
          ),
        ],
      ),
    );
  }
}

class _SelectedProductCard extends StatelessWidget {
  const _SelectedProductCard({
    required this.code,
    required this.name,
    required this.spec,
    required this.onChange,
  });

  final String code;
  final String name;
  final String? spec;
  final VoidCallback? onChange;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      padding: const EdgeInsets.fromLTRB(14, 12, 8, 12),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Row(
        children: [
          Container(
            width: 38,
            height: 38,
            decoration: BoxDecoration(
              color: scheme.primaryContainer,
              borderRadius: BorderRadius.circular(11),
            ),
            child: Icon(
              Icons.widgets_outlined,
              size: 19,
              color: scheme.onPrimaryContainer,
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
                Text(
                  <String>[
                    code,
                    if (spec?.isNotEmpty ?? false) spec!,
                  ].join(' · '),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          if (onChange != null)
            TextButton(onPressed: onChange, child: const Text('更换')),
        ],
      ),
    );
  }
}
