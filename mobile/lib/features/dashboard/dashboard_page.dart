import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../app/theme.dart';
import '../../core/auth/session_controller.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/document_spec.dart';
import '../documents/document_type_ui.dart';
import 'business_snapshot.dart';

class DashboardPage extends ConsumerWidget {
  const DashboardPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(sessionControllerProvider);
    final capabilities = session.capabilities;
    final roles = capabilities?.user.roles ?? const <String>[];
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final canDocuments = Perm.documentView.any(session.can);
    final canStock = session.can(Perm.stockView);
    final canMasterData = Perm.masterDataView.any(session.can);
    final canFinanceAccounts = session.can(Perm.financeAccountView);
    final canFinancePayments = session.can(Perm.financePaymentView);
    final canFinanceArap = session.can(Perm.financeARAPView);
    final hasFinance =
        canFinanceAccounts || canFinancePayments || canFinanceArap;
    final documentSpecs = DocumentTypes.navigation
        .where((spec) => session.can(spec.viewPermission))
        .toList(growable: false);

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
      children: [
        _HeroCard(
          displayName: session.displayName,
          roles: roles,
          scheme: scheme,
          theme: theme,
        ),
        if (session.can(Perm.reportingDashboardView)) ...[
          const SizedBox(height: 22),
          const BusinessSnapshot(),
        ],
        const SizedBox(height: 22),
        _SectionTitle(title: '快捷入口', caption: 'M2 移动端'),
        const SizedBox(height: 12),
        GridView.count(
          crossAxisCount: 2,
          mainAxisSpacing: 12,
          crossAxisSpacing: 12,
          childAspectRatio: 1.3,
          shrinkWrap: true,
          physics: const NeverScrollableScrollPhysics(),
          children: [
            _QuickActionCard(
              icon: Icons.description_outlined,
              title: '单据中心',
              caption: canDocuments ? '销售 / 采购 / 库存单据' : '无单据权限',
              accent: scheme.primary,
              locked: !canDocuments,
              onTap: canDocuments ? () => context.go('/documents') : null,
            ),
            _QuickActionCard(
              icon: Icons.inventory_2_outlined,
              title: '库存查询',
              caption: canStock ? '余额与台账' : '无库存权限',
              accent: scheme.tertiary,
              locked: !canStock,
              onTap: canStock ? () => context.go('/inventory') : null,
            ),
            _QuickActionCard(
              icon: Icons.dataset_outlined,
              title: '主数据',
              caption: canMasterData ? '商品 / 伙伴 / 仓库' : '无主数据权限',
              accent: scheme.secondary,
              locked: !canMasterData,
              onTap: canMasterData ? () => context.go('/masterdata') : null,
            ),
            _QuickActionCard(
              icon: Icons.tune_outlined,
              title: '系统设置',
              caption: '服务器与账号',
              accent: scheme.onSurfaceVariant,
              onTap: () => context.go('/settings'),
            ),
          ],
        ),
        if (hasFinance) ...[
          const SizedBox(height: 22),
          _SectionTitle(title: '财务', caption: '按权限显示'),
          const SizedBox(height: 12),
          GridView.count(
            crossAxisCount: 2,
            mainAxisSpacing: 12,
            crossAxisSpacing: 12,
            childAspectRatio: 1.42,
            shrinkWrap: true,
            physics: const NeverScrollableScrollPhysics(),
            children: [
              if (canFinanceAccounts)
                _QuickActionCard(
                  icon: Icons.account_balance_wallet_outlined,
                  title: '资金账户',
                  caption: '余额与收支台账',
                  accent: scheme.primary,
                  onTap: () => context.go('/finance/accounts'),
                ),
              if (canFinancePayments)
                _QuickActionCard(
                  icon: Icons.payments_outlined,
                  title: '收付款',
                  caption: '收款 / 付款 / 转账',
                  accent: scheme.tertiary,
                  onTap: () => context.go('/finance/payments'),
                ),
              if (canFinanceArap)
                _QuickActionCard(
                  icon: Icons.account_balance_outlined,
                  title: '应收应付',
                  caption: '未结单据与账龄',
                  accent: scheme.secondary,
                  onTap: () => context.go('/finance/arap'),
                ),
            ],
          ),
        ],
        if (documentSpecs.isNotEmpty) ...[
          const SizedBox(height: 22),
          _SectionTitle(title: '业务单据', caption: '按权限显示'),
          const SizedBox(height: 12),
          GridView.count(
            crossAxisCount: 2,
            mainAxisSpacing: 12,
            crossAxisSpacing: 12,
            childAspectRatio: 1.42,
            shrinkWrap: true,
            physics: const NeverScrollableScrollPhysics(),
            children: [
              for (final spec in documentSpecs) _DocumentEntryCard(spec: spec),
            ],
          ),
        ],
        const SizedBox(height: 16),
        _CapabilityCard(
          theme: theme,
          scheme: scheme,
          permissionCount: capabilities?.permissions.length ?? 0,
          scopeCount: capabilities?.dataScopes.length ?? 0,
          fieldPolicyCount: capabilities?.fieldPolicies.length ?? 0,
          permissionVersion: capabilities?.permissionVersion ?? 0,
          roles: roles,
        ),
        const SizedBox(height: 16),
        Card(
          child: InkWell(
            onTap: canDocuments ? () => context.go('/documents') : null,
            child: Padding(
              padding: const EdgeInsets.all(18),
              child: Row(
                children: [
                  Container(
                    width: 44,
                    height: 44,
                    decoration: BoxDecoration(
                      color: scheme.secondaryContainer,
                      borderRadius: BorderRadius.circular(14),
                    ),
                    child: Icon(
                      Icons.event_note_outlined,
                      color: scheme.onSecondaryContainer,
                    ),
                  ),
                  const SizedBox(width: 14),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text('单据工作台', style: theme.textTheme.titleMedium),
                        const SizedBox(height: 4),
                        Text(
                          canDocuments
                              ? '销售订单、出库、退货、采购退货、调拨与盘点均在手机上完成开单与审核。'
                              : '当前账号没有单据查看权限。',
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                            height: 1.4,
                          ),
                        ),
                      ],
                    ),
                  ),
                  if (canDocuments)
                    Icon(Icons.chevron_right, color: scheme.onSurfaceVariant),
                ],
              ),
            ),
          ),
        ),
      ],
    );
  }
}

class _HeroCard extends StatelessWidget {
  const _HeroCard({
    required this.displayName,
    required this.roles,
    required this.scheme,
    required this.theme,
  });

  final String displayName;
  final List<String> roles;
  final ColorScheme scheme;
  final ThemeData theme;

  @override
  Widget build(BuildContext context) {
    return Container(
      clipBehavior: Clip.antiAlias,
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(26),
        gradient: const LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [ForgeColors.steel, Color(0xFF22364A), ForgeColors.flowBlue],
        ),
      ),
      child: Stack(
        children: [
          Positioned(
            right: -16,
            bottom: -42,
            child: Text(
              'SF',
              style: TextStyle(
                fontSize: 118,
                height: 1,
                fontWeight: FontWeight.w900,
                letterSpacing: -8,
                color: Colors.white.withValues(alpha: 0.06),
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(22),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 10,
                        vertical: 5,
                      ),
                      decoration: BoxDecoration(
                        border: Border.all(
                          color: Colors.white.withValues(alpha: 0.28),
                        ),
                        borderRadius: BorderRadius.circular(999),
                      ),
                      child: const Text(
                        'M2 移动端',
                        style: TextStyle(
                          color: Colors.white,
                          fontSize: 11,
                          fontWeight: FontWeight.w600,
                          letterSpacing: 0.6,
                        ),
                      ),
                    ),
                    const Spacer(),
                    const Icon(
                      Icons.bolt_outlined,
                      color: ForgeColors.forgeOrangeSoft,
                      size: 22,
                    ),
                  ],
                ),
                const SizedBox(height: 22),
                Text(
                  '你好，$displayName',
                  style: theme.textTheme.headlineSmall?.copyWith(
                    color: Colors.white,
                  ),
                ),
                const SizedBox(height: 6),
                Text(
                  '在手机上完成查、扫、审、快改。',
                  style: theme.textTheme.bodyMedium?.copyWith(
                    color: Colors.white.withValues(alpha: 0.74),
                  ),
                ),
                if (roles.isNotEmpty) ...[
                  const SizedBox(height: 16),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      for (final role in roles.take(3))
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 10,
                            vertical: 4,
                          ),
                          decoration: BoxDecoration(
                            color: Colors.white.withValues(alpha: 0.12),
                            borderRadius: BorderRadius.circular(8),
                          ),
                          child: Text(
                            role,
                            style: const TextStyle(
                              color: Colors.white,
                              fontSize: 11,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                        ),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _QuickActionCard extends StatelessWidget {
  const _QuickActionCard({
    required this.icon,
    required this.title,
    required this.caption,
    required this.accent,
    this.locked = false,
    this.onTap,
  });

  final IconData icon;
  final String title;
  final String caption;
  final Color accent;
  final bool locked;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Opacity(
      opacity: locked ? 0.62 : 1,
      child: Card(
        child: InkWell(
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.all(15),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Container(
                      width: 38,
                      height: 38,
                      decoration: BoxDecoration(
                        color: accent.withValues(alpha: 0.12),
                        borderRadius: BorderRadius.circular(12),
                      ),
                      child: Icon(icon, size: 20, color: accent),
                    ),
                    const Spacer(),
                    Icon(
                      locked ? Icons.lock_outline : Icons.arrow_outward,
                      size: 16,
                      color: scheme.onSurfaceVariant,
                    ),
                  ],
                ),
                const Spacer(),
                Text(title, style: theme.textTheme.titleMedium),
                const SizedBox(height: 2),
                Text(
                  caption,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _DocumentEntryCard extends StatelessWidget {
  const _DocumentEntryCard({required this.spec});

  final DocumentTypeSpec spec;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      key: ValueKey('dashboard_doc_${spec.code}'),
      child: InkWell(
        onTap: () => context.go('/documents/${spec.code}'),
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Container(
                    width: 36,
                    height: 36,
                    decoration: BoxDecoration(
                      color: scheme.primary.withValues(alpha: 0.1),
                      borderRadius: BorderRadius.circular(11),
                    ),
                    child: Icon(
                      DocumentTypeUi.iconFor(spec.code),
                      size: 19,
                      color: scheme.primary,
                    ),
                  ),
                  const Spacer(),
                  Icon(
                    Icons.arrow_outward,
                    size: 15,
                    color: scheme.onSurfaceVariant,
                  ),
                ],
              ),
              const Spacer(),
              Text(spec.label, style: theme.textTheme.titleSmall),
              const SizedBox(height: 2),
              Text(
                spec.description,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _CapabilityCard extends StatelessWidget {
  const _CapabilityCard({
    required this.theme,
    required this.scheme,
    required this.permissionCount,
    required this.scopeCount,
    required this.fieldPolicyCount,
    required this.permissionVersion,
    required this.roles,
  });

  final ThemeData theme;
  final ColorScheme scheme;
  final int permissionCount;
  final int scopeCount;
  final int fieldPolicyCount;
  final int permissionVersion;
  final List<String> roles;

  @override
  Widget build(BuildContext context) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(18),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  Icons.verified_user_outlined,
                  size: 20,
                  color: scheme.primary,
                ),
                const SizedBox(width: 8),
                Text('权限概览', style: theme.textTheme.titleMedium),
                const Spacer(),
                Text(
                  'v$permissionVersion',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 14),
            Wrap(
              spacing: 10,
              runSpacing: 10,
              children: [
                _Metric(
                  label: '操作权限',
                  value: '$permissionCount',
                  theme: theme,
                  scheme: scheme,
                ),
                _Metric(
                  label: '数据范围',
                  value: '$scopeCount',
                  theme: theme,
                  scheme: scheme,
                ),
                _Metric(
                  label: '字段策略',
                  value: '$fieldPolicyCount',
                  theme: theme,
                  scheme: scheme,
                ),
              ],
            ),
            if (roles.isNotEmpty) ...[
              const SizedBox(height: 14),
              Text(
                '角色：${roles.join('、')}',
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _Metric extends StatelessWidget {
  const _Metric({
    required this.label,
    required this.value,
    required this.theme,
    required this.scheme,
  });

  final String label;
  final String value;
  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 96,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            value,
            style: theme.textTheme.titleLarge?.copyWith(
              color: scheme.onSurface,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
          const SizedBox(height: 2),
          Text(
            label,
            style: theme.textTheme.labelSmall?.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

class _SectionTitle extends StatelessWidget {
  const _SectionTitle({required this.title, required this.caption});

  final String title;
  final String caption;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        Text(title, style: theme.textTheme.titleMedium),
        const SizedBox(width: 8),
        Padding(
          padding: const EdgeInsets.only(bottom: 2),
          child: Text(
            caption,
            style: theme.textTheme.labelSmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ),
      ],
    );
  }
}
