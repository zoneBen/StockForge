/// Date helpers for business dates (`YYYY-MM-DD`) and ISO timestamps.
abstract final class DateFmt {
  static String formatDocDate(DateTime date) {
    final month = date.month.toString().padLeft(2, '0');
    final day = date.day.toString().padLeft(2, '0');
    return '${date.year}-$month-$day';
  }

  static DateTime parseDocDate(String? raw) {
    if (raw != null) {
      final parsed = DateTime.tryParse(raw.trim());
      if (parsed != null) {
        return DateTime(parsed.year, parsed.month, parsed.day);
      }
    }
    final now = DateTime.now();
    return DateTime(now.year, now.month, now.day);
  }

  /// Compact local display for ledger timestamps, e.g. `11-27 14:28`.
  static String formatDateTimeShort(String? raw) {
    final parsed = DateTime.tryParse(raw?.trim() ?? '');
    if (parsed == null) return raw?.trim() ?? '';
    final local = parsed.toLocal();
    String two(int value) => value.toString().padLeft(2, '0');
    return '${two(local.month)}-${two(local.day)} '
        '${two(local.hour)}:${two(local.minute)}';
  }
}
