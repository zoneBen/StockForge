import 'package:flutter/material.dart';

import '../../../core/permissions/capabilities.dart';
import '../../../core/utils/money.dart';
import '../../../data/models/finance_allocation.dart';
import '../../../shared/widgets/money_text.dart';
import 'payment_editor_controller.dart';

/// Allocation list inside the receipt/payment editor.
class PaymentAllocationSection extends StatelessWidget {
  const PaymentAllocationSection({
    super.key,
    required this.state,
    required this.amountPolicy,
    required this.onPick,
    required this.onAmountChanged,
    required this.onRemove,
  });

  final PaymentEditorState state;
  final FieldPolicy amountPolicy;
  final VoidCallback? onPick;
  final void Function(String billId, String amount) onAmountChanged;
  final ValueChanged<String> onRemove;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 10, 14, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Icon(Icons.link_outlined, size: 18, color: scheme.primary),
                const SizedBox(width: 6),
                Text('单据分摊', style: theme.textTheme.titleSmall),
                const Spacer(),
                if (onPick != null)
                  TextButton.icon(
                    key: const ValueKey('payment_pick_allocations'),
                    onPressed: onPick,
                    icon: const Icon(Icons.add, size: 16),
                    label: const Text('选择单据'),
                  ),
              ],
            ),
            if (state.partner == null)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Text(
                  '选择往来单位后可从未结单据中分摊。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              )
            else if (state.allocations.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Text(
                  '未分摊。未分摊金额将作为预收/预付。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              )
            else
              for (final draft in state.allocations)
                _AllocationRow(
                  draft: draft,
                  amountPolicy: amountPolicy,
                  editable: state.editable,
                  onAmountChanged: (value) =>
                      onAmountChanged(draft.billId, value),
                  onRemove: state.editable
                      ? () => onRemove(draft.billId)
                      : null,
                ),
            if (state.allocations.isNotEmpty) ...[
              const SizedBox(height: 6),
              Row(
                children: [
                  Text(
                    '已分摊 ¥${Money.format(state.allocated)}',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.primary,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const Spacer(),
                  Text(
                    '剩余 ¥${Money.format(state.remaining)}',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _AllocationRow extends StatelessWidget {
  const _AllocationRow({
    required this.draft,
    required this.amountPolicy,
    required this.editable,
    required this.onAmountChanged,
    required this.onRemove,
  });

  final AllocationDraft draft;
  final FieldPolicy amountPolicy;
  final bool editable;
  final ValueChanged<String> onAmountChanged;
  final VoidCallback? onRemove;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.only(top: 8),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  draft.docNo,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                Text(
                  '未结 ¥${Money.format(draft.openDebt)}',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(width: 10),
          SizedBox(
            width: 128,
            child: amountPolicy == FieldPolicy.visible && editable
                ? TextFormField(
                    key: ValueKey('payment_alloc_${draft.billId}'),
                    initialValue: draft.amount,
                    keyboardType: const TextInputType.numberWithOptions(
                      decimal: true,
                    ),
                    onChanged: onAmountChanged,
                    decoration: const InputDecoration(
                      isDense: true,
                      prefixText: '¥ ',
                    ),
                  )
                : MoneyText(
                    draft.amount,
                    policy: amountPolicy,
                    symbol: '¥',
                    style: theme.textTheme.bodyMedium,
                  ),
          ),
          if (onRemove != null)
            IconButton(
              tooltip: '移除',
              onPressed: onRemove,
              icon: const Icon(Icons.close, size: 18),
            ),
        ],
      ),
    );
  }
}
