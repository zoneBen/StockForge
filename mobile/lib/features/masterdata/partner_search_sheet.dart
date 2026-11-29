import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../data/models/master_data.dart';
import 'master_data_providers.dart';

/// Searchable partner picker used by finance ledger/statement screens.
Future<Partner?> showPartnerSearchSheet(
  BuildContext context, {
  String title = '选择往来单位',
}) {
  return showModalBottomSheet<Partner>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) => _PartnerSearchSheet(title: title),
  );
}

class _PartnerSearchSheet extends ConsumerStatefulWidget {
  const _PartnerSearchSheet({required this.title});

  final String title;

  @override
  ConsumerState<_PartnerSearchSheet> createState() =>
      _PartnerSearchSheetState();
}

class _PartnerSearchSheetState extends ConsumerState<_PartnerSearchSheet> {
  final TextEditingController _search = TextEditingController();
  String _query = '';

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final partners = ref.watch(partnersProvider(''));
    final height = MediaQuery.sizeOf(context).height * 0.72;
    return SizedBox(
      height: height,
      child: Padding(
        padding: EdgeInsets.only(
          bottom: MediaQuery.viewInsetsOf(context).bottom,
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 18, 12, 8),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      widget.title,
                      style: theme.textTheme.titleLarge,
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
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
              child: TextField(
                key: const ValueKey('partner_search_field'),
                controller: _search,
                textInputAction: TextInputAction.search,
                autofocus: true,
                onChanged: (value) => setState(() => _query = value),
                decoration: const InputDecoration(
                  hintText: '搜索名称 / 编码 / 联系人',
                  prefixIcon: Icon(Icons.search),
                ),
              ),
            ),
            Expanded(
              child: partners.when(
                loading: () => const Center(child: CircularProgressIndicator()),
                error: (error, _) => Center(
                  child: Padding(
                    padding: const EdgeInsets.all(24),
                    child: Text(
                      '无法加载往来单位：$error',
                      textAlign: TextAlign.center,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.error,
                      ),
                    ),
                  ),
                ),
                data: (items) {
                  final needle = _query.trim().toLowerCase();
                  final filtered = needle.isEmpty
                      ? items
                      : items
                            .where(
                              (partner) =>
                                  partner.name.toLowerCase().contains(needle) ||
                                  partner.code.toLowerCase().contains(needle) ||
                                  (partner.contact ?? '')
                                      .toLowerCase()
                                      .contains(needle),
                            )
                            .toList(growable: false);
                  if (filtered.isEmpty) {
                    return Center(
                      child: Text(
                        '没有匹配的往来单位',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    );
                  }
                  return ListView.separated(
                    itemCount: filtered.length,
                    separatorBuilder: (_, _) => Divider(
                      height: 1,
                      color: scheme.outlineVariant.withValues(alpha: 0.6),
                    ),
                    itemBuilder: (context, index) {
                      final partner = filtered[index];
                      return ListTile(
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
                            if (partner.contact?.isNotEmpty ?? false)
                              partner.contact!,
                          ].join(' · '),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                        trailing: partner.enabled
                            ? null
                            : const Icon(Icons.block, size: 18),
                        enabled: partner.enabled,
                        onTap: () => Navigator.of(context).pop(partner),
                      );
                    },
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }
}
