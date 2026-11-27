import 'json_utils.dart';

/// Server response envelope: `{ "data": ..., "meta": ... }`.
class Envelope<T> {
  const Envelope({required this.data, this.meta});

  final T data;
  final EnvelopeMeta? meta;
}

/// Pagination metadata returned with list endpoints.
class EnvelopeMeta {
  const EnvelopeMeta({this.page, this.pageSize, this.total, this.extra});

  final int? page;
  final int? pageSize;
  final int? total;
  final Map<String, dynamic>? extra;

  static EnvelopeMeta? fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) return null;
    return EnvelopeMeta(
      page: asJsonIntOrNull(map['page']),
      pageSize: asJsonIntOrNull(map['page_size'] ?? map['pageSize']),
      total: asJsonIntOrNull(map['total']),
      extra: map,
    );
  }
}

/// Error envelope: `{ "error": { "code", "message", "trace_id", ... } }`.
class ApiErrorBody {
  const ApiErrorBody({
    required this.message,
    this.code,
    this.traceId,
    this.details,
  });

  final String message;
  final String? code;
  final String? traceId;
  final Object? details;

  factory ApiErrorBody.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) {
      return ApiErrorBody(message: asJsonStringOrNull(json) ?? '请求失败');
    }
    return ApiErrorBody(
      code: asJsonStringOrNull(map['code']),
      message: asJsonString(map['message'], fallback: '请求失败'),
      traceId: asJsonStringOrNull(map['trace_id'] ?? map['traceId']),
      details: map['details'],
    );
  }
}
