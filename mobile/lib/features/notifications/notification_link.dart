import '../../core/permissions/permissions.dart';
import '../../data/models/capabilities.dart';

/// Maps a server notification deep link to a mobile route.
///
/// Only known, same-app paths are accepted; unknown links and absolute URLs
/// (including cross-origin or `javascript:`) are ignored. Permission checks
/// keep a link from opening a screen the account cannot view.
String? notificationRouteFor(String? link, Capabilities? capabilities) {
  final raw = link?.trim();
  if (raw == null || raw.isEmpty) return null;

  final uri = Uri.tryParse(raw);
  if (uri == null || uri.hasScheme || uri.host.isNotEmpty) return null;

  final segments = uri.path
      .split('/')
      .where((segment) => segment.isNotEmpty)
      .toList(growable: false);
  if (segments.isEmpty) return null;

  // /masterdata/products/{id} -> product detail.
  if (segments.length >= 3 &&
      segments[0] == 'masterdata' &&
      segments[1] == 'products') {
    if (!_can(capabilities, Perm.productView)) return null;
    return '/products/${Uri.encodeComponent(segments[2])}';
  }

  // /finance/payments/{id} -> payment editor (mobile has no read-only page).
  if (segments.length >= 3 &&
      segments[0] == 'finance' &&
      segments[1] == 'payments') {
    if (!_can(capabilities, Perm.financePaymentView)) return null;
    return '/finance/payments/${Uri.encodeComponent(segments[2])}/edit';
  }

  // /finance/partner-statements/{id} -> statement list; the mobile client
  // does not have a per-statement detail route.
  if (segments.length >= 2 &&
      segments[0] == 'finance' &&
      segments[1] == 'partner-statements') {
    if (!_can(capabilities, Perm.financeARAPView)) return null;
    return '/finance/partner-statements';
  }

  // /documents/{id} needs a document type that the link does not carry, so
  // fall back to the documents hub instead of guessing.
  if (segments.length >= 2 && segments[0] == 'documents') {
    return '/documents';
  }

  return null;
}

bool _can(Capabilities? capabilities, String permission) {
  if (capabilities == null) return false;
  return capabilities.can(permission);
}
