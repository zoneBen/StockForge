import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/session_controller.dart';
import '../../core/permissions/capabilities.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';

class StockPage extends ConsumerWidget {
  const StockPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(sessionControllerProvider);
    final canView = session.can('inventory.stock.view');
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    if (!canView) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: const [
          SizedBox(
            height: 420,
            child: EmptyState(
              icon: Icons.lock_outline,
              title: '没有库存查看权限',
              message: '需要权限 inventory.stock.view。\n请联系管理员调整角色或数据范围。',
            ),
          ),
        ],
      );
    }

    final capabilities = session.capabilities;
    final costPolicy =
        capabilities?.fieldPolicy('inventory.stock', 'cost_price') ??
        FieldPolicy.visible;
    final amountPolicy =
        capabilities?.fieldPolicy('inventory.stock', 'stock_amount') ??
        FieldPolicy.visible;

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
      children: [
        _StockHero(theme: theme, scheme: scheme),
        const SizedBox(height: 16),
        Card(
          child: Padding(
            padding: const EdgeInsets.all(18),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(
                      Icons.visibility_off_outlined,
                      size: 19,
                      color: scheme.primary,
                    ),
                    const SizedBox(width: 8),
                    Text('金额脱敏预览', style: theme.textTheme.titleMedium),
                    const Spacer(),
                    Text(
                      'field_policies',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 14),
                _MoneyRow(
                  label: '库存成本（成本价）',
                  policy: costPolicy,
                  amount: '1234.5',
                  theme: theme,
                  scheme: scheme,
                ),
                const SizedBox(height: 10),
                _MoneyRow(
                  label: '库存金额',
                  policy: amountPolicy,
                  amount: '98765.432',
                  theme: theme,
                  scheme: scheme,
                ),
                const SizedBox(height: 12),
                Text(
                  '示例数据。可见、脱敏、隐藏由服务端字段投影决定，客户端仅按策略呈现。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                    height: 1.4,
                  ),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 16),
        Card(
          child: Padding(
            padding: const EdgeInsets.all(18),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text('M1 接入计划', style: theme.textTheme.titleMedium),
                const SizedBox(height: 4),
                Text(
                  '服务端 /api/v1/inventory/stock 与 /ledger 就绪后启用。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 8),
                const _FeatureRow(
                  icon: Icons.inventory_2_outlined,
                  title: '可用库存',
                  caption: '按仓库与数据范围过滤',
                ),
                const _FeatureRow(
                  icon: Icons.qr_code_scanner,
                  title: '扫码定位',
                  caption: '扫商品条码直接查看批次库存',
                ),
                const _FeatureRow(
                  icon: Icons.history_outlined,
                  title: '台账流水',
                  caption: '出入库明细与库存变化',
                ),
                const _FeatureRow(
                  icon: Icons.tune_outlined,
                  title: '字段策略',
                  caption: '成本价与金额按权限脱敏',
                ),
              ],
            ),
          ),
        ),
      ],
    );
  }
}

class _StockHero extends StatelessWidget {
  const _StockHero({required this.theme, required this.scheme});

  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(20),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(22),
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [scheme.tertiaryContainer, scheme.surfaceContainerLow],
        ),
        border: Border.all(color: scheme.tertiary.withValues(alpha: 0.18)),
      ),
      child: Row(
        children: [
          Container(
            width: 54,
            height: 54,
            decoration: BoxDecoration(
              color: scheme.tertiary,
              borderRadius: BorderRadius.circular(16),
            ),
            child: Icon(Icons.warehouse_outlined, color: scheme.onTertiary),
          ),
          const SizedBox(width: 16),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '库存查询',
                  style: theme.textTheme.titleLarge?.copyWith(
                    color: scheme.onTertiaryContainer,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  'M0 占位页 · 查询、批次与台账在 M1 接入',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onTertiaryContainer.withValues(alpha: 0.8),
                    height: 1.4,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _MoneyRow extends StatelessWidget {
  const _MoneyRow({
    required this.label,
    required this.policy,
    required this.amount,
    required this.theme,
    required this.scheme,
  });

  final String label;
  final FieldPolicy policy;
  final String amount;
  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Expanded(
          child: Text(
            label,
            style: theme.textTheme.bodyMedium?.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
        ),
        MoneyText(
          amount,
          policy: policy,
          symbol: '¥',
          style: theme.textTheme.titleMedium?.copyWith(
            fontFeatures: const [FontFeature.tabularFigures()],
          ),
        ),
      ],
    );
  }
}

class _FeatureRow extends StatelessWidget {
  const _FeatureRow({
    required this.icon,
    required this.title,
    required this.caption,
  });

  final IconData icon;
  final String title;
  final String caption;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(
        children: [
          Icon(icon, size: 19, color: scheme.onSurfaceVariant),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: theme.textTheme.bodyMedium),
                Text(
                  caption,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
            decoration: BoxDecoration(
              color: scheme.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(5),
            ),
            child: Text(
              'M1',
              style: theme.textTheme.labelSmall?.copyWith(
                color: scheme.onSurfaceVariant,
                fontWeight: FontWeight.w700,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
