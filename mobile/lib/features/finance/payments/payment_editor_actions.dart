import 'package:flutter/material.dart';

import '../../../data/models/finance.dart';
import 'payment_editor_controller.dart';

/// Sticky save/approve/unapprove/void action bar.
class PaymentActionsBar extends StatelessWidget {
  const PaymentActionsBar({
    super.key,
    required this.state,
    required this.showSave,
    required this.canApprove,
    required this.canVoid,
    required this.onSave,
    required this.onApprove,
    required this.onUnapprove,
    required this.onVoid,
  });

  final PaymentEditorState state;
  final bool showSave;
  final bool canApprove;
  final bool canVoid;
  final Future<void> Function() onSave;
  final Future<void> Function() onApprove;
  final Future<void> Function() onUnapprove;
  final Future<void> Function() onVoid;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final buttons = <Widget>[];
    if (showSave) {
      buttons.add(
        Expanded(
          child: FilledButton.icon(
            key: const ValueKey('payment_save'),
            onPressed: state.busy ? null : onSave,
            icon: state.saving
                ? const SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.save_outlined),
            label: Text(state.saving ? '保存中…' : '保存'),
          ),
        ),
      );
    }
    if (!state.isNew && state.status == FinanceStatuses.draft && canApprove) {
      buttons.add(
        Expanded(
          child: FilledButton.tonalIcon(
            key: const ValueKey('payment_approve'),
            onPressed: state.busy ? null : onApprove,
            icon: const Icon(Icons.verified_outlined),
            label: const Text('审核'),
          ),
        ),
      );
    }
    if (!state.isNew &&
        state.status == FinanceStatuses.approved &&
        canApprove) {
      buttons.add(
        Expanded(
          child: OutlinedButton.icon(
            key: const ValueKey('payment_unapprove'),
            onPressed: state.busy ? null : onUnapprove,
            icon: const Icon(Icons.undo),
            label: const Text('反审核'),
          ),
        ),
      );
    }
    if (!state.isNew && state.status != FinanceStatuses.voided && canVoid) {
      buttons.add(
        Expanded(
          child: OutlinedButton.icon(
            key: const ValueKey('payment_void'),
            style: OutlinedButton.styleFrom(foregroundColor: scheme.error),
            onPressed: state.busy ? null : onVoid,
            icon: const Icon(Icons.block),
            label: const Text('作废'),
          ),
        ),
      );
    }
    if (buttons.isEmpty) return const SizedBox.shrink();
    return SafeArea(
      top: false,
      child: Container(
        padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
        decoration: BoxDecoration(
          color: scheme.surfaceContainerLowest,
          border: Border(top: BorderSide(color: scheme.outlineVariant)),
        ),
        child: Row(
          children: [
            for (var index = 0; index < buttons.length; index++) ...[
              if (index > 0) const SizedBox(width: 8),
              buttons[index],
            ],
          ],
        ),
      ),
    );
  }
}
