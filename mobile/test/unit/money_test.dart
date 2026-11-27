import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/utils/money.dart';

void main() {
  group('Money.format', () {
    test('pads fraction digits and groups thousands', () {
      expect(Money.format('1234.5'), '1,234.50');
      expect(Money.format('1234567.891'), '1,234,567.89');
      expect(Money.format('0'), '0.00');
    });

    test('treats null and blank as zero', () {
      expect(Money.format(null), '0.00');
      expect(Money.format('  '), '0.00');
    });

    test('rounds half up using decimal strings', () {
      expect(Money.format('0.005'), '0.01');
      expect(Money.format('-12.345'), '-12.35');
      expect(Money.format('9.999'), '10.00');
    });

    test('does not show a negative sign for rounded zero', () {
      expect(Money.format('-0.001'), '0.00');
    });

    test('returns invalid input unchanged', () {
      expect(Money.format('abc'), 'abc');
      expect(Money.format('12,34'), '12,34');
    });

    test('supports custom separators and symbol', () {
      expect(
        Money.format('1234.5', groupSeparator: ' ', decimalSeparator: ','),
        '1 234,50',
      );
      expect(Money.formatWithSymbol('99.9'), '¥99.90');
    });
  });

  group('Money.formatQuantity', () {
    test('trims trailing zeros', () {
      expect(Money.formatQuantity('12.5000'), '12.5');
      expect(Money.formatQuantity('12.000'), '12');
      expect(Money.formatQuantity('0.0004'), '0');
    });

    test('rounds to requested precision', () {
      expect(Money.formatQuantity('1234.5678'), '1,234.568');
    });
  });

  group('Money.mask', () {
    test('returns the placeholder regardless of input', () {
      expect(Money.mask('1234.50'), '••••');
      expect(Money.mask(null), '••••');
      expect(Money.mask('1', placeholder: '***'), '***');
    });
  });
}
