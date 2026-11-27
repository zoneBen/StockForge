part of 'purchase_receipt_editor_page.dart';

class _LinesCard extends ConsumerWidget {
  const _LinesCard({
    required this.state,
    required this.meta,
    required this.controller,
  });

  final PurchaseEditorState state;
  final DocumentType? meta;
  final PurchaseEditorController controller;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final capabilities = ref.watch(capabilitiesProvider);
    final pricePolicy = fieldPolicyOf(
      capabilities,
      PurchaseReceiptUi.policyResource,
      'unit_price',
    );
    final amountPolicy = fieldPolicyOf(
      capabilities,
      PurchaseReceiptUi.policyResource,
      'amount',
    );
    final canEdit = state.isNew
        ? (capabilities?.can(Perm.purchaseReceiptCreate) ?? false)
        : (capabilities?.can(Perm.purchaseReceiptEdit) ?? false);
    final editable = state.editable && canEdit;

    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Text(
                  PurchaseReceiptUi.lineLabel(meta, 'product_id'),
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
                    key: const ValueKey('add_line'),
                    onPressed: () => showPurchaseLineSheet(
                      context,
                      onSave: controller.upsertLine,
                    ),
                    icon: const Icon(Icons.add, size: 18),
                    label: const Text('添加'),
                  ),
              ],
            ),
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
                      '还没有明细，点击“添加”录入商品。',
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
                  child: _LineTile(
                    line: line,
                    pricePolicy: pricePolicy,
                    amountPolicy: amountPolicy,
                    editable: editable,
                    onEdit: () => showPurchaseLineSheet(
                      context,
                      initial: line,
                      onSave: controller.upsertLine,
                    ),
                    onDelete: () => controller.removeLine(line.localKey),
                  ),
                ),
          ],
        ),
      ),
    );
  }
}

class _LineTile extends StatelessWidget {
  const _LineTile({
    required this.line,
    required this.pricePolicy,
    required this.amountPolicy,
    required this.editable,
    required this.onEdit,
    required this.onDelete,
  });

  final EditorLine line;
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
                    '${Money.formatQuantity(line.quantity)} '
                    '${line.unitName}',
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

  final PurchaseEditorState state;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final capabilities = ref.watch(capabilitiesProvider);
    final totalPolicy = fieldPolicyOf(
      capabilities,
      PurchaseReceiptUi.policyResource,
      'total_amount',
    );

    return Container(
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
                  '合计数量',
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
    );
  }
}
