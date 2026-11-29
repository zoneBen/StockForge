import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_error.dart';
import '../../../data/models/account_adjustment.dart';
import '../../../data/models/finance.dart';
import '../../../data/repositories/finance_repository.dart';
import '../../../shared/widgets/money_text.dart';

enum _AdjustDirection { increase, decrease }

/// Reason-required balance correction sheet. Returns true when saved.
Future<bool> showAccountAdjustmentSheet(
  BuildContext context, {
  required FinanceAccount account,
}) async {
  final saved = await showModalBottomSheet<bool>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) => _AccountAdjustmentSheet(account: account),
  );
  return saved ?? false;
}

/// Reversal sheet used from the adjustment history. Returns true when saved.
Future<bool> showAdjustmentReverseSheet(
  BuildContext context, {
  required AccountAdjustment adjustment,
}) async {
  final saved = await showModalBottomSheet<bool>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) => _AdjustmentReverseSheet(adjustment: adjustment),
  );
  return saved ?? false;
}

class _AccountAdjustmentSheet extends ConsumerStatefulWidget {
  const _AccountAdjustmentSheet({required this.account});

  final FinanceAccount account;

  @override
  ConsumerState<_AccountAdjustmentSheet> createState() =>
      _AccountAdjustmentSheetState();
}

class _AccountAdjustmentSheetState
    extends ConsumerState<_AccountAdjustmentSheet> {
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _reason = TextEditingController();
  _AdjustDirection _direction = _AdjustDirection.increase;
  bool _saving = false;
  String? _error;

  static final RegExp _amountPattern = RegExp(r'^\d+(\.\d{1,4})?$');

  @override
  void dispose() {
    _amount.dispose();
    _reason.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_saving) return;
    final amount = _amount.text.trim();
    final reason = _reason.text.trim();
    if (!_amountPattern.hasMatch(amount) ||
        !RegExp(r'[1-9]').hasMatch(amount)) {
      setState(() => _error = '请输入大于 0 的调整金额，最多 4 位小数');
      return;
    }
    if (reason.runes.length < 2) {
      setState(() => _error = '请填写至少 2 个字的调整原因');
      return;
    }
    setState(() {
      _saving = true;
      _error = null;
    });
    final signed = _direction == _AdjustDirection.decrease
        ? '-$amount'
        : amount;
    try {
      await ref
          .read(financeRepositoryProvider)
          .adjustAccount(widget.account.id, amount: signed, reason: reason);
      if (!mounted) return;
      Navigator.of(context).pop(true);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _saving = false;
        _error = error.message;
      });
    } on Exception catch (error) {
      if (!mounted) return;
      setState(() {
        _saving = false;
        _error = error.toString();
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: EdgeInsets.only(
        left: 18,
        right: 18,
        top: 18,
        bottom: MediaQuery.viewInsetsOf(context).bottom + 18,
      ),
      child: SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text('余额调整', style: theme.textTheme.titleLarge),
                ),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.of(context).pop(false),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
            Text(
              '${widget.account.name} · 当前余额 ',
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
            MoneyText(
              widget.account.balance,
              symbol: '¥',
              style: theme.textTheme.titleMedium?.copyWith(
                fontWeight: FontWeight.w800,
              ),
            ),
            const SizedBox(height: 14),
            SegmentedButton<_AdjustDirection>(
              key: const ValueKey('adjustment_direction'),
              segments: const [
                ButtonSegment(
                  value: _AdjustDirection.increase,
                  label: Text('增加余额'),
                  icon: Icon(Icons.add, size: 16),
                ),
                ButtonSegment(
                  value: _AdjustDirection.decrease,
                  label: Text('减少余额'),
                  icon: Icon(Icons.remove, size: 16),
                ),
              ],
              selected: <_AdjustDirection>{_direction},
              showSelectedIcon: false,
              onSelectionChanged: (selection) {
                if (selection.isNotEmpty) {
                  setState(() => _direction = selection.first);
                }
              },
            ),
            const SizedBox(height: 12),
            TextField(
              key: const ValueKey('adjustment_amount'),
              controller: _amount,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: const InputDecoration(
                labelText: '调整金额',
                hintText: '例如 100.00',
                prefixText: '¥ ',
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              key: const ValueKey('adjustment_reason'),
              controller: _reason,
              minLines: 2,
              maxLines: 4,
              maxLength: 500,
              decoration: const InputDecoration(
                labelText: '调整原因（必填）',
                hintText: '说明调整依据，保存后不可修改，仅可冲正',
                alignLabelWithHint: true,
              ),
            ),
            if (_error != null) ...[
              const SizedBox(height: 4),
              Text(
                _error!,
                style: theme.textTheme.bodySmall?.copyWith(color: scheme.error),
              ),
            ],
            const SizedBox(height: 12),
            FilledButton.icon(
              key: const ValueKey('adjustment_submit'),
              onPressed: _saving ? null : _submit,
              icon: _saving
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.save_outlined),
              label: const Text('保存调整'),
            ),
            const SizedBox(height: 6),
            Text(
              '调整会立即更新账户余额并写入审计记录。',
              style: theme.textTheme.labelSmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AdjustmentReverseSheet extends ConsumerStatefulWidget {
  const _AdjustmentReverseSheet({required this.adjustment});

  final AccountAdjustment adjustment;

  @override
  ConsumerState<_AdjustmentReverseSheet> createState() =>
      _AdjustmentReverseSheetState();
}

class _AdjustmentReverseSheetState
    extends ConsumerState<_AdjustmentReverseSheet> {
  final TextEditingController _reason = TextEditingController();
  bool _saving = false;
  String? _error;

  @override
  void dispose() {
    _reason.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_saving) return;
    final reason = _reason.text.trim();
    if (reason.runes.length < 2) {
      setState(() => _error = '请填写至少 2 个字的冲正原因');
      return;
    }
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await ref
          .read(financeRepositoryProvider)
          .reverseAdjustment(widget.adjustment.id, reason: reason);
      if (!mounted) return;
      Navigator.of(context).pop(true);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _saving = false;
        _error = error.message;
      });
    } on Exception catch (error) {
      if (!mounted) return;
      setState(() {
        _saving = false;
        _error = error.toString();
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final adjustment = widget.adjustment;
    return Padding(
      padding: EdgeInsets.only(
        left: 18,
        right: 18,
        top: 18,
        bottom: MediaQuery.viewInsetsOf(context).bottom + 18,
      ),
      child: SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text('冲正调整', style: theme.textTheme.titleLarge),
                ),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.of(context).pop(false),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
            Text(
              '${adjustment.docNo} · ${adjustment.direction == 'IN' ? '增加' : '减少'} '
              '${adjustment.amount}',
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 4),
            Text(adjustment.reason, style: theme.textTheme.bodySmall),
            const SizedBox(height: 12),
            TextField(
              key: const ValueKey('adjustment_reverse_reason'),
              controller: _reason,
              minLines: 2,
              maxLines: 4,
              maxLength: 500,
              decoration: const InputDecoration(
                labelText: '冲正原因（必填）',
                hintText: '说明冲正依据，将生成一笔反向调整',
                alignLabelWithHint: true,
              ),
            ),
            if (_error != null) ...[
              const SizedBox(height: 4),
              Text(
                _error!,
                style: theme.textTheme.bodySmall?.copyWith(color: scheme.error),
              ),
            ],
            const SizedBox(height: 8),
            FilledButton.icon(
              key: const ValueKey('adjustment_reverse_submit'),
              onPressed: _saving ? null : _submit,
              icon: _saving
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.undo),
              label: const Text('确认冲正'),
            ),
          ],
        ),
      ),
    );
  }
}
