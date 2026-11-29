import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../core/auth/capabilities_provider.dart';
import '../../../core/permissions/capabilities.dart';
import '../../../core/permissions/permissions.dart';
import '../../../data/models/finance.dart';
import '../../../shared/widgets/empty_state.dart';
import '../../../shared/widgets/money_text.dart';
import '../finance_ui.dart';
import 'account_adjustment_sheet.dart';
import 'account_form_sheet.dart';
import 'accounts_controller.dart';

/// 资金账户 list with masked balances and a create/edit sheet.
class AccountsPage extends ConsumerStatefulWidget {
  const AccountsPage({super.key});

  @override
  ConsumerState<AccountsPage> createState() => _AccountsPageState();
}

class _AccountsPageState extends ConsumerState<AccountsPage> {
  final TextEditingController _search = TextEditingController();
  Timer? _debounce;

  @override
  void dispose() {
    _debounce?.cancel();
    _search.dispose();
    super.dispose();
  }

  void _onSearchChanged(String value) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 320), () {
      if (!mounted) return;
      ref.read(accountsControllerProvider.notifier).setQuery(value);
    });
  }

  Future<void> _openForm(FinanceAccount? account) async {
    final saved = await showAccountFormSheet(context, account: account);
    if (saved == true && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(account == null ? '账户已创建' : '账户已更新')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final canView = ref.watch(canProvider(Perm.financeAccountView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有资金账户查看权限',
        message: '需要 finance.account.view。',
      );
    }

    final state = ref.watch(accountsControllerProvider);
    final controller = ref.read(accountsControllerProvider.notifier);
    final capabilities = ref.watch(capabilitiesProvider);
    final canCreate = capabilities?.can(Perm.financeAccountCreate) ?? false;
    final canEdit = capabilities?.can(Perm.financeAccountEdit) ?? false;
    final canAdjust = capabilities?.can(Perm.financeAccountAdjust) ?? false;
    final balancePolicy = fieldPolicyOf(
      capabilities,
      FinanceUi.accountPolicy,
      'balance',
    );

    return Column(
      children: [
        _AccountsHeader(
          state: state,
          searchController: _search,
          canCreate: canCreate,
          onSearchChanged: _onSearchChanged,
          onTypeChanged: controller.setAccountType,
          onEnabledChanged: controller.setEnabled,
          onRefresh: controller.refresh,
          onCreate: () => _openForm(null),
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: controller.refresh,
            child: _AccountsBody(
              state: state,
              canEdit: canEdit,
              canAdjust: canAdjust,
              balancePolicy: balancePolicy,
              onRetry: controller.refresh,
              onLoadMore: controller.loadMore,
              onEdit: _openForm,
              onAdjust: (account) async {
                final saved = await showAccountAdjustmentSheet(
                  context,
                  account: account,
                );
                if (!saved || !context.mounted) return;
                await controller.refresh();
                if (!context.mounted) return;
                ScaffoldMessenger.of(
                  context,
                ).showSnackBar(const SnackBar(content: Text('余额调整已保存')));
              },
              onCreate: canCreate ? () => _openForm(null) : null,
            ),
          ),
        ),
      ],
    );
  }
}

class _AccountsHeader extends StatelessWidget {
  const _AccountsHeader({
    required this.state,
    required this.searchController,
    required this.canCreate,
    required this.onSearchChanged,
    required this.onTypeChanged,
    required this.onEnabledChanged,
    required this.onRefresh,
    required this.onCreate,
  });

  final AccountsState state;
  final TextEditingController searchController;
  final bool canCreate;
  final ValueChanged<String> onSearchChanged;
  final ValueChanged<String> onTypeChanged;
  final ValueChanged<bool?> onEnabledChanged;
  final Future<void> Function() onRefresh;
  final VoidCallback onCreate;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: TextField(
                  key: const ValueKey('account_search'),
                  controller: searchController,
                  textInputAction: TextInputAction.search,
                  onChanged: onSearchChanged,
                  decoration: InputDecoration(
                    hintText: '搜索账户名称',
                    prefixIcon: const Icon(Icons.search),
                    suffixIcon: state.loading
                        ? const Padding(
                            padding: EdgeInsets.all(14),
                            child: SizedBox(
                              width: 18,
                              height: 18,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            ),
                          )
                        : null,
                  ),
                ),
              ),
              if (canCreate) ...[
                const SizedBox(width: 8),
                IconButton.filled(
                  key: const ValueKey('account_new'),
                  tooltip: '新增资金账户',
                  onPressed: onCreate,
                  icon: const Icon(Icons.add),
                ),
              ],
            ],
          ),
          const SizedBox(height: 8),
          SizedBox(
            height: 38,
            child: ListView(
              scrollDirection: Axis.horizontal,
              children: [
                _TypeChip(
                  label: '全部',
                  selected: state.accountType.isEmpty,
                  onTap: () => onTypeChanged(''),
                ),
                for (final type in FinanceAccountTypes.all)
                  _TypeChip(
                    label: FinanceAccountTypes.label(type),
                    selected: state.accountType == type,
                    onTap: () => onTypeChanged(type),
                  ),
                const SizedBox(width: 12),
                _EnabledChip(
                  label: '启用',
                  selected: state.enabled == true,
                  onTap: () =>
                      onEnabledChanged(state.enabled == true ? null : true),
                ),
                _EnabledChip(
                  label: '停用',
                  selected: state.enabled == false,
                  onTap: () =>
                      onEnabledChanged(state.enabled == false ? null : false),
                ),
              ],
            ),
          ),
          const SizedBox(height: 2),
          Row(
            children: [
              Text(
                '共 ${state.total} 个账户',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              const Spacer(),
              TextButton.icon(
                onPressed: onRefresh,
                icon: const Icon(Icons.refresh, size: 16),
                label: const Text('刷新'),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _TypeChip extends StatelessWidget {
  const _TypeChip({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(right: 8),
      child: FilterChip(
        label: Text(label),
        selected: selected,
        showCheckmark: false,
        onSelected: (_) => onTap(),
      ),
    );
  }
}

class _EnabledChip extends StatelessWidget {
  const _EnabledChip({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(right: 8),
      child: FilterChip(
        label: Text(label),
        selected: selected,
        showCheckmark: false,
        onSelected: (_) => onTap(),
      ),
    );
  }
}

class _AccountsBody extends StatelessWidget {
  const _AccountsBody({
    required this.state,
    required this.canEdit,
    required this.canAdjust,
    required this.balancePolicy,
    required this.onRetry,
    required this.onLoadMore,
    required this.onEdit,
    required this.onAdjust,
    required this.onCreate,
  });

  final AccountsState state;
  final bool canEdit;
  final bool canAdjust;
  final FieldPolicy balancePolicy;
  final Future<void> Function() onRetry;
  final Future<void> Function() onLoadMore;
  final ValueChanged<FinanceAccount> onEdit;
  final ValueChanged<FinanceAccount> onAdjust;
  final VoidCallback? onCreate;

  @override
  Widget build(BuildContext context) {
    if (state.items.isEmpty && state.loading) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          SizedBox(height: 180),
          Center(child: CircularProgressIndicator()),
        ],
      );
    }
    if (state.items.isEmpty && state.error != null) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          SizedBox(
            height: 380,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载资金账户',
              message: state.traceId == null
                  ? state.error!
                  : '${state.error!}\nTrace: ${state.traceId}',
              actionLabel: '重试',
              onAction: onRetry,
            ),
          ),
        ],
      );
    }
    if (state.items.isEmpty) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          SizedBox(
            height: 380,
            child: EmptyState(
              icon: Icons.account_balance_wallet_outlined,
              title: '暂无资金账户',
              message: onCreate == null ? '当前筛选条件下没有账户。' : '点击右上角 + 创建第一个资金账户。',
              actionLabel: onCreate == null ? null : '新增资金账户',
              onAction: onCreate,
            ),
          ),
        ],
      );
    }

    return ListView.separated(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(12, 2, 12, 20),
      itemCount: state.items.length + (state.hasMore ? 1 : 0),
      separatorBuilder: (_, _) => const SizedBox(height: 8),
      itemBuilder: (context, index) {
        if (index >= state.items.length) {
          return Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: OutlinedButton(
              onPressed: state.loadingMore ? null : onLoadMore,
              child: state.loadingMore
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : Text('加载更多（${state.items.length}/${state.total}）'),
            ),
          );
        }
        final account = state.items[index];
        return _AccountCard(
          account: account,
          canEdit: canEdit,
          canAdjust: canAdjust,
          balancePolicy: balancePolicy,
          onEdit: () => onEdit(account),
          onAdjust: () => onAdjust(account),
        );
      },
    );
  }
}

class _AccountCard extends StatelessWidget {
  const _AccountCard({
    required this.account,
    required this.canEdit,
    required this.canAdjust,
    required this.balancePolicy,
    required this.onEdit,
    required this.onAdjust,
  });

  final FinanceAccount account;
  final bool canEdit;
  final bool canAdjust;
  final FieldPolicy balancePolicy;
  final VoidCallback onEdit;
  final VoidCallback onAdjust;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      key: ValueKey('finance_account_${account.id}'),
      child: InkWell(
        onTap: () => context.push('/finance/accounts/${account.id}/ledger'),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 12, 8, 12),
          child: Row(
            children: [
              Container(
                width: 40,
                height: 40,
                decoration: BoxDecoration(
                  color: scheme.primary.withValues(alpha: 0.1),
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Icon(
                  FinanceUi.accountIcon(account.accountType),
                  size: 20,
                  color: scheme.primary,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Flexible(
                          child: Text(
                            account.name,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.titleSmall?.copyWith(
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                        const SizedBox(width: 6),
                        FinancePill(
                          label: account.typeLabel,
                          color: scheme.tertiary,
                        ),
                        if (!account.enabled) ...[
                          const SizedBox(width: 4),
                          FinancePill(label: '停用', color: scheme.error),
                        ],
                      ],
                    ),
                    const SizedBox(height: 5),
                    Row(
                      children: [
                        Text(
                          '余额 ',
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                        MoneyText(
                          account.balance,
                          policy: balancePolicy,
                          symbol: '¥',
                          style: theme.textTheme.titleSmall?.copyWith(
                            fontWeight: FontWeight.w800,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
              if (canAdjust)
                IconButton(
                  key: ValueKey('account_adjust_${account.id}'),
                  tooltip: '余额调整',
                  onPressed: onAdjust,
                  icon: const Icon(Icons.tune_outlined, size: 20),
                ),
              if (canEdit)
                IconButton(
                  key: ValueKey('account_edit_${account.id}'),
                  tooltip: '编辑账户',
                  onPressed: onEdit,
                  icon: const Icon(Icons.edit_outlined, size: 20),
                ),
              if (!canAdjust && !canEdit)
                Icon(Icons.chevron_right, color: scheme.onSurfaceVariant),
            ],
          ),
        ),
      ),
    );
  }
}
