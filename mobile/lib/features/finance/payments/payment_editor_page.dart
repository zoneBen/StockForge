import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/auth/capabilities_provider.dart';
import '../../../core/permissions/capabilities.dart';
import '../../../core/permissions/permissions.dart';
import '../../../data/models/finance.dart';
import '../../../shared/widgets/empty_state.dart';
import '../../../shared/widgets/money_text.dart';
import '../../masterdata/pickers.dart';
import '../finance_ui.dart';
import 'allocation_picker.dart';
import 'payment_editor_actions.dart';
import 'payment_editor_allocations.dart';
import 'payment_editor_controller.dart';
import 'payment_editor_header.dart';

/// Create/edit page for a receipt, payment or fund transfer.
class PaymentEditorPage extends ConsumerStatefulWidget {
  const PaymentEditorPage({
    super.key,
    this.paymentType = FinanceTypes.receipt,
    this.paymentId = '',
  });

  final String paymentType;
  final String paymentId;

  @override
  ConsumerState<PaymentEditorPage> createState() => _PaymentEditorPageState();
}

class _PaymentEditorPageState extends ConsumerState<PaymentEditorPage> {
  final TextEditingController _amount = TextEditingController();
  final TextEditingController _remark = TextEditingController();
  bool _hydrated = false;

  @override
  void dispose() {
    _amount.dispose();
    _remark.dispose();
    super.dispose();
  }

  PaymentEditorArgs get _args =>
      (paymentType: widget.paymentType, paymentId: widget.paymentId);

  void _hydrate(PaymentEditorState state) {
    if (_hydrated || state.loading) return;
    _hydrated = true;
    _amount.text = state.amount;
    _remark.text = state.remark;
  }

  Future<void> _pickPartner(
    PaymentEditorState state,
    PaymentEditorController controller,
  ) async {
    final type = state.paymentType == FinanceTypes.receipt
        ? 'CUSTOMER'
        : 'SUPPLIER';
    final partner = await pickPartner(
      context,
      ref,
      type: type,
      title: state.paymentType == FinanceTypes.receipt ? '选择收款客户' : '选择付款供应商',
    );
    if (partner != null) {
      controller.setPartner(FinanceRef(id: partner.id, name: partner.name));
    }
  }

  Future<void> _pickAccount(
    PaymentEditorState state,
    PaymentEditorController controller, {
    required bool target,
  }) async {
    final accounts = state.accounts
        .where(
          (account) =>
              account.enabled && (!target || account.id != state.account?.id),
        )
        .toList(growable: false);
    if (accounts.isEmpty) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(const SnackBar(content: Text('暂无可用资金账户，请先创建账户')));
      return;
    }
    final balancePolicy = fieldPolicyOf(
      ref.read(capabilitiesProvider),
      FinanceUi.accountPolicy,
      'balance',
    );
    final picked = await showModalBottomSheet<FinanceAccount>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (sheetContext) => _AccountPickerSheet(
        title: target ? '选择转入账户' : '选择资金账户',
        accounts: accounts,
        balancePolicy: balancePolicy,
      ),
    );
    if (picked != null) {
      final refValue = FinanceRef(id: picked.id, name: picked.name);
      if (target) {
        controller.setTargetAccount(refValue);
      } else {
        controller.setAccount(refValue);
      }
    }
  }

  Future<void> _pickAllocations(
    PaymentEditorState state,
    PaymentEditorController controller,
  ) async {
    final partner = state.partner;
    final family = FinanceTypes.familyForPayment(state.paymentType);
    if (partner == null || family == null) return;
    final drafts = await showAllocationPicker(
      context,
      family: family,
      partnerId: partner.id,
      paymentAmount: state.amount,
      existing: state.allocations,
    );
    if (drafts != null) controller.setAllocations(drafts);
  }

  Future<void> _confirmAction(
    String title,
    String message,
    Future<PaymentActionOutcome> Function() action,
  ) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(title),
        content: Text(message),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: const Text('确认'),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    final outcome = await action();
    if (!mounted) return;
    await _handleOutcome(outcome);
  }

  Future<void> _handleOutcome(
    PaymentActionOutcome outcome, {
    String success = '操作成功',
  }) async {
    if (outcome.ok) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(success)));
      return;
    }
    if (outcome.conflict) {
      final refresh = await showDialog<bool>(
        context: context,
        builder: (dialogContext) => AlertDialog(
          title: const Text('数据已被修改'),
          content: Text(outcome.message ?? '该单据已被其他用户修改，请刷新后重试。'),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(dialogContext).pop(false),
              child: const Text('保留当前页'),
            ),
            FilledButton(
              onPressed: () => Navigator.of(dialogContext).pop(true),
              child: const Text('刷新'),
            ),
          ],
        ),
      );
      if (refresh == true) {
        final controller = ref.read(
          paymentEditorControllerProvider(_args).notifier,
        );
        await controller.load();
        if (mounted) {
          _hydrated = false;
          setState(() {});
        }
      }
      return;
    }
    final message = outcome.message ?? '操作失败';
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          outcome.traceId == null
              ? message
              : '$message\nTrace: ${outcome.traceId}',
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final canView = ref.watch(canProvider(Perm.financePaymentView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有收付款查看权限',
        message: '需要 finance.payment.view。',
      );
    }
    final provider = paymentEditorControllerProvider(_args);
    final state = ref.watch(provider);
    final controller = ref.read(provider.notifier);
    _hydrate(state);
    final caps = ref.watch(capabilitiesProvider);
    final isTransfer = state.isTransfer;
    final canCreate =
        caps?.can(
          isTransfer ? Perm.financeTransferCreate : Perm.financePaymentCreate,
        ) ??
        false;
    final canEdit = caps?.can(Perm.financePaymentEdit) ?? false;
    final canApprove =
        caps?.can(
          isTransfer ? Perm.financeTransferApprove : Perm.financePaymentApprove,
        ) ??
        false;
    final canVoid = caps?.can(Perm.financePaymentVoid) ?? false;
    final amountPolicy = fieldPolicyOf(caps, FinanceUi.paymentPolicy, 'amount');
    final amountVisible = amountPolicy == FieldPolicy.visible;

    if (state.loading) {
      return const Center(child: CircularProgressIndicator());
    }

    final showSave =
        amountVisible &&
        (state.isNew
            ? canCreate
            : state.status == FinanceStatuses.draft && canEdit);

    return Column(
      children: [
        Expanded(
          child: ListView(
            padding: const EdgeInsets.fromLTRB(12, 8, 12, 16),
            children: [
              PaymentEditorHeader(
                state: state,
                amountPolicy: amountPolicy,
                amountVisible: amountVisible,
                amountController: _amount,
                remarkController: _remark,
                onPickDate: () async {
                  final picked = await FinanceUi.pickDate(
                    context,
                    initial: FinanceUi.parseDate(state.docDate),
                    helpText: '选择单据日期',
                  );
                  if (picked != null) {
                    controller.setDocDate(FinanceUi.formatDate(picked));
                  }
                },
                onPickPartner: state.isTransfer
                    ? null
                    : () => _pickPartner(state, controller),
                onPickAccount: isTransfer
                    ? null
                    : () => _pickAccount(state, controller, target: false),
                onPickSource: isTransfer
                    ? () => _pickAccount(state, controller, target: false)
                    : null,
                onPickTarget: isTransfer
                    ? () => _pickAccount(state, controller, target: true)
                    : null,
                onAmountChanged: controller.setAmount,
                onRemarkChanged: controller.setRemark,
              ),
              if (!isTransfer) ...[
                const SizedBox(height: 12),
                PaymentAllocationSection(
                  state: state,
                  amountPolicy: amountPolicy,
                  onPick: state.editable
                      ? () => _pickAllocations(state, controller)
                      : null,
                  onAmountChanged: controller.updateAllocationAmount,
                  onRemove: controller.removeAllocation,
                ),
              ],
              if (state.error != null) ...[
                const SizedBox(height: 12),
                Text(
                  state.error!,
                  key: const ValueKey('payment_editor_error'),
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: Theme.of(context).colorScheme.error,
                  ),
                ),
              ],
            ],
          ),
        ),
        PaymentActionsBar(
          state: state,
          showSave: showSave,
          canApprove: canApprove,
          canVoid: canVoid,
          onSave: () async {
            final outcome = await controller.save();
            if (!mounted) return;
            await _handleOutcome(
              outcome,
              success: state.isNew ? '单据已保存' : '单据已更新',
            );
          },
          onApprove: () => _confirmAction(
            '审核确认',
            '审核后将更新账户余额和单据核销金额，确定继续？',
            controller.approve,
          ),
          onUnapprove: () => _confirmAction(
            '反审核确认',
            '反审核将回滚账户余额与核销金额，单据回到草稿，确定继续？',
            controller.unapprove,
          ),
          onVoid: () => _confirmAction(
            '作废确认',
            '作废后不可恢复；已审核单据会同步回滚余额与核销，确定继续？',
            controller.voidPayment,
          ),
        ),
      ],
    );
  }
}

class _AccountPickerSheet extends StatelessWidget {
  const _AccountPickerSheet({
    required this.title,
    required this.accounts,
    required this.balancePolicy,
  });

  final String title;
  final List<FinanceAccount> accounts;
  final FieldPolicy balancePolicy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.6,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 18, 12, 8),
            child: Row(
              children: [
                Text(title, style: theme.textTheme.titleLarge),
                const Spacer(),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
          ),
          Divider(color: theme.colorScheme.outlineVariant),
          Expanded(
            child: ListView.separated(
              itemCount: accounts.length,
              separatorBuilder: (_, _) => Divider(
                height: 1,
                color: theme.colorScheme.outlineVariant.withValues(alpha: 0.5),
              ),
              itemBuilder: (context, index) {
                final account = accounts[index];
                return ListTile(
                  leading: Icon(
                    FinanceUi.accountIcon(account.accountType),
                    color: theme.colorScheme.primary,
                  ),
                  title: Text(account.name),
                  subtitle: Text(account.typeLabel),
                  trailing: MoneyText(
                    account.balance,
                    policy: balancePolicy,
                    symbol: '¥',
                  ),
                  onTap: () => Navigator.of(context).pop(account),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}
