import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/document.dart';
import '../models/json_utils.dart';
import '../models/paged_result.dart';

/// Purchase receipt document operations.
abstract interface class DocumentsRepository {
  Future<PageResult<DocumentSummary>> listDocuments({
    String docType,
    String? status,
    String? q,
    String? partnerId,
    String? warehouseId,
    String? from,
    String? to,
    int page,
    int pageSize,
  });

  Future<DocumentDetail> getDocument(String id);

  Future<DocumentDetail> createDocument(DocumentPayload payload);

  Future<DocumentDetail> updateDocument(String id, DocumentPayload payload);

  Future<DocumentDetail> submit(String id);

  Future<DocumentDetail> approve(String id);

  Future<DocumentDetail> unapprove(String id);

  Future<DocumentDetail> voidDocument(String id);
}

class ApiDocumentsRepository implements DocumentsRepository {
  ApiDocumentsRepository(this._api);

  static const String purchaseReceipt = 'PURCHASE_RECEIPT';
  static final Random _random = Random();

  final ApiClient _api;

  @override
  Future<PageResult<DocumentSummary>> listDocuments({
    String docType = purchaseReceipt,
    String? status,
    String? q,
    String? partnerId,
    String? warehouseId,
    String? from,
    String? to,
    int page = 1,
    int pageSize = 20,
  }) async {
    final envelope = await _api.get<List<DocumentSummary>>(
      '/api/v1/documents',
      query: <String, dynamic>{
        'doc_type': docType,
        if (status != null && status.isNotEmpty) 'status': status,
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        if (partnerId != null && partnerId.isNotEmpty) 'partner_id': partnerId,
        if (warehouseId != null && warehouseId.isNotEmpty)
          'warehouse_id': warehouseId,
        if (from != null && from.isNotEmpty) 'from': from,
        if (to != null && to.isNotEmpty) 'to': to,
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, DocumentSummary.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }

  @override
  Future<DocumentDetail> getDocument(String id) async {
    final envelope = await _api.get<DocumentDetail>(
      '/api/v1/documents/${Uri.encodeComponent(id)}',
      decode: DocumentDetail.fromJson,
    );
    return envelope.data;
  }

  @override
  Future<DocumentDetail> createDocument(DocumentPayload payload) async {
    final envelope = await _api.post<DocumentDetail>(
      '/api/v1/documents',
      body: payload.toJson(),
      decode: DocumentDetail.fromJson,
      idempotencyKey: _idempotencyKey(),
    );
    return envelope.data;
  }

  @override
  Future<DocumentDetail> updateDocument(
    String id,
    DocumentPayload payload,
  ) async {
    final envelope = await _api.put<DocumentDetail>(
      '/api/v1/documents/${Uri.encodeComponent(id)}',
      body: payload.toJson(),
      decode: DocumentDetail.fromJson,
    );
    return envelope.data;
  }

  @override
  Future<DocumentDetail> submit(String id) => _transition(id, 'submit');

  @override
  Future<DocumentDetail> approve(String id) => _transition(id, 'approve');

  @override
  Future<DocumentDetail> unapprove(String id) => _transition(id, 'unapprove');

  @override
  Future<DocumentDetail> voidDocument(String id) => _transition(id, 'void');

  Future<DocumentDetail> _transition(String id, String action) async {
    final envelope = await _api.post<DocumentDetail>(
      '/api/v1/documents/${Uri.encodeComponent(id)}/$action',
      decode: DocumentDetail.fromJson,
      idempotencyKey: _idempotencyKey(),
    );
    return envelope.data;
  }

  static String _idempotencyKey() {
    final now = DateTime.now().microsecondsSinceEpoch.toRadixString(16);
    final salt = _random.nextInt(1 << 32).toRadixString(16).padLeft(8, '0');
    return 'm-$now-$salt';
  }
}

final documentsRepositoryProvider = Provider<DocumentsRepository>((ref) {
  return ApiDocumentsRepository(ref.watch(apiClientProvider));
});
