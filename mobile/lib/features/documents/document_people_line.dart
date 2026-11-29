import 'package:flutter/material.dart';

import '../../data/models/document.dart';

/// Compact document people summary used under list-card meta rows.
///
/// Renders up to two wrapped lines:
/// `制单 张三 · 审核 李四`
/// `销售 王五 · 出库 赵六`
class DocumentPeopleLine extends StatelessWidget {
  const DocumentPeopleLine({super.key, required this.item});

  final DocumentSummary item;

  static const String _fallback = '—';

  bool get _hasAny => hasPeople;

  /// True when at least one person field is present.
  bool get hasPeople =>
      item.createdByName.isNotEmpty ||
      item.approvedByName.isNotEmpty ||
      (item.salesperson?.name.isNotEmpty ?? false) ||
      (item.handler?.name.isNotEmpty ?? false);

  static String _name(String value) => value.trim().isEmpty ? _fallback : value;

  static String _ref(NameRef? ref) =>
      ref == null || ref.name.trim().isEmpty ? _fallback : ref.name;

  @override
  Widget build(BuildContext context) {
    if (!_hasAny) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final style = theme.textTheme.labelSmall?.copyWith(
      color: scheme.onSurfaceVariant,
    );
    return Wrap(
      spacing: 10,
      runSpacing: 2,
      children: [
        Text(
          '制单 ${_name(item.createdByName)} · 审核 ${_name(item.approvedByName)}',
          style: style,
        ),
        Text(
          '销售 ${_ref(item.salesperson)} · 出库 ${_ref(item.handler)}',
          style: style,
        ),
      ],
    );
  }
}
