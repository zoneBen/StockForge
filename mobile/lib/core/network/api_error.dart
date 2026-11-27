/// Transport/API error surfaced to the UI. Messages are user-presentable.
class ApiException implements Exception {
  const ApiException({
    required this.message,
    this.code,
    this.statusCode,
    this.traceId,
    this.details,
  });

  final String message;
  final String? code;
  final int? statusCode;
  final String? traceId;
  final Object? details;

  bool get isUnauthorized => statusCode == 401;

  /// Copyable text for support screens/logs (no tokens or secrets).
  String get diagnostic {
    final parts = <String>[
      if (code != null) 'code=$code',
      if (statusCode != null) 'status=$statusCode',
      if (traceId != null) 'trace_id=$traceId',
      'message=$message',
    ];
    return parts.join(', ');
  }

  @override
  String toString() => message;
}
