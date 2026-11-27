import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/network/api_error.dart';
import '../../core/permissions/capabilities.dart';
import '../../data/meta/demo_document_types.dart';
import '../../data/models/document_type.dart';
import '../../data/repositories/meta_repository.dart';
import '../../shared/widgets/empty_state.dart';

final documentTypeProvider = FutureProvider.autoDispose
    .family<DocumentType, String>((ref, docType) {
      return ref.watch(metaRepositoryProvider).fetchDocumentType(docType);
    });

class DocumentEditorPage extends ConsumerWidget {
  const DocumentEditorPage({
    super.key,
    required this.docType,
    this.demo = false,
  });

  final String docType;
  final bool demo;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (demo) {
      final type = DemoDocumentTypes.byCode(docType);
      if (type == null) {
        return _MissingType(docType: docType);
      }
      return _EditorBody(documentType: type, isDemo: true);
    }

    final asyncType = ref.watch(documentTypeProvider(docType));
    return asyncType.when(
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
            height: 360,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载单据元数据',
              message: _errorMessage(error),
              actionLabel: '重新加载',
              onAction: () => ref.invalidate(documentTypeProvider(docType)),
            ),
          ),
          if (DemoDocumentTypes.byCode(docType) != null)
            Center(
              child: TextButton.icon(
                onPressed: () => context.go(
                  '/documents/${Uri.encodeComponent(docType)}/new?demo=1',
                ),
                icon: const Icon(Icons.visibility_outlined, size: 18),
                label: const Text('查看示例结构'),
              ),
            ),
        ],
      ),
      data: (type) => _EditorBody(documentType: type, isDemo: false),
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

class _MissingType extends StatelessWidget {
  const _MissingType({required this.docType});

  final String docType;

  @override
  Widget build(BuildContext context) {
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
      children: [
        SizedBox(
          height: 380,
          child: EmptyState(
            icon: Icons.help_outline,
            title: '没有该单据的示例',
            message: '示例元数据中不存在单据类型 $docType。',
            actionLabel: '返回单据列表',
            onAction: () => context.go('/documents'),
          ),
        ),
      ],
    );
  }
}

class _EditorBody extends StatelessWidget {
  const _EditorBody({required this.documentType, required this.isDemo});

  final DocumentType documentType;
  final bool isDemo;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
      children: [
        _HeaderCard(type: documentType, theme: theme, scheme: scheme),
        if (isDemo) ...[
          const SizedBox(height: 12),
          _DemoBanner(theme: theme, scheme: scheme),
        ],
        const SizedBox(height: 16),
        _FieldSection(
          title: '表头字段',
          caption: '${documentType.headerFields.length} 个字段',
          fields: documentType.headerFields,
          emptyText: '该单据没有表头字段',
          theme: theme,
          scheme: scheme,
        ),
        const SizedBox(height: 16),
        _FieldSection(
          title: '明细字段',
          caption: '${documentType.lineFields.length} 个字段',
          fields: documentType.lineFields,
          emptyText: '该单据没有明细字段',
          theme: theme,
          scheme: scheme,
        ),
        if (documentType.customFields.isNotEmpty) ...[
          const SizedBox(height: 16),
          _FieldSection(
            title: '自定义字段',
            caption: '${documentType.customFields.length} 个字段',
            fields: documentType.customFields,
            emptyText: '无自定义字段',
            theme: theme,
            scheme: scheme,
          ),
        ],
        const SizedBox(height: 16),
        _ActionsSection(
          actions: documentType.actions,
          theme: theme,
          scheme: scheme,
        ),
        const SizedBox(height: 16),
        _RoadmapCard(theme: theme, scheme: scheme),
      ],
    );
  }
}

class _HeaderCard extends StatelessWidget {
  const _HeaderCard({
    required this.type,
    required this.theme,
    required this.scheme,
  });

  final DocumentType type;
  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    final effectLabel = switch (type.inventoryEffect) {
      'IN' => '入库',
      'OUT' => '出库',
      _ => '中性',
    };

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(18),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Container(
                  width: 46,
                  height: 46,
                  decoration: BoxDecoration(
                    color: scheme.primary,
                    borderRadius: BorderRadius.circular(14),
                  ),
                  child: Icon(
                    Icons.receipt_long_outlined,
                    color: scheme.onPrimary,
                  ),
                ),
                const SizedBox(width: 14),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(type.name, style: theme.textTheme.titleLarge),
                      const SizedBox(height: 3),
                      Text(
                        '${type.docType} · schema v${type.schemaVersion}',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 14),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                _Tag(label: effectLabel, color: scheme.tertiary, theme: theme),
                _Tag(
                  label: '表头 ${type.headerFields.length}',
                  color: scheme.secondary,
                  theme: theme,
                ),
                _Tag(
                  label: '明细 ${type.lineFields.length}',
                  color: scheme.secondary,
                  theme: theme,
                ),
                if (type.printTemplateDocType != null)
                  _Tag(
                    label: '打印 ${type.printTemplateDocType}',
                    color: scheme.onSurfaceVariant,
                    theme: theme,
                  ),
              ],
            ),
            if (type.defaults.isNotEmpty) ...[
              const SizedBox(height: 14),
              Text(
                '默认值：${type.defaults.entries.map((entry) => '${entry.key}=${entry.value}').join(' · ')}',
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
            const SizedBox(height: 6),
            Text(
              'M0 只读预览：字段与动作来自元数据，保存/提交尚未接入。',
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
                height: 1.4,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _DemoBanner extends StatelessWidget {
  const _DemoBanner({required this.theme, required this.scheme});

  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(
        color: scheme.primaryContainer.withValues(alpha: 0.6),
        borderRadius: BorderRadius.circular(14),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            Icons.science_outlined,
            size: 20,
            color: scheme.onPrimaryContainer,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              '示例元数据 · 未连接服务端，仅展示元数据驱动的渲染结构。',
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onPrimaryContainer,
                height: 1.4,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _FieldSection extends StatelessWidget {
  const _FieldSection({
    required this.title,
    required this.caption,
    required this.fields,
    required this.emptyText,
    required this.theme,
    required this.scheme,
  });

  final String title;
  final String caption;
  final List<DocumentField> fields;
  final String emptyText;
  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 6),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Text(title, style: theme.textTheme.titleMedium),
                const SizedBox(width: 8),
                Text(
                  caption,
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 4),
            if (fields.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 16),
                child: Text(
                  emptyText,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              )
            else
              for (final field in fields)
                _FieldRow(field: field, theme: theme, scheme: scheme),
          ],
        ),
      ),
    );
  }
}

class _FieldRow extends StatelessWidget {
  const _FieldRow({
    required this.field,
    required this.theme,
    required this.scheme,
  });

  final DocumentField field;
  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 34,
            height: 34,
            decoration: BoxDecoration(
              color: scheme.surfaceContainer,
              borderRadius: BorderRadius.circular(10),
            ),
            child: Icon(
              _iconFor(field.type),
              size: 17,
              color: scheme.onSurfaceVariant,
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
                        field.label,
                        style: theme.textTheme.bodyMedium?.copyWith(
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    ),
                    const SizedBox(width: 6),
                    Text(
                      field.type,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 2),
                Text(
                  _description(field),
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                    height: 1.35,
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(width: 8),
          Column(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              if (field.required)
                _Badge(
                  label: '必填',
                  color: scheme.primary,
                  scheme: scheme,
                  theme: theme,
                ),
              if (field.isSensitive) ...[
                const SizedBox(height: 4),
                _Badge(
                  label: FieldPolicy.fromWire(field.fieldPolicy).wireValue,
                  color: scheme.error,
                  scheme: scheme,
                  theme: theme,
                  icon: Icons.lock_outline,
                ),
              ],
            ],
          ),
        ],
      ),
    );
  }

  static String _description(DocumentField field) {
    final parts = <String>[field.key];
    if (field.computed != null) parts.add('计算 ${field.computed}');
    if (field.dependsOn != null) parts.add('依赖 ${field.dependsOn}');
    if (field.visibleWhen != null) parts.add('显示条件 ${field.visibleWhen}');
    if (field.min != null) parts.add('最小 ${field.min}');
    if (field.maxLength != null) parts.add('最多 ${field.maxLength} 字');
    if (field.partnerType != null) {
      parts.add(field.partnerType == 'SUPPLIER' ? '供应商' : '客户');
    }
    if (field.options.isNotEmpty) parts.add(field.options.join(' / '));
    return parts.join(' · ');
  }

  static IconData _iconFor(String type) {
    return switch (type) {
      'text' || 'textarea' => Icons.notes_outlined,
      'date' || 'datetime' => Icons.event_outlined,
      'decimal' || 'int' => Icons.pin_outlined,
      'product' => Icons.widgets_outlined,
      'sku' => Icons.qr_code_2,
      'unit' => Icons.straighten,
      'partner' => Icons.handshake_outlined,
      'warehouse' => Icons.warehouse_outlined,
      'batch' || 'serial' => Icons.qr_code_scanner,
      'bool' => Icons.toggle_on_outlined,
      'select' => Icons.list_alt_outlined,
      _ => Icons.text_fields,
    };
  }
}

class _ActionsSection extends StatelessWidget {
  const _ActionsSection({
    required this.actions,
    required this.theme,
    required this.scheme,
  });

  final List<String> actions;
  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('可用动作', style: theme.textTheme.titleMedium),
            const SizedBox(height: 4),
            Text(
              '按元数据 actions 与能力集显示；M1 接入保存、提交、审核、打印。',
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
                height: 1.4,
              ),
            ),
            const SizedBox(height: 12),
            if (actions.isEmpty)
              Text(
                '无动作定义',
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              )
            else
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (final action in actions)
                    OutlinedButton.icon(
                      onPressed: null,
                      icon: const Icon(Icons.lock_clock_outlined, size: 16),
                      label: Text(_labelFor(action)),
                    ),
                ],
              ),
          ],
        ),
      ),
    );
  }

  static String _labelFor(String action) {
    return switch (action) {
      'save_draft' => '保存草稿',
      'submit' => '提交',
      'approve' => '审核',
      'unapprove' => '反审核',
      'void' => '作废',
      'print' => '打印',
      _ => action,
    };
  }
}

class _RoadmapCard extends StatelessWidget {
  const _RoadmapCard({required this.theme, required this.scheme});

  final ThemeData theme;
  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    const steps = <String>[
      'M0 · 元数据加载与只读字段预览',
      'M1 · 动态字段控件与表头校验',
      'M1 · 明细列表 + 底部行编辑弹层',
      'M1 · 草稿自动保存、提交/审核动作',
      'M1 · 409 版本冲突与权限按钮显隐',
    ];
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.route_outlined, size: 20, color: scheme.tertiary),
              const SizedBox(width: 8),
              Text('编辑器路线图', style: theme.textTheme.titleSmall),
            ],
          ),
          const SizedBox(height: 10),
          for (final step in steps)
            Padding(
              padding: const EdgeInsets.only(bottom: 6),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Container(
                    width: 5,
                    height: 5,
                    margin: const EdgeInsets.only(top: 7, right: 8),
                    decoration: BoxDecoration(
                      color: scheme.outline,
                      shape: BoxShape.circle,
                    ),
                  ),
                  Expanded(
                    child: Text(
                      step,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                        height: 1.4,
                      ),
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

class _Badge extends StatelessWidget {
  const _Badge({
    required this.label,
    required this.color,
    required this.scheme,
    required this.theme,
    this.icon,
  });

  final String label;
  final Color color;
  final ColorScheme scheme;
  final ThemeData theme;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(5),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[
            Icon(icon, size: 10, color: color),
            const SizedBox(width: 3),
          ],
          Text(
            label,
            style: theme.textTheme.labelSmall?.copyWith(
              color: color,
              fontWeight: FontWeight.w700,
              fontSize: 10,
            ),
          ),
        ],
      ),
    );
  }
}

class _Tag extends StatelessWidget {
  const _Tag({required this.label, required this.color, required this.theme});

  final String label;
  final Color color;
  final ThemeData theme;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.09),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Text(
        label,
        style: theme.textTheme.labelSmall?.copyWith(
          color: color,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}
