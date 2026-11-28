import 'package:flutter/material.dart';

import '../../core/utils/date_utils.dart';
import '../../data/models/finance.dart';

/// Shared finance affordances: status colors/pills, type icons, date helpers.
abstract final class FinanceUi {
  static const String accountPolicy = 'finance.account';
  static const String paymentPolicy = 'finance.payment';
  static const String arapPolicy = 'finance.ar_ap';

  static Color statusColor(String status, ColorScheme scheme) {
    return switch (status) {
      FinanceStatuses.draft => scheme.onSurfaceVariant,
      FinanceStatuses.approved => scheme.primary,
      FinanceStatuses.voided => scheme.error,
      _ => scheme.onSurfaceVariant,
    };
  }

  static IconData paymentIcon(String paymentType) => switch (paymentType) {
    FinanceTypes.receipt => Icons.call_received,
    FinanceTypes.payment => Icons.call_made,
    FinanceTypes.transfer => Icons.swap_horiz,
    _ => Icons.payments_outlined,
  };

  static IconData accountIcon(String accountType) => switch (accountType) {
    FinanceAccountTypes.cash => Icons.payments_outlined,
    FinanceAccountTypes.bank => Icons.account_balance_outlined,
    FinanceAccountTypes.wechat => Icons.chat_outlined,
    FinanceAccountTypes.alipay => Icons.account_balance_wallet_outlined,
    _ => Icons.savings_outlined,
  };

  static String signedLabel(String direction) =>
      direction == 'IN' ? '收入' : '支出';

  static DateTime parseDate(String? raw) => DateFmt.parseDocDate(raw);

  static String formatDate(DateTime date) => DateFmt.formatDocDate(date);

  static Future<DateTime?> pickDate(
    BuildContext context, {
    DateTime? initial,
    required String helpText,
  }) {
    final now = DateTime.now();
    final base = initial ?? DateTime(now.year, now.month, now.day);
    return showDatePicker(
      context: context,
      helpText: helpText,
      initialDate: base,
      firstDate: DateTime(2000),
      lastDate: DateTime(2100),
    );
  }
}

class FinanceStatusPill extends StatelessWidget {
  const FinanceStatusPill({super.key, required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final color = FinanceUi.statusColor(status, theme.colorScheme);
    return FinancePill(label: FinanceStatuses.label(status), color: color);
  }
}

class FinancePill extends StatelessWidget {
  const FinancePill({
    super.key,
    required this.label,
    required this.color,
    this.icon,
  });

  final String label;
  final Color color;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[
            Icon(icon, size: 12, color: color),
            const SizedBox(width: 3),
          ],
          Text(
            label,
            style: theme.textTheme.labelSmall?.copyWith(
              color: color,
              fontWeight: FontWeight.w700,
            ),
          ),
        ],
      ),
    );
  }
}

/// Compact date filter button with an optional clear action.
class FinanceDateButton extends StatelessWidget {
  const FinanceDateButton({
    super.key,
    required this.label,
    required this.value,
    required this.onPick,
    this.onClear,
  });

  final String label;
  final String? value;
  final VoidCallback onPick;
  final VoidCallback? onClear;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final hasValue = value != null && value!.isNotEmpty;
    return InkWell(
      onTap: onPick,
      borderRadius: BorderRadius.circular(10),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
        decoration: BoxDecoration(
          border: Border.all(color: theme.colorScheme.outlineVariant),
          borderRadius: BorderRadius.circular(10),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Icon(Icons.event_outlined, size: 15),
            const SizedBox(width: 5),
            Text(
              hasValue ? value! : label,
              style: theme.textTheme.labelMedium?.copyWith(
                color: hasValue
                    ? theme.colorScheme.onSurface
                    : theme.colorScheme.onSurfaceVariant,
              ),
            ),
            if (hasValue && onClear != null) ...[
              const SizedBox(width: 4),
              InkWell(onTap: onClear, child: const Icon(Icons.close, size: 14)),
            ],
          ],
        ),
      ),
    );
  }
}

/// Label/value metric used in totals and aging cards.
class FinanceMetric extends StatelessWidget {
  const FinanceMetric({
    super.key,
    required this.label,
    required this.value,
    this.color,
    this.align = CrossAxisAlignment.start,
  });

  final String label;
  final Widget value;
  final Color? color;
  final CrossAxisAlignment align;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      crossAxisAlignment: align,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          label,
          style: theme.textTheme.labelSmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 2),
        DefaultTextStyle.merge(
          style: theme.textTheme.titleSmall?.copyWith(
            color: color ?? theme.colorScheme.onSurface,
            fontWeight: FontWeight.w800,
            fontFeatures: const [FontFeature.tabularFigures()],
          ),
          child: value,
        ),
      ],
    );
  }
}
