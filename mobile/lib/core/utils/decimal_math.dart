/// Exact decimal-string arithmetic for totals and line amounts.
///
/// The API sends amounts as decimal strings. Using [double] would introduce
/// rounding drift; all operations below use [BigInt] with an explicit scale.
abstract final class DecimalMath {
  static final RegExp _pattern = RegExp(r'^[+-]?\d+(?:\.\d+)?$');

  static String add(String? a, String? b) => sum(<String?>[a, b]);

  /// Sums valid decimal strings, ignoring null/blank/invalid values.
  static String sum(Iterable<String?> values) {
    final parsed = <({BigInt units, int scale})>[];
    for (final raw in values) {
      final value = _parse(raw);
      if (value != null) parsed.add(value);
    }
    if (parsed.isEmpty) return '0';

    final scale = parsed
        .map((item) => item.scale)
        .reduce((a, b) => a > b ? a : b);
    var total = BigInt.zero;
    for (final item in parsed) {
      total += item.units * _pow10(scale - item.scale);
    }
    return _format(total, scale);
  }

  /// Multiplies two decimal strings. Returns an empty string when either
  /// operand is invalid so the UI can surface the raw value instead of zero.
  static String multiply(String? a, String? b) {
    final left = _parse(a);
    final right = _parse(b);
    if (left == null || right == null) return '';
    return _format(left.units * right.units, left.scale + right.scale);
  }

  /// Returns true only when [raw] is a valid decimal greater than zero.
  static bool isPositive(String? raw) {
    final value = _parse(raw);
    return value != null && value.units > BigInt.zero;
  }

  static bool isZero(String? raw) {
    final value = _parse(raw);
    return value != null && value.units == BigInt.zero;
  }

  static bool isNegative(String? raw) {
    final value = _parse(raw);
    return value != null && value.units < BigInt.zero;
  }

  static bool isValid(String? raw) => _parse(raw) != null;

  /// Canonical form: no redundant leading/trailing zeros (e.g. `"7.50"` → `"7.5"`).
  static String normalize(String? raw) {
    final value = _parse(raw);
    if (value == null) return raw?.trim() ?? '';
    return _format(value.units, value.scale);
  }

  static ({BigInt units, int scale})? _parse(String? raw) {
    final text = raw?.trim() ?? '';
    if (text.isEmpty || !_pattern.hasMatch(text)) return null;
    final negative = text.startsWith('-');
    final unsigned = (text.startsWith('-') || text.startsWith('+'))
        ? text.substring(1)
        : text;
    final dot = unsigned.indexOf('.');
    final integerPart = dot == -1 ? unsigned : unsigned.substring(0, dot);
    final fractionPart = dot == -1 ? '' : unsigned.substring(dot + 1);
    final digits = '$integerPart$fractionPart';
    var units = BigInt.parse(digits);
    if (negative && units != BigInt.zero) units = -units;
    return (units: units, scale: fractionPart.length);
  }

  static BigInt _pow10(int exponent) {
    var result = BigInt.one;
    for (var index = 0; index < exponent; index++) {
      result *= BigInt.from(10);
    }
    return result;
  }

  static String _format(BigInt units, int scale) {
    final negative = units.isNegative;
    var digits = units.abs().toString();
    if (scale <= 0) {
      return negative && units != BigInt.zero ? '-$digits' : digits;
    }
    if (digits.length <= scale) {
      digits = digits.padLeft(scale + 1, '0');
    }
    final cut = digits.length - scale;
    final integerPart = digits.substring(0, cut);
    var fractionPart = digits.substring(cut);
    fractionPart = fractionPart.replaceFirst(RegExp(r'0+$'), '');
    final sign = negative && units != BigInt.zero ? '-' : '';
    return fractionPart.isEmpty
        ? '$sign$integerPart'
        : '$sign$integerPart.$fractionPart';
  }
}
