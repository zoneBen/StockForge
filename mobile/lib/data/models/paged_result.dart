import 'envelope.dart';
import 'json_utils.dart';

/// One page of a list endpoint together with server pagination metadata.
class PageResult<T> {
  const PageResult({
    required this.items,
    required this.page,
    required this.pageSize,
    required this.total,
    this.traceId,
  });

  final List<T> items;
  final int page;
  final int pageSize;
  final int total;
  final String? traceId;

  bool get hasMore => items.length < total;

  static PageResult<T> fromEnvelope<T>(Envelope<List<T>> envelope) {
    final meta = envelope.meta;
    final items = List<T>.unmodifiable(envelope.data);
    return PageResult<T>(
      items: items,
      page: meta?.page ?? 1,
      pageSize: meta?.pageSize ?? items.length,
      total: meta?.total ?? items.length,
      traceId: asJsonStringOrNull(meta?.extra?['trace_id']),
    );
  }
}
