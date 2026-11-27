/// Field-level policy from `field_policies` in the capability payload.
enum FieldPolicy {
  visible,
  masked,
  hidden;

  static FieldPolicy fromWire(Object? value) {
    final raw = value?.toString().toUpperCase();
    return switch (raw) {
      'MASKED' => FieldPolicy.masked,
      'HIDDEN' => FieldPolicy.hidden,
      _ => FieldPolicy.visible,
    };
  }

  String get wireValue => name.toUpperCase();
}

/// Data scope for a resource, e.g. limited warehouse access.
class DataScope {
  const DataScope({
    required this.type,
    this.warehouseIds = const <String>[],
    this.partnerIds = const <String>[],
    this.departmentIds = const <String>[],
  });

  final String type;
  final List<String> warehouseIds;
  final List<String> partnerIds;
  final List<String> departmentIds;

  bool get isAll => type == 'ALL';
  bool get isNone => type == 'NONE';

  factory DataScope.fromJson(Object? json) {
    if (json is! Map) {
      return const DataScope(type: 'ALL');
    }
    return DataScope(
      type: (json['type']?.toString() ?? 'ALL').toUpperCase(),
      warehouseIds: _stringList(json['warehouse_ids']),
      partnerIds: _stringList(json['partner_ids']),
      departmentIds: _stringList(json['department_ids'] ?? json['dept_ids']),
    );
  }

  static List<String> _stringList(Object? value) {
    if (value is! List) return const <String>[];
    return List<String>.unmodifiable(
      value
          .map((item) => item?.toString() ?? '')
          .where((item) => item.isNotEmpty),
    );
  }
}

/// Client-side mirror of `GET /api/v1/me/capabilities`.
///
/// This is used for UI affordances only. The server remains authoritative.
class CapabilitySet {
  CapabilitySet({
    required Iterable<String> permissions,
    required Map<String, DataScope> dataScopes,
    required Map<String, Map<String, FieldPolicy>> fieldPolicies,
    this.permissionVersion = 0,
  }) : permissions = Set<String>.unmodifiable(permissions),
       dataScopes = Map<String, DataScope>.unmodifiable(dataScopes),
       fieldPolicies = Map<String, Map<String, FieldPolicy>>.unmodifiable({
         for (final entry in fieldPolicies.entries)
           entry.key: Map<String, FieldPolicy>.unmodifiable(entry.value),
       });

  factory CapabilitySet.empty() => CapabilitySet(
    permissions: const <String>[],
    dataScopes: const <String, DataScope>{},
    fieldPolicies: const <String, Map<String, FieldPolicy>>{},
  );

  final Set<String> permissions;
  final Map<String, DataScope> dataScopes;
  final Map<String, Map<String, FieldPolicy>> fieldPolicies;
  final int permissionVersion;

  bool can(String permission) => permissions.contains(permission);

  bool canAll(Iterable<String> required) =>
      required.every(permissions.contains);

  bool canAny(Iterable<String> required) => required.any(permissions.contains);

  DataScope? scopeFor(String resource) => dataScopes[resource];

  FieldPolicy fieldPolicy(String resource, String field) =>
      fieldPolicies[resource]?[field] ?? FieldPolicy.visible;

  factory CapabilitySet.fromJson(Map<String, dynamic> json) {
    final permissions = (json['permissions'] is List)
        ? (json['permissions'] as List)
              .map((item) => item?.toString() ?? '')
              .where((item) => item.isNotEmpty)
              .toSet()
        : <String>{};

    final rawScopes = json['data_scopes'];
    final scopes = <String, DataScope>{};
    if (rawScopes is Map) {
      rawScopes.forEach((key, value) {
        scopes[key.toString()] = DataScope.fromJson(value);
      });
    }

    final policies = <String, Map<String, FieldPolicy>>{};
    final rawPolicies = json['field_policies'];
    if (rawPolicies is Map) {
      rawPolicies.forEach((resource, fields) {
        if (fields is! Map) return;
        final parsed = <String, FieldPolicy>{};
        fields.forEach((field, policy) {
          final wire = policy is Map
              ? (policy['policy'] ?? policy['mode'])
              : policy;
          parsed[field.toString()] = FieldPolicy.fromWire(wire);
        });
        policies[resource.toString()] = parsed;
      });
    }

    final rawVersion = json['permission_version'];
    final version = rawVersion is num
        ? rawVersion.toInt()
        : int.tryParse(rawVersion?.toString() ?? '') ?? 0;

    return CapabilitySet(
      permissions: permissions,
      dataScopes: scopes,
      fieldPolicies: policies,
      permissionVersion: version,
    );
  }
}
