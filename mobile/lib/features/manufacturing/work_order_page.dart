import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/decimal_math.dart';
import '../../data/models/manufacturing.dart';
import '../../data/repositories/manufacturing_repository.dart';
import '../../data/repositories/masterdata_repository.dart';
import '../../shared/widgets/empty_state.dart';
import '../printing/print_document_sheet.dart';

/// Work-order detail with issue / report / complete actions.
class WorkOrderPage extends ConsumerStatefulWidget {
  const WorkOrderPage({super.key, required this.workOrderId});

  final String workOrderId;

  @override
  ConsumerState<WorkOrderPage> createState() => _WorkOrderPageState();
}

class _WorkOrderPageState extends ConsumerState<WorkOrderPage> {
  WorkOrderDetail? _detail;
  bool _loading = true;
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final detail = await ref
          .read(manufacturingRepositoryProvider)
          .getWorkOrder(widget.workOrderId);
      if (!mounted) return;
      setState(() => _detail = detail);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _error = error.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _apply(Future<WorkOrderDetail> Function() action) async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      final detail = await action();
      if (!mounted) return;
      setState(() => _detail = detail);
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(const SnackBar(content: Text('操作成功')));
    } on ApiException catch (error) {
      if (!mounted) return;
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(error.message)));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _openIssueSheet() async {
    final detail = _detail;
    if (detail == null) return;
    final lines = await showModalBottomSheet<List<IssueLineDraft>>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (_) => _IssueSheet(detail: detail),
    );
    if (lines == null || lines.isEmpty) return;
    await _apply(
      () => ref
          .read(manufacturingRepositoryProvider)
          .issue(detail.summary.id, lines: lines),
    );
  }

  Future<void> _openReportSheet() async {
    final detail = _detail;
    if (detail == null) return;
    final report =
        await showModalBottomSheet<
          ({String operationId, String goodQty, String scrapQty, String remark})
        >(
          context: context,
          isScrollControlled: true,
          useSafeArea: true,
          builder: (_) => _ReportSheet(detail: detail),
        );
    if (report == null) return;
    await _apply(
      () => ref
          .read(manufacturingRepositoryProvider)
          .report(
            detail.summary.id,
            operationId: report.operationId,
            goodQty: report.goodQty,
            scrapQty: report.scrapQty,
            remark: report.remark,
          ),
    );
  }

  Future<void> _openCompleteSheet() async {
    final detail = _detail;
    if (detail == null) return;
    final completion =
        await showModalBottomSheet<
          ({String quantity, String warehouseId, String batchNo, String remark})
        >(
          context: context,
          isScrollControlled: true,
          useSafeArea: true,
          builder: (_) => _CompleteSheet(detail: detail),
        );
    if (completion == null) return;
    await _apply(
      () => ref
          .read(manufacturingRepositoryProvider)
          .complete(
            detail.summary.id,
            quantity: completion.quantity,
            warehouseId: completion.warehouseId,
            batchNo: completion.batchNo,
            remark: completion.remark,
          ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final capabilities = ref.watch(capabilitiesProvider);
    final detail = _detail;
    if (_loading && detail == null) {
      return const Center(child: CircularProgressIndicator());
    }
    if (_error != null && detail == null) {
      return ListView(
        padding: const EdgeInsets.all(16),
        children: [
          SizedBox(
            height: 400,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载工作单',
              message: _error!,
              actionLabel: '重新加载',
              onAction: _load,
            ),
          ),
        ],
      );
    }
    if (detail == null) return const SizedBox.shrink();

    final canViewCost =
        capabilities?.can(Perm.manufacturingBomViewCost) ?? false;
    final canIssue =
        capabilities?.can(Perm.manufacturingWorkOrderIssue) ?? false;
    final canReport =
        capabilities?.can(Perm.manufacturingWorkOrderReport) ?? false;
    final canComplete =
        capabilities?.can(Perm.manufacturingWorkOrderComplete) ?? false;
    final canPrint = capabilities?.can(Perm.printingPrintExecute) ?? false;
    final summary = detail.summary;
    final open =
        summary.status == WorkOrderStatuses.released ||
        summary.status == WorkOrderStatuses.inProgress;

    return Column(
      children: [
        Expanded(
          child: RefreshIndicator(
            onRefresh: _load,
            child: ListView(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 18),
              children: [
                _HeroCard(detail: detail),
                if (canViewCost) ...[
                  const SizedBox(height: 10),
                  _CostCard(detail: detail),
                ],
                if (detail.laserText != null || detail.hasLogo) ...[
                  const SizedBox(height: 10),
                  _NoteCard(
                    icon: Icons.local_fire_department_outlined,
                    title: '激光定制',
                    body: [
                      if (detail.laserText != null) detail.laserText!,
                      if (detail.hasLogo) 'logo 已上传',
                    ].join(' · '),
                  ),
                ],
                const SizedBox(height: 16),
                Text('组件需求', style: Theme.of(context).textTheme.titleSmall),
                const SizedBox(height: 8),
                for (final material in detail.materials)
                  _MaterialTile(material: material),
                const SizedBox(height: 16),
                Text('工序', style: Theme.of(context).textTheme.titleSmall),
                const SizedBox(height: 8),
                for (final op in detail.operations)
                  _OperationTile(operation: op),
                if (detail.productionDocs.isNotEmpty) ...[
                  const SizedBox(height: 16),
                  Text('生产单据', style: Theme.of(context).textTheme.titleSmall),
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: 8,
                    runSpacing: 6,
                    children: [
                      for (final doc in detail.productionDocs)
                        ActionChip(
                          avatar: canPrint
                              ? const Icon(Icons.print_outlined, size: 16)
                              : null,
                          label: Text(
                            '${doc.docTypeName} ${doc.docNo}',
                            style: const TextStyle(fontSize: 11),
                          ),
                          onPressed: canPrint
                              ? () => showPrintDocumentSheet(
                                  context,
                                  docType: doc.docType,
                                  docId: doc.id,
                                  docNo: doc.docNo,
                                )
                              : null,
                        ),
                    ],
                  ),
                ],
              ],
            ),
          ),
        ),
        if (open && (canIssue || canReport || canComplete))
          SafeArea(
            top: false,
            child: Container(
              padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
              decoration: BoxDecoration(
                color: Theme.of(context).colorScheme.surfaceContainerLowest,
                border: Border(
                  top: BorderSide(
                    color: Theme.of(context).colorScheme.outlineVariant,
                  ),
                ),
              ),
              child: Row(
                children: [
                  if (canIssue)
                    Expanded(
                      child: OutlinedButton.icon(
                        key: const ValueKey('wo_issue'),
                        onPressed: _busy ? null : _openIssueSheet,
                        icon: const Icon(Icons.outbox_outlined, size: 18),
                        label: const Text('领料'),
                      ),
                    ),
                  if (canReport) ...[
                    const SizedBox(width: 8),
                    Expanded(
                      child: OutlinedButton.icon(
                        key: const ValueKey('wo_report'),
                        onPressed: _busy ? null : _openReportSheet,
                        icon: const Icon(Icons.fact_check_outlined, size: 18),
                        label: const Text('报工'),
                      ),
                    ),
                  ],
                  if (canComplete) ...[
                    const SizedBox(width: 8),
                    Expanded(
                      child: FilledButton.icon(
                        key: const ValueKey('wo_complete'),
                        onPressed: _busy ? null : _openCompleteSheet,
                        icon: const Icon(Icons.inventory_outlined, size: 18),
                        label: const Text('完工'),
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ),
        if (summary.status == WorkOrderStatuses.draft &&
            (capabilities?.can(Perm.manufacturingWorkOrderRelease) ?? false))
          SafeArea(
            top: false,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
              child: SizedBox(
                width: double.infinity,
                child: FilledButton.icon(
                  onPressed: _busy
                      ? null
                      : () => _apply(
                          () => ref
                              .read(manufacturingRepositoryProvider)
                              .release(summary.id),
                        ),
                  icon: const Icon(Icons.play_circle_outline),
                  label: const Text('下达工作单'),
                ),
              ),
            ),
          ),
      ],
    );
  }
}

class _HeroCard extends StatelessWidget {
  const _HeroCard({required this.detail});

  final WorkOrderDetail detail;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final summary = detail.summary;
    final planned = double.tryParse(summary.plannedQty) ?? 0;
    final completed = double.tryParse(summary.completedQty) ?? 0;
    final percent = planned > 0
        ? (completed / planned).clamp(0, 1).toDouble()
        : 0.0;
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [
            scheme.secondary,
            Color.lerp(scheme.secondary, scheme.tertiary, 0.5)!,
          ],
        ),
        borderRadius: BorderRadius.circular(20),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  summary.docNo,
                  style: theme.textTheme.titleMedium?.copyWith(
                    color: Colors.white,
                    fontFamily: 'monospace',
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: 10,
                  vertical: 4,
                ),
                decoration: BoxDecoration(
                  color: Colors.white.withValues(alpha: 0.18),
                  borderRadius: BorderRadius.circular(99),
                ),
                child: Text(
                  WorkOrderStatuses.label(summary.status),
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: Colors.white,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            '${summary.productCode} · ${summary.productName}',
            style: theme.textTheme.bodyMedium?.copyWith(
              color: Colors.white.withValues(alpha: 0.9),
            ),
          ),
          if (summary.bomVersion.isNotEmpty)
            Text(
              'BOM ${summary.bomVersion}'
              '${summary.sourceDocNo.isEmpty ? '' : ' · 源单 ${summary.sourceDocNo}'}',
              style: theme.textTheme.bodySmall?.copyWith(
                color: Colors.white.withValues(alpha: 0.7),
              ),
            ),
          const SizedBox(height: 12),
          ClipRRect(
            borderRadius: BorderRadius.circular(99),
            child: LinearProgressIndicator(
              value: percent,
              minHeight: 6,
              backgroundColor: Colors.white.withValues(alpha: 0.2),
              valueColor: const AlwaysStoppedAnimation<Color>(Colors.white),
            ),
          ),
          const SizedBox(height: 6),
          Text(
            '${summary.completedQty} / ${summary.plannedQty}',
            style: theme.textTheme.labelSmall?.copyWith(
              color: Colors.white.withValues(alpha: 0.8),
              fontFamily: 'monospace',
            ),
          ),
        ],
      ),
    );
  }
}

class _CostCard extends StatelessWidget {
  const _CostCard({required this.detail});

  final WorkOrderDetail detail;

  @override
  Widget build(BuildContext context) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Row(
          children: [
            _costCell(context, '材料', detail.materialCost),
            _costCell(context, '工序', detail.operationCost),
            _costCell(context, '合计', detail.totalCost),
            _costCell(context, '单位', detail.unitCost, accent: true),
          ],
        ),
      ),
    );
  }

  Widget _costCell(
    BuildContext context,
    String label,
    String value, {
    bool accent = false,
  }) {
    final theme = Theme.of(context);
    return Expanded(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            label,
            style: theme.textTheme.labelSmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 3),
          Text(
            '¥$value',
            style: theme.textTheme.bodySmall?.copyWith(
              fontFamily: 'monospace',
              fontWeight: FontWeight.w700,
              color: accent ? theme.colorScheme.primary : null,
            ),
          ),
        ],
      ),
    );
  }
}

class _NoteCard extends StatelessWidget {
  const _NoteCard({
    required this.icon,
    required this.title,
    required this.body,
  });

  final IconData icon;
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: scheme.tertiaryContainer.withValues(alpha: 0.45),
        borderRadius: BorderRadius.circular(14),
      ),
      child: Row(
        children: [
          Icon(icon, color: scheme.onTertiaryContainer),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: Theme.of(context).textTheme.labelMedium?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
                Text(body, style: Theme.of(context).textTheme.bodySmall),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _MaterialTile extends StatelessWidget {
  const _MaterialTile({required this.material});

  final WorkOrderMaterial material;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      margin: const EdgeInsets.only(bottom: 6),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
        child: Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    material.productName,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  Text(
                    '${material.productCode} · ${material.unitName}',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
            Text(
              '${material.issuedQty} / ${material.requiredQty}',
              style: theme.textTheme.bodySmall?.copyWith(
                fontFamily: 'monospace',
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _OperationTile extends StatelessWidget {
  const _OperationTile({required this.operation});

  final WorkOrderOperation operation;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      margin: const EdgeInsets.only(bottom: 6),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
        child: Row(
          children: [
            CircleAvatar(
              radius: 15,
              backgroundColor: scheme.surfaceContainerHigh,
              child: Text(
                '${operation.seqNo}',
                style: theme.textTheme.labelSmall,
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    operation.name,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  Text(
                    '合格 ${operation.goodQty} · 报废 ${operation.scrapQty} · ¥${operation.cost}',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
            Text(
              switch (operation.status) {
                'DONE' => '已完成',
                'RUNNING' => '进行中',
                _ => '待开始',
              },
              style: theme.textTheme.labelSmall?.copyWith(
                color: operation.isDone
                    ? scheme.primary
                    : scheme.onSurfaceVariant,
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/* ------------------------------------------------------------------ */
/* Action sheets                                                      */
/* ------------------------------------------------------------------ */

class _SheetShell extends StatelessWidget {
  const _SheetShell({required this.title, required this.children});

  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: EdgeInsets.fromLTRB(
        16,
        14,
        16,
        MediaQuery.viewInsetsOf(context).bottom + 20,
      ),
      child: SingleChildScrollView(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Center(
              child: Container(
                width: 42,
                height: 4,
                margin: const EdgeInsets.only(bottom: 14),
                decoration: BoxDecoration(
                  color: theme.colorScheme.outlineVariant,
                  borderRadius: BorderRadius.circular(2),
                ),
              ),
            ),
            Text(
              title,
              style: theme.textTheme.titleMedium?.copyWith(
                fontWeight: FontWeight.w700,
              ),
            ),
            const SizedBox(height: 12),
            ...children,
          ],
        ),
      ),
    );
  }
}

class _IssueSheet extends ConsumerStatefulWidget {
  const _IssueSheet({required this.detail});

  final WorkOrderDetail detail;

  @override
  ConsumerState<_IssueSheet> createState() => _IssueSheetState();
}

class _IssueSheetState extends ConsumerState<_IssueSheet> {
  late final List<TextEditingController> _controllers;
  late final List<TextEditingController> _batchControllers;
  final TextEditingController _barcode = TextEditingController();
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _controllers = [
      for (final material in widget.detail.materials)
        TextEditingController(text: material.remainingQty),
    ];
    _batchControllers = [
      for (final _ in widget.detail.materials) TextEditingController(),
    ];
  }

  @override
  void dispose() {
    for (final controller in _controllers) {
      controller.dispose();
    }
    for (final controller in _batchControllers) {
      controller.dispose();
    }
    _barcode.dispose();
    super.dispose();
  }

  Future<void> _applyBarcode() async {
    final code = _barcode.text.trim();
    if (code.isEmpty) {
      setState(() => _error = '请输入或扫描条码');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final products = await ref
          .read(masterDataRepositoryProvider)
          .searchProducts(barcode: code);
      if (!mounted) return;
      if (products.isEmpty) {
        setState(() => _error = '未找到条码对应的商品');
        return;
      }
      final product = products.first;
      var found = false;
      for (var index = 0; index < widget.detail.materials.length; index += 1) {
        if (widget.detail.materials[index].productId == product.id) {
          _controllers[index].text =
              widget.detail.materials[index].remainingQty;
          found = true;
          break;
        }
      }
      if (!found) {
        setState(() => _error = '该商品不在本工作单的组件中');
        return;
      }
      _barcode.clear();
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text('已填入 ${product.name}')));
    } on ApiException catch (error) {
      if (mounted) setState(() => _error = error.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _submit() async {
    final lines = <IssueLineDraft>[];
    for (var index = 0; index < widget.detail.materials.length; index += 1) {
      final text = _controllers[index].text.trim();
      if (text.isEmpty || DecimalMath.isZero(text)) continue;
      if (!DecimalMath.isValid(text) || DecimalMath.isNegative(text)) {
        setState(() => _error = '领料数量必须是不小于 0 的数字');
        return;
      }
      final batch = _batchControllers[index].text.trim();
      lines.add(
        IssueLineDraft(
          materialId: widget.detail.materials[index].id,
          quantity: text,
          batchNo: batch.isEmpty ? null : batch,
        ),
      );
    }
    if (lines.isEmpty) {
      setState(() => _error = '请填写至少一行领料数量');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      // The parent calls the repository so the sheet only validates input.
      if (!mounted) return;
      Navigator.of(context).pop(lines);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return _SheetShell(
      title: '领料',
      children: [
        Row(
          children: [
            Expanded(
              child: TextField(
                key: const ValueKey('issue_barcode'),
                controller: _barcode,
                textInputAction: TextInputAction.search,
                onSubmitted: (_) => _applyBarcode(),
                decoration: const InputDecoration(
                  labelText: '条码 / 扫码枪',
                  prefixIcon: Icon(Icons.qr_code_scanner, size: 20),
                  isDense: true,
                ),
              ),
            ),
            const SizedBox(width: 8),
            OutlinedButton(
              onPressed: _busy ? null : _applyBarcode,
              child: const Text('填入'),
            ),
          ],
        ),
        const SizedBox(height: 10),
        for (var index = 0; index < widget.detail.materials.length; index += 1)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(widget.detail.materials[index].productName),
                      Text(
                        '剩余 ${widget.detail.materials[index].remainingQty}',
                        style: Theme.of(context).textTheme.labelSmall,
                      ),
                    ],
                  ),
                ),
                SizedBox(
                  width: 110,
                  child: TextField(
                    key: ValueKey(
                      'issue_qty_${widget.detail.materials[index].id}',
                    ),
                    controller: _controllers[index],
                    keyboardType: const TextInputType.numberWithOptions(
                      decimal: true,
                    ),
                    decoration: const InputDecoration(isDense: true),
                  ),
                ),
              ],
            ),
          ),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: Text(
              _error!,
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          ),
        Text(
          '支持扫码枪或手动输入条码；相机会在后续版本接入。',
          style: Theme.of(context).textTheme.labelSmall?.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 8),
        SizedBox(
          width: double.infinity,
          child: FilledButton(
            key: const ValueKey('issue_submit'),
            onPressed: _busy ? null : _submit,
            child: Text(_busy ? '提交中…' : '确认领料'),
          ),
        ),
      ],
    );
  }
}

class _ReportSheet extends StatelessWidget {
  const _ReportSheet({required this.detail});

  final WorkOrderDetail detail;

  @override
  Widget build(BuildContext context) {
    return _ReportSheetBody(detail: detail);
  }
}

class _ReportSheetBody extends StatefulWidget {
  const _ReportSheetBody({required this.detail});

  final WorkOrderDetail detail;

  @override
  State<_ReportSheetBody> createState() => _ReportSheetBodyState();
}

class _ReportSheetBodyState extends State<_ReportSheetBody> {
  late String _operationId;
  final TextEditingController _good = TextEditingController();
  final TextEditingController _scrap = TextEditingController();
  String? _error;

  @override
  void initState() {
    super.initState();
    final pending = widget.detail.operations.where((op) => !op.isDone);
    _operationId = pending.isNotEmpty
        ? pending.first.id
        : widget.detail.operations.isEmpty
        ? ''
        : widget.detail.operations.first.id;
  }

  @override
  void dispose() {
    _good.dispose();
    _scrap.dispose();
    super.dispose();
  }

  void _submit() {
    final good = _good.text.trim().isEmpty ? '0' : _good.text.trim();
    final scrap = _scrap.text.trim().isEmpty ? '0' : _scrap.text.trim();
    if (!DecimalMath.isValid(good) || !DecimalMath.isValid(scrap)) {
      setState(() => _error = '数量必须是数字');
      return;
    }
    if (!DecimalMath.isPositive(good) && !DecimalMath.isPositive(scrap)) {
      setState(() => _error = '合格或报废数量至少一个大于 0');
      return;
    }
    Navigator.of(context).pop((
      operationId: _operationId,
      goodQty: good,
      scrapQty: scrap,
      remark: '',
    ));
  }

  @override
  Widget build(BuildContext context) {
    return _SheetShell(
      title: '报工',
      children: [
        DropdownButtonFormField<String>(
          initialValue: _operationId,
          decoration: const InputDecoration(labelText: '工序'),
          items: [
            for (final op in widget.detail.operations)
              DropdownMenuItem(
                value: op.id,
                child: Text('${op.seqNo} · ${op.name}'),
              ),
          ],
          onChanged: (value) => setState(() => _operationId = value ?? ''),
        ),
        const SizedBox(height: 10),
        Row(
          children: [
            Expanded(
              child: TextField(
                key: const ValueKey('report_good'),
                controller: _good,
                keyboardType: const TextInputType.numberWithOptions(
                  decimal: true,
                ),
                decoration: const InputDecoration(labelText: '合格数量'),
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: TextField(
                key: const ValueKey('report_scrap'),
                controller: _scrap,
                keyboardType: const TextInputType.numberWithOptions(
                  decimal: true,
                ),
                decoration: const InputDecoration(labelText: '报废数量'),
              ),
            ),
          ],
        ),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text(
              _error!,
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          ),
        const SizedBox(height: 12),
        SizedBox(
          width: double.infinity,
          child: FilledButton(
            key: const ValueKey('report_submit'),
            onPressed: _submit,
            child: const Text('确认报工'),
          ),
        ),
      ],
    );
  }
}

class _CompleteSheet extends StatelessWidget {
  const _CompleteSheet({required this.detail});

  final WorkOrderDetail detail;

  @override
  Widget build(BuildContext context) {
    return _CompleteSheetBody(detail: detail);
  }
}

class _CompleteSheetBody extends StatefulWidget {
  const _CompleteSheetBody({required this.detail});

  final WorkOrderDetail detail;

  @override
  State<_CompleteSheetBody> createState() => _CompleteSheetBodyState();
}

class _CompleteSheetBodyState extends State<_CompleteSheetBody> {
  late final TextEditingController _quantity;
  final TextEditingController _batch = TextEditingController();
  String? _error;

  @override
  void initState() {
    super.initState();
    final remaining = DecimalMath.subtract(
      widget.detail.summary.plannedQty,
      widget.detail.summary.completedQty,
    );
    _quantity = TextEditingController(text: remaining);
  }

  @override
  void dispose() {
    _quantity.dispose();
    _batch.dispose();
    super.dispose();
  }

  void _submit() {
    final qty = _quantity.text.trim();
    if (!DecimalMath.isValid(qty) || !DecimalMath.isPositive(qty)) {
      setState(() => _error = '完工数量必须大于 0');
      return;
    }
    final warehouseId = widget.detail.materials.isEmpty
        ? ''
        : widget.detail.materials.first.warehouseId;
    Navigator.of(context).pop((
      quantity: qty,
      warehouseId: warehouseId,
      batchNo: _batch.text.trim(),
      remark: '',
    ));
  }

  @override
  Widget build(BuildContext context) {
    return _SheetShell(
      title: '完工入库',
      children: [
        TextField(
          key: const ValueKey('complete_qty'),
          controller: _quantity,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          decoration: const InputDecoration(labelText: '完工数量'),
        ),
        const SizedBox(height: 10),
        TextField(
          controller: _batch,
          decoration: const InputDecoration(labelText: '批次（可选）'),
        ),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text(
              _error!,
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
          ),
        const SizedBox(height: 12),
        SizedBox(
          width: double.infinity,
          child: FilledButton(
            key: const ValueKey('complete_submit'),
            onPressed: _submit,
            child: const Text('确认完工'),
          ),
        ),
      ],
    );
  }
}
