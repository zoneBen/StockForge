part of 'purchase_receipt_editor_page.dart';

class _DocumentHeaderCard extends ConsumerWidget {
  const _DocumentHeaderCard({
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
    final label = PurchaseReceiptUi.headerLabel;
    final capabilities = ref.watch(capabilitiesProvider);
    final canEdit = state.isNew
        ? (capabilities?.can(Perm.purchaseReceiptCreate) ?? false)
        : (capabilities?.can(Perm.purchaseReceiptEdit) ?? false);
    final editable = state.editable && canEdit;

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Container(
                  width: 44,
                  height: 44,
                  decoration: BoxDecoration(
                    color: scheme.primaryContainer,
                    borderRadius: BorderRadius.circular(13),
                  ),
                  child: Icon(
                    Icons.south_west,
                    color: scheme.onPrimaryContainer,
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        state.docNo.isEmpty ? '新建采购入库' : state.docNo,
                        style: theme.textTheme.titleMedium?.copyWith(
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        state.isNew
                            ? '尚未保存 · 保存后生成单号'
                            : '版本 v${state.version} · ${state.docDate.year}',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                _StatusPill(status: state.status),
              ],
            ),
            const SizedBox(height: 16),
            InkWell(
              onTap: editable ? () => _pickDate(context) : null,
              borderRadius: BorderRadius.circular(14),
              child: InputDecorator(
                decoration: InputDecoration(
                  labelText: label(meta, 'doc_date'),
                  suffixIcon: const Icon(Icons.event_outlined),
                ),
                child: Text(DateFmt.formatDocDate(state.docDate)),
              ),
            ),
            const SizedBox(height: 12),
            _PickerField(
              icon: Icons.local_shipping_outlined,
              label: label(meta, 'partner_id'),
              value: state.partner?.name ?? '未选择',
              onTap: editable ? () => _pickSupplier(context, ref) : null,
            ),
            const SizedBox(height: 10),
            _PickerField(
              icon: Icons.warehouse_outlined,
              label: label(meta, 'warehouse_id'),
              value: state.warehouse?.name ?? '未选择',
              onTap: editable ? () => _pickWarehouse(context, ref) : null,
            ),
            const SizedBox(height: 12),
            TextFormField(
              key: ValueKey('remark-${state.documentId}'),
              initialValue: state.remark,
              enabled: editable,
              maxLines: 2,
              maxLength: 1000,
              onChanged: controller.setRemark,
              decoration: InputDecoration(
                labelText: label(meta, 'remark'),
                counterText: '',
              ),
            ),
            if (!editable)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Text(
                  canEdit ? '当前状态不可编辑；如需修改请先反审核或新建草稿。' : '当前账号为只读权限，不能修改单据。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  Future<void> _pickDate(BuildContext context) async {
    final picked = await showDatePicker(
      context: context,
      initialDate: state.docDate,
      firstDate: DateTime(2000),
      lastDate: DateTime.now().add(const Duration(days: 365 * 5)),
    );
    if (picked != null) controller.setDate(picked);
  }

  Future<void> _pickSupplier(BuildContext context, WidgetRef ref) async {
    final partner = await pickPartner(
      context,
      ref,
      type: 'SUPPLIER',
      title: '选择供应商',
    );
    if (partner != null) controller.setPartner(partner);
  }

  Future<void> _pickWarehouse(BuildContext context, WidgetRef ref) async {
    final warehouse = await pickWarehouse(context, ref);
    if (warehouse != null) controller.setWarehouse(warehouse);
  }
}

class _PickerField extends StatelessWidget {
  const _PickerField({
    required this.icon,
    required this.label,
    required this.value,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final String value;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(14),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 13),
        decoration: BoxDecoration(
          color: scheme.surfaceContainerLowest,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: scheme.outlineVariant),
        ),
        child: Row(
          children: [
            Icon(icon, size: 19, color: scheme.onSurfaceVariant),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    label,
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                  const SizedBox(height: 1),
                  Text(
                    value,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ],
              ),
            ),
            Icon(
              onTap == null ? Icons.lock_outline : Icons.expand_more,
              size: 20,
              color: scheme.onSurfaceVariant,
            ),
          ],
        ),
      ),
    );
  }
}

class _StatusPill extends StatelessWidget {
  const _StatusPill({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final color = switch (status) {
      DocumentStatus.draft => scheme.onSurfaceVariant,
      DocumentStatus.submitted => scheme.tertiary,
      DocumentStatus.approved => scheme.primary,
      DocumentStatus.voided => scheme.error,
      _ => scheme.onSurfaceVariant,
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        DocumentStatus.label(status),
        style: theme.textTheme.labelSmall?.copyWith(
          color: color,
          fontWeight: FontWeight.w700,
        ),
      ),
    );
  }
}
