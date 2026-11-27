import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/utils/money.dart';
import '../../data/models/master_data.dart';
import '../../shared/widgets/money_text.dart';

const String productPolicyResource = 'masterdata.product';

Future<void> showProductDetailSheet(
  BuildContext context,
  WidgetRef ref,
  Product product,
) {
  return showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (_) => _ProductDetailSheet(product: product),
  );
}

class _ProductDetailSheet extends ConsumerWidget {
  const _ProductDetailSheet({required this.product});

  final Product product;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final capabilities = ref.watch(capabilitiesProvider);

    FieldPolicy policy(String field) =>
        fieldPolicyOf(capabilities, productPolicyResource, field);

    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.86,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 18, 12, 6),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Container(
                  width: 46,
                  height: 46,
                  decoration: BoxDecoration(
                    color: scheme.primaryContainer,
                    borderRadius: BorderRadius.circular(14),
                  ),
                  child: Icon(
                    Icons.widgets_outlined,
                    color: scheme.onPrimaryContainer,
                  ),
                ),
                const SizedBox(width: 14),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(product.name, style: theme.textTheme.titleLarge),
                      const SizedBox(height: 3),
                      Text(
                        '${product.code} · ${product.typeLabel}',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
          ),
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(20, 8, 20, 28),
              children: [
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    _Tag(label: '单位 ${product.baseUnitName}'),
                    if (product.categoryName?.isNotEmpty ?? false)
                      _Tag(label: product.categoryName!),
                    if (product.trackBatch) const _Tag(label: '批次管理'),
                    if (product.trackSerial) const _Tag(label: '序列号'),
                    _Tag(label: product.enabled ? '启用' : '停用'),
                  ],
                ),
                const SizedBox(height: 18),
                _Section(
                  title: '基础信息',
                  children: [
                    _InfoRow(label: '商品编码', value: product.code),
                    _InfoRow(label: '规格', value: product.spec ?? '—'),
                    _InfoRow(label: '品牌', value: product.brand ?? '—'),
                    _InfoRow(label: '型号', value: product.model ?? '—'),
                    _InfoRow(label: '条码', value: product.barcodeDefault ?? '—'),
                    _InfoRow(
                      label: '保质期',
                      value: product.shelfLifeDays == null
                          ? '—'
                          : '${product.shelfLifeDays} 天',
                    ),
                  ],
                ),
                const SizedBox(height: 14),
                _Section(
                  title: '安全库存',
                  children: [
                    _InfoRow(
                      label: '库存下限',
                      value: product.lowSafeStock == null
                          ? '—'
                          : Money.formatQuantity(product.lowSafeStock),
                    ),
                    _InfoRow(
                      label: '库存上限',
                      value: product.highSafeStock == null
                          ? '—'
                          : Money.formatQuantity(product.highSafeStock),
                    ),
                  ],
                ),
                const SizedBox(height: 14),
                _Section(
                  title: '价格',
                  caption: '按当前账号字段策略显示',
                  children: [
                    _PriceRow(
                      label: '采购价',
                      amount: product.purchasePrice,
                      policy: policy('purchase_price'),
                    ),
                    _PriceRow(
                      label: '零售价',
                      amount: product.retailPrice,
                      policy: policy('retail_price'),
                    ),
                    _PriceRow(
                      label: '批发价',
                      amount: product.wholesalePrice,
                      policy: policy('wholesale_price'),
                    ),
                    _PriceRow(
                      label: '最低价',
                      amount: product.minPrice,
                      policy: policy('min_price'),
                    ),
                  ],
                ),
                if (product.unitConversions.isNotEmpty) ...[
                  const SizedBox(height: 14),
                  _Section(
                    title: '单位换算',
                    children: [
                      for (final conversion in product.unitConversions)
                        _InfoRow(
                          label: conversion.unitName,
                          value:
                              '1 ${conversion.unitName} = '
                              '${Money.formatQuantity(conversion.ratioToBase)} '
                              '${product.baseUnitName}',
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

class _Section extends StatelessWidget {
  const _Section({required this.title, required this.children, this.caption});

  final String title;
  final String? caption;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Text(title, style: theme.textTheme.titleMedium),
                if (caption != null) ...[
                  const SizedBox(width: 8),
                  Text(
                    caption!,
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ],
            ),
            const SizedBox(height: 6),
            ...children,
          ],
        ),
      ),
    );
  }
}

class _InfoRow extends StatelessWidget {
  const _InfoRow({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 7),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 92,
            child: Text(
              label,
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
          Expanded(
            child: Text(
              value,
              style: theme.textTheme.bodyMedium?.copyWith(
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PriceRow extends StatelessWidget {
  const _PriceRow({
    required this.label,
    required this.amount,
    required this.policy,
  });

  final String label;
  final String? amount;
  final FieldPolicy policy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 7),
      child: Row(
        children: [
          Expanded(
            child: Text(
              label,
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
          MoneyText(
            amount,
            policy: policy,
            symbol: '¥',
            style: theme.textTheme.bodyMedium?.copyWith(
              fontWeight: FontWeight.w700,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
        ],
      ),
    );
  }
}

class _Tag extends StatelessWidget {
  const _Tag({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 4),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(8),
      ),
      child: Text(
        label,
        style: theme.textTheme.labelSmall?.copyWith(
          color: scheme.onSurfaceVariant,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}
