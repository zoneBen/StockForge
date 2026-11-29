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
    final code = asJsonStringOrNull(map['code']);
    final zh = asJsonStringOrNull(map['message_zh'])?.trim() ?? '';
    final raw = asJsonStringOrNull(map['message'])?.trim() ?? '';
    final message = zh.isNotEmpty
        ? zh
        : (raw.isNotEmpty && _hasChinese(raw)
              ? raw
              : _fallbackErrorMessage(code));
    return ApiErrorBody(
      code: code,
      message: message,
      traceId: asJsonStringOrNull(map['trace_id'] ?? map['traceId']),
      details: map['details'],
    );
  }
}


/// True when the string already contains Han characters, meaning the server or
/// a local caller produced a user-facing Chinese message.
bool _hasChinese(String value) {
  for (final rune in value.runes) {
    if (rune >= 0x3400 && rune <= 0x9fff) return true;
  }
  return false;
}

/// Last-resort Chinese text for framework/network errors without message_zh.
String _fallbackErrorMessage(String? code) {
  return switch (code) {
    'UNAUTHORIZED' => '登录已过期，请重新登录',
    'FORBIDDEN' => '没有执行该操作的权限',
    'NOT_FOUND' => '未找到相关数据',
    'CONFLICT' || 'VERSION_CONFLICT' => '操作冲突，请刷新后重试',
    'INSUFFICIENT_STOCK' => '库存不足，请检查所选仓库和商品数量',
    'INVALID_STATE' => '当前单据状态不允许此操作，请刷新后重试',
    'RATE_LIMITED' => '操作过于频繁，请稍后再试',
    'INTERNAL' || 'PRINT_RENDERER_UNAVAILABLE' => '服务器处理失败，请稍后重试',
    'VALIDATION_FAILED' => '输入内容有误，请检查填写内容后重试',
    'NETWORK_ERROR' => '无法连接服务器，请检查地址与网络',
    _ => '操作失败，请稍后重试',
  };
}
