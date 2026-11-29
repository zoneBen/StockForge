import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/utils/date_utils.dart';
import '../../data/models/document.dart';
import '../../data/models/stock.dart';
import '../../data/repositories/documents_repository.dart';

/// Admin-only stock correction: creates an approved OTHER_IN / OTHER_OUT
/// document with a mandatory reason, keeping an immutable inventory ledger.
Future<bool?> showStockCorrectionSheet(
  BuildContext context,
  WidgetRef ref,
  StockItem item,
) {
  return showDialog<bool>(
    context: context,
    barrierDismissible: false,
    builder: (_) => _StockCorrectionDialog(item: item),
  );
}

class _StockCorrectionDialog extends ConsumerStatefulWidget {
  const _StockCorrectionDialog({required this.item});

  final StockItem item;

  @override
  ConsumerState<_StockCorrectionDialog> createState() =>
      _StockCorrectionDialogState();
}

class _StockCorrectionDialogState
    extends ConsumerState<_StockCorrectionDialog> {
  final _quantity = TextEditingController();
  final _reason = TextEditingController();
  bool _increase = true;
  bool _saving = false;
  String? _error;

  @override
  void dispose() {
    _quantity.dispose();
    _reason.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final quantity = double.tryParse(_quantity.text.trim());
    final reason = _reason.text.trim();
    if (quantity == null || quantity <= 0) {
      setState(() => _error = '修正数量必须大于 0');
      return;
    }
    final current = double.tryParse(widget.item.quantity) ?? 0;
    if (!_increase && quantity > current) {
      setState(() => _error = '盘亏数量不能超过当前库存');
      return;
    }
    if (reason.length < 2) {
      setState(() => _error = '请填写修正原因');
      return;
    }
    setState(() {
      _saving = true;
      _error = null;
    });
    final repository = ref.read(documentsRepositoryProvider);
    try {
      final created = await repository.createDocument(
        DocumentPayload(
          docType: _increase ? 'OTHER_IN' : 'OTHER_OUT',
          docDate: DateFmt.formatDocDate(DateTime.now()),
          warehouseId: widget.item.warehouseId,
          remark: '库存修正：$reason',
          lines: <DocumentLineInput>[
            DocumentLineInput(
              productId: widget.item.productId,
              skuId: widget.item.skuId == '0' ? '' : widget.item.skuId,
              unitId: widget.item.unitId,
              quantity: _quantity.text.trim(),
              unitPrice: _increase ? (widget.item.avgCost ?? '0') : '0',
              remark: reason,
            ),
          ],
        ),
      );
      await repository.submit(created.id);
      await repository.approve(created.id);
      if (mounted) {
        Navigator.of(context).pop(true);
      }
    } on Exception catch (error) {
      if (mounted) {
        setState(() {
          _saving = false;
          _error = error.toString();
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final item = widget.item;
    return AlertDialog(
      title: const Text('库存修正'),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              '${item.productName} · ${item.warehouseName}',
              style: theme.textTheme.titleSmall,
            ),
            const SizedBox(height: 2),
            Text(
              '当前库存 ${item.quantity} ${item.unitName}',
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 14),
            SegmentedButton<bool>(
              segments: const <ButtonSegment<bool>>[
                ButtonSegment(value: true, label: Text('盘盈')),
                ButtonSegment(value: false, label: Text('盘亏')),
              ],
              selected: <bool>{_increase},
              onSelectionChanged: _saving
                  ? null
                  : (selection) => setState(() => _increase = selection.first),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: _quantity,
              enabled: !_saving,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: InputDecoration(
                labelText: '修正数量',
                suffixText: item.unitName,
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: _reason,
              enabled: !_saving,
              maxLength: 200,
              maxLines: 3,
              decoration: const InputDecoration(
                labelText: '修正原因（必填）',
                hintText: '例如：盘点差异、历史数据纠正',
              ),
            ),
            if (_error != null) ...[
              const SizedBox(height: 8),
              Text(_error!, style: TextStyle(color: theme.colorScheme.error)),
            ],
            const SizedBox(height: 4),
            Text(
              '保存后自动生成并审核“${_increase ? '其他入库' : '其他出库'}”单据，'
              '库存流水保持可追溯，历史记录不会被修改。',
              style: theme.textTheme.labelSmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: _saving ? null : () => Navigator.of(context).pop(false),
          child: const Text('取消'),
        ),
        FilledButton(
          onPressed: _saving ? null : _submit,
          child: _saving
              ? const SizedBox(
                  width: 18,
                  height: 18,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : const Text('保存修正'),
        ),
      ],
    );
  }
}
