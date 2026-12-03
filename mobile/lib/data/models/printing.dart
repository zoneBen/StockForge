import 'dart:convert';
import 'dart:typed_data';

import 'json_utils.dart';

/// Client view of a print template (server `printing.TemplateDTO`).
///
/// The TemplateModel JSON is owned and validated by the server; mobile only
/// needs the identifying fields for selection.
class PrintTemplate {
  const PrintTemplate({
    required this.id,
    required this.code,
    required this.name,
    required this.docType,
    required this.status,
    required this.currentVersion,
    required this.isDefault,
    required this.pageSize,
    required this.orientation,
    this.defaultPrinter = '',
  });

  final String id;
  final String code;
  final String name;
  final String docType;
  final String status;
  final int currentVersion;
  final bool isDefault;
  final String pageSize;
  final String orientation;

  /// Server-queue printer configured on the template; empty means the server
  /// default printer should be used.
  final String defaultPrinter;

  bool get isActive => status.toUpperCase() == 'ACTIVE';

  static const Map<String, String> _paperLabels = <String, String>{
    '241X279': '241 整张',
    '241X140': '241 二等分',
    '241X93': '241 三等分',
    '381X279': '381 整张',
    '381X140': '381 二等分',
    '381X93': '381 三等分',
  };

  String get paperLabel {
    final code = pageSize.toUpperCase();
    final label = _paperLabels[code] ?? code;
    return '$label · ${orientation.toUpperCase() == 'LANDSCAPE' ? '横向' : '纵向'}';
  }

  factory PrintTemplate.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) {
      throw const FormatException('打印模板数据格式不正确');
    }
    return PrintTemplate(
      id: asJsonString(map['id']),
      code: asJsonString(map['code']),
      name: asJsonString(map['name']),
      docType: asJsonString(map['doc_type']),
      status: asJsonString(map['status'], fallback: 'ACTIVE').toUpperCase(),
      currentVersion: asJsonInt(map['current_version'], fallback: 1),
      isDefault: asJsonBool(map['is_default']),
      pageSize: asJsonString(map['page_size'], fallback: 'A4'),
      orientation: asJsonString(map['orientation'], fallback: 'PORTRAIT'),
      defaultPrinter: asJsonString(map['default_printer']).trim(),
    );
  }
}

/// One printer reported by the server print queue.
class ServerPrinter {
  const ServerPrinter({required this.name, required this.isDefault});

  final String name;
  final bool isDefault;

  factory ServerPrinter.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) {
      throw const FormatException('打印机数据格式不正确');
    }
    return ServerPrinter(
      name: asJsonString(map['name']).trim(),
      isDefault: asJsonBool(map['is_default']),
    );
  }
}

/// Decoded render response. `pdfBytes` is the final server PDF (already masked
/// for the caller's field policy).
class PrintRenderResult {
  const PrintRenderResult({
    required this.fileName,
    required this.sha256,
    required this.sizeBytes,
    required this.pdfBytes,
    required this.templateId,
    required this.templateVersion,
    required this.cached,
  });

  final String fileName;
  final String sha256;
  final int sizeBytes;
  final Uint8List pdfBytes;
  final String templateId;
  final int templateVersion;
  final bool cached;

  String get sizeLabel {
    if (sizeBytes < 1024) return '$sizeBytes B';
    if (sizeBytes < 1024 * 1024) {
      return '${(sizeBytes / 1024).toStringAsFixed(1)} KB';
    }
    return '${(sizeBytes / (1024 * 1024)).toStringAsFixed(2)} MB';
  }

  factory PrintRenderResult.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) {
      throw const FormatException('打印响应格式不正确');
    }
    final encoded = asJsonString(map['pdf_base64']).trim();
    if (encoded.isEmpty) {
      throw const FormatException('打印响应缺少 PDF 数据');
    }

    final Uint8List bytes;
    try {
      bytes = base64Decode(encoded);
    } on FormatException {
      throw const FormatException('PDF 数据损坏，无法解析');
    }

    return PrintRenderResult(
      fileName: sanitizePdfFileName(asJsonString(map['file_name'])),
      sha256: asJsonString(map['sha256']),
      sizeBytes: asJsonInt(map['size_bytes'], fallback: bytes.length),
      pdfBytes: bytes,
      templateId: asJsonString(map['template_id']),
      templateVersion: asJsonInt(map['template_version'], fallback: 1),
      cached: asJsonBool(map['cached']),
    );
  }
}

/// Keeps the suggested download name safe across Android/iOS share targets.
String sanitizePdfFileName(String raw) {
  final trimmed = raw.trim();
  final cleaned = trimmed
      .replaceAll(RegExp(r'[\\/:*?"<>|]'), '_')
      .replaceAll(RegExp(r'[\u0000-\u001f]'), '');
  final name = cleaned.isEmpty ? 'print.pdf' : cleaned;
  return name.toLowerCase().endsWith('.pdf') ? name : '$name.pdf';
}

/// Server-side print job (mobile enqueues, the server dispatches to a printer).
class PrintJob {
  const PrintJob({
    required this.id,
    required this.status,
    required this.docType,
    required this.docId,
    required this.docNo,
    required this.copies,
    required this.errorMessage,
    required this.createdAt,
  });

  final String id;
  final String status;
  final String docType;
  final String docId;
  final String docNo;
  final int copies;
  final String? errorMessage;
  final String createdAt;

  bool get isTerminal =>
      status == 'SUCCESS' || status == 'FAILED' || status == 'CANCELED';

  String get statusLabel => switch (status) {
    'PENDING' => '排队中',
    'PRINTING' => '打印中',
    'SUCCESS' => '已发送到打印机',
    'FAILED' => '打印失败',
    'CANCELED' => '已取消',
    _ => status,
  };

  factory PrintJob.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) throw const FormatException('打印任务数据格式不正确');
    return PrintJob(
      id: asJsonString(map['id']),
      status: asJsonString(map['status'], fallback: 'PENDING').toUpperCase(),
      docType: asJsonString(map['doc_type']),
      docId: asJsonString(map['doc_id']),
      docNo: asJsonString(map['doc_no']),
      copies: asJsonInt(map['copies'], fallback: 1),
      errorMessage: asJsonStringOrNull(map['error_message']),
      createdAt: asJsonString(map['created_at']),
    );
  }
}
