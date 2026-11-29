import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/session_controller.dart';
import '../../core/permissions/permissions.dart';
import '../../shared/widgets/empty_state.dart';
import '../../app/theme.dart';

/// Finance entry hub; each destination is permission-gated independently.
class FinanceHubPage extends ConsumerWidget {
  const FinanceHubPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(sessionControllerProvider);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final entries = <_FinanceEntry>[
      _FinanceEntry(
        path: '/finance/accounts',
        title: '资金账户',
        caption: '账户余额与收支台账',
        icon: Icons.account_balance_wallet_outlined,
        permission: Perm.financeAccountView,
        accent: scheme.primary,
      ),
      _FinanceEntry(
        path: '/finance/payments',
        title: '收付款',
        caption: '收款 / 付款 / 资金转账',
        icon: Icons.payments_outlined,
        permission: Perm.financePaymentView,
        accent: scheme.tertiary,
      ),
      _FinanceEntry(
        path: '/finance/arap',
        title: '应收应付',
        caption: '未结单据与账龄分析',
        icon: Icons.account_balance_outlined,
        permission: Perm.financeARAPView,
        accent: scheme.secondary,
      ),
      _FinanceEntry(
        path: '/finance/partner-ledger',
        title: '往来流水',
        caption: '伙伴对账流水与逐笔余额',
        icon: Icons.receipt_long_outlined,
        permission: Perm.financeARAPView,
        accent: scheme.primary,
      ),
      _FinanceEntry(
        path: '/finance/partner-statements',
        title: '月度对账单',
        caption: '月度快照、审核与不可变明细',
        icon: Icons.fact_check_outlined,
        permission: Perm.financeARAPView,
        accent: scheme.tertiary,
      ),
    ];
    final visible = entries
        .where((entry) => session.can(entry.permission))
        .toList(growable: false);
    if (visible.isEmpty) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有财务查看权限',
        message: '财务模块仅对具备资金账户、收付款或应收应付权限的账号开放。',
      );
    }
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 10, 16, 24),
      children: [
        Container(
          padding: const EdgeInsets.all(18),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(22),
            gradient: const LinearGradient(
              begin: Alignment.topLeft,
              end: Alignment.bottomRight,
              colors: [ForgeColors.steel, Color(0xFF1F3448)],
            ),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(
                '财务',
                style: TextStyle(
                  color: Colors.white,
                  fontSize: 22,
                  fontWeight: FontWeight.w800,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                '账户余额、收付款过账与应收应付账龄。金额按字段策略脱敏。',
                style: theme.textTheme.bodySmall?.copyWith(
                  color: Colors.white.withValues(alpha: 0.72),
                  height: 1.45,
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),
        for (final entry in visible) ...[
          Card(
            key: ValueKey('finance_hub_${entry.path}'),
            child: InkWell(
              onTap: () => context.go(entry.path),
              borderRadius: BorderRadius.circular(12),
              child: Padding(
                padding: const EdgeInsets.fromLTRB(14, 14, 14, 14),
                child: Row(
                  children: [
                    Container(
                      width: 44,
                      height: 44,
                      decoration: BoxDecoration(
                        color: entry.accent.withValues(alpha: 0.12),
                        borderRadius: BorderRadius.circular(13),
                      ),
                      child: Icon(entry.icon, color: entry.accent, size: 22),
                    ),
                    const SizedBox(width: 14),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(entry.title, style: theme.textTheme.titleMedium),
                          const SizedBox(height: 3),
                          Text(
                            entry.caption,
                            style: theme.textTheme.bodySmall?.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                          ),
                        ],
                      ),
                    ),
                    Icon(Icons.chevron_right, color: scheme.onSurfaceVariant),
                  ],
                ),
              ),
            ),
          ),
          const SizedBox(height: 10),
        ],
      ],
    );
  }
}

class _FinanceEntry {
  const _FinanceEntry({
    required this.path,
    required this.title,
    required this.caption,
    required this.icon,
    required this.permission,
    required this.accent,
  });

  final String path;
  final String title;
  final String caption;
  final IconData icon;
  final String permission;
  final Color accent;
}
