import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/permissions.dart';
import '../../data/models/document_spec.dart';
import '../../shared/widgets/empty_state.dart';
import 'document_type_ui.dart';

/// Document entry hub opened by the shell "单据" destination.
class DocumentsHubPage extends ConsumerWidget {
  const DocumentsHubPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final capabilities = ref.watch(capabilitiesProvider);
    final visible = DocumentTypeUi.visibleSpecs(capabilities);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    if (visible.isEmpty) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: const [
          SizedBox(
            height: 420,
            child: EmptyState(
              icon: Icons.lock_outline,
              title: '没有单据权限',
              message: '当前账号没有销售、采购或库存单据的查看权限。',
            ),
          ),
        ],
      );
    }

    final groups = <String, List<DocumentTypeSpec>>{};
    for (final spec in visible) {
      groups.putIfAbsent(DocumentTypeUi.groupOf(spec.code), () => []).add(spec);
    }

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
      children: [
        Container(
          padding: const EdgeInsets.fromLTRB(18, 18, 18, 18),
          decoration: BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.topLeft,
              end: Alignment.bottomRight,
              colors: <Color>[
                scheme.secondary,
                Color.lerp(scheme.secondary, scheme.tertiary, 0.55)!,
              ],
            ),
            borderRadius: BorderRadius.circular(22),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                '单据中心',
                style: theme.textTheme.headlineSmall?.copyWith(
                  color: Colors.white,
                  fontWeight: FontWeight.w700,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                '销售、采购、调拨与盘点共用一套开单、审核与履约流程。',
                style: theme.textTheme.bodySmall?.copyWith(
                  color: Colors.white.withValues(alpha: 0.76),
                  height: 1.4,
                ),
              ),
            ],
          ),
        ),
        for (final entry in groups.entries) ...[
          const SizedBox(height: 22),
          Row(
            children: [
              Text(entry.key, style: theme.textTheme.titleMedium),
              const SizedBox(width: 8),
              Text(
                '${entry.value.length} 类单据',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
          const SizedBox(height: 10),
          for (final spec in entry.value)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: _DocumentEntryCard(spec: spec),
            ),
        ],
        if (capabilities?.can(Perm.manufacturingWorkOrderView) ?? false) ...[
          const SizedBox(height: 22),
          Row(
            children: [
              Text('生产单据', style: theme.textTheme.titleMedium),
              const SizedBox(width: 8),
              Text(
                '只读 · 由工作单生成',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
          const SizedBox(height: 10),
          for (final entry
              in const <({String code, String label, String description})>[
                (
                  code: 'PRODUCTION_ISSUE',
                  label: '生产领料',
                  description: '组件出库与领料成本',
                ),
                (
                  code: 'PRODUCTION_RETURN',
                  label: '生产退料',
                  description: '组件退回与成本冲减',
                ),
                (
                  code: 'PRODUCTION_RECEIPT',
                  label: '完工入库',
                  description: '成品入库与成本归集',
                ),
              ])
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: _ProductionEntryCard(
                code: entry.code,
                label: entry.label,
                description: entry.description,
              ),
            ),
        ],
      ],
    );
  }
}

class _ProductionEntryCard extends StatelessWidget {
  const _ProductionEntryCard({
    required this.code,
    required this.label,
    required this.description,
  });

  final String code;
  final String label;
  final String description;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      key: ValueKey('hub_$code'),
      child: InkWell(
        onTap: () => context.push('/documents/production?doc_type=$code'),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 13, 12, 13),
          child: Row(
            children: [
              Container(
                width: 44,
                height: 44,
                decoration: BoxDecoration(
                  color: scheme.tertiaryContainer,
                  borderRadius: BorderRadius.circular(13),
                ),
                child: Icon(
                  Icons.precision_manufacturing_outlined,
                  color: scheme.onTertiaryContainer,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      label,
                      style: theme.textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      description,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
              Icon(
                Icons.chevron_right,
                color: scheme.onSurfaceVariant,
                size: 20,
              ),
            ],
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
      key: ValueKey('hub_${spec.code}'),
      child: InkWell(
        onTap: () => context.push('/documents/${spec.code}'),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 13, 12, 13),
          child: Row(
            children: [
              Container(
                width: 44,
                height: 44,
                decoration: BoxDecoration(
                  color: scheme.primaryContainer,
                  borderRadius: BorderRadius.circular(13),
                ),
                child: Icon(
                  DocumentTypeUi.iconFor(spec.code),
                  color: scheme.onPrimaryContainer,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      spec.label,
                      style: theme.textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      spec.description,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
              Icon(
                Icons.chevron_right,
                color: scheme.onSurfaceVariant,
                size: 20,
              ),
            ],
          ),
        ),
      ),
    );
  }
}
