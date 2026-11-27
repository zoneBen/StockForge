import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/utils/decimal_math.dart';
import '../../data/models/master_data.dart';
import '../../shared/widgets/money_text.dart';
import '../masterdata/product_search_panel.dart';
import 'purchase_receipt_editor_controller.dart';
import 'purchase_receipt_ui.dart';

Future<void> showPurchaseLineSheet(
  BuildContext context, {
  EditorLine? initial,
  required ValueChanged<EditorLine> onSave,
}) {
  return showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (_) => _LineEditorSheet(initial: initial, onSave: onSave),
  );
}

class _LineEditorSheet extends ConsumerStatefulWidget {
  const _LineEditorSheet({this.initial, required this.onSave});

  final EditorLine? initial;
  final ValueChanged<EditorLine> onSave;

  @override
  ConsumerState<_LineEditorSheet> createState() => _LineEditorSheetState();
}

class _LineEditorSheetState extends ConsumerState<_LineEditorSheet> {
  late final TextEditingController _quantity;
  late final TextEditingController _price;
  late final TextEditingController _batch;

  String _productId = '';
  String _productCode = '';
  String _productName = '';
  String? _spec;
  String _skuId = '';
  String _unitId = '';
  List<UnitChoice> _unitChoices = const <UnitChoice>[];
  bool _trackBatch = false;
  bool _searching = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    final initial = widget.initial;
    _quantity = TextEditingController(text: initial?.quantity ?? '');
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
      _trackBatch = initial.trackBatch;
    }
  }

  @override
  void dispose() {
    _quantity.dispose();
    _price.dispose();
    _batch.dispose();
    super.dispose();
  }

  void _selectProduct(Product product) {
    setState(() {
      _productId = product.id;
      _productCode = product.code;
      _productName = product.name;
      _spec = product.spec;
      _skuId = product.defaultSkuId;
      _unitId = product.baseUnitId;
      _unitChoices = <UnitChoice>[
        UnitChoice(id: product.baseUnitId, name: product.baseUnitName),
        for (final conversion in product.unitConversions)
          UnitChoice(
            id: conversion.unitId,
            name: conversion.unitName,
            ratioToBase: conversion.ratioToBase,
          ),
      ];
      _trackBatch = product.trackBatch;
      _searching = false;
      if (product.purchasePrice != null && _price.text.isEmpty) {
        _price.text = product.purchasePrice!;
      }
      _error = null;
    });
  }

  void _save() {
    if (_productId.isEmpty) {
      setState(() => _error = '请先选择商品');
      return;
    }
    if (!DecimalMath.isPositive(_quantity.text)) {
      setState(() => _error = '数量必须大于 0');
      return;
    }
    if (_price.text.trim().isNotEmpty && !DecimalMath.isValid(_price.text)) {
      setState(() => _error = '单价格式不正确');
      return;
    }
    if (DecimalMath.isNegative(_price.text)) {
      setState(() => _error = '单价不能为负数');
      return;
    }
    String? unitName;
    for (final choice in _unitChoices) {
      if (choice.id == _unitId) {
        unitName = choice.name;
        break;
      }
    }
    final line = EditorLine(
      localKey: widget.initial?.localKey ?? '',
      productId: _productId,
      productCode: _productCode,
      productName: _productName,
      spec: _spec,
      skuId: _skuId,
      unitId: _unitId,
      unitName: unitName ?? widget.initial?.unitName ?? '',
      unitChoices: _unitChoices,
      quantity: _quantity.text.trim(),
      unitPrice: _price.text.trim(),
      batchNo: _batch.text.trim(),
      trackBatch: _trackBatch,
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
      PurchaseReceiptUi.policyResource,
      'unit_price',
    );
    final amountPolicy = fieldPolicyOf(
      capabilities,
      PurchaseReceiptUi.policyResource,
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
                  onChange: () => setState(() => _searching = true),
                ),
                const SizedBox(height: 14),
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
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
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
                  '同商品多批次请分多行录入；单位换算按商品默认换算率计算。',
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
  final VoidCallback onChange;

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
          TextButton(onPressed: onChange, child: const Text('更换')),
        ],
      ),
    );
  }
}
