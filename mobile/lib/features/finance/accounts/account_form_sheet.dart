import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/utils/decimal_math.dart';
import '../../../data/models/finance.dart';
import '../../../data/repositories/finance_repository.dart';
import 'accounts_controller.dart';

/// Opens the create/edit bottom sheet. [account] null means create.
Future<bool?> showAccountFormSheet(
  BuildContext context, {
  FinanceAccount? account,
}) {
  return showModalBottomSheet<bool>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) => Padding(
      padding: EdgeInsets.only(
        left: 16,
        right: 16,
        top: 16,
        bottom: MediaQuery.viewInsetsOf(sheetContext).bottom + 16,
      ),
      child: AccountFormSheet(account: account),
    ),
  );
}

class AccountFormSheet extends ConsumerStatefulWidget {
  const AccountFormSheet({super.key, this.account});

  final FinanceAccount? account;

  @override
  ConsumerState<AccountFormSheet> createState() => _AccountFormSheetState();
}

class _AccountFormSheetState extends ConsumerState<AccountFormSheet> {
  late final TextEditingController _name;
  late final TextEditingController _initial;
  late String _type;
  late bool _enabled;
  String? _error;

  bool get _isEdit => widget.account != null;

  @override
  void initState() {
    super.initState();
    final account = widget.account;
    _name = TextEditingController(text: account?.name ?? '');
    _initial = TextEditingController(text: account?.initialAmount ?? '');
    _type = account?.accountType ?? FinanceAccountTypes.cash;
    _enabled = account?.enabled ?? true;
  }

  @override
  void dispose() {
    _name.dispose();
    _initial.dispose();
    super.dispose();
  }

  Future<void> _save(AccountsController controller) async {
    final name = _name.text.trim();
    if (name.isEmpty) {
      setState(() => _error = '请输入账户名称');
      return;
    }
    final initialText = _initial.text.trim();
    if (!_isEdit && initialText.isNotEmpty) {
      if (!DecimalMath.isValid(initialText) ||
          DecimalMath.isNegative(initialText)) {
        setState(() => _error = '初始金额必须是不小于 0 的数字');
        return;
      }
    }
    setState(() => _error = null);
    final payload = FinanceAccountPayload(
      name: name,
      accountType: _type,
      initialAmount: _isEdit ? null : initialText,
      enabled: _enabled,
    );
    final message = _isEdit
        ? await controller.updateAccount(widget.account!.id, payload)
        : await controller.createAccount(payload);
    if (!mounted) return;
    if (message == null) {
      Navigator.of(context).pop(true);
    } else {
      setState(() => _error = message);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final state = ref.watch(accountsControllerProvider);
    final controller = ref.read(accountsControllerProvider.notifier);
    return SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Text(
                _isEdit ? '编辑资金账户' : '新增资金账户',
                style: theme.textTheme.titleLarge,
              ),
              const Spacer(),
              IconButton(
                tooltip: '关闭',
                onPressed: state.saving
                    ? null
                    : () => Navigator.of(context).pop(),
                icon: const Icon(Icons.close),
              ),
            ],
          ),
          const SizedBox(height: 8),
          TextField(
            key: const ValueKey('account_name'),
            controller: _name,
            textInputAction: TextInputAction.next,
            decoration: const InputDecoration(
              labelText: '账户名称',
              prefixIcon: Icon(Icons.badge_outlined),
            ),
          ),
          const SizedBox(height: 12),
          DropdownButtonFormField<String>(
            key: const ValueKey('account_type'),
            initialValue: _type,
            decoration: const InputDecoration(
              labelText: '账户类型',
              prefixIcon: Icon(Icons.category_outlined),
            ),
            items: [
              for (final type in FinanceAccountTypes.all)
                DropdownMenuItem(
                  value: type,
                  child: Text(FinanceAccountTypes.label(type)),
                ),
            ],
            onChanged: state.saving
                ? null
                : (value) {
                    if (value != null) setState(() => _type = value);
                  },
          ),
          const SizedBox(height: 12),
          if (!_isEdit)
            TextField(
              key: const ValueKey('account_initial'),
              controller: _initial,
              keyboardType: const TextInputType.numberWithOptions(
                decimal: true,
              ),
              decoration: const InputDecoration(
                labelText: '初始金额',
                prefixText: '¥ ',
                hintText: '0.00',
              ),
            )
          else
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: theme.colorScheme.surfaceContainerLow,
                borderRadius: BorderRadius.circular(12),
              ),
              child: Row(
                children: [
                  Icon(
                    Icons.lock_outline,
                    size: 16,
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      '余额与初始金额由审核/反审核维护，编辑时不可修改。',
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: theme.colorScheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          const SizedBox(height: 12),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: const Text('启用账户'),
            subtitle: const Text('停用账户不可用于新的收付款'),
            value: _enabled,
            onChanged: state.saving
                ? null
                : (value) => setState(() => _enabled = value),
          ),
          if (_error != null) ...[
            const SizedBox(height: 4),
            Text(
              _error!,
              key: const ValueKey('account_form_error'),
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.error,
              ),
            ),
          ],
          const SizedBox(height: 12),
          FilledButton.icon(
            key: const ValueKey('account_save'),
            onPressed: state.saving ? null : () => _save(controller),
            icon: state.saving
                ? const SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.save_outlined),
            label: Text(state.saving ? '保存中…' : '保存'),
          ),
        ],
      ),
    );
  }
}
