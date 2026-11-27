import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/document_type.dart';
import '../models/json_utils.dart';

/// Reads runtime metadata. Document fields are never hardcoded in the UI.
class MetaRepository {
  const MetaRepository(this._api);

  final ApiClient _api;

  Future<List<DocumentType>> fetchDocumentTypes({
    CancelToken? cancelToken,
  }) async {
    final envelope = await _api.get<Object?>(
      '/api/v1/meta/document-types',
      decode: (data) => data,
      cancelToken: cancelToken,
    );
    final data = envelope.data;
    final map = asJsonMap(data);
    final rawList = data is List
        ? data
        : asJsonList(map?['items'] ?? map?['document_types'] ?? map?['types']);
    return List<DocumentType>.unmodifiable(rawList.map(DocumentType.fromJson));
  }

  Future<DocumentType> fetchDocumentType(
    String docType, {
    CancelToken? cancelToken,
  }) async {
    final encoded = Uri.encodeComponent(docType);
    final envelope = await _api.get<DocumentType>(
      '/api/v1/meta/document-types/$encoded',
      decode: DocumentType.fromJson,
      cancelToken: cancelToken,
    );
    return envelope.data;
  }
}

final metaRepositoryProvider = Provider<MetaRepository>(
  (ref) => MetaRepository(ref.watch(apiClientProvider)),
);
