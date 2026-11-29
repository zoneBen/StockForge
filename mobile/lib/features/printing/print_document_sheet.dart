import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:printing/printing.dart';

import '../../core/network/api_error.dart';
import '../../data/models/printing.dart';
import '../../data/repositories/printing_repository.dart';

/// Opens the print/export bottom sheet for a saved document.
///
/// The server PDF is already masked for the caller, so mobile never handles
/// prices the account is not allowed to see. Printing is always a server print
/// job: the device never talks to a printer directly. "分享 PDF" hands the
/// same bytes to the system share sheet.
Future<void> showPrintDocumentSheet(
  BuildContext context, {
  required String docType,
  required String docId,
  String docNo = '',
  String initialTemplateCode = '',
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
      child: PrintDocumentSheet(
        docType: docType,
        docId: docId,
        docNo: docNo,
        initialTemplateCode: initialTemplateCode,
      ),
    ),
  );
}

class PrintDocumentSheet extends ConsumerStatefulWidget {
  const PrintDocumentSheet({
    super.key,
    required this.docType,
    required this.docId,
    this.docNo = '',
    this.initialTemplateCode = '',
  });

  final String docType;
  final String docId;
  final String docNo;

  /// Preselects the ACTIVE template with this code when the sheet opens.
  final String initialTemplateCode;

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
  PrintJob? _job;
  bool _queueing = false;
  String? _actionError;
  String? _presetNotice;

  List<ServerPrinter> _printers = const <ServerPrinter>[];
  bool _loadingPrinters = true;
  String? _printersError;
  String _printerName = '';

  @override
  void initState() {
    super.initState();
    _loadTemplates();
    _loadPrinters();
  }

  PrintTemplate? get _selectedTemplate {
    for (final template in _templates) {
      if (template.id == _templateId) return template;
    }
    return null;
  }

  String get _serverDefaultPrinter {
    for (final printer in _printers) {
      if (printer.isDefault && printer.name.isNotEmpty) return printer.name;
    }
    return '';
  }

  /// Template default printer first, then the server default. A template may
  /// reference a printer the server no longer lists, so fall back safely (the
  /// dropdown would otherwise assert on an unknown value).
  void _applyPrinterDefault() {
    final templateDefault = _selectedTemplate?.defaultPrinter ?? '';
    final available = _printers.any(
      (printer) => printer.name == templateDefault,
    );
    final next = templateDefault.isNotEmpty && available
        ? templateDefault
        : _serverDefaultPrinter;
    if (_printerName == next || !mounted) return;
    setState(() => _printerName = next);
  }

  Future<void> _loadPrinters() async {
    setState(() {
      _loadingPrinters = true;
      _printersError = null;
    });
    try {
      final printers = await ref
          .read(printingRepositoryProvider)
          .listPrinters();
      if (!mounted) return;
      setState(() {
        _printers = List<ServerPrinter>.unmodifiable(printers);
      });
      _applyPrinterDefault();
    } on ApiException catch (error) {
      if (mounted) {
        setState(() => _printersError = _describe(error));
      }
    } finally {
      if (mounted) {
        setState(() => _loadingPrinters = false);
      }
    }
  }

  Future<void> _queueServerPrint() async {
    if (_queueing) return;
    setState(() {
      _queueing = true;
      _actionError = null;
      _job = null;
    });
    try {
      final job = await ref
          .read(printingRepositoryProvider)
          .createJob(
            docType: widget.docType,
            docId: widget.docId,
            copies: _copies,
            templateId: _templateId,
            printerName: _printerName,
          );
      if (!mounted) return;
      setState(() => _job = job);
      unawaited(_pollJob(job.id));
    } on ApiException catch (error) {
      if (mounted) {
        setState(() => _actionError = _describe(error));
      }
    } finally {
      if (mounted) setState(() => _queueing = false);
    }
  }

  Future<void> _pollJob(String id) async {
    for (var attempt = 0; attempt < 20; attempt += 1) {
      await Future<void>.delayed(const Duration(seconds: 2));
      if (!mounted) return;
      try {
        final job = await ref.read(printingRepositoryProvider).getJob(id);
        if (!mounted) return;
        setState(() => _job = job);
        if (job.isTerminal) return;
      } on ApiException catch (error) {
        if (mounted) {
          setState(() => _actionError = _describe(error));
        }
        return;
      }
    }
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
      final active = List<PrintTemplate>.unmodifiable(
        templates.where((template) => template.isActive),
      );
      final requestedCode = widget.initialTemplateCode.trim().toUpperCase();
      PrintTemplate? preset;
      if (requestedCode.isNotEmpty) {
        for (final template in active) {
          if (template.code.trim().toUpperCase() == requestedCode) {
            preset = template;
            break;
          }
        }
      }
      setState(() {
        _templates = active;
        if (preset != null) {
          _templateId = preset.id;
          _presetNotice = null;
        } else if (requestedCode.isNotEmpty) {
          _templateId = '';
          _presetNotice = '未找到销售合同模板，已回退默认模板';
        }
      });
      _applyPrinterDefault();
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

  Future<void> _sharePdf() async {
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
      await Printing.sharePdf(
        bytes: result.pdfBytes,
        filename: result.fileName,
      );
    } on ApiException catch (error) {
      if (mounted) {
        setState(() => _actionError = _describe(error));
      }
    } on Exception catch (error) {
      if (mounted) {
        setState(() => _actionError = '无法打开系统分享：$error');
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
              onChanged: _rendering || _queueing
                  ? null
                  : (value) {
                      setState(() {
                        _templateId = value ?? '';
                        _result = null;
                      });
                      _applyPrinterDefault();
                    },
            ),
            if (_presetNotice != null)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  _presetNotice!,
                  key: const ValueKey('print_preset_notice'),
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.tertiary,
                  ),
                ),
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
            DropdownButtonFormField<String>(
              // Rebuild when printers/selection load so the default printer is
              // reflected even though this is a FormField.
              key: ValueKey(
                'print_printer_select_${_printers.length}_$_printerName',
              ),
              initialValue: _printerName,
              isExpanded: true,
              decoration: const InputDecoration(
                labelText: '服务器打印机',
                prefixIcon: Icon(Icons.print_outlined),
              ),
              items: [
                const DropdownMenuItem(value: '', child: Text('服务器默认打印机')),
                for (final printer in _printers)
                  DropdownMenuItem(
                    value: printer.name,
                    child: Text(
                      '${printer.name}${printer.isDefault ? ' · 默认' : ''}',
                      overflow: TextOverflow.ellipsis,
                    ),
                  ),
              ],
              onChanged: _queueing
                  ? null
                  : (value) => setState(() => _printerName = value ?? ''),
            ),
            if (_loadingPrinters)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  '正在读取服务器打印机…',
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              )
            else if (_printersError != null)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  '打印机加载失败：$_printersError',
                  style: TextStyle(color: scheme.error, fontSize: 12),
                ),
              )
            else if (_printers.isEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  '服务器未配置打印机；提交的任务会失败，请联系管理员。',
                  style: TextStyle(color: scheme.error, fontSize: 12),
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
                    key: const ValueKey('print_server_job'),
                    onPressed: _queueing ? null : _queueServerPrint,
                    icon: _queueing
                        ? const SizedBox(
                            width: 16,
                            height: 16,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.print_outlined),
                    label: Text(_queueing ? '提交中…' : '服务器打印'),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: OutlinedButton.icon(
                    key: const ValueKey('print_share_action'),
                    onPressed: _rendering || _queueing ? null : _sharePdf,
                    icon: const Icon(Icons.ios_share_outlined),
                    label: Text(_rendering ? '生成中…' : '分享 PDF'),
                  ),
                ),
              ],
            ),
            if (_job case final job?) ...[
              const SizedBox(height: 10),
              Container(
                key: const ValueKey('print_server_job_status'),
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: scheme.surfaceContainerLowest,
                  border: Border.all(color: scheme.outlineVariant),
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Row(
                  children: [
                    Icon(
                      job.status == 'FAILED'
                          ? Icons.error_outline
                          : job.status == 'SUCCESS'
                          ? Icons.check_circle_outline
                          : Icons.schedule_outlined,
                      size: 18,
                      color: job.status == 'FAILED'
                          ? scheme.error
                          : job.status == 'SUCCESS'
                          ? scheme.primary
                          : scheme.onSurfaceVariant,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        '后台打印：${job.statusLabel}'
                        '${job.copies > 1 ? ' · ${job.copies} 份' : ''}'
                        '${job.errorMessage == null ? '' : ' · ${job.errorMessage}'}',
                        style: theme.textTheme.bodySmall,
                      ),
                    ),
                  ],
                ),
              ),
            ],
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
            '“服务器打印”把任务加入服务端打印队列，按所选模板的默认打印机或服务器默认打印机分发，'
            '手机不会直连打印机；“分享 PDF”使用系统分享面板。',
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
