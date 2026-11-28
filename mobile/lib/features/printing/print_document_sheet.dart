import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:printing/printing.dart';

import '../../core/network/api_error.dart';
import '../../data/models/printing.dart';
import '../../data/repositories/printing_repository.dart';

/// Opens the print/export bottom sheet for a saved document.
///
/// The server PDF is already masked for the caller, so mobile never handles
/// prices the account is not allowed to see. "预览并打印" opens the platform
/// print dialog; "分享 PDF" hands the same bytes to the system share sheet.
Future<void> showPrintDocumentSheet(
  BuildContext context, {
  required String docType,
  required String docId,
  String docNo = '',
}) {
  return showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (sheetContext) => Padding(
      padding: EdgeInsets.only(
        left: 16,
        right: 16,
        top: 12,
        bottom: MediaQuery.viewInsetsOf(sheetContext).bottom + 16,
      ),
      child: PrintDocumentSheet(docType: docType, docId: docId, docNo: docNo),
    ),
  );
}

class PrintDocumentSheet extends ConsumerStatefulWidget {
  const PrintDocumentSheet({
    super.key,
    required this.docType,
    required this.docId,
    this.docNo = '',
  });

  final String docType;
  final String docId;
  final String docNo;

  @override
  ConsumerState<PrintDocumentSheet> createState() => _PrintDocumentSheetState();
}

class _PrintDocumentSheetState extends ConsumerState<PrintDocumentSheet> {
  List<PrintTemplate> _templates = const <PrintTemplate>[];
  bool _loadingTemplates = true;
  String? _templatesError;
  String _templateId = '';
  int _copies = 1;
  bool _rendering = false;
  PrintRenderResult? _result;
  String? _actionError;

  @override
  void initState() {
    super.initState();
    _loadTemplates();
  }

  Future<void> _loadTemplates() async {
    setState(() {
      _loadingTemplates = true;
      _templatesError = null;
    });
    try {
      final templates = await ref
          .read(printingRepositoryProvider)
          .listTemplates(docType: widget.docType);
      if (!mounted) return;
      setState(() {
        _templates = List<PrintTemplate>.unmodifiable(
          templates.where((template) => template.isActive),
        );
      });
    } on ApiException catch (error) {
      if (mounted) {
        setState(() => _templatesError = _describe(error));
      }
    } finally {
      if (mounted) {
        setState(() => _loadingTemplates = false);
      }
    }
  }

  void _changeCopies(int delta) {
    final next = (_copies + delta).clamp(1, 99);
    if (next == _copies) return;
    setState(() {
      _copies = next;
      _result = null;
    });
  }

  Future<void> _render({required bool share}) async {
    if (_rendering) return;
    setState(() {
      _rendering = true;
      _actionError = null;
    });
    try {
      final result = await ref
          .read(printingRepositoryProvider)
          .render(
            docType: widget.docType,
            docId: widget.docId,
            templateId: _templateId,
            copies: _copies,
          );
      if (!mounted) return;
      setState(() => _result = result);

      if (share) {
        await Printing.sharePdf(
          bytes: result.pdfBytes,
          filename: result.fileName,
        );
      } else {
        await Printing.layoutPdf(
          name: result.fileName,
          onLayout: (_) async => result.pdfBytes,
        );
      }
    } on ApiException catch (error) {
      if (mounted) {
        setState(() => _actionError = _describe(error));
      }
    } on Exception catch (error) {
      if (mounted) {
        setState(() => _actionError = '无法打开系统打印/分享：$error');
      }
    } finally {
      if (mounted) {
        setState(() => _rendering = false);
      }
    }
  }

  String _describe(ApiException error) {
    if (error.traceId == null) return error.message;
    return '${error.message} · ${error.traceId}';
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Center(
            child: Container(
              width: 42,
              height: 4,
              margin: const EdgeInsets.only(bottom: 14),
              decoration: BoxDecoration(
                color: scheme.outlineVariant,
                borderRadius: BorderRadius.circular(2),
              ),
            ),
          ),
          Row(
            children: [
              Icon(Icons.print_outlined, color: scheme.primary),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '打印 / 导出 PDF',
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                    Text(
                      widget.docNo.isEmpty ? widget.docId : widget.docNo,
                      style: theme.textTheme.bodySmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                        fontFamily: 'monospace',
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: 16),
          if (_loadingTemplates)
            const Padding(
              padding: EdgeInsets.symmetric(vertical: 18),
              child: Center(child: CircularProgressIndicator()),
            )
          else ...[
            DropdownButtonFormField<String>(
              key: const ValueKey('print_template_select'),
              initialValue: _templateId,
              isExpanded: true,
              decoration: const InputDecoration(
                labelText: '打印模板',
                prefixIcon: Icon(Icons.description_outlined),
              ),
              items: [
                const DropdownMenuItem(
                  value: '',
                  child: Text('自动匹配（客户绑定 → 默认 → 内置）'),
                ),
                for (final template in _templates)
                  DropdownMenuItem(
                    value: template.id,
                    child: Text(
                      '${template.name} · v${template.currentVersion}'
                      '${template.isDefault ? ' · 默认' : ''}',
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
              ],
              onChanged: _rendering
                  ? null
                  : (value) => setState(() {
                      _templateId = value ?? '';
                      _result = null;
                    }),
            ),
            if (_templatesError != null)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  '模板加载失败：$_templatesError',
                  style: TextStyle(color: scheme.error, fontSize: 12),
                ),
              ),
            if (!_loadingTemplates &&
                _templates.isEmpty &&
                _templatesError == null)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  '当前单据类型暂无启用模板，将按服务端规则自动匹配。',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ),
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(
                  child: Text(
                    '份数（记入打印日志）',
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ),
                IconButton.outlined(
                  key: const ValueKey('print_copies_minus'),
                  onPressed: _rendering || _copies <= 1
                      ? null
                      : () => _changeCopies(-1),
                  icon: const Icon(Icons.remove, size: 18),
                ),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  child: Text(
                    '$_copies',
                    key: const ValueKey('print_copies_value'),
                    style: theme.textTheme.titleMedium,
                  ),
                ),
                IconButton.outlined(
                  key: const ValueKey('print_copies_plus'),
                  onPressed: _rendering || _copies >= 99
                      ? null
                      : () => _changeCopies(1),
                  icon: const Icon(Icons.add, size: 18),
                ),
              ],
            ),
            if (_actionError != null)
              Padding(
                padding: const EdgeInsets.only(top: 10),
                child: Text(
                  _actionError!,
                  style: TextStyle(color: scheme.error, fontSize: 12),
                ),
              ),
            const SizedBox(height: 16),
            Row(
              children: [
                Expanded(
                  child: FilledButton.icon(
                    key: const ValueKey('print_preview_action'),
                    onPressed: _rendering ? null : () => _render(share: false),
                    icon: _rendering
                        ? const SizedBox(
                            width: 16,
                            height: 16,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.print_outlined),
                    label: Text(_rendering ? '生成中…' : '预览并打印'),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: OutlinedButton.icon(
                    key: const ValueKey('print_share_action'),
                    onPressed: _rendering ? null : () => _render(share: true),
                    icon: const Icon(Icons.ios_share_outlined),
                    label: const Text('分享 PDF'),
                  ),
                ),
              ],
            ),
            if (_result case final result?) ...[
              const SizedBox(height: 14),
              Container(
                key: const ValueKey('print_result_info'),
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: scheme.surfaceContainerLowest,
                  border: Border.all(color: scheme.outlineVariant),
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Row(
                  children: [
                    Icon(Icons.picture_as_pdf_outlined, color: scheme.primary),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            result.fileName,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.bodySmall?.copyWith(
                              fontWeight: FontWeight.w600,
                            ),
                          ),
                          Text(
                            '${result.sizeLabel} · 模板 v${result.templateVersion}'
                            '${result.cached ? ' · 缓存命中' : ''}',
                            style: theme.textTheme.labelSmall?.copyWith(
                              color: scheme.onSurfaceVariant,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ],
          const SizedBox(height: 14),
          Text(
            'PDF 由服务端按当前账号的字段策略生成；仓库等受限角色看到的金额已脱敏。'
            '打印与分享均调用系统能力，不会绕过服务端权限。',
            style: theme.textTheme.bodySmall?.copyWith(
              color: scheme.onSurfaceVariant,
              height: 1.5,
            ),
          ),
        ],
      ),
    );
  }
}
