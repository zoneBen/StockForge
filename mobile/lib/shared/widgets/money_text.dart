import 'package:flutter/material.dart';

import '../../core/permissions/capabilities.dart';
import '../../core/utils/money.dart';

/// Renders a money string according to the current user's field policy.
///
/// `hidden` never shows a value, `masked` shows a fixed placeholder, and
/// `visible` formats the decimal string with grouping.
class MoneyText extends StatelessWidget {
  const MoneyText(
    this.amount, {
    super.key,
    this.policy = FieldPolicy.visible,
    this.fractionDigits = 2,
    this.symbol,
    this.style,
    this.hiddenPlaceholder = '已隐藏',
    this.maskedPlaceholder = Money.defaultMask,
  });

  final String? amount;
  final FieldPolicy policy;
  final int fractionDigits;
  final String? symbol;
  final TextStyle? style;
  final String hiddenPlaceholder;
  final String maskedPlaceholder;

  @override
  Widget build(BuildContext context) {
    final (text, semantics) = switch (policy) {
      FieldPolicy.hidden => (hiddenPlaceholder, '金额已按权限隐藏'),
      FieldPolicy.masked => (maskedPlaceholder, '金额已按权限脱敏'),
      FieldPolicy.visible => (
        '${symbol ?? ''}${Money.format(amount, fractionDigits: fractionDigits)}',
        '金额 ${Money.format(amount, fractionDigits: fractionDigits)}',
      ),
    };

    return Semantics(
      label: semantics,
      excludeSemantics: true,
      child: Text(
        text,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: style,
      ),
    );
  }
}
