import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../data/models/capabilities.dart';
import '../../core/permissions/capabilities.dart';
import 'session_controller.dart';

/// The current capability set, exposed separately so widgets and tests can
/// observe or override permissions without rewriting login/session internals.
final capabilitiesProvider = Provider<Capabilities?>((ref) {
  return ref.watch(sessionControllerProvider).capabilities;
});

/// Convenience `can()` over [capabilitiesProvider].
final canProvider = Provider.family<bool, String>((ref, permission) {
  return ref.watch(capabilitiesProvider)?.can(permission) ?? false;
});

/// Field policy lookup with a visible default when no capability is loaded.
FieldPolicy fieldPolicyOf(
  Capabilities? capabilities,
  String resource,
  String field,
) {
  return capabilities?.fieldPolicy(resource, field) ?? FieldPolicy.visible;
}
