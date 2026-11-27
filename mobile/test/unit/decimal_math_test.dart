import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/utils/decimal_math.dart';

void main() {
  group('DecimalMath.add', () {
    test('adds decimals without floating point drift', () {
      expect(DecimalMath.add('0.1', '0.2'), '0.3');
      expect(DecimalMath.add('1.5', '2.25'), '3.75');
      expect(DecimalMath.add('-2.5', '1'), '-1.5');
    });

    test('treats null and blank as zero', () {
      expect(DecimalMath.add(null, '2.50'), '2.5');
      expect(DecimalMath.add('', ''), '0');
    });
  });

  group('DecimalMath.sum', () {
    test('aligns different scales and ignores invalid values', () {
      expect(
        DecimalMath.sum(<String?>['1', '2.5', null, 'abc', '0.25']),
        '3.75',
      );
      expect(DecimalMath.sum(<String?>[]), '0');
    });

    test('sums line amounts', () {
      expect(DecimalMath.sum(<String?>['12.30', '7.50']), '19.8');
    });
  });

  group('DecimalMath.multiply', () {
    test('multiplies quantity by unit price', () {
      expect(DecimalMath.multiply('2', '3.50'), '7');
      expect(DecimalMath.multiply('1.250', '4.00'), '5');
      expect(DecimalMath.multiply('-2', '3'), '-6');
    });

    test('returns empty on invalid input', () {
      expect(DecimalMath.multiply('', '3'), '');
      expect(DecimalMath.multiply('x', '3'), '');
    });
  });

  group('DecimalMath.normalize', () {
    test('removes redundant zeros', () {
      expect(DecimalMath.normalize('7.5000'), '7.5');
      expect(DecimalMath.normalize('001.250'), '1.25');
      expect(DecimalMath.normalize('-0.000'), '0');
    });
  });

  group('DecimalMath predicates', () {
    test('detects positivity, negativity and validity', () {
      expect(DecimalMath.isPositive('0.000001'), isTrue);
      expect(DecimalMath.isPositive('0'), isFalse);
      expect(DecimalMath.isNegative('-1'), isTrue);
      expect(DecimalMath.isNegative('0'), isFalse);
      expect(DecimalMath.isValid('12.34'), isTrue);
      expect(DecimalMath.isValid('12,34'), isFalse);
    });
  });
}
