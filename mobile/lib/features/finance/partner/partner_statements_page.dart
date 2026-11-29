import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/auth/capabilities_provider.dart';
import '../../../core/network/api_error.dart';
import '../../../core/permissions/permissions.dart';
import '../../../data/models/partner_statement.dart';
import '../../../data/repositories/finance_repository.dart';
import '../../../shared/widgets/empty_state.dart';
import '../../../shared/widgets/money_text.dart';
import '../../masterdata/partner_search_sheet.dart';
import '../../printing/print_document_sheet.dart';
import '../finance_ui.dart';
import 'partner_statements_controller.dart';

/// Monthly partner statements with an idempotent ensure on first open.
class PartnerStatementsPage extends ConsumerWidget {
  const PartnerStatementsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final canView = ref.watch(canProvider(Perm.financeARAPView));
    if (!canView) {
      return const EmptyState(
        icon: Icons.lock_outline,
        title: '没有月度对账单查看权限',
        message: '需要 finance.ar_ap.view。',
      );
    }
    final capabilities = ref.watch(capabilitiesProvider);
    final canApprove =
        capabilities?.can(Perm.financePartnerStatementApprove) ?? false;
    final canPrint = capabilities?.can(Perm.printingPrintExecute) ?? false;
    final state = ref.watch(partnerStatementsControllerProvider);
    final controller = ref.read(partnerStatementsControllerProvider.notifier);

    return Column(
      children: [
        _StatementsHeader(
          state: state,
          onPickPartner: () async {
            final partner = await showPartnerSearchSheet(
              context,
              title: '选择往来单位',
            );
            if (partner == null) return;
            await controller.setPartner(partner.id, name: partner.name);
          },
          onClearPartner: () => controller.setPartner(null),
          onPickPeriod: () async {
            final period = await _pickMonth(context, state.period);
            if (period != null) await controller.setPeriod(period);
          },
          onClearPeriod: () => controller.setPeriod(null),
          onStatusChanged: controller.setStatus,
          onRefresh: () => controller.refresh(),
        ),
        Expanded(
          child: RefreshIndicator(
            onRefresh: () => controller.refresh(),
            child: _StatementsBody(
              state: state,
              canApprove: canApprove,
              canPrint: canPrint,
              onRetry: controller.refresh,
              onLoadMore: controller.loadMore,
              onOpen: (summary) async {
                final approved = await showPartnerStatementDetailSheet(
                  context,
                  statementId: summary.id,
                  canApprove: canApprove,
                );
                // Refresh after any approver visit: a swipe-dismissed sheet
                // still returns null even when the statement was approved.
                if (approved || canApprove) await controller.refresh();
              },
            ),
          ),
        ),
      ],
    );
  }
}

/// Printable document label for a monthly statement: partner code + period.
String statementPrintDocNo(PartnerStatementSummary summary) {
  final code = summary.partner.code.trim();
  return code.isEmpty ? summary.period : '$code · ${summary.period}';
}

Future<String?> _pickMonth(BuildContext context, String? current) async {
  final now = DateTime.now();
  var initial = DateTime(now.year, now.month);
  if (current != null && current.length >= 7) {
    final parsed = DateTime.tryParse('$current-01');
    if (parsed != null) initial = parsed;
  }
  final picked = await showDatePicker(
    context: context,
    helpText: '选择月份',
    initialDate: initial,
    firstDate: DateTime(2000),
    lastDate: DateTime(2100),
  );
  if (picked == null) return null;
  final month = picked.month.toString().padLeft(2, '0');
  return '${picked.year}-$month';
}

class _StatementsHeader extends StatelessWidget {
  const _StatementsHeader({
    required this.state,
    required this.onPickPartner,
    required this.onClearPartner,
    required this.onPickPeriod,
    required this.onClearPeriod,
    required this.onStatusChanged,
    required this.onRefresh,
  });

  final PartnerStatementsState state;
  final VoidCallback onPickPartner;
  final VoidCallback onClearPartner;
  final VoidCallback onPickPeriod;
  final VoidCallback onClearPeriod;
  final ValueChanged<String> onStatusChanged;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '月度对账单',
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      state.ensureMessage ?? '打开时自动补齐历史月度快照',
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
              if (state.ensuring)
                const Padding(
                  padding: EdgeInsets.only(right: 8),
                  child: SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  ),
                ),
              IconButton(
                tooltip: '刷新',
                onPressed: () => onRefresh(),
                icon: const Icon(Icons.refresh),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              ActionChip(
                key: const ValueKey('statement_partner_filter'),
                avatar: const Icon(Icons.business_outlined, size: 16),
                label: Text(state.partnerName ?? '全部往来单位'),
                onPressed: onPickPartner,
              ),
              if (state.partnerId != null)
                IconButton(
                  tooltip: '清除往来单位',
                  onPressed: onClearPartner,
                  icon: const Icon(Icons.close, size: 18),
                ),
              ActionChip(
                key: const ValueKey('statement_period_filter'),
                avatar: const Icon(Icons.event_outlined, size: 16),
                label: Text(state.period ?? '全部月份'),
                onPressed: onPickPeriod,
              ),
              if (state.period != null)
                IconButton(
                  tooltip: '清除月份',
                  onPressed: onClearPeriod,
                  icon: const Icon(Icons.close, size: 18),
                ),
            ],
          ),
          const SizedBox(height: 6),
          Row(
            children: [
              _StatusChip(
                label: '全部',
                selected: state.status.isEmpty,
                onTap: () => onStatusChanged(''),
              ),
              const SizedBox(width: 8),
              for (final status in PartnerStatementStatus.all) ...[
                _StatusChip(
                  label: PartnerStatementStatus.label(status),
                  selected: state.status == status,
                  onTap: () => onStatusChanged(status),
                ),
                const SizedBox(width: 8),
              ],
              const Spacer(),
              Text(
                '共 ${state.total} 张',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _StatusChip extends StatelessWidget {
  const _StatusChip({
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return FilterChip(
      label: Text(label),
      selected: selected,
      showCheckmark: false,
      onSelected: (_) => onTap(),
    );
  }
}

class _StatementsBody extends StatelessWidget {
  const _StatementsBody({
    required this.state,
    required this.canApprove,
    required this.canPrint,
    required this.onRetry,
    required this.onLoadMore,
    required this.onOpen,
  });

  final PartnerStatementsState state;
  final bool canApprove;
  final bool canPrint;
  final Future<void> Function() onRetry;
  final Future<void> Function() onLoadMore;
  final ValueChanged<PartnerStatementSummary> onOpen;

  @override
  Widget build(BuildContext context) {
    if (state.items.isEmpty && state.loading) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          SizedBox(height: 180),
          Center(child: CircularProgressIndicator()),
        ],
      );
    }
    if (state.items.isEmpty && state.error != null) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: [
          SizedBox(
            height: 380,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载月度对账单',
              message: state.traceId == null
                  ? state.error!
                  : '${state.error!}\nTrace: ${state.traceId}',
              actionLabel: '重试',
              onAction: onRetry,
            ),
          ),
        ],
      );
    }
    if (state.items.isEmpty) {
      return ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        children: const [
          SizedBox(
            height: 380,
            child: EmptyState(
              icon: Icons.fact_check_outlined,
              title: '暂无月度对账单',
              message: '当前筛选条件下没有已生成的月度快照。',
            ),
          ),
        ],
      );
    }
    return ListView.separated(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(12, 2, 12, 20),
      itemCount: state.items.length + (state.hasMore ? 1 : 0),
      separatorBuilder: (_, _) => const SizedBox(height: 8),
      itemBuilder: (context, index) {
        if (index >= state.items.length) {
          return Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: OutlinedButton(
              onPressed: state.loadingMore ? null : onLoadMore,
              child: state.loadingMore
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : Text('加载更多（${state.items.length}/${state.total}）'),
            ),
          );
        }
        final summary = state.items[index];
        return _StatementCard(
          summary: summary,
          canApprove: canApprove,
          canPrint: canPrint,
          onTap: () => onOpen(summary),
          onPrint: () => showPrintDocumentSheet(
            context,
            docType: 'PARTNER_STATEMENT',
            docId: summary.id,
            docNo: statementPrintDocNo(summary),
          ),
        );
      },
    );
  }
}

class _StatementCard extends StatelessWidget {
  const _StatementCard({
    required this.summary,
    required this.canApprove,
    required this.canPrint,
    required this.onTap,
    required this.onPrint,
  });

  final PartnerStatementSummary summary;
  final bool canApprove;
  final bool canPrint;
  final VoidCallback onTap;
  final VoidCallback onPrint;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final pending = summary.isPending;
    final statusColor = pending ? const Color(0xFFC9861A) : scheme.primary;
    return Card(
      key: ValueKey('partner_statement_${summary.id}'),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 12, 10, 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      summary.partner.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  FinancePill(label: summary.statusLabel, color: statusColor),
                  if (canPrint) ...[
                    const SizedBox(width: 2),
                    IconButton(
                      key: ValueKey('statement_print_${summary.id}'),
                      tooltip: '打印 / 分享 PDF',
                      visualDensity: VisualDensity.compact,
                      padding: EdgeInsets.zero,
                      constraints: const BoxConstraints.tightFor(
                        width: 32,
                        height: 32,
                      ),
                      onPressed: onPrint,
                      icon: const Icon(Icons.print_outlined, size: 18),
                    ),
                  ],
                ],
              ),
              const SizedBox(height: 4),
              Text(
                '${summary.period} · ${summary.lineCount} 笔 · ${summary.partner.typeLabel}',
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 8),
              Row(
                children: [
                  Expanded(
                    child: _Amount(
                      label: '期初',
                      value: summary.openingBalance,
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                  Expanded(
                    child: _Amount(
                      label: '增加',
                      value: summary.increaseTotal,
                      color: scheme.primary,
                    ),
                  ),
                  Expanded(
                    child: _Amount(
                      label: '减少',
                      value: summary.decreaseTotal,
                      color: scheme.error,
                    ),
                  ),
                  Expanded(
                    child: _Amount(
                      label: '期末',
                      value: summary.closingBalance,
                      color: scheme.onSurface,
                    ),
                  ),
                ],
              ),
              if (pending && canApprove) ...[
                const SizedBox(height: 6),
                Align(
                  alignment: Alignment.centerRight,
                  child: Text(
                    '等待审核 · 点击查看并审核',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: statusColor,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _Amount extends StatelessWidget {
  const _Amount({
    required this.label,
    required this.value,
    required this.color,
  });

  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: theme.textTheme.labelSmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        MoneyText(
          value,
          symbol: '¥',
          style: theme.textTheme.labelMedium?.copyWith(
            color: color,
            fontWeight: FontWeight.w700,
            fontFeatures: const [FontFeature.tabularFigures()],
          ),
        ),
      ],
    );
  }
}

/// Opens the immutable statement snapshot sheet. Returns true when the user
/// approved the statement while the sheet was open.
Future<bool> showPartnerStatementDetailSheet(
  BuildContext context, {
  required String statementId,
  required bool canApprove,
}) async {
  final approved = await showModalBottomSheet<bool>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) => _PartnerStatementDetailSheet(
      statementId: statementId,
      canApprove: canApprove,
    ),
  );
  return approved ?? false;
}

class _PartnerStatementDetailSheet extends ConsumerStatefulWidget {
  const _PartnerStatementDetailSheet({
    required this.statementId,
    required this.canApprove,
  });

  final String statementId;
  final bool canApprove;

  @override
  ConsumerState<_PartnerStatementDetailSheet> createState() =>
      _PartnerStatementDetailSheetState();
}

class _PartnerStatementDetailSheetState
    extends ConsumerState<_PartnerStatementDetailSheet> {
  PartnerStatementDetail? _detail;
  bool _loading = true;
  bool _approving = false;
  bool _approved = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    Future<void>.microtask(_load);
  }

  Future<void> _load() async {
    try {
      final detail = await ref
          .read(financeRepositoryProvider)
          .getPartnerStatement(widget.statementId);
      if (!mounted) return;
      setState(() {
        _detail = detail;
        _loading = false;
        _error = null;
      });
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = error.message;
      });
    } on Exception catch (error) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = error.toString();
      });
    }
  }

  Future<void> _approve() async {
    if (_approving) return;
    setState(() => _approving = true);
    try {
      final detail = await ref
          .read(financeRepositoryProvider)
          .approvePartnerStatement(widget.statementId);
      if (!mounted) return;
      setState(() {
        _detail = detail;
        _approving = false;
        _approved = true;
      });
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(const SnackBar(content: Text('对账单已审核')));
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _approving = false);
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(error.message)));
    } on Exception catch (error) {
      if (!mounted) return;
      setState(() => _approving = false);
      ScaffoldMessenger.of(
        context,
      ).showSnackBar(SnackBar(content: Text(error.toString())));
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final detail = _detail;
    final canPrint =
        ref.watch(capabilitiesProvider)?.can(Perm.printingPrintExecute) ??
        false;
    final canApprove = detail != null && detail.isPending && widget.canApprove;
    final height = MediaQuery.sizeOf(context).height * 0.86;
    return SizedBox(
      height: height,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 16, 10, 6),
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    detail == null
                        ? '月度对账单'
                        : '${detail.summary.period} · ${detail.summary.partner.name}',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.titleLarge,
                  ),
                ),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.of(context).pop(_approved),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
          ),
          Divider(height: 1, color: scheme.outlineVariant),
          Expanded(child: _buildContent(context)),
          if (detail != null && (canPrint || canApprove))
            SafeArea(
              top: false,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 16),
                child: Row(
                  children: [
                    if (canPrint)
                      Expanded(
                        child: OutlinedButton.icon(
                          key: const ValueKey('statement_print'),
                          onPressed: () => showPrintDocumentSheet(
                            context,
                            docType: 'PARTNER_STATEMENT',
                            docId: detail.summary.id,
                            docNo: statementPrintDocNo(detail.summary),
                          ),
                          icon: const Icon(Icons.print_outlined, size: 18),
                          label: const Text('打印 / 分享 PDF'),
                        ),
                      ),
                    if (canPrint && canApprove) const SizedBox(width: 10),
                    if (canApprove)
                      Expanded(
                        child: FilledButton.icon(
                          key: const ValueKey('statement_approve'),
                          onPressed: _approving ? null : _approve,
                          icon: _approving
                              ? const SizedBox(
                                  width: 18,
                                  height: 18,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                  ),
                                )
                              : const Icon(Icons.verified_outlined),
                          label: const Text('审核对账单'),
                        ),
                      ),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }

  Widget _buildContent(BuildContext context) {
    final theme = Theme.of(context);
    final detail = _detail;
    if (_loading) {
      return const Center(child: CircularProgressIndicator());
    }
    if (detail == null) {
      return EmptyState(
        icon: Icons.cloud_off_outlined,
        title: '无法加载对账单',
        message: _error,
        actionLabel: '重试',
        onAction: _load,
      );
    }
    final summary = detail.summary;
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 20),
      children: [
        Row(
          children: [
            FinancePill(
              label: summary.statusLabel,
              color: summary.isPending
                  ? const Color(0xFFC9861A)
                  : theme.colorScheme.primary,
            ),
            const SizedBox(width: 8),
            Text(
              '${summary.lineCount} 笔 · ${summary.partner.typeLabel}',
              style: theme.textTheme.labelSmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const Spacer(),
            Text(
              summary.period,
              style: theme.textTheme.labelSmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ],
        ),
        const SizedBox(height: 10),
        Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: theme.colorScheme.surfaceContainerLow,
            borderRadius: BorderRadius.circular(14),
          ),
          child: Row(
            children: [
              Expanded(
                child: _Amount(
                  label: '期初',
                  value: summary.openingBalance,
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              Expanded(
                child: _Amount(
                  label: '增加',
                  value: summary.increaseTotal,
                  color: theme.colorScheme.primary,
                ),
              ),
              Expanded(
                child: _Amount(
                  label: '减少',
                  value: summary.decreaseTotal,
                  color: theme.colorScheme.error,
                ),
              ),
              Expanded(
                child: _Amount(
                  label: '期末',
                  value: summary.closingBalance,
                  color: theme.colorScheme.onSurface,
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 14),
        Text(
          '快照明细（生成后不可修改）',
          style: theme.textTheme.titleSmall?.copyWith(
            fontWeight: FontWeight.w700,
          ),
        ),
        const SizedBox(height: 6),
        if (detail.lines.isEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 24),
            child: Text(
              '该期间没有发生额。',
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          )
        else
          for (final line in detail.lines) ...[
            _StatementLineTile(line: line),
            const SizedBox(height: 6),
          ],
        if (summary.approvedAt != null) ...[
          const SizedBox(height: 4),
          Text(
            '审核时间 ${summary.approvedAt}',
            style: theme.textTheme.labelSmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ],
    );
  }
}

class _StatementLineTile extends StatelessWidget {
  const _StatementLineTile({required this.line});

  final PartnerStatementLine line;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final increase = RegExp(r'[1-9]').hasMatch(line.increase);
    final decrease = RegExp(r'[1-9]').hasMatch(line.decrease);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
      decoration: BoxDecoration(
        color: scheme.surface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  line.docNo.isEmpty ? line.type : line.docNo,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.labelMedium?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ),
              Text(
                line.date,
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
          const SizedBox(height: 3),
          Text(
            line.summary.isEmpty ? line.type : line.summary,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: theme.textTheme.labelSmall?.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 5),
          Row(
            children: [
              if (increase)
                MoneyText(
                  line.increase,
                  symbol: '+¥',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.primary,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              if (decrease) ...[
                if (increase) const SizedBox(width: 10),
                MoneyText(
                  line.decrease,
                  symbol: '-¥',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.error,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ],
              const Spacer(),
              Text(
                '余 ',
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
              MoneyText(
                line.balance,
                symbol: '¥',
                style: theme.textTheme.labelMedium?.copyWith(
                  fontWeight: FontWeight.w800,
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
