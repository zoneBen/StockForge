import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/master_data.dart';
import '../../data/repositories/product_assets_repository.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import 'master_data_providers.dart';
import 'product_list_controller.dart';

class MasterDataPage extends ConsumerStatefulWidget {
  const MasterDataPage({super.key});

  @override
  ConsumerState<MasterDataPage> createState() => _MasterDataPageState();
}

const String productPolicyResource = 'masterdata.product';

class _MasterDataPageState extends ConsumerState<MasterDataPage>
    with SingleTickerProviderStateMixin {
  late final TabController _tabs = TabController(length: 3, vsync: this);
  final TextEditingController _search = TextEditingController();
  Timer? _debounce;
  String _partnerFilter = '';

  @override
  void dispose() {
    _debounce?.cancel();
    _search.dispose();
    _tabs.dispose();
    super.dispose();
  }

  void _onSearchChanged(String value) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 320), () {
      if (!mounted) return;
      ref.read(productListControllerProvider.notifier).setQuery(value);
    });
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final capabilities = ref.watch(capabilitiesProvider);
    final canAnyMasterData = Perm.masterDataView.any(
      (permission) => capabilities?.can(permission) ?? false,
    );

    if (!canAnyMasterData) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: const [
          SizedBox(
            height: 420,
            child: EmptyState(
              icon: Icons.lock_outline,
              title: '没有主数据查看权限',
              message: '需要商品、往来单位或仓库的查看权限。\n请联系管理员调整角色。',
            ),
          ),
        ],
      );
    }

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 10),
          child: _MasterDataHero(scheme: scheme, theme: theme),
        ),
        Container(
          margin: const EdgeInsets.symmetric(horizontal: 16),
          decoration: BoxDecoration(
            color: scheme.surfaceContainerLow,
            borderRadius: BorderRadius.circular(16),
            border: Border.all(color: scheme.outlineVariant),
          ),
          child: TabBar(
            controller: _tabs,
            dividerColor: Colors.transparent,
            labelColor: scheme.primary,
            unselectedLabelColor: scheme.onSurfaceVariant,
            indicatorSize: TabBarIndicatorSize.tab,
            indicator: BoxDecoration(
              color: scheme.primaryContainer,
              borderRadius: BorderRadius.circular(12),
            ),
            indicatorPadding: const EdgeInsets.all(4),
            tabs: const [
              Tab(text: '商品'),
              Tab(text: '往来单位'),
              Tab(text: '仓库'),
            ],
          ),
        ),
        const SizedBox(height: 8),
        Expanded(
          child: TabBarView(
            controller: _tabs,
            children: [
              _ProductsTab(
                searchController: _search,
                onSearchChanged: _onSearchChanged,
              ),
              _PartnersTab(
                filter: _partnerFilter,
                onFilterChanged: (value) =>
                    setState(() => _partnerFilter = value),
              ),
              const _WarehousesTab(),
            ],
          ),
        ),
      ],
    );
  }
}

class _MasterDataHero extends StatelessWidget {
  const _MasterDataHero({required this.scheme, required this.theme});

  final ColorScheme scheme;
  final ThemeData theme;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(18),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(22),
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [scheme.secondaryContainer, scheme.surfaceContainerLow],
        ),
        border: Border.all(color: scheme.secondary.withValues(alpha: 0.16)),
      ),
      child: Row(
        children: [
          Container(
            width: 48,
            height: 48,
            decoration: BoxDecoration(
              color: scheme.secondary,
              borderRadius: BorderRadius.circular(14),
            ),
            child: Icon(Icons.dataset_outlined, color: scheme.onSecondary),
          ),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text('主数据', style: theme.textTheme.titleLarge),
                const SizedBox(height: 3),
                Text(
                  '商品价格与成本按字段策略脱敏；选择即用，无需离开开单流程。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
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

class _ProductsTab extends ConsumerWidget {
  const _ProductsTab({
    required this.searchController,
    required this.onSearchChanged,
  });

  final TextEditingController searchController;
  final ValueChanged<String> onSearchChanged;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final canView = ref.watch(canProvider(Perm.productView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有商品查看权限',
        message: '需要 masterdata.product.view。',
      );
    }

    final state = ref.watch(productListControllerProvider);
    final capabilities = ref.watch(capabilitiesProvider);
    final assetsRepository = ref.watch(productAssetsRepositoryProvider);
    final pricePolicy = fieldPolicyOf(
      capabilities,
      productPolicyResource,
      'purchase_price',
    );
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return RefreshIndicator(
      onRefresh: () =>
          ref.read(productListControllerProvider.notifier).refresh(),
      child: CustomScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        slivers: [
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 16, 10),
              child: TextField(
                key: const ValueKey('masterdata_product_search'),
                controller: searchController,
                textInputAction: TextInputAction.search,
                onChanged: onSearchChanged,
                decoration: InputDecoration(
                  hintText: '搜索编码 / 名称 / 规格',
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
          ),
          if (state.error != null && state.items.isEmpty)
            SliverFillRemaining(
              hasScrollBody: false,
              child: EmptyState(
                icon: Icons.cloud_off_outlined,
                title: '无法加载商品',
                message: state.traceId == null
                    ? state.error!
                    : '${state.error!}\nTrace: ${state.traceId}',
                actionLabel: '重试',
                onAction: () =>
                    ref.read(productListControllerProvider.notifier).refresh(),
              ),
            )
          else if (state.items.isEmpty && state.loading)
            const SliverFillRemaining(
              hasScrollBody: false,
              child: Center(child: CircularProgressIndicator()),
            )
          else if (state.items.isEmpty)
            const SliverFillRemaining(
              hasScrollBody: false,
              child: EmptyState(
                icon: Icons.widgets_outlined,
                title: '暂无商品',
                message: '调整搜索条件或联系管理员维护商品。',
              ),
            )
          else
            SliverToBoxAdapter(
              child: LayoutBuilder(
                builder: (context, constraints) {
                  final wide = constraints.maxWidth >= 720;
                  return Padding(
                    padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
                    child: wide
                        ? GridView.builder(
                            shrinkWrap: true,
                            physics: const NeverScrollableScrollPhysics(),
                            padding: EdgeInsets.zero,
                            gridDelegate:
                                const SliverGridDelegateWithFixedCrossAxisCount(
                                  crossAxisCount: 2,
                                  mainAxisSpacing: 8,
                                  crossAxisSpacing: 8,
                                  childAspectRatio: 2.7,
                                ),
                            itemCount: state.items.length,
                            itemBuilder: (context, index) {
                              final product = state.items[index];
                              return _ProductCard(
                                product: product,
                                pricePolicy: pricePolicy,
                                imageUrl: _thumbnailUrl(
                                  assetsRepository,
                                  product,
                                ),
                                onTap: () =>
                                    context.push('/products/${product.id}'),
                              );
                            },
                          )
                        : Column(
                            children: [
                              for (final product in state.items)
                                Padding(
                                  padding: const EdgeInsets.only(bottom: 8),
                                  child: _ProductCard(
                                    product: product,
                                    pricePolicy: pricePolicy,
                                    imageUrl: _thumbnailUrl(
                                      assetsRepository,
                                      product,
                                    ),
                                    onTap: () =>
                                        context.push('/products/${product.id}'),
                                  ),
                                ),
                            ],
                          ),
                  );
                },
              ),
            ),
          if (state.hasMore)
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 4, 16, 18),
                child: OutlinedButton(
                  onPressed: state.loadingMore
                      ? null
                      : () => ref
                            .read(productListControllerProvider.notifier)
                            .loadMore(),
                  child: state.loadingMore
                      ? const SizedBox(
                          width: 18,
                          height: 18,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : Text('加载更多（${state.items.length}/${state.total}）'),
                ),
              ),
            ),
          if (state.error != null && state.items.isNotEmpty)
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 18),
                child: Text(
                  state.error!,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.error,
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

String _thumbnailUrl(ProductAssetsRepository repository, Product product) {
  final raw = product.primaryImageUrl?.trim() ?? '';
  return raw.isEmpty ? '' : repository.resolveFileUrl(raw);
}

class _ProductCard extends StatelessWidget {
  const _ProductCard({
    required this.product,
    required this.pricePolicy,
    required this.imageUrl,
    required this.onTap,
  });

  final Product product;
  final FieldPolicy pricePolicy;
  final String imageUrl;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final accent = switch (product.productType) {
      'RAW' => scheme.tertiary,
      'FINISHED' => scheme.primary,
      'SERVICE' => scheme.secondary,
      _ => scheme.onSurfaceVariant,
    };

    return Card(
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 12, 12, 12),
          child: Row(
            children: [
              ClipRRect(
                borderRadius: BorderRadius.circular(10),
                child: SizedBox(
                  width: 48,
                  height: 48,
                  child: imageUrl.isEmpty
                      ? ColoredBox(
                          color: accent.withValues(alpha: 0.12),
                          child: Icon(
                            product.trackBatch
                                ? Icons.qr_code_2
                                : Icons.inventory_2_outlined,
                            size: 22,
                            color: accent,
                          ),
                        )
                      : Image.network(
                          imageUrl,
                          fit: BoxFit.cover,
                          errorBuilder: (context, error, stackTrace) =>
                              ColoredBox(
                                color: accent.withValues(alpha: 0.12),
                                child: Icon(
                                  Icons.image_not_supported_outlined,
                                  size: 22,
                                  color: accent,
                                ),
                              ),
                        ),
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    Text(
                      product.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      <String>[
                        product.code,
                        if (product.spec?.isNotEmpty ?? false) product.spec!,
                      ].join(' · '),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 5),
                    Row(
                      children: [
                        _MiniTag(label: product.typeLabel, color: accent),
                        const SizedBox(width: 6),
                        Text(
                          product.baseUnitName,
                          style: theme.textTheme.labelSmall?.copyWith(
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                        const Spacer(),
                        MoneyText(
                          product.purchasePrice,
                          policy: pricePolicy,
                          symbol: '¥',
                          style: theme.textTheme.labelLarge?.copyWith(
                            color: scheme.onSurface,
                            fontFeatures: const [FontFeature.tabularFigures()],
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 4),
              Icon(Icons.chevron_right, color: scheme.onSurfaceVariant),
            ],
          ),
        ),
      ),
    );
  }
}

class _PartnersTab extends ConsumerWidget {
  const _PartnersTab({required this.filter, required this.onFilterChanged});

  final String filter;
  final ValueChanged<String> onFilterChanged;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final canView = ref.watch(canProvider(Perm.partnerView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有往来单位查看权限',
        message: '需要 masterdata.partner.view。',
      );
    }

    final asyncPartners = ref.watch(partnersProvider(filter));
    final canLedger = ref.watch(canProvider(Perm.financeARAPView));
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
          child: SegmentedButton<String>(
            segments: const [
              ButtonSegment(value: '', label: Text('全部')),
              ButtonSegment(value: 'SUPPLIER', label: Text('供应商')),
              ButtonSegment(value: 'CUSTOMER', label: Text('客户')),
            ],
            selected: <String>{filter},
            showSelectedIcon: false,
            onSelectionChanged: (selection) => onFilterChanged(selection.first),
          ),
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: () async {
              ref.invalidate(partnersProvider(filter));
              await ref.read(partnersProvider(filter).future);
            },
            child: asyncPartners.when(
              loading: () => const Center(child: CircularProgressIndicator()),
              error: (error, _) => ListView(
                physics: const AlwaysScrollableScrollPhysics(),
                children: [
                  SizedBox(
                    height: 340,
                    child: EmptyState(
                      icon: Icons.cloud_off_outlined,
                      title: '无法加载往来单位',
                      message: error.toString(),
                      actionLabel: '重试',
                      onAction: () => ref.invalidate(partnersProvider(filter)),
                    ),
                  ),
                ],
              ),
              data: (items) {
                if (items.isEmpty) {
                  return ListView(
                    physics: const AlwaysScrollableScrollPhysics(),
                    children: const [
                      SizedBox(
                        height: 340,
                        child: EmptyState(
                          icon: Icons.handshake_outlined,
                          title: '暂无往来单位',
                          message: '当前筛选条件下没有客户或供应商。',
                        ),
                      ),
                    ],
                  );
                }
                return ListView.separated(
                  physics: const AlwaysScrollableScrollPhysics(),
                  padding: const EdgeInsets.fromLTRB(16, 0, 16, 20),
                  itemCount: items.length,
                  separatorBuilder: (_, _) => const SizedBox(height: 8),
                  itemBuilder: (context, index) {
                    final partner = items[index];
                    final accent = partner.isSupplier
                        ? scheme.tertiary
                        : scheme.primary;
                    return Card(
                      clipBehavior: Clip.antiAlias,
                      child: InkWell(
                        onTap: canLedger
                            ? () => context.push(
                                '/finance/partner-ledger?partner_id='
                                '${Uri.encodeQueryComponent(partner.id)}',
                              )
                            : null,
                        child: Padding(
                          padding: const EdgeInsets.all(14),
                          child: Row(
                            children: [
                              Container(
                                width: 38,
                                height: 38,
                                decoration: BoxDecoration(
                                  color: accent.withValues(alpha: 0.12),
                                  borderRadius: BorderRadius.circular(11),
                                ),
                                child: Icon(
                                  partner.isSupplier
                                      ? Icons.local_shipping_outlined
                                      : Icons.storefront_outlined,
                                  size: 19,
                                  color: accent,
                                ),
                              ),
                              const SizedBox(width: 12),
                              Expanded(
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    Row(
                                      children: [
                                        Expanded(
                                          child: Text(
                                            partner.name,
                                            maxLines: 1,
                                            overflow: TextOverflow.ellipsis,
                                            style: theme.textTheme.titleSmall
                                                ?.copyWith(
                                                  fontWeight: FontWeight.w700,
                                                ),
                                          ),
                                        ),
                                        _MiniTag(
                                          label: partner.typeLabel,
                                          color: accent,
                                        ),
                                      ],
                                    ),
                                    const SizedBox(height: 3),
                                    Text(
                                      <String>[
                                        partner.code,
                                        if (partner.contact?.isNotEmpty ??
                                            false)
                                          partner.contact!,
                                        if (partner.phone?.isNotEmpty ?? false)
                                          partner.phone!,
                                      ].join(' · '),
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: theme.textTheme.bodySmall
                                          ?.copyWith(
                                            color: scheme.onSurfaceVariant,
                                          ),
                                    ),
                                  ],
                                ),
                              ),
                              if (!partner.enabled)
                                const _MiniTag(
                                  label: '停用',
                                  color: Color(0xFFB3261E),
                                ),
                              if (canLedger)
                                Icon(
                                  Icons.chevron_right,
                                  size: 18,
                                  color: scheme.outline,
                                ),
                            ],
                          ),
                        ),
                      ),
                    );
                  },
                );
              },
            ),
          ),
        ),
      ],
    );
  }
}

class _WarehousesTab extends ConsumerWidget {
  const _WarehousesTab();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final canView = ref.watch(canProvider(Perm.warehouseView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有仓库查看权限',
        message: '需要 masterdata.warehouse.view。',
      );
    }

    final asyncWarehouses = ref.watch(warehousesProvider);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(warehousesProvider);
        await ref.read(warehousesProvider.future);
      },
      child: asyncWarehouses.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (error, _) => ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          children: [
            SizedBox(
              height: 340,
              child: EmptyState(
                icon: Icons.cloud_off_outlined,
                title: '无法加载仓库',
                message: error.toString(),
                actionLabel: '重试',
                onAction: () => ref.invalidate(warehousesProvider),
              ),
            ),
          ],
        ),
        data: (items) {
          if (items.isEmpty) {
            return ListView(
              physics: const AlwaysScrollableScrollPhysics(),
              children: const [
                SizedBox(
                  height: 340,
                  child: EmptyState(
                    icon: Icons.warehouse_outlined,
                    title: '暂无仓库',
                    message: '请联系管理员维护仓库资料。',
                  ),
                ),
              ],
            );
          }
          return ListView.separated(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 20),
            itemCount: items.length,
            separatorBuilder: (_, _) => const SizedBox(height: 8),
            itemBuilder: (context, index) {
              final warehouse = items[index];
              return Card(
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Row(
                    children: [
                      Container(
                        width: 42,
                        height: 42,
                        decoration: BoxDecoration(
                          color: scheme.tertiaryContainer,
                          borderRadius: BorderRadius.circular(12),
                        ),
                        child: Icon(
                          Icons.warehouse_outlined,
                          color: scheme.onTertiaryContainer,
                        ),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              warehouse.name,
                              style: theme.textTheme.titleSmall?.copyWith(
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                            const SizedBox(height: 2),
                            Text(
                              <String>[
                                warehouse.code,
                                if (warehouse.address?.isNotEmpty ?? false)
                                  warehouse.address!,
                              ].join(' · '),
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: scheme.onSurfaceVariant,
                              ),
                            ),
                          ],
                        ),
                      ),
                      if (warehouse.isDefault)
                        const _MiniTag(label: '默认', color: Color(0xFF1A5FB4)),
                    ],
                  ),
                ),
              );
            },
          );
        },
      ),
    );
  }
}

class _MiniTag extends StatelessWidget {
  const _MiniTag({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Text(
        label,
        style: theme.textTheme.labelSmall?.copyWith(
          color: color,
          fontWeight: FontWeight.w700,
          fontSize: 10,
        ),
      ),
    );
  }
}
