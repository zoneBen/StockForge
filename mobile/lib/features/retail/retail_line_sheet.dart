import 'package:flutter/material.dart';

import '../../core/utils/decimal_math.dart';
import '../../core/utils/money.dart';
import 'retail_cart.dart';

typedef RetailLineEdit = ({String quantity, String unitPrice});

/// Edits the quantity and unit price of one cart line as decimal strings.
Future<RetailLineEdit?> showRetailLineEditor(
  BuildContext context,
  RetailCartLine line,
) {
  return showModalBottomSheet<RetailLineEdit>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) => Padding(
      padding: EdgeInsets.only(
        left: 16,
        right: 16,
        top: 12,
        bottom: MediaQuery.viewInsetsOf(sheetContext).bottom + 16,
      ),
      child: _RetailLineSheet(line: line),
    ),
  );
}

class _RetailLineSheet extends StatefulWidget {
  const _RetailLineSheet({required this.line});

  final RetailCartLine line;

  @override
  State<_RetailLineSheet> createState() => _RetailLineSheetState();
}

class _RetailLineSheetState extends State<_RetailLineSheet> {
  late final TextEditingController _quantity = TextEditingController(
    text: widget.line.quantity,
  );
  late final TextEditingController _price = TextEditingController(
    text: widget.line.unitPrice,
  );
  String? _error;

  @override
  void dispose() {
    _quantity.dispose();
    _price.dispose();
    super.dispose();
  }

  void _save() {
    final quantity = _quantity.text.trim();
    final unitPrice = _price.text.trim();
    if (!DecimalMath.isPositive(quantity)) {
      setState(() => _error = '数量必须大于 0');
      return;
    }
    if (!DecimalMath.isPositive(unitPrice)) {
      setState(() => _error = '单价必须大于 0');
      return;
    }
    Navigator.of(context).pop((quantity: quantity, unitPrice: unitPrice));
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final amount = DecimalMath.multiply(_quantity.text, _price.text);

    return SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Center(
            child: Container(
              width: 42,
              height: 4,
              margin: const EdgeInsets.only(bottom: 14),
              decoration: BoxDecoration(
                color: scheme.outlineVariant,
                borderRadius: BorderRadius.circular(2),
              ),
            ),
          ),
          Text(
            widget.line.productName,
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w700,
            ),
          ),
          const SizedBox(height: 2),
          Text(
            widget.line.productCode,
            style: theme.textTheme.bodySmall?.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 16),
          TextField(
            key: const ValueKey('retail_line_qty_input'),
            controller: _quantity,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            onChanged: (_) => setState(() => _error = null),
            decoration: InputDecoration(
              labelText: '数量',
              suffixText: widget.line.unitName,
              prefixIcon: const Icon(Icons.numbers_outlined),
            ),
          ),
          const SizedBox(height: 12),
          TextField(
            key: const ValueKey('retail_line_price_input'),
            controller: _price,
            keyboardType: const TextInputType.numberWithOptions(decimal: true),
            onChanged: (_) => setState(() => _error = null),
            decoration: const InputDecoration(
              labelText: '单价',
              prefixText: '¥ ',
              prefixIcon: Icon(Icons.sell_outlined),
            ),
          ),
          const SizedBox(height: 14),
          Row(
            children: [
              Text(
                '小计',
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
              const Spacer(),
              Text(
                amount.isEmpty ? '—' : '¥${Money.format(amount)}',
                style: theme.textTheme.titleMedium?.copyWith(
                  fontWeight: FontWeight.w800,
                  fontFeatures: const [FontFeature.tabularFigures()],
                ),
              ),
            ],
          ),
          if (_error != null) ...[
            const SizedBox(height: 8),
            Text(
              _error!,
              style: theme.textTheme.bodySmall?.copyWith(color: scheme.error),
            ),
          ],
          const SizedBox(height: 18),
          SizedBox(
            width: double.infinity,
            child: FilledButton.icon(
              key: const ValueKey('retail_line_save'),
              onPressed: _save,
              icon: const Icon(Icons.check),
              label: const Text('更新明细'),
            ),
          ),
        ],
      ),
    );
  }
}
