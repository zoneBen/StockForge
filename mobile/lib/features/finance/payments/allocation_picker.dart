import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_error.dart';
import '../../../core/utils/decimal_math.dart';
import '../../../core/utils/money.dart';
import '../../../data/models/finance.dart';
import '../../../data/models/finance_allocation.dart';
import '../../../data/repositories/finance_repository.dart';

/// Opens the AR/AP open-bill allocation picker.
///
/// [family] is AR for receipts and AP for payments. Only bills with a positive
/// open amount for the selected partner are offered. The returned drafts are
/// still re-validated by the editor and the server before saving/approving.
Future<List<AllocationDraft>?> showAllocationPicker(
  BuildContext context, {
  required String family,
  required String partnerId,
  required String paymentAmount,
  required List<AllocationDraft> existing,
}) {
  return showModalBottomSheet<List<AllocationDraft>>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) => Padding(
      padding: EdgeInsets.only(
        left: 12,
        right: 12,
        top: 12,
        bottom: MediaQuery.viewInsetsOf(sheetContext).bottom + 12,
      ),
      child: SizedBox(
        height: MediaQuery.sizeOf(sheetContext).height * 0.82,
        child: AllocationPickerSheet(
          family: family,
          partnerId: partnerId,
          paymentAmount: paymentAmount,
          existing: existing,
        ),
      ),
    ),
  );
}

class AllocationPickerSheet extends ConsumerStatefulWidget {
  const AllocationPickerSheet({
    super.key,
    required this.family,
    required this.partnerId,
    required this.paymentAmount,
    required this.existing,
  });

  final String family;
  final String partnerId;
  final String paymentAmount;
  final List<AllocationDraft> existing;

  @override
  ConsumerState<AllocationPickerSheet> createState() =>
      _AllocationPickerSheetState();
}

class _AllocationPickerSheetState extends ConsumerState<AllocationPickerSheet> {
  final Map<String, TextEditingController> _controllers =
      <String, TextEditingController>{};
  final Set<String> _selected = <String>{};
  List<FinanceBill> _bills = const <FinanceBill>[];
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    for (final draft in widget.existing) {
      _selected.add(draft.billId);
      _controllers[draft.billId] = TextEditingController(text: draft.amount);
    }
    Future<void>.microtask(_load);
  }

  @override
  void dispose() {
    for (final controller in _controllers.values) {
      controller.dispose();
    }
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final result = await ref
          .read(financeRepositoryProvider)
          .listArap(
            type: widget.family,
            partnerId: widget.partnerId,
            pageSize: 200,
          );
      if (!mounted) return;
      final open = result.rows
          .where(
            (bill) =>
                DecimalMath.isValid(bill.openDebt) &&
                DecimalMath.isPositive(bill.openDebt),
          )
          .toList(growable: false);
      for (final bill in open) {
        _controllers.putIfAbsent(bill.id, () => TextEditingController());
      }
      setState(() {
        _bills = open;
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

  String get _selectedTotal {
    return DecimalMath.sum(
      _bills
          .where((bill) => _selected.contains(bill.id))
          .map((bill) => _controllers[bill.id]?.text ?? ''),
    );
  }

  String? get _validationError {
    if (_selected.isEmpty) return null;
    final total = _selectedTotal;
    if (!DecimalMath.isValid(widget.paymentAmount) ||
        !DecimalMath.isPositive(widget.paymentAmount)) {
      return '请先在编辑页输入收付款金额';
    }
    final compared = DecimalMath.compare(total, widget.paymentAmount);
    if (compared != null && compared > 0) {
      return '分摊合计不能超过 ${Money.format(widget.paymentAmount)}';
    }
    for (final bill in _bills.where((bill) => _selected.contains(bill.id))) {
      final amount = _controllers[bill.id]?.text ?? '';
      if (!DecimalMath.isValid(amount) || !DecimalMath.isPositive(amount)) {
        return '单据 ${bill.docNo} 的分摊金额必须大于 0';
      }
      final compared = DecimalMath.compare(amount, bill.openDebt);
      if (compared != null && compared > 0) {
        return '单据 ${bill.docNo} 的分摊金额超过未结金额';
      }
    }
    return null;
  }

  void _toggle(FinanceBill bill, bool? value) {
    setState(() {
      if (value == true) {
        _selected.add(bill.id);
        final controller = _controllers[bill.id]!;
        if (controller.text.trim().isEmpty) {
          controller.text = DecimalMath.normalize(bill.openDebt);
        }
      } else {
        _selected.remove(bill.id);
      }
    });
  }

  void _apply() {
    final error = _validationError;
    if (error != null) {
      setState(() => _error = error);
      return;
    }
    final drafts = <AllocationDraft>[
      for (final bill in _bills)
        if (_selected.contains(bill.id))
          AllocationDraft(
            billId: bill.id,
            docNo: bill.docNo,
            openDebt: bill.openDebt ?? '',
            amount: (_controllers[bill.id]?.text ?? '').trim(),
            docType: bill.docType,
            docDate: bill.docDate,
          ),
    ];
    Navigator.of(context).pop(drafts);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final validation = _validationError;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    '选择${FinanceFamilies.label(widget.family)}单据',
                    style: theme.textTheme.titleLarge,
                  ),
                  const SizedBox(height: 2),
                  Text(
                    '仅显示该往来单位有未结金额的单据',
                    style: theme.textTheme.labelSmall?.copyWith(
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
        const SizedBox(height: 6),
        Row(
          children: [
            Text(
              '已选 ${_selected.length} 张',
              style: theme.textTheme.labelMedium?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
            const Spacer(),
            Text(
              '分摊 ¥${Money.format(_selectedTotal)}',
              style: theme.textTheme.labelMedium?.copyWith(
                fontWeight: FontWeight.w700,
                color: scheme.primary,
              ),
            ),
          ],
        ),
        const SizedBox(height: 4),
        Text(
          '收款/付款金额 ¥${Money.format(widget.paymentAmount)}',
          style: theme.textTheme.labelSmall?.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        if (validation != null) ...[
          const SizedBox(height: 4),
          Text(
            validation,
            key: const ValueKey('allocation_picker_validation'),
            style: theme.textTheme.labelSmall?.copyWith(color: scheme.error),
          ),
        ],
        const SizedBox(height: 8),
        Expanded(child: _body(theme)),
        const SizedBox(height: 8),
        Row(
          children: [
            Expanded(
              child: OutlinedButton(
                onPressed: () {
                  setState(() {
                    _selected.clear();
                    for (final controller in _controllers.values) {
                      controller.text = '';
                    }
                  });
                },
                child: const Text('清空选择'),
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: FilledButton.icon(
                key: const ValueKey('allocation_picker_apply'),
                onPressed: _loading || validation != null ? null : _apply,
                icon: const Icon(Icons.check),
                label: const Text('确定分摊'),
              ),
            ),
          ],
        ),
      ],
    );
  }

  Widget _body(ThemeData theme) {
    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_error != null) {
      return Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              _error!,
              textAlign: TextAlign.center,
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.error,
              ),
            ),
            const SizedBox(height: 10),
            OutlinedButton(onPressed: _load, child: const Text('重试')),
          ],
        ),
      );
    }
    if (_bills.isEmpty) {
      return Center(
        child: Text(
          '该往来单位暂无未结${FinanceFamilies.label(widget.family)}单据',
          style: theme.textTheme.bodyMedium?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
      );
    }
    return ListView.separated(
      itemCount: _bills.length,
      separatorBuilder: (_, _) => const SizedBox(height: 6),
      itemBuilder: (context, index) {
        final bill = _bills[index];
        final selected = _selected.contains(bill.id);
        final controller = _controllers[bill.id]!;
        return Card(
          margin: EdgeInsets.zero,
          child: Column(
            children: [
              CheckboxListTile(
                key: ValueKey('allocation_bill_${bill.id}'),
                value: selected,
                onChanged: (value) => _toggle(bill, value),
                controlAffinity: ListTileControlAffinity.leading,
                title: Text(
                  bill.docNo,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
                subtitle: Text(
                  '${bill.typeLabel} · ${bill.docDate} · 未结 ¥${Money.format(bill.openDebt)}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              if (selected)
                Padding(
                  padding: const EdgeInsets.fromLTRB(52, 0, 12, 10),
                  child: TextField(
                    key: ValueKey('allocation_amount_${bill.id}'),
                    controller: controller,
                    keyboardType: const TextInputType.numberWithOptions(
                      decimal: true,
                    ),
                    onChanged: (_) => setState(() {}),
                    decoration: InputDecoration(
                      isDense: true,
                      labelText: '分摊金额',
                      prefixText: '¥ ',
                      helperText: '最多 ¥${Money.format(bill.openDebt)}',
                    ),
                  ),
                ),
            ],
          ),
        );
      },
    );
  }
}
