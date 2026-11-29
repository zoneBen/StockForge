import 'json_utils.dart';

/// `GET /api/v1/user-options` item. Minimal enabled-user reference.
class UserOption {
  const UserOption({required this.id, required this.displayName});

  final String id;
  final String displayName;

  factory UserOption.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return UserOption(
      id: asJsonString(map['id']),
      displayName: asJsonString(map['display_name'], fallback: '未命名用户'),
    );
  }
}
