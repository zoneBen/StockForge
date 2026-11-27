part of 'purchase_receipt_editor_page.dart';

class _ActionBar extends ConsumerWidget {
  const _ActionBar({
    required this.state,
    required this.meta,
    required this.controller,
  });

  final PurchaseEditorState state;
  final DocumentType? meta;
  final PurchaseEditorController controller;

  static const Set<String> _supported = <String>{
    'save_draft',
    'submit',
    'approve',
    'unapprove',
    'void',
  };

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final capabilities = ref.watch(capabilitiesProvider);
    final scheme = Theme.of(context).colorScheme;
    final visible = _visibleActions(capabilities);

    return SafeArea(
      top: false,
      child: Container(
        padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
        decoration: BoxDecoration(
          color: scheme.surfaceContainerLowest,
          border: Border(top: BorderSide(color: scheme.outlineVariant)),
        ),
        child: SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Row(
            children: [
              for (final action in visible)
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 4),
                  child: _ActionButton(
                    action: action,
                    busy: state.busy,
                    onPressed: () => _run(context, ref, action),
                  ),
                ),
              if (visible.isEmpty)
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 8,
                    vertical: 12,
                  ),
                  child: Text(
                    '当前账号没有可执行动作',
                    style: Theme.of(context).textTheme.bodySmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }

  List<String> _visibleActions(Capabilities? capabilities) {
    final actions = PurchaseReceiptUi.actions(meta);
    final stateActions = DocumentStatus.actionsFor(state.status);
    final result = <String>[];
    for (final action in actions) {
      if (!_supported.contains(action)) continue;
      if (!PurchaseReceiptUi.metaAllows(meta, action)) continue;
      if (!stateActions.contains(action)) continue;
      if (state.isNew && (action == 'void' || action == 'approve')) continue;
      if (!_hasPermission(capabilities, action)) continue;
      result.add(action);
    }
    return result;
  }

  bool _hasPermission(Capabilities? capabilities, String action) {
    if (capabilities == null) return false;
    final permission = switch (action) {
      'save_draft' || 'submit' =>
        state.isNew ? Perm.purchaseReceiptCreate : Perm.purchaseReceiptEdit,
      'approve' || 'unapprove' => Perm.purchaseReceiptApprove,
      'void' => Perm.purchaseReceiptVoid,
      _ => Perm.purchaseReceiptView,
    };
    return capabilities.can(permission);
  }

  Future<void> _run(BuildContext context, WidgetRef ref, String action) async {
    if (action == 'approve' || action == 'void') {
      final confirmed = await _confirm(context, action);
      if (!confirmed) return;
    }
    if (!context.mounted) return;
    final future = switch (action) {
      'save_draft' => controller.saveDraft(),
      'submit' => controller.submit(),
      'approve' => controller.approve(),
      'unapprove' => controller.unapprove(),
      'void' => controller.voidDocument(),
      _ => Future<EditorActionOutcome>.value(
        const EditorActionOutcome.failure('不支持的动作'),
      ),
    };
    final outcome = await future;
    if (!context.mounted) return;
    if (outcome.ok) {
      ref.invalidate(purchaseReceiptListControllerProvider);
    }
    await _handleOutcome(context, outcome);
  }

  Future<bool> _confirm(BuildContext context, String action) async {
    final isVoid = action == 'void';
    final result = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(isVoid ? '确认作废？' : '确认审核？'),
        content: Text(
          isVoid ? '作废后单据不可继续流转；已审核的单据会冲回库存。' : '审核后将按明细记入库存，操作前请确认数量与单价。',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(isVoid ? '作废' : '审核'),
          ),
        ],
      ),
    );
    return result ?? false;
  }

  Future<void> _handleOutcome(
    BuildContext context,
    EditorActionOutcome outcome,
  ) async {
    final messenger = ScaffoldMessenger.of(context);
    if (outcome.ok) {
      messenger.showSnackBar(
        SnackBar(content: Text(outcome.message ?? '操作成功')),
      );
      return;
    }
    if (outcome.conflict) {
      final reload = await showDialog<bool>(
        context: context,
        builder: (dialogContext) => AlertDialog(
          title: const Text('数据已被修改'),
          content: Text(
            '服务端版本已变化，请重新加载最新单据。\n'
            '${outcome.message ?? ''}'
            '${outcome.traceId == null ? '' : '\nTrace: ${outcome.traceId}'}',
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(false),
              child: const Text('保留本地'),
            ),
            FilledButton(
              onPressed: () => Navigator.of(dialogContext).pop(true),
              child: const Text('重新加载'),
            ),
          ],
        ),
      );
      if (reload ?? false) await controller.load();
      return;
    }
    messenger.showSnackBar(
      SnackBar(
        content: Text(
          outcome.traceId == null
              ? (outcome.message ?? '操作失败')
              : '${outcome.message ?? '操作失败'} · ${outcome.traceId}',
        ),
      ),
    );
  }
}

class _ActionButton extends StatelessWidget {
  const _ActionButton({
    required this.action,
    required this.busy,
    required this.onPressed,
  });

  final String action;
  final bool busy;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final label = DocumentStatus.actionLabel(action);
    final primary =
        action == 'save_draft' || action == 'submit' || action == 'approve';
    final icon = switch (action) {
      'save_draft' => Icons.save_outlined,
      'submit' => Icons.send_outlined,
      'approve' => Icons.verified_outlined,
      'unapprove' => Icons.undo_outlined,
      'void' => Icons.block_outlined,
      _ => Icons.play_arrow_outlined,
    };
    final onTap = busy ? null : onPressed;
    if (primary) {
      return FilledButton.icon(
        key: ValueKey('action_$action'),
        onPressed: onTap,
        style: FilledButton.styleFrom(
          minimumSize: const Size(72, 46),
          padding: const EdgeInsets.symmetric(horizontal: 14),
        ),
        icon: Icon(icon, size: 18),
        label: Text(label),
      );
    }
    return OutlinedButton.icon(
      key: ValueKey('action_$action'),
      onPressed: onTap,
      style: OutlinedButton.styleFrom(
        minimumSize: const Size(72, 46),
        padding: const EdgeInsets.symmetric(horizontal: 14),
      ),
      icon: Icon(icon, size: 18),
      label: Text(label),
    );
  }
}
