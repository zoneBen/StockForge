import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/features/notifications/notification_link.dart';

import '../support/fixtures.dart';

void main() {
  final allPermissions = fixtureCapabilities(
    permissions: <String>{
      Perm.notificationView,
      Perm.productView,
      Perm.financePaymentView,
      Perm.financeARAPView,
    },
  );

  group('notificationRouteFor', () {
    test('maps product links to the product detail route', () {
      expect(
        notificationRouteFor('/masterdata/products/42', allPermissions),
        '/products/42',
      );
    });

    test('maps payment links to the payment editor', () {
      expect(
        notificationRouteFor('/finance/payments/7', allPermissions),
        '/finance/payments/7/edit',
      );
    });

    test('maps partner statements to the statement list', () {
      expect(
        notificationRouteFor('/finance/partner-statements/9', allPermissions),
        '/finance/partner-statements',
      );
    });

    test('falls back to the documents hub for document links', () {
      expect(
        notificationRouteFor('/documents/100', allPermissions),
        '/documents',
      );
    });

    test('ignores links whose destination permission is missing', () {
      final noProduct = fixtureCapabilities(
        permissions: <String>{Perm.notificationView},
      );
      expect(
        notificationRouteFor('/masterdata/products/42', noProduct),
        isNull,
      );
      expect(notificationRouteFor('/finance/payments/7', noProduct), isNull);
      expect(
        notificationRouteFor('/finance/partner-statements/9', noProduct),
        isNull,
      );
    });

    test('ignores absolute, empty and unknown links', () {
      expect(
        notificationRouteFor(
          'https://evil.example/documents/1',
          allPermissions,
        ),
        isNull,
      );
      expect(
        notificationRouteFor('javascript:alert(1)', allPermissions),
        isNull,
      );
      expect(notificationRouteFor('/unknown/path', allPermissions), isNull);
      expect(notificationRouteFor('', allPermissions), isNull);
      expect(notificationRouteFor(null, allPermissions), isNull);
    });
  });
}
