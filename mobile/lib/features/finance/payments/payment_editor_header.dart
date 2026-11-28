import 'package:flutter/material.dart';

import '../../../core/permissions/capabilities.dart';
import '../../../data/models/finance.dart';
import '../../../shared/widgets/money_text.dart';
import '../finance_ui.dart';
import 'payment_editor_controller.dart';

/// Header card of the receipt/payment/transfer editor.
class PaymentEditorHeader extends StatelessWidget {
  const PaymentEditorHeader({
    super.key,
    required this.state,
    required this.amountPolicy,
    required this.amountVisible,
    required this.amountController,
    required this.remarkController,
    required this.onPickDate,
    required this.onPickPartner,
    required this.onPickAccount,
    required this.onPickSource,
    required this.onPickTarget,
    required this.onAmountChanged,
    required this.onRemarkChanged,
  });

  final PaymentEditorState state;
  final FieldPolicy amountPolicy;
  final bool amountVisible;
  final TextEditingController amountController;
  final TextEditingController remarkController;
  final VoidCallback onPickDate;
  final VoidCallback? onPickPartner;
  final VoidCallback? onPickAccount;
  final VoidCallback? onPickSource;
  final VoidCallback? onPickTarget;
  final ValueChanged<String> onAmountChanged;
  final ValueChanged<String> onRemarkChanged;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final editable = state.editable;
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 14, 14, 14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Container(
                  width: 38,
                  height: 38,
                  decoration: BoxDecoration(
                    color: scheme.primary.withValues(alpha: 0.1),
                    borderRadius: BorderRadius.circular(12),
                  ),
                  child: Icon(
                    FinanceUi.paymentIcon(state.paymentType),
                    color: scheme.primary,
                    size: 20,
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        state.isNew ? '新建${state.typeLabel}' : state.typeLabel,
                        style: theme.textTheme.titleMedium,
                      ),
                      const SizedBox(height: 2),
                      Text(
                        state.isNew
                            ? '保存为草稿，审核后过账'
                            : state.docNo.isEmpty
                            ? state.paymentId
                            : state.docNo,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                if (!state.isNew) FinanceStatusPill(status: state.status),
              ],
            ),
            const SizedBox(height: 14),
            PaymentTileRow(
              icon: Icons.event_outlined,
              label: '单据日期',
              value: state.docDate,
              onTap: editable ? onPickDate : null,
            ),
            if (!state.isTransfer) ...[
              PaymentTileRow(
                icon: Icons.business_outlined,
                label: state.paymentType == FinanceTypes.receipt
                    ? '收款客户'
                    : '付款供应商',
                value: state.partner?.name,
                onTap: editable ? onPickPartner : null,
              ),
              PaymentTileRow(
                icon: Icons.account_balance_wallet_outlined,
                label: '资金账户',
                value: state.account?.name,
                onTap: editable ? onPickAccount : null,
              ),
            ] else ...[
              PaymentTileRow(
                icon: Icons.call_made,
                label: '转出账户',
                value: state.account?.name,
                onTap: editable ? onPickSource : null,
              ),
              PaymentTileRow(
                icon: Icons.call_received,
                label: '转入账户',
                value: state.targetAccount?.name,
                onTap: editable ? onPickTarget : null,
              ),
            ],
            const SizedBox(height: 10),
            if (amountVisible)
              TextField(
                key: const ValueKey('payment_amount'),
                controller: amountController,
                readOnly: !editable,
                keyboardType: const TextInputType.numberWithOptions(
                  decimal: true,
                ),
                onChanged: onAmountChanged,
                decoration: const InputDecoration(
                  labelText: '金额',
                  prefixText: '¥ ',
                  hintText: '0.00',
                ),
              )
            else
              InputDecorator(
                decoration: const InputDecoration(labelText: '金额'),
                child: MoneyText(
                  state.amount.isEmpty ? null : state.amount,
                  policy: amountPolicy,
                  symbol: '¥',
                  style: theme.textTheme.titleMedium,
                ),
              ),
            const SizedBox(height: 10),
            TextField(
              key: const ValueKey('payment_remark'),
              controller: remarkController,
              readOnly: !editable,
              maxLines: 2,
              maxLength: 500,
              onChanged: onRemarkChanged,
              decoration: const InputDecoration(
                labelText: '备注',
                hintText: '可选',
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class PaymentTileRow extends StatelessWidget {
  const PaymentTileRow({
    super.key,
    required this.icon,
    required this.label,
    required this.value,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final String? value;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final hasValue = value != null && value!.isNotEmpty;
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(10),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 9, horizontal: 2),
        child: Row(
          children: [
            Icon(icon, size: 17, color: scheme.onSurfaceVariant),
            const SizedBox(width: 8),
            Text(
              label,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Text(
                hasValue ? value! : '请选择',
                textAlign: TextAlign.right,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.bodyMedium?.copyWith(
                  color: hasValue ? scheme.onSurface : scheme.onSurfaceVariant,
                  fontWeight: hasValue ? FontWeight.w600 : FontWeight.w400,
                ),
              ),
            ),
            if (onTap != null) ...[
              const SizedBox(width: 4),
              Icon(
                Icons.chevron_right,
                size: 18,
                color: scheme.onSurfaceVariant,
              ),
            ],
          ],
        ),
      ),
    );
  }
}
