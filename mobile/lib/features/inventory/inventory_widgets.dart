import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/widgets/empty_state.dart';
import '../masterdata/pickers.dart';
import 'inventory_controllers.dart';

class InventoryFilterBar extends ConsumerWidget {
  const InventoryFilterBar({
    super.key,
    required this.filter,
    required this.onChanged,
    required this.onRefresh,
  });

  final InventoryFilter filter;
  final ValueChanged<InventoryFilter> onChanged;
  final VoidCallback onRefresh;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 6, 12, 4),
      child: Row(
        children: [
          Expanded(
            child: Wrap(
              spacing: 8,
              runSpacing: 6,
              children: [
                InputChip(
                  avatar: Icon(
                    Icons.widgets_outlined,
                    size: 16,
                    color: scheme.onSurfaceVariant,
                  ),
                  label: Text(
                    filter.hasProduct ? filter.productLabel : '全部商品',
                    overflow: TextOverflow.ellipsis,
                  ),
                  selected: filter.hasProduct,
                  onPressed: () async {
                    final product = await pickProduct(context, ref);
                    if (product != null) {
                      onChanged(filter.withProduct(product.id, product.name));
                    }
                  },
                  onDeleted: filter.hasProduct
                      ? () => onChanged(filter.clearProduct())
                      : null,
                  deleteIcon: const Icon(Icons.close, size: 16),
                ),
                InputChip(
                  avatar: Icon(
                    Icons.warehouse_outlined,
                    size: 16,
                    color: scheme.onSurfaceVariant,
                  ),
                  label: Text(
                    filter.hasWarehouse ? filter.warehouseLabel : '全部仓库',
                    overflow: TextOverflow.ellipsis,
                  ),
                  selected: filter.hasWarehouse,
                  onPressed: () async {
                    final warehouse = await pickWarehouse(context, ref);
                    if (warehouse != null) {
                      onChanged(
                        filter.withWarehouse(warehouse.id, warehouse.name),
                      );
                    }
                  },
                  onDeleted: filter.hasWarehouse
                      ? () => onChanged(filter.clearWarehouse())
                      : null,
                  deleteIcon: const Icon(Icons.close, size: 16),
                ),
              ],
            ),
          ),
          IconButton(
            tooltip: '刷新',
            onPressed: onRefresh,
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
    );
  }
}

class InventoryErrorState extends StatelessWidget {
  const InventoryErrorState({
    super.key,
    required this.title,
    required this.error,
    required this.traceId,
    required this.onRetry,
  });

  final String title;
  final String error;
  final String? traceId;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 360,
      child: EmptyState(
        icon: Icons.cloud_off_outlined,
        title: title,
        message: traceId == null ? error : '$error\nTrace: $traceId',
        actionLabel: '重试',
        onAction: onRetry,
      ),
    );
  }
}

class InventoryEmptyState extends StatelessWidget {
  const InventoryEmptyState({
    super.key,
    required this.icon,
    required this.title,
    required this.message,
  });

  final IconData icon;
  final String title;
  final String message;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: 340,
      child: EmptyState(icon: icon, title: title, message: message),
    );
  }
}

class LoadMoreButton extends StatelessWidget {
  const LoadMoreButton({
    super.key,
    required this.loading,
    required this.loaded,
    required this.total,
    required this.onPressed,
  });

  final bool loading;
  final int loaded;
  final int total;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 2, 12, 18),
      child: OutlinedButton(
        onPressed: loading ? null : onPressed,
        child: loading
            ? const SizedBox(
                width: 18,
                height: 18,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            : Text('加载更多（$loaded/$total）'),
      ),
    );
  }
}
