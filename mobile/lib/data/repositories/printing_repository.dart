import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/json_utils.dart';
import '../models/printing.dart';

/// Print template lookup and PDF rendering (docs/05 §6, docs/08 §8).
abstract interface class PrintingRepository {
  Future<List<PrintTemplate>> listTemplates({String? docType});

  Future<PrintRenderResult> render({
    required String docType,
    required String docId,
    String? templateId,
    int copies,
  });

  Future<PrintRenderResult> renderBatch({
    required String docType,
    required List<String> docIds,
    String? templateId,
  });

  Future<List<ServerPrinter>> listPrinters();

  Future<PrintJob> createJob({
    required String docType,
    required String docId,
    int copies,
    String? templateId,
    String? printerName,
  });

  Future<PrintJob> getJob(String id);
}

class ApiPrintingRepository implements PrintingRepository {
  ApiPrintingRepository(this._api);

  static final Random _random = Random();

  final ApiClient _api;

  @override
  Future<List<PrintTemplate>> listTemplates({String? docType}) async {
    final envelope = await _api.get<List<PrintTemplate>>(
      '/api/v1/print/templates',
      query: <String, dynamic>{
        if (docType != null && docType.isNotEmpty) 'doc_type': docType,
      },
      decode: (data) => decodeJsonList(data, PrintTemplate.fromJson),
    );
    return envelope.data;
  }

  @override
  Future<PrintRenderResult> render({
    required String docType,
    required String docId,
    String? templateId,
    int copies = 1,
  }) async {
    final envelope = await _api.post<PrintRenderResult>(
      '/api/v1/print/render',
      body: <String, Object?>{
        'doc_type': docType,
        'doc_id': docId,
        if (templateId != null && templateId.isNotEmpty)
          'template_id': templateId,
        'copies': copies,
      },
      decode: PrintRenderResult.fromJson,
      idempotencyKey: _idempotencyKey(),
    );
    return envelope.data;
  }

  @override
  Future<PrintRenderResult> renderBatch({
    required String docType,
    required List<String> docIds,
    String? templateId,
  }) async {
    final envelope = await _api.post<PrintRenderResult>(
      '/api/v1/print/render-batch',
      body: <String, Object?>{
        'doc_type': docType,
        'doc_ids': docIds,
        if (templateId != null && templateId.isNotEmpty)
          'template_id': templateId,
      },
      decode: PrintRenderResult.fromJson,
      idempotencyKey: _idempotencyKey('batch'),
    );
    return envelope.data;
  }

  @override
  Future<List<ServerPrinter>> listPrinters() async {
    final envelope = await _api.get<List<ServerPrinter>>(
      '/api/v1/print/printers',
      decode: (data) => decodeJsonList(data, ServerPrinter.fromJson),
    );
    return envelope.data;
  }

  @override
  Future<PrintJob> createJob({
    required String docType,
    required String docId,
    int copies = 1,
    String? templateId,
    String? printerName,
  }) async {
    final printer = printerName?.trim() ?? '';
    final envelope = await _api.post<PrintJob>(
      '/api/v1/print/jobs',
      body: <String, Object?>{
        'doc_type': docType,
        'doc_id': docId,
        'copies': copies,
        if (templateId != null && templateId.isNotEmpty)
          'template_id': templateId,
        if (printer.isNotEmpty) 'printer_name': printer,
      },
      decode: PrintJob.fromJson,
      idempotencyKey: _idempotencyKey('print-job'),
    );
    return envelope.data;
  }

  @override
  Future<PrintJob> getJob(String id) async {
    final envelope = await _api.get<PrintJob>(
      '/api/v1/print/jobs/${Uri.encodeComponent(id)}',
      decode: PrintJob.fromJson,
    );
    return envelope.data;
  }

  static String _idempotencyKey([String prefix = 'print']) {
    final now = DateTime.now().microsecondsSinceEpoch.toRadixString(16);
    final salt = _random.nextInt(1 << 32).toRadixString(16).padLeft(8, '0');
    return '$prefix-$now-$salt';
  }
}

final printingRepositoryProvider = Provider<PrintingRepository>((ref) {
  return ApiPrintingRepository(ref.watch(apiClientProvider));
});
