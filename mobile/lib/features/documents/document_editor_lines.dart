part of 'document_editor_page.dart';

class _LinesCard extends ConsumerWidget {
  const _LinesCard({
    required this.state,
    required this.meta,
    required this.controller,
  });

  final DocumentEditorState state;
  final DocumentType? meta;
  final DocumentEditorController controller;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final spec = state.spec;
    final capabilities = ref.watch(capabilitiesProvider);
    final pricePolicy = fieldPolicyOf(
      capabilities,
      spec.policyResource,
      'unit_price',
    );
    final amountPolicy = fieldPolicyOf(
      capabilities,
      spec.policyResource,
      'amount',
    );
    final canEdit = state.isNew
        ? (capabilities?.can(spec.createPermission) ?? false)
        : (capabilities?.can(spec.editPermission) ?? false);
    final editable = state.editable && canEdit;
    final source = state.sourceDoc;

    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Text(
                  spec.counted ? '盘点明细' : '单据明细',
                  style: theme.textTheme.titleMedium,
                ),
                const SizedBox(width: 8),
                Text(
                  '${state.lines.length} 行',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
                const Spacer(),
                if (editable)
                  TextButton.icon(
                    key: const ValueKey('doc_add_line'),
                    onPressed: () => _addLine(context, ref),
                    icon: const Icon(Icons.add, size: 18),
                    label: Text(
                      spec.hasSource && source != null ? '源单行' : '添加',
                    ),
                  ),
              ],
            ),
            if (source != null) ...[
              const SizedBox(height: 4),
              _SourceSummaryCard(
                source: source,
                existingSourceLineIds: state.lines
                    .map((line) => line.sourceLineId)
                    .where((id) => id.isNotEmpty)
                    .toSet(),
                editable: editable,
                onAddRemaining: () {
                  final outcome = controller.addAllRemainingSourceLines();
                  ScaffoldMessenger.of(context).showSnackBar(
                    SnackBar(content: Text(outcome.message ?? '操作完成')),
                  );
                },
              ),
            ],
            const SizedBox(height: 4),
            if (state.lines.isEmpty)
              Container(
                width: double.infinity,
                padding: const EdgeInsets.symmetric(vertical: 26),
                child: Column(
                  children: [
                    Icon(Icons.playlist_add, size: 32, color: scheme.outline),
                    const SizedBox(height: 8),
                    Text(
                      source != null
                          ? '源单没有可预填的剩余明细，可点击“源单行”选择。'
                          : '还没有明细，点击“添加”录入商品。',
                      textAlign: TextAlign.center,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              )
            else
              for (final line in state.lines)
                Padding(
                  padding: const EdgeInsets.only(top: 10),
                  child: _EditorLineTile(
                    line: line,
                    spec: spec,
                    pricePolicy: pricePolicy,
                    amountPolicy: amountPolicy,
                    editable: editable,
                    onEdit: () => _editLine(context, ref, line),
                    onDelete: () => controller.removeLine(line.localKey),
                  ),
                ),
          ],
        ),
      ),
    );
  }

  Future<void> _addLine(BuildContext context, WidgetRef ref) async {
    final spec = state.spec;
    final source = state.sourceDoc;
    if (spec.hasSource && source != null) {
      if (!source.loaded) {
        ScaffoldMessenger.of(
          context,
        ).showSnackBar(SnackBar(content: Text(source.error ?? '源单未加载')));
        return;
      }
      final pricePolicy = fieldPolicyOf(
        ref.read(capabilitiesProvider),
        spec.policyResource,
        'unit_price',
      );
      final option = await showSourceLinePicker(
        context,
        source: source,
        existingSourceLineIds: state.lines
            .map((line) => line.sourceLineId)
            .where((id) => id.isNotEmpty)
            .toSet(),
        priced: spec.priced,
        pricePolicy: pricePolicy,
      );
      if (option == null || !context.mounted) return;
      final outcome = controller.addSourceLine(option.id);
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(outcome.message ?? '已添加')));
      return;
    }
    await _openProductSheet(context, null);
  }

  Future<void> _editLine(
    BuildContext context,
    WidgetRef ref,
    DocLineDraft line,
  ) async {
    await _openProductSheet(context, line);
  }

  Future<void> _openProductSheet(
    BuildContext context,
    DocLineDraft? line,
  ) async {
    await showDocumentLineSheet(
      context,
      spec: state.spec,
      headerWarehouseId: state.warehouse?.id ?? '',
      priceFor: controller.defaultPriceFor,
      initial: line,
      onSave: controller.upsertLine,
    );
  }
}

class _SourceSummaryCard extends StatelessWidget {
  const _SourceSummaryCard({
    required this.source,
    required this.existingSourceLineIds,
    required this.editable,
    required this.onAddRemaining,
  });

  final SourceDocInfo source;
  final Set<String> existingSourceLineIds;
  final bool editable;
  final VoidCallback onAddRemaining;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final remaining = source.lines
        .where(
          (line) =>
              line.hasRemaining && !existingSourceLineIds.contains(line.id),
        )
        .length;
    return Container(
      margin: const EdgeInsets.only(top: 6),
      padding: const EdgeInsets.fromLTRB(12, 10, 8, 10),
      decoration: BoxDecoration(
        color: scheme.tertiaryContainer.withValues(alpha: 0.45),
        borderRadius: BorderRadius.circular(12),
      ),
      child: Row(
        children: [
          Icon(Icons.link, size: 17, color: scheme.tertiary),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '源单 ${source.docNo}',
                  style: theme.textTheme.labelMedium?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
                Text(
                  source.loaded
                      ? '${source.lines.length} 行 · 可添加剩余 $remaining 行'
                      : (source.error ?? '无法加载源单明细'),
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: source.error == null
                        ? scheme.onSurfaceVariant
                        : scheme.error,
                  ),
                ),
              ],
            ),
          ),
          if (editable && remaining > 0)
            TextButton(
              key: const ValueKey('source_add_all_remaining'),
              onPressed: onAddRemaining,
              child: const Text('全部剩余'),
            ),
        ],
      ),
    );
  }
}

class _EditorLineTile extends StatelessWidget {
  const _EditorLineTile({
    required this.line,
    required this.spec,
    required this.pricePolicy,
    required this.amountPolicy,
    required this.editable,
    required this.onEdit,
    required this.onDelete,
  });

  final DocLineDraft line;
  final DocumentTypeSpec spec;
  final FieldPolicy pricePolicy;
  final FieldPolicy amountPolicy;
  final bool editable;
  final VoidCallback onEdit;
  final VoidCallback onDelete;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: InkWell(
        onTap: editable ? onEdit : null,
        borderRadius: BorderRadius.circular(14),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(12, 10, 6, 10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          line.productName.isEmpty ? '未选择商品' : line.productName,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.bodyMedium?.copyWith(
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        const SizedBox(height: 1),
                        Text(
                          <String>[
                            if (line.productCode.isNotEmpty) line.productCode,
                            if (line.spec?.isNotEmpty ?? false) line.spec!,
                            if (line.batchNo.isNotEmpty) '批次 ${line.batchNo}',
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
                  Text(
                    spec.counted
                        ? '实盘 ${Money.formatQuantity(line.countedQuantity)} ${line.unitName}'
                        : '${Money.formatQuantity(line.quantity)} ${line.unitName}',
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontWeight: FontWeight.w700,
                      fontFeatures: const [FontFeature.tabularFigures()],
                    ),
                  ),
                  if (editable)
                    PopupMenuButton<String>(
                      tooltip: '明细操作',
                      onSelected: (value) {
                        if (value == 'edit') onEdit();
                        if (value == 'delete') onDelete();
                      },
                      itemBuilder: (_) => const [
                        PopupMenuItem(value: 'edit', child: Text('编辑')),
                        PopupMenuItem(value: 'delete', child: Text('删除')),
                      ],
                      icon: Icon(
                        Icons.more_vert,
                        size: 19,
                        color: scheme.onSurfaceVariant,
                      ),
                    )
                  else
                    const SizedBox(width: 6),
                ],
              ),
              if (spec.nextWarehouse) ...[
                const SizedBox(height: 4),
                Row(
                  children: [
                    Icon(
                      Icons.swap_horiz,
                      size: 14,
                      color: scheme.onSurfaceVariant,
                    ),
                    const SizedBox(width: 4),
                    Text(
                      '调入 ${line.targetWarehouse?.name ?? '未选择'}',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: line.targetWarehouse == null
                            ? scheme.error
                            : scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ],
              if (line.isSourceLinked &&
                  (line.sourceOrdered.isNotEmpty ||
                      line.sourceRemaining.isNotEmpty)) ...[
                const SizedBox(height: 4),
                Wrap(
                  spacing: 10,
                  runSpacing: 2,
                  children: [
                    Text(
                      '源单 ${Money.formatQuantity(line.sourceOrdered)}',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    Text(
                      '已履约 ${Money.formatQuantity(line.sourceFulfilled)}',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    Text(
                      '已退货 ${Money.formatQuantity(line.sourceReturned)}',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    Text(
                      '剩余 ${Money.formatQuantity(line.sourceRemaining)}',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.primary,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ],
                ),
              ],
              if (spec.priced) ...[
                const SizedBox(height: 7),
                Row(
                  children: [
                    Expanded(
                      child: _AmountPair(
                        label: '单价',
                        amount: line.unitPrice,
                        policy: pricePolicy,
                      ),
                    ),
                    Expanded(
                      child: _AmountPair(
                        label: '金额',
                        amount: line.amount,
                        policy: amountPolicy,
                      ),
                    ),
                  ],
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _AmountPair extends StatelessWidget {
  const _AmountPair({
    required this.label,
    required this.amount,
    required this.policy,
  });

  final String label;
  final String amount;
  final FieldPolicy policy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Row(
      children: [
        Text(
          '$label ',
          style: theme.textTheme.labelSmall?.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        Flexible(
          child: MoneyText(
            amount,
            policy: policy,
            symbol: '¥',
            style: theme.textTheme.bodySmall?.copyWith(
              fontWeight: FontWeight.w600,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
        ),
      ],
    );
  }
}

class _TotalsCard extends ConsumerWidget {
  const _TotalsCard({required this.state});

  final DocumentEditorState state;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final spec = state.spec;
    final capabilities = ref.watch(capabilitiesProvider);
    final totalPolicy = fieldPolicyOf(
      capabilities,
      spec.policyResource,
      'total_amount',
    );
    final warnings = state.visibleWarnings;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (warnings.isNotEmpty) ...[
          Container(
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(
              color: scheme.tertiaryContainer.withValues(alpha: 0.5),
              borderRadius: BorderRadius.circular(14),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(Icons.info_outline, size: 17, color: scheme.tertiary),
                    const SizedBox(width: 6),
                    Text(
                      '需要确认',
                      style: theme.textTheme.labelMedium?.copyWith(
                        color: scheme.tertiary,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 4),
                for (final warning in warnings)
                  Padding(
                    padding: const EdgeInsets.only(top: 2),
                    child: Text(
                      '· $warning',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                        height: 1.4,
                      ),
                    ),
                  ),
              ],
            ),
          ),
          const SizedBox(height: 10),
        ],
        Container(
          padding: const EdgeInsets.all(16),
          decoration: BoxDecoration(
            color: scheme.surfaceContainer,
            borderRadius: BorderRadius.circular(18),
            border: Border.all(color: scheme.outlineVariant),
          ),
          child: Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      spec.counted ? '合计实盘' : '合计数量',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      Money.formatQuantity(state.totalQty),
                      style: theme.textTheme.titleLarge?.copyWith(
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ],
                ),
              ),
              if (spec.priced)
                Column(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    Text(
                      '合计金额',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 2),
                    MoneyText(
                      state.totalAmount,
                      policy: totalPolicy,
                      symbol: '¥',
                      style: theme.textTheme.headlineSmall?.copyWith(
                        color: scheme.primary,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ],
                ),
            ],
          ),
        ),
      ],
    );
  }
}
