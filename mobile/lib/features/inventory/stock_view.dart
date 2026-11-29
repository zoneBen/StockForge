import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/money.dart';
import '../../data/models/stock.dart';
import '../../data/repositories/product_assets_repository.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import '../../shared/widgets/product_thumbnail.dart';
import 'inventory_controllers.dart';
import 'inventory_widgets.dart';
import 'stock_correction_sheet.dart';

class StockView extends ConsumerWidget {
  const StockView({super.key});

  static const String policyResource = 'inventory.stock';

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final canView = ref.watch(canProvider(Perm.stockView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有库存查看权限',
        message: '需要 inventory.stock.view。',
      );
    }

    final state = ref.watch(stockListControllerProvider);
    final controller = ref.read(stockListControllerProvider.notifier);
    final imageIds = <String>{
      for (final item in state.items)
        if (item.productId.isNotEmpty) item.productId,
    }.toList(growable: false);
    final imageUrls = imageIds.isEmpty
        ? const <String, String>{}
        : ref
                  .watch(productPrimaryImageUrlsProvider(imageIds.join(',')))
                  .asData
                  ?.value ??
              const <String, String>{};
    final capabilities = ref.watch(capabilitiesProvider);
    final canCorrect =
        (ref.watch(canProvider(Perm.otherInCreate)) &&
            ref.watch(canProvider(Perm.otherInApprove))) ||
        (ref.watch(canProvider(Perm.otherOutCreate)) &&
            ref.watch(canProvider(Perm.otherOutApprove)));
    final costPolicy = fieldPolicyOf(capabilities, policyResource, 'avg_cost');
    final amountPolicy = fieldPolicyOf(
      capabilities,
      policyResource,
      'stock_amount',
    );
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return LayoutBuilder(
      builder: (context, constraints) {
        final wide = constraints.maxWidth >= 760;
        return RefreshIndicator(
          onRefresh: controller.refresh,
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: EdgeInsets.zero,
            children: [
              InventoryFilterBar(
                filter: state.filter,
                onChanged: controller.setFilter,
                onRefresh: controller.refresh,
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
                child: Row(
                  children: [
                    Text('库存余额', style: theme.textTheme.titleSmall),
                    const SizedBox(width: 8),
                    Text(
                      '${state.total} 条',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    const Spacer(),
                    if (costPolicy != FieldPolicy.visible)
                      _MaskNotice(label: '成本/金额已脱敏'),
                  ],
                ),
              ),
              if (state.items.isEmpty && state.loading)
                const SizedBox(
                  height: 220,
                  child: Center(child: CircularProgressIndicator()),
                )
              else if (state.items.isEmpty && state.error != null)
                InventoryErrorState(
                  title: '无法加载库存',
                  error: state.error!,
                  traceId: state.traceId,
                  onRetry: controller.refresh,
                )
              else if (state.items.isEmpty)
                const InventoryEmptyState(
                  icon: Icons.inventory_2_outlined,
                  title: '暂无库存',
                  message: '调整商品/仓库筛选，或先录入采购入库。',
                )
              else if (wide)
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                  child: GridView.builder(
                    shrinkWrap: true,
                    physics: const NeverScrollableScrollPhysics(),
                    padding: EdgeInsets.zero,
                    gridDelegate:
                        const SliverGridDelegateWithFixedCrossAxisCount(
                          crossAxisCount: 2,
                          mainAxisSpacing: 8,
                          crossAxisSpacing: 8,
                          childAspectRatio: 2.6,
                        ),
                    itemCount: state.items.length,
                    itemBuilder: (context, index) => Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 4),
                      child: _StockCard(
                        item: state.items[index],
                        imageUrl: imageUrls[state.items[index].productId],
                        costPolicy: costPolicy,
                        amountPolicy: amountPolicy,
                        canCorrect: canCorrect,
                        onCorrect: () =>
                            _correct(context, ref, state.items[index]),
                      ),
                    ),
                  ),
                )
              else
                for (final item in state.items)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
                    child: _StockCard(
                      item: item,
                      imageUrl: imageUrls[item.productId],
                      costPolicy: costPolicy,
                      amountPolicy: amountPolicy,
                      canCorrect: canCorrect,
                      onCorrect: () => _correct(context, ref, item),
                    ),
                  ),
              if (state.hasMore)
                LoadMoreButton(
                  loading: state.loadingMore,
                  loaded: state.items.length,
                  total: state.total,
                  onPressed: controller.loadMore,
                ),
            ],
          ),
        );
      },
    );
  }
}

Future<void> _correct(
  BuildContext context,
  WidgetRef ref,
  StockItem item,
) async {
  final saved = await showStockCorrectionSheet(context, ref, item);
  if (saved == true) {
    await ref.read(stockListControllerProvider.notifier).refresh();
    if (context.mounted) {
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(const SnackBar(content: Text('库存修正已审核，流水已更新')));
    }
  }
}

class _StockCard extends StatelessWidget {
  const _StockCard({
    required this.item,
    required this.costPolicy,
    required this.amountPolicy,
    required this.canCorrect,
    required this.onCorrect,
    this.imageUrl,
  });

  final StockItem item;
  final String? imageUrl;
  final FieldPolicy costPolicy;
  final FieldPolicy amountPolicy;
  final bool canCorrect;
  final VoidCallback onCorrect;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      key: ValueKey('stock_${item.productId}_${item.warehouseId}'),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 12, 12, 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Row(
              children: [
                ProductThumbnail(imageUrl: imageUrl, size: 46),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        item.productName,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.titleSmall?.copyWith(
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      Text(
                        <String>[
                          item.productCode,
                          if (item.spec?.isNotEmpty ?? false) item.spec!,
                        ].join(' · '),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                if (canCorrect)
                  IconButton(
                    tooltip: '库存修正',
                    visualDensity: VisualDensity.compact,
                    onPressed: onCorrect,
                    icon: const Icon(Icons.tune, size: 18),
                  ),
                Column(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    Text(
                      Money.formatQuantity(item.quantity),
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w800,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                    Text(
                      item.unitName,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ],
            ),
            const SizedBox(height: 9),
            Row(
              children: [
                Icon(
                  Icons.warehouse_outlined,
                  size: 14,
                  color: scheme.onSurfaceVariant,
                ),
                const SizedBox(width: 4),
                Text(
                  '${item.warehouseName} · ${item.warehouseCode}',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                const Spacer(),
                Text(
                  '均价 ',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                MoneyText(
                  item.avgCost,
                  policy: costPolicy,
                  symbol: '¥',
                  style: theme.textTheme.labelSmall?.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 3),
            Row(
              children: [
                const Spacer(),
                Text(
                  '金额 ',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                MoneyText(
                  item.stockAmount,
                  policy: amountPolicy,
                  symbol: '¥',
                  style: theme.textTheme.labelSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _MaskNotice extends StatelessWidget {
  const _MaskNotice({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(Icons.visibility_off_outlined, size: 13, color: scheme.error),
        const SizedBox(width: 3),
        Text(
          label,
          style: theme.textTheme.labelSmall?.copyWith(color: scheme.error),
        ),
      ],
    );
  }
}
