import 'json_utils.dart';

/// Minimal user identity carried by login and capability responses.
class UserSummary {
  const UserSummary({
    required this.id,
    required this.displayName,
    this.roles = const <String>[],
  });

  static const UserSummary unknown = UserSummary(id: '', displayName: '未知用户');

  final String id;
  final String displayName;
  final List<String> roles;

  factory UserSummary.fromJson(Object? json) {
    final map = asJsonMap(json);
    if (map == null) return UserSummary.unknown;
    final displayName = asJsonString(
      map['display_name'] ?? map['displayName'],
      fallback: '未知用户',
    );
    return UserSummary(
      id: asJsonString(map['id']),
      displayName: displayName,
      roles: List<String>.unmodifiable(asJsonStringList(map['roles'])),
    );
  }
}
