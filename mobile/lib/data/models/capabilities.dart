import '../../core/permissions/capabilities.dart';
import 'json_utils.dart';
import 'user_summary.dart';

/// `GET /api/v1/me/capabilities` payload.
class Capabilities {
  Capabilities({
    required this.user,
    required this.capabilitySet,
    this.serverVersion,
    this.minClientVersion = const <String, String>{},
  });

  factory Capabilities.empty() => Capabilities(
    user: UserSummary.unknown,
    capabilitySet: CapabilitySet.empty(),
  );

  final UserSummary user;
  final CapabilitySet capabilitySet;
  final String? serverVersion;
  final Map<String, String> minClientVersion;

  Set<String> get permissions => capabilitySet.permissions;
  int get permissionVersion => capabilitySet.permissionVersion;
  Map<String, DataScope> get dataScopes => capabilitySet.dataScopes;
  Map<String, Map<String, FieldPolicy>> get fieldPolicies =>
      capabilitySet.fieldPolicies;

  bool can(String permission) => capabilitySet.can(permission);

  DataScope? scopeFor(String resource) => capabilitySet.scopeFor(resource);

  FieldPolicy fieldPolicy(String resource, String field) =>
      capabilitySet.fieldPolicy(resource, field);

  factory Capabilities.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    final minVersions = <String, String>{};
    final rawMin = asJsonMap(map['min_client_version']);
    if (rawMin != null) {
      rawMin.forEach((key, value) {
        minVersions[key] = asJsonString(value);
      });
    }
    return Capabilities(
      user: UserSummary.fromJson(map['user']),
      capabilitySet: CapabilitySet.fromJson(map),
      serverVersion: asJsonStringOrNull(map['server_version']),
      minClientVersion: Map<String, String>.unmodifiable(minVersions),
    );
  }
}
