import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../data/models/master_data.dart';
import 'master_data_providers.dart';
import 'product_search_panel.dart';

Future<Product?> pickProduct(BuildContext context, WidgetRef ref) {
  return showModalBottomSheet<Product>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) {
      final viewInsets = MediaQuery.viewInsetsOf(sheetContext);
      final availableHeight =
          MediaQuery.sizeOf(sheetContext).height - viewInsets.bottom;
      return Padding(
        padding: EdgeInsets.only(
          left: 16,
          right: 16,
          top: 16,
          bottom: viewInsets.bottom + 16,
        ),
        child: SizedBox(
          height: availableHeight * 0.72,
          child: ProductSearchPanel(
            autoFocus: true,
            onSelected: (product) => Navigator.of(sheetContext).pop(product),
          ),
        ),
      );
    },
  );
}

Future<Warehouse?> pickWarehouse(BuildContext context, WidgetRef ref) {
  return showModalBottomSheet<Warehouse>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) {
      return Consumer(
        builder: (context, sheetRef, _) => _PickerSheet<Warehouse>(
          title: '选择仓库',
          asyncItems: sheetRef.watch(warehousesProvider),
          itemBuilder: (warehouse) => ListTile(
            leading: const Icon(Icons.warehouse_outlined),
            title: Text(warehouse.name),
            subtitle: Text(
              <String>[
                warehouse.code,
                if (warehouse.address?.isNotEmpty ?? false) warehouse.address!,
              ].join(' · '),
            ),
            trailing: warehouse.isDefault
                ? const _Pill(label: '默认')
                : warehouse.enabled
                ? null
                : const _Pill(label: '停用'),
            onTap: () => Navigator.of(sheetContext).pop(warehouse),
          ),
        ),
      );
    },
  );
}

/// [type] is `SUPPLIER`, `CUSTOMER`, `BOTH`, or empty for all.
Future<Partner?> pickPartner(
  BuildContext context,
  WidgetRef ref, {
  required String type,
  String title = '选择往来单位',
}) {
  return showModalBottomSheet<Partner>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) {
      return Consumer(
        builder: (context, sheetRef, _) => _PickerSheet<Partner>(
          title: title,
          asyncItems: sheetRef.watch(partnersProvider(type)),
          itemBuilder: (partner) => ListTile(
            leading: Icon(
              partner.isSupplier
                  ? Icons.local_shipping_outlined
                  : Icons.storefront_outlined,
            ),
            title: Text(partner.name),
            subtitle: Text(
              <String>[
                partner.code,
                partner.typeLabel,
                if (partner.contact?.isNotEmpty ?? false) partner.contact!,
                if (partner.phone?.isNotEmpty ?? false) partner.phone!,
              ].join(' · '),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            enabled: partner.enabled,
            onTap: () => Navigator.of(sheetContext).pop(partner),
          ),
        ),
      );
    },
  );
}

class _PickerSheet<T> extends StatelessWidget {
  const _PickerSheet({
    required this.title,
    required this.asyncItems,
    required this.itemBuilder,
  });

  final String title;
  final AsyncValue<List<T>> asyncItems;
  final Widget Function(T item) itemBuilder;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.66,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 20, 20, 10),
            child: Row(
              children: [
                Text(title, style: theme.textTheme.titleLarge),
                const Spacer(),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
          ),
          Divider(color: scheme.outlineVariant),
          Expanded(
            child: asyncItems.when(
              loading: () => const Center(child: CircularProgressIndicator()),
              error: (error, _) => Center(
                child: Padding(
                  padding: const EdgeInsets.all(20),
                  child: Text(
                    '加载失败：$error',
                    textAlign: TextAlign.center,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: scheme.error,
                    ),
                  ),
                ),
              ),
              data: (items) {
                if (items.isEmpty) {
                  return Center(
                    child: Text(
                      '暂无可选项',
                      style: theme.textTheme.bodyMedium?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  );
                }
                return ListView.separated(
                  padding: const EdgeInsets.symmetric(vertical: 4),
                  itemCount: items.length,
                  separatorBuilder: (_, _) => Divider(
                    height: 1,
                    color: scheme.outlineVariant.withValues(alpha: 0.5),
                  ),
                  itemBuilder: (context, index) => itemBuilder(items[index]),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

class _Pill extends StatelessWidget {
  const _Pill({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: scheme.secondaryContainer,
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        label,
        style: theme.textTheme.labelSmall?.copyWith(
          color: scheme.onSecondaryContainer,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}
