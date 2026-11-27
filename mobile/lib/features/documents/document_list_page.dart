import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/network/api_error.dart';
import '../../data/models/document_type.dart';
import '../../data/repositories/meta_repository.dart';
import '../../shared/widgets/empty_state.dart';

final documentTypesProvider = FutureProvider.autoDispose<List<DocumentType>>((
  ref,
) {
  final repository = ref.watch(metaRepositoryProvider);
  return repository.fetchDocumentTypes();
});

class DocumentListPage extends ConsumerWidget {
  const DocumentListPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final asyncTypes = ref.watch(documentTypesProvider);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return RefreshIndicator(
      onRefresh: () async {
        ref.invalidate(documentTypesProvider);
        await ref.read(documentTypesProvider.future);
      },
      child: asyncTypes.when(
        loading: () => ListView(
          padding: const EdgeInsets.all(16),
          children: const [
            SizedBox(height: 140),
            Center(child: CircularProgressIndicator()),
          ],
        ),
        error: (error, _) => ListView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
          children: [
            SizedBox(
              height: 380,
              child: EmptyState(
                icon: Icons.cloud_off_outlined,
                title: '无法加载单据类型',
                message: _errorMessage(error),
                actionLabel: '重新加载',
                onAction: () => ref.invalidate(documentTypesProvider),
              ),
            ),
            Center(
              child: TextButton.icon(
                onPressed: () =>
                    context.go('/documents/PURCHASE_RECEIPT/new?demo=1'),
                icon: const Icon(Icons.visibility_outlined, size: 18),
                label: const Text('使用示例元数据预览'),
              ),
            ),
          ],
        ),
        data: (types) {
          if (types.isEmpty) {
            return ListView(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
              children: [
                SizedBox(
                  height: 340,
                  child: EmptyState(
                    icon: Icons.receipt_long_outlined,
                    title: '暂无单据类型',
                    message: '服务端尚未配置单据元数据。可先查看示例结构。',
                    actionLabel: '刷新',
                    onAction: () => ref.invalidate(documentTypesProvider),
                  ),
                ),
                Center(
                  child: TextButton.icon(
                    onPressed: () =>
                        context.go('/documents/PURCHASE_RECEIPT/new?demo=1'),
                    icon: const Icon(Icons.visibility_outlined, size: 18),
                    label: const Text('使用示例元数据预览'),
                  ),
                ),
              ],
            );
          }
          return ListView.separated(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
            itemCount: types.length + 1,
            separatorBuilder: (_, _) => const SizedBox(height: 10),
            itemBuilder: (context, index) {
              if (index == 0) {
                return _MetadataIntroCard(
                  count: types.length,
                  theme: theme,
                  scheme: scheme,
                );
              }
              final type = types[index - 1];
              return _DocumentTypeCard(
                type: type,
                theme: theme,
                scheme: scheme,
                onTap: () => context.go(
                  '/documents/${Uri.encodeComponent(type.docType)}/new',
                ),
              );
            },
          );
        },
      ),
    );
  }

  static String _errorMessage(Object error) {
    if (error is ApiException) {
      final trace = error.traceId;
      return trace == null ? error.message : '${error.message}\nTrace: $trace';
    }
    return error.toString();
  }
}

class _MetadataIntroCard extends StatelessWidget {
  const _MetadataIntroCard({
    required this.count,
    required this.theme,
    required this.scheme,
  });

  final int count;
  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: scheme.tertiaryContainer.withValues(alpha: 0.55),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: scheme.tertiary.withValues(alpha: 0.18)),
      ),
      child: Row(
        children: [
          Container(
            width: 40,
            height: 40,
            decoration: BoxDecoration(
              color: scheme.tertiary,
              borderRadius: BorderRadius.circular(12),
            ),
            child: Icon(
              Icons.auto_awesome_outlined,
              size: 20,
              color: scheme.onTertiary,
            ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '元数据驱动 · $count 种单据',
                  style: theme.textTheme.titleSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                    color: scheme.onTertiaryContainer,
                  ),
                ),
                const SizedBox(height: 3),
                Text(
                  '表头、明细、动作均由服务端下发，客户端不硬编码字段。',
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

class _DocumentTypeCard extends StatelessWidget {
  const _DocumentTypeCard({
    required this.type,
    required this.theme,
    required this.scheme,
    required this.onTap,
  });

  final DocumentType type;
  final ThemeData theme;
  final ColorScheme scheme;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final accent = switch (type.inventoryEffect) {
      'IN' => scheme.tertiary,
      'OUT' => scheme.primary,
      _ => scheme.secondary,
    };
    final effectLabel = switch (type.inventoryEffect) {
      'IN' => '入库',
      'OUT' => '出库',
      _ => '中性',
    };

    return Card(
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Row(
            children: [
              Container(
                width: 46,
                height: 46,
                decoration: BoxDecoration(
                  color: accent.withValues(alpha: 0.12),
                  borderRadius: BorderRadius.circular(14),
                ),
                child: Icon(
                  type.inventoryEffect == 'IN'
                      ? Icons.south_west
                      : Icons.north_east,
                  size: 22,
                  color: accent,
                ),
              ),
              const SizedBox(width: 14),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            type.name,
                            style: theme.textTheme.titleMedium,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 7,
                            vertical: 2,
                          ),
                          decoration: BoxDecoration(
                            color: accent.withValues(alpha: 0.1),
                            borderRadius: BorderRadius.circular(6),
                          ),
                          child: Text(
                            effectLabel,
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: accent,
                              fontWeight: FontWeight.w700,
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 3),
                    Text(
                      '${type.docType} · 表头 ${type.headerFields.length} / 明细 ${type.lineFields.length}',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    if (type.actions.isNotEmpty) ...[
                      const SizedBox(height: 3),
                      Text(
                        '动作：${type.actions.join(' · ')}',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant.withValues(alpha: 0.8),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              const SizedBox(width: 6),
              Icon(Icons.chevron_right, color: scheme.onSurfaceVariant),
            ],
          ),
        ),
      ),
    );
  }
}
