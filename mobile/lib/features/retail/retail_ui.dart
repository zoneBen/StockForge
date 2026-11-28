import 'package:flutter/material.dart';

import '../../data/models/retail.dart';

/// Presentation helpers for the retail counter.
abstract final class RetailUi {
  static IconData paymentIcon(String method) {
    return switch (method) {
      RetailPaymentMethods.cash => Icons.payments_outlined,
      RetailPaymentMethods.wechat => Icons.chat_bubble_outline,
      RetailPaymentMethods.alipay => Icons.account_balance_wallet_outlined,
      RetailPaymentMethods.bank => Icons.account_balance_outlined,
      _ => Icons.credit_card_outlined,
    };
  }

  static Color paymentColor(String method, ColorScheme scheme) {
    return switch (method) {
      RetailPaymentMethods.cash => scheme.primary,
      RetailPaymentMethods.wechat => const Color(0xFF1AAD19),
      RetailPaymentMethods.alipay => const Color(0xFF1677FF),
      RetailPaymentMethods.bank => scheme.tertiary,
      _ => scheme.onSurfaceVariant,
    };
  }
}
