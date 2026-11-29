import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/data/models/printing.dart';

void main() {
  group('PrintTemplate', () {
    test('parses the template summary fields', () {
      final template = PrintTemplate.fromJson(<String, Object?>{
        'id': '7',
        'code': 'SALES_ORDER',
        'name': '销售订单（内置）',
        'doc_type': 'SALES_ORDER',
        'status': 'active',
        'current_version': 3,
        'is_default': true,
        'page_size': 'A4',
        'orientation': 'PORTRAIT',
        'default_printer': ' Office ',
      });

      expect(template.id, '7');
      expect(template.code, 'SALES_ORDER');
      expect(template.status, 'ACTIVE');
      expect(template.isActive, isTrue);
      expect(template.currentVersion, 3);
      expect(template.isDefault, isTrue);
      expect(template.paperLabel, 'A4 · 纵向');
      expect(template.defaultPrinter, 'Office');
    });

    test('defaults the template printer to empty', () {
      final template = PrintTemplate.fromJson(<String, Object?>{
        'id': '8',
        'doc_type': 'SALES_ORDER',
      });
      expect(template.defaultPrinter, isEmpty);
    });

    test('rejects non-object payloads', () {
      expect(() => PrintTemplate.fromJson(null), throwsFormatException);
    });
  });

  group('PrintRenderResult', () {
    test('decodes base64 PDF bytes and metadata', () {
      final bytes = utf8.encode('%PDF-1.7');
      final result = PrintRenderResult.fromJson(<String, Object?>{
        'file_name': '送货单/001.pdf',
        'sha256': 'abc',
        'size_bytes': bytes.length,
        'pdf_base64': base64Encode(bytes),
        'template_id': '7',
        'template_version': 2,
        'cached': true,
      });

      expect(result.fileName, '送货单_001.pdf');
      expect(result.pdfBytes, bytes);
      expect(result.sizeBytes, bytes.length);
      expect(result.templateVersion, 2);
      expect(result.cached, isTrue);
      expect(result.sizeLabel, '8 B');
    });

    test('throws when PDF data is missing or malformed', () {
      expect(
        () =>
            PrintRenderResult.fromJson(<String, Object?>{'file_name': 'a.pdf'}),
        throwsFormatException,
      );
      expect(
        () => PrintRenderResult.fromJson(<String, Object?>{
          'pdf_base64': '***not-base64***',
        }),
        throwsFormatException,
      );
    });
  });

  test('sanitizePdfFileName keeps names safe', () {
    expect(sanitizePdfFileName('销售/订单:1'), '销售_订单_1.pdf');
    expect(sanitizePdfFileName(' report.PDF '), 'report.PDF');
    expect(sanitizePdfFileName(''), 'print.pdf');
  });

  test('ServerPrinter parses name and default flag', () {
    final printer = ServerPrinter.fromJson(<String, Object?>{
      'name': ' Office ',
      'is_default': true,
    });
    expect(printer.name, 'Office');
    expect(printer.isDefault, isTrue);
    expect(() => ServerPrinter.fromJson(null), throwsFormatException);
  });

  test('PrintJob parses status and terminal state', () {
    final job = PrintJob.fromJson(<String, Object?>{
      'id': '99',
      'status': 'printing',
      'doc_type': 'PRODUCTION_ISSUE',
      'doc_id': '1',
      'doc_no': 'GDL-202611-00001',
      'copies': 2,
      'error_message': null,
      'created_at': '2026-11-28T10:00:00Z',
    });
    expect(job.status, 'PRINTING');
    expect(job.statusLabel, '打印中');
    expect(job.copies, 2);
    expect(job.isTerminal, isFalse);
    expect(
      PrintJob.fromJson(<String, Object?>{'status': 'SUCCESS'}).isTerminal,
      isTrue,
    );
  });
}
