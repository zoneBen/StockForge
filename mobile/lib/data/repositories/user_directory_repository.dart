import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/json_utils.dart';
import '../models/paged_result.dart';
import '../models/user_option.dart';

/// Minimal user directory used by salesperson / handler pickers.
class UserDirectoryRepository {
  const UserDirectoryRepository(this._api);

  final ApiClient _api;

  Future<PageResult<UserOption>> listUserOptions({
    String? q,
    int page = 1,
    int pageSize = 200,
  }) async {
    final envelope = await _api.get<List<UserOption>>(
      '/api/v1/user-options',
      query: <String, dynamic>{
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, UserOption.fromJson),
    );
    return PageResult.fromEnvelope(envelope);
  }
}

final userDirectoryRepositoryProvider = Provider<UserDirectoryRepository>(
  (ref) => UserDirectoryRepository(ref.watch(apiClientProvider)),
);

/// Enabled users for pickers; refreshes only when the provider is invalidated.
final userOptionsProvider = FutureProvider.autoDispose<List<UserOption>>((
  ref,
) async {
  final page = await ref
      .watch(userDirectoryRepositoryProvider)
      .listUserOptions(pageSize: 500);
  return page.items;
});
