part of 'document_editor_page.dart';

class _DocumentHeaderCard extends ConsumerWidget {
  const _DocumentHeaderCard({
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
    final canEdit = state.isNew
        ? (capabilities?.can(spec.createPermission) ?? false)
        : (capabilities?.can(spec.editPermission) ?? false);
    final editable = state.editable && canEdit;
    final partnerLocked = state.sourceDoc != null;
    final warehouseLocked =
        state.sourceDoc != null && spec.code == DocumentTypes.salesDelivery;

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
                        state.docNo.isEmpty ? '新建${spec.label}' : state.docNo,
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
                Column(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    _EditorStatusPill(status: state.status),
                    if (spec.fulfillmentTracked ||
                        state.fulfillmentStatus == 'PARTIAL' ||
                        state.fulfillmentStatus == 'COMPLETE') ...[
                      const SizedBox(height: 4),
                      _EditorFulfillmentPill(status: state.fulfillmentStatus),
                    ],
                  ],
                ),
              ],
            ),
            const SizedBox(height: 16),
            InkWell(
              onTap: editable ? () => _pickDate(context) : null,
              borderRadius: BorderRadius.circular(14),
              child: InputDecorator(
                decoration: InputDecoration(
                  labelText: _headerLabel(meta, 'doc_date', '单据日期'),
                  suffixIcon: const Icon(Icons.event_outlined),
                ),
                child: Text(DateFmt.formatDocDate(state.docDate)),
              ),
            ),
            if (spec.hasPartner) ...[
              const SizedBox(height: 12),
              _HeaderPickerField(
                icon: spec.partnerKind == DocumentPartnerKind.customer
                    ? Icons.storefront_outlined
                    : Icons.local_shipping_outlined,
                label: _headerLabel(meta, 'partner_id', spec.partnerFieldLabel),
                value: state.partner?.name ?? '未选择',
                locked: partnerLocked,
                onTap: editable && !partnerLocked
                    ? () => _pickPartner(context, ref)
                    : null,
              ),
              if (partnerLocked) _LockHint(text: '往来单位已由源单锁定'),
            ],
            const SizedBox(height: 10),
            _HeaderPickerField(
              icon: Icons.warehouse_outlined,
              label: _headerLabel(
                meta,
                'warehouse_id',
                spec.warehouseFieldLabel,
              ),
              value: state.warehouse?.name ?? '未选择',
              locked: warehouseLocked,
              onTap: editable && !warehouseLocked
                  ? () => _pickWarehouse(context, ref)
                  : null,
            ),
            if (warehouseLocked) _LockHint(text: '出库仓库必须与销售订单一致'),
            if (spec.hasSource) ...[
              const SizedBox(height: 12),
              _SourceField(
                state: state,
                editable: editable,
                onPick: () => _pickSource(context),
                onClear: () => _clearSource(context),
              ),
            ],
            const SizedBox(height: 12),
            TextFormField(
              key: ValueKey('remark-${state.documentId}-${state.docType}'),
              initialValue: state.remark,
              enabled: editable,
              maxLines: 2,
              maxLength: 1000,
              onChanged: controller.setRemark,
              decoration: InputDecoration(
                labelText: _headerLabel(meta, 'remark', '备注'),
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
            const SizedBox(height: 14),
            _PeopleSection(
              state: state,
              controller: controller,
              editable: editable,
            ),
          ],
        ),
      ),
    );
  }

  String _headerLabel(DocumentType? meta, String key, String fallback) {
    if (meta != null) {
      for (final field in meta.headerFields) {
        if (field.key == key && field.label.isNotEmpty) return field.label;
      }
    }
    return fallback;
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

  Future<void> _pickPartner(BuildContext context, WidgetRef ref) async {
    final partner = await pickPartner(
      context,
      ref,
      type: state.spec.partnerType,
      title: state.spec.partnerTitle,
    );
    if (partner != null) controller.setPartner(partner);
  }

  Future<void> _pickWarehouse(BuildContext context, WidgetRef ref) async {
    final warehouse = await pickWarehouse(context, ref);
    if (warehouse != null) controller.setWarehouse(warehouse);
  }

  Future<void> _pickSource(BuildContext context) async {
    final currentSource = state.sourceDoc;
    if (currentSource != null) {
      final replace = await _confirm(
        context,
        title: '更换源单？',
        message: '更换源单会清空当前明细并重新预填剩余数量。',
        actionLabel: '更换',
      );
      if (!replace) return;
    } else if (state.lines.isNotEmpty) {
      final replace = await _confirm(
        context,
        title: '关联源单？',
        message: '关联源单后当前明细会被源单剩余明细替换。',
        actionLabel: '关联',
      );
      if (!replace) return;
    }
    if (!context.mounted) return;
    final summary = await showSourceDocumentPicker(
      context,
      spec: state.spec,
      partnerId: state.partner?.id,
      warehouseId: state.warehouse?.id,
    );
    if (summary == null || !context.mounted) return;
    final outcome = await controller.selectSource(summary);
    if (!context.mounted) return;
    ScaffoldMessenger.of(
      context,
    ).showSnackBar(SnackBar(content: Text(outcome.message ?? '已关联源单')));
  }

  Future<void> _clearSource(BuildContext context) async {
    final confirmed = await _confirm(
      context,
      title: '取消源单关联？',
      message: '取消后已关联源单的明细会被移除，未关联源单的明细保留。',
      actionLabel: '取消关联',
    );
    if (!confirmed) return;
    controller.clearSource();
  }

  Future<bool> _confirm(
    BuildContext context, {
    required String title,
    required String message,
    required String actionLabel,
  }) async {
    final result = await showDialog<bool>(
      context: context,
      builder: (dialogContext) => AlertDialog(
        title: Text(title),
        content: Text(message),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: const Text('返回'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: Text(actionLabel),
          ),
        ],
      ),
    );
    return result ?? false;
  }
}

class _SourceField extends StatelessWidget {
  const _SourceField({
    required this.state,
    required this.editable,
    required this.onPick,
    required this.onClear,
  });

  final DocumentEditorState state;
  final bool editable;
  final VoidCallback onPick;
  final VoidCallback onClear;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final source = state.sourceDoc;
    final sourceSpec = DocumentTypes.of(state.spec.sourceType);
    final subtitle = source == null
        ? '未关联源单，可手工录入'
        : source.loaded
        ? '${sourceSpec.label} · 剩余 ${source.lines.where((line) => line.hasRemaining).length} 行'
        : '已关联，但无法加载源单剩余数量';
    return InkWell(
      key: const ValueKey('source_doc_field'),
      onTap: editable ? onPick : null,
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
            Icon(
              Icons.link,
              size: 19,
              color: source == null ? scheme.onSurfaceVariant : scheme.tertiary,
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    '源单',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                  const SizedBox(height: 1),
                  Text(
                    source?.docNo ?? '选择${sourceSpec.label}',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  Text(
                    subtitle,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: source?.error != null
                          ? scheme.error
                          : scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
            if (source != null && editable)
              IconButton(
                tooltip: '取消关联源单',
                onPressed: onClear,
                icon: Icon(Icons.close, size: 19, color: scheme.error),
              )
            else
              Icon(
                editable ? Icons.expand_more : Icons.lock_outline,
                size: 20,
                color: scheme.onSurfaceVariant,
              ),
          ],
        ),
      ),
    );
  }
}

class _LockHint extends StatelessWidget {
  const _LockHint({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.only(top: 4, left: 2),
      child: Text(
        text,
        style: theme.textTheme.labelSmall?.copyWith(
          color: theme.colorScheme.onSurfaceVariant,
        ),
      ),
    );
  }
}

class _HeaderPickerField extends StatelessWidget {
  const _HeaderPickerField({
    required this.icon,
    required this.label,
    required this.value,
    required this.onTap,
    this.locked = false,
  });

  final IconData icon;
  final String label;
  final String value;
  final VoidCallback? onTap;
  final bool locked;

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

class _EditorStatusPill extends StatelessWidget {
  const _EditorStatusPill({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final color = DocumentTypeUi.statusColor(status, scheme);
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

class _EditorFulfillmentPill extends StatelessWidget {
  const _EditorFulfillmentPill({required this.status});

  final String status;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final color = DocumentTypeUi.fulfillmentColor(status, scheme);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        DocumentStatus.fulfillmentLabel(status),
        style: theme.textTheme.labelSmall?.copyWith(color: color),
      ),
    );
  }
}

/// Read-only people rows plus editable salesperson / handler / account
/// selectors for the current document.
class _PeopleSection extends ConsumerWidget {
  const _PeopleSection({
    required this.state,
    required this.controller,
    required this.editable,
  });

  final DocumentEditorState state;
  final DocumentEditorController controller;
  final bool editable;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final spec = state.spec;
    final salesperson = state.salesperson;
    final handler = state.handler;

    return Container(
      padding: const EdgeInsets.fromLTRB(14, 12, 14, 10),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLowest,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            '单据人员',
            style: theme.textTheme.labelSmall?.copyWith(
              color: scheme.onSurfaceVariant,
              fontWeight: FontWeight.w700,
            ),
          ),
          const SizedBox(height: 4),
          _PersonRow(
            icon: Icons.person_outline,
            label: '操作人',
            value: _orDash(state.createdByName),
          ),
          _PersonRow(
            icon: Icons.verified_outlined,
            label: '审核人',
            value: _orDash(state.approvedByName),
          ),
          _PersonRow(
            icon: Icons.badge_outlined,
            label: '销售人员',
            value: salesperson?.name ?? (editable ? '默认当前用户' : '—'),
            onTap: editable
                ? () => _pickUser(context, ref, title: '选择销售人员', handler: false)
                : null,
          ),
          _PersonRow(
            icon: Icons.local_shipping_outlined,
            label: '出库人员',
            value: handler?.name ?? (editable ? '默认当前用户' : '—'),
            onTap: editable
                ? () => _pickUser(context, ref, title: '选择出库人员', handler: true)
                : null,
          ),
          if (spec.isRetail)
            _PersonRow(
              icon: Icons.account_balance_wallet_outlined,
              label: '收款账户',
              value: state.accountName.isNotEmpty
                  ? state.accountName
                  : (editable ? '自动匹配收款方式' : '—'),
              onTap: editable ? () => _pickAccount(context, ref) : null,
            ),
          if (state.status == DocumentStatus.approved &&
              !state.canUnapprove &&
              (state.unapproveBlockedReason ?? '').isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(
                '不可反审核：${_blockedReasonLabel(state.unapproveBlockedReason)}',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.error,
                ),
              ),
            ),
        ],
      ),
    );
  }

  String _orDash(String value) => value.trim().isEmpty ? '—' : value;

  String _blockedReasonLabel(String? reason) => switch (reason) {
    'DOWNSTREAM' => '已被下游单据/工单使用',
    'INVENTORY' => '库存批次已被下游耗用',
    'HISTORICAL' => '历史库存数据无法反审核',
    'FINANCE' => '已有资金核销占用',
    _ => '当前不可反审核',
  };

  Future<void> _pickUser(
    BuildContext context,
    WidgetRef ref, {
    required String title,
    required bool handler,
  }) async {
    List<UserOption> options;
    try {
      final page = await ref
          .read(userDirectoryRepositoryProvider)
          .listUserOptions(pageSize: 500);
      options = page.items;
    } on ApiException catch (error) {
      if (!context.mounted) return;
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(error.message)));
      return;
    } on Exception catch (error) {
      if (!context.mounted) return;
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text('无法加载用户：$error')));
      return;
    }
    if (!context.mounted) return;
    final selected = await showModalBottomSheet<UserOption>(
      context: context,
      showDragHandle: true,
      builder: (sheetContext) => SafeArea(
        child: ListView(
          shrinkWrap: true,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 6),
              child: Text(
                title,
                style: Theme.of(sheetContext).textTheme.titleMedium,
              ),
            ),
            ListTile(
              leading: const Icon(Icons.person_outline),
              title: const Text('默认当前用户'),
              subtitle: const Text('使用登录账号'),
              onTap: () => Navigator.of(
                sheetContext,
              ).pop(const UserOption(id: '', displayName: '默认当前用户')),
            ),
            for (final option in options)
              ListTile(
                leading: const Icon(Icons.person_outline),
                title: Text(option.displayName),
                onTap: () => Navigator.of(sheetContext).pop(option),
              ),
            if (options.isEmpty)
              const ListTile(enabled: false, title: Text('暂无可选用户')),
          ],
        ),
      ),
    );
    if (selected == null) return;
    final ref2 = selected.id.isEmpty
        ? null
        : NameRef(id: selected.id, name: selected.displayName);
    if (handler) {
      controller.setHandler(ref2);
    } else {
      controller.setSalesperson(ref2);
    }
  }

  Future<void> _pickAccount(BuildContext context, WidgetRef ref) async {
    List<FinanceAccount> accounts;
    try {
      final page = await ref
          .read(financeRepositoryProvider)
          .listAccounts(pageSize: 200);
      accounts = page.items;
    } on ApiException catch (error) {
      if (!context.mounted) return;
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(error.message)));
      return;
    } on Exception catch (error) {
      if (!context.mounted) return;
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text('无法加载账户：$error')));
      return;
    }
    if (!context.mounted) return;
    final selected = await showModalBottomSheet<FinanceAccount>(
      context: context,
      showDragHandle: true,
      builder: (sheetContext) => SafeArea(
        child: ListView(
          shrinkWrap: true,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 6),
              child: Text(
                '选择收款账户',
                style: Theme.of(sheetContext).textTheme.titleMedium,
              ),
            ),
            ListTile(
              leading: const Icon(Icons.auto_awesome_outlined),
              title: const Text('自动匹配收款方式'),
              subtitle: const Text('按支付方式匹配可用账户'),
              onTap: () => Navigator.of(sheetContext).pop(
                const FinanceAccount(id: '', name: '自动匹配收款方式', accountType: ''),
              ),
            ),
            for (final account in accounts)
              ListTile(
                leading: const Icon(Icons.account_balance_wallet_outlined),
                title: Text(account.name),
                subtitle: Text(account.typeLabel),
                onTap: () => Navigator.of(sheetContext).pop(account),
              ),
            if (accounts.isEmpty)
              const ListTile(enabled: false, title: Text('暂无可用账户')),
          ],
        ),
      ),
    );
    if (selected == null) return;
    controller.setAccount(
      selected.id.isEmpty
          ? null
          : NameRef(id: selected.id, name: selected.name),
    );
  }
}

class _PersonRow extends StatelessWidget {
  const _PersonRow({
    required this.icon,
    required this.label,
    required this.value,
    this.onTap,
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
      borderRadius: BorderRadius.circular(8),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 6, horizontal: 2),
        child: Row(
          children: [
            Icon(icon, size: 17, color: scheme.onSurfaceVariant),
            const SizedBox(width: 8),
            SizedBox(
              width: 64,
              child: Text(
                label,
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ),
            Expanded(
              child: Text(
                value,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.bodySmall?.copyWith(
                  fontWeight: FontWeight.w600,
                ),
              ),
            ),
            if (onTap != null)
              Icon(Icons.expand_more, size: 18, color: scheme.onSurfaceVariant),
          ],
        ),
      ),
    );
  }
}
