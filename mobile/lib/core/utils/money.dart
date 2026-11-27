/// Decimal-string money helpers. No floating point arithmetic is used, so
/// values coming from the API (`"1234.5000"`) are formatted exactly.
abstract final class Money {
  static const String defaultMask = '••••';

  static final RegExp _decimalPattern = RegExp(r'^[+-]?\d+(?:\.\d+)?$');
  static final RegExp _leadingZeros = RegExp(r'^0+(?=\d)');
  static final RegExp _trailingZeros = RegExp(r'0+$');

  /// Formats [raw] with grouping, fixed fraction digits, and half-up rounding.
  ///
  /// Invalid input is returned trimmed as-is so server anomalies stay visible
  /// instead of silently becoming zero.
  static String format(
    String? raw, {
    int fractionDigits = 2,
    bool trimTrailingZeros = false,
    String groupSeparator = ',',
    String decimalSeparator = '.',
  }) {
    final digits = fractionDigits < 0 ? 0 : fractionDigits;
    final value = raw?.trim() ?? '';
    if (value.isEmpty) {
      return _assemble(
        '0',
        _zeros(digits),
        trimTrailingZeros: trimTrailingZeros,
        groupSeparator: groupSeparator,
        decimalSeparator: decimalSeparator,
        negative: false,
      );
    }
    if (!_decimalPattern.hasMatch(value)) return value;

    final negative = value.startsWith('-');
    final unsigned = value.startsWith('+') || value.startsWith('-')
        ? value.substring(1)
        : value;
    final dot = unsigned.indexOf('.');
    final integerText = dot == -1 ? unsigned : unsigned.substring(0, dot);
    final fractionText = dot == -1 ? '' : unsigned.substring(dot + 1);

    final parts = _round(integerText, fractionText, digits);
    final isZero =
        parts.integerDigits == '0' &&
        !parts.fractionDigits.contains(RegExp('[1-9]'));

    return _assemble(
      parts.integerDigits,
      parts.fractionDigits,
      trimTrailingZeros: trimTrailingZeros,
      groupSeparator: groupSeparator,
      decimalSeparator: decimalSeparator,
      negative: negative && !isZero,
    );
  }

  /// Quantity formatting: up to [fractionDigits] decimals, trailing zeros
  /// removed.
  static String formatQuantity(String? raw, {int fractionDigits = 3}) {
    return format(raw, fractionDigits: fractionDigits, trimTrailingZeros: true);
  }

  static String formatWithSymbol(
    String? raw, {
    String symbol = '¥',
    int fractionDigits = 2,
  }) {
    return '$symbol${format(raw, fractionDigits: fractionDigits)}';
  }

  /// Placeholder for values the current user may not see.
  static String mask(String? raw, {String placeholder = defaultMask}) {
    return placeholder;
  }

  static String _assemble(
    String integerDigits,
    String fractionDigits, {
    required bool trimTrailingZeros,
    required String groupSeparator,
    required String decimalSeparator,
    required bool negative,
  }) {
    var fraction = fractionDigits;
    if (trimTrailingZeros) {
      fraction = fraction.replaceFirst(_trailingZeros, '');
    }
    final grouped = _groupThousands(integerDigits, groupSeparator);
    final sign = negative ? '-' : '';
    return fraction.isEmpty
        ? '$sign$grouped'
        : '$sign$grouped$decimalSeparator$fraction';
  }

  static ({String integerDigits, String fractionDigits}) _round(
    String integerText,
    String fractionText,
    int digits,
  ) {
    var integerDigits = integerText.replaceFirst(_leadingZeros, '');
    if (integerDigits.isEmpty) integerDigits = '0';

    var fractionDigits = fractionText.length <= digits
        ? fractionText.padRight(digits, '0')
        : fractionText.substring(0, digits);

    if (fractionText.length > digits) {
      final nextDigit = fractionText.codeUnitAt(digits);
      if (nextDigit >= 0x35) {
        final combined = _increment(integerDigits + fractionDigits);
        final split = combined.length - digits;
        integerDigits = combined.substring(0, split);
        fractionDigits = combined.substring(split);
      }
    }

    return (integerDigits: integerDigits, fractionDigits: fractionDigits);
  }

  static String _increment(String digits) {
    final buffer = StringBuffer();
    var carry = 1;
    for (var index = digits.length - 1; index >= 0; index--) {
      final value = digits.codeUnitAt(index) - 0x30 + carry;
      buffer.writeCharCode(0x30 + (value % 10));
      carry = value >= 10 ? 1 : 0;
    }
    if (carry > 0) buffer.writeCharCode(0x31);
    return buffer.toString().split('').reversed.join();
  }

  static String _groupThousands(String digits, String separator) {
    if (separator.isEmpty || digits.length <= 3) return digits;
    final buffer = StringBuffer();
    var count = 0;
    for (var index = digits.length - 1; index >= 0; index--) {
      buffer.write(digits[index]);
      count++;
      if (count % 3 == 0 && index > 0) buffer.write(separator);
    }
    return buffer.toString().split('').reversed.join();
  }

  static String _zeros(int count) => List<String>.filled(count, '0').join();
}
