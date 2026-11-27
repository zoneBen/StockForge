import 'json_utils.dart';

/// One metadata-driven field (header, line, or custom).
class DocumentField {
  const DocumentField({
    required this.key,
    required this.label,
    required this.type,
    this.required = false,
    this.fieldPolicy,
    this.computed,
    this.dependsOn,
    this.visibleWhen,
    this.partnerType,
    this.maxLength,
    this.min,
    this.options = const <String>[],
  });

  final String key;
  final String label;
  final String type;
  final bool required;
  final String? fieldPolicy;
  final String? computed;
  final String? dependsOn;
  final String? visibleWhen;
  final String? partnerType;
  final int? maxLength;
  final String? min;
  final List<String> options;

  bool get isSensitive => fieldPolicy != null && fieldPolicy!.isNotEmpty;

  factory DocumentField.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return DocumentField(
      key: asJsonString(map['key']),
      label: asJsonString(map['label'], fallback: asJsonString(map['key'])),
      type: asJsonString(map['type'], fallback: 'text'),
      required: asJsonBool(map['required']),
      fieldPolicy: asJsonStringOrNull(map['field_policy']),
      computed: asJsonStringOrNull(map['computed']),
      dependsOn: asJsonStringOrNull(map['depends_on']),
      visibleWhen: asJsonStringOrNull(map['visible_when']),
      partnerType: asJsonStringOrNull(map['partner_type']),
      maxLength: asJsonIntOrNull(map['max_length']),
      min: asJsonStringOrNull(map['min']),
      options: List<String>.unmodifiable(asJsonStringList(map['options'])),
    );
  }
}

/// `GET /api/v1/meta/document-types/{doc_type}` payload.
///
/// Fields are rendered from this definition; the client never hardcodes
/// per-document-type form fields.
class DocumentType {
  const DocumentType({
    required this.schemaVersion,
    required this.docType,
    required this.name,
    this.inventoryEffect,
    this.permissions = const <String, String>{},
    this.headerFields = const <DocumentField>[],
    this.lineFields = const <DocumentField>[],
    this.customFields = const <DocumentField>[],
    this.actions = const <String>[],
    this.defaults = const <String, Object?>{},
    this.printTemplateDocType,
  });

  final int schemaVersion;
  final String docType;
  final String name;
  final String? inventoryEffect;
  final Map<String, String> permissions;
  final List<DocumentField> headerFields;
  final List<DocumentField> lineFields;
  final List<DocumentField> customFields;
  final List<String> actions;
  final Map<String, Object?> defaults;
  final String? printTemplateDocType;

  factory DocumentType.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    final rawPermissions = asJsonMap(map['permissions']);
    final permissions = <String, String>{};
    if (rawPermissions != null) {
      rawPermissions.forEach((key, value) {
        permissions[key] = asJsonString(value);
      });
    }
    final rawDefaults = asJsonMap(map['defaults']);
    return DocumentType(
      schemaVersion: asJsonInt(map['schema_version'], fallback: 1),
      docType: asJsonString(map['doc_type']),
      name: asJsonString(map['name'], fallback: asJsonString(map['doc_type'])),
      inventoryEffect: asJsonStringOrNull(map['inventory_effect']),
      permissions: Map<String, String>.unmodifiable(permissions),
      headerFields: _fields(map['header_fields']),
      lineFields: _fields(map['line_fields']),
      customFields: _fields(map['custom_fields']),
      actions: List<String>.unmodifiable(asJsonStringList(map['actions'])),
      defaults: Map<String, Object?>.unmodifiable(
        rawDefaults ?? const <String, Object?>{},
      ),
      printTemplateDocType: asJsonStringOrNull(
        asJsonMap(map['print'])?['template_doc_type'],
      ),
    );
  }

  static List<DocumentField> _fields(Object? raw) {
    return List<DocumentField>.unmodifiable(
      asJsonList(raw).map(DocumentField.fromJson),
    );
  }
}
