import 'package:flutter/foundation.dart';

import '../../core/utils/decimal_math.dart';
import 'finance.dart';

/// Editable allocation row used by the payment editor and allocation picker.
///
/// [openDebt] is the bill's current open amount at pick time. The server
/// re-validates partner/family/open amount on create and again under lock on
/// approve, so these values are advisory UI limits only.
@immutable
class AllocationDraft {
  const AllocationDraft({
    required this.billId,
    required this.docNo,
    required this.openDebt,
    required this.amount,
    this.docType = '',
    this.docDate = '',
  });

  final String billId;
  final String docNo;
  final String openDebt;
  final String amount;
  final String docType;
  final String docDate;

  bool get hasPositiveAmount => DecimalMath.isPositive(amount);

  AllocationDraft copyWith({String? amount}) {
    return AllocationDraft(
      billId: billId,
      docNo: docNo,
      openDebt: openDebt,
      amount: amount ?? this.amount,
      docType: docType,
      docDate: docDate,
    );
  }

  Map<String, Object?> toJson() => <String, Object?>{
    'bill_id': billId,
    'amount': amount.trim(),
  };
}

/// Sums positive allocation amounts as a decimal string.
String allocatedTotal(Iterable<AllocationDraft> allocations) {
  return DecimalMath.sum(
    allocations
        .where((item) => item.hasPositiveAmount)
        .map((item) => item.amount),
  );
}

/// Payment amount minus allocated total, never assumed to be positive.
String remainingAmount(
  String? paymentAmount,
  Iterable<AllocationDraft> allocations,
) {
  if (!DecimalMath.isValid(paymentAmount)) return '';
  return DecimalMath.subtract(paymentAmount, allocatedTotal(allocations));
}

/// Validates the allocation set the same way the server does (docs/03 §6):
/// positive rows, no duplicate bills, per-bill open-debt cap, and the total not
/// exceeding the payment amount. Returns a user-facing message or null.
String? validateAllocationDrafts(
  String paymentAmount,
  List<AllocationDraft> allocations,
) {
  final seen = <String>{};
  for (final item in allocations) {
    if (!seen.add(item.billId)) {
      return '不能重复分摊同一张单据（${item.docNo}）';
    }
    if (!DecimalMath.isValid(item.amount) ||
        !DecimalMath.isPositive(item.amount)) {
      return '单据 ${item.docNo} 的分摊金额必须大于 0';
    }
    if (DecimalMath.isValid(item.openDebt)) {
      final compared = DecimalMath.compare(item.amount, item.openDebt);
      if (compared != null && compared > 0) {
        return '单据 ${item.docNo} 的分摊金额超过未结金额';
      }
    }
  }
  if (!DecimalMath.isValid(paymentAmount) ||
      !DecimalMath.isPositive(paymentAmount)) {
    return '请先输入有效的收款/付款金额';
  }
  final total = allocatedTotal(allocations);
  final compared = DecimalMath.compare(total, paymentAmount);
  if (compared != null && compared > 0) {
    return '分摊合计不能超过收款/付款金额';
  }
  return null;
}

/// Inclusive aging bucket defined by the server (`BucketForDays`): future or
/// same-day bills are 0-30, boundaries 30/60/90 stay in the lower bucket.
@immutable
class AgingBucketSpec {
  const AgingBucketSpec({
    required this.key,
    required this.label,
    required this.minDays,
    required this.maxDays,
  });

  final String key;
  final String label;
  final int minDays;
  final int? maxDays;

  static const List<AgingBucketSpec> buckets = <AgingBucketSpec>[
    AgingBucketSpec(
      key: 'bucket_0_30',
      label: '0-30天',
      minDays: 0,
      maxDays: 30,
    ),
    AgingBucketSpec(
      key: 'bucket_31_60',
      label: '31-60天',
      minDays: 31,
      maxDays: 60,
    ),
    AgingBucketSpec(
      key: 'bucket_61_90',
      label: '61-90天',
      minDays: 61,
      maxDays: 90,
    ),
    AgingBucketSpec(
      key: 'bucket_over_90',
      label: '90天以上',
      minDays: 91,
      maxDays: null,
    ),
  ];

  static AgingBucketSpec forDays(int days) {
    return buckets.firstWhere(
      (bucket) =>
          days >= bucket.minDays &&
          (bucket.maxDays == null || days <= bucket.maxDays!),
      orElse: () => days < 0 ? buckets.first : buckets.last,
    );
  }
}

/// Bucket rows in display order with the raw amount string from the server.
List<({String key, String label, String? amount})> agingBucketRows(
  FinanceAgingBuckets buckets,
) {
  return <({String key, String label, String? amount})>[
    (
      key: AgingBucketSpec.buckets[0].key,
      label: AgingBucketSpec.buckets[0].label,
      amount: buckets.bucket0To30,
    ),
    (
      key: AgingBucketSpec.buckets[1].key,
      label: AgingBucketSpec.buckets[1].label,
      amount: buckets.bucket31To60,
    ),
    (
      key: AgingBucketSpec.buckets[2].key,
      label: AgingBucketSpec.buckets[2].label,
      amount: buckets.bucket61To90,
    ),
    (
      key: AgingBucketSpec.buckets[3].key,
      label: AgingBucketSpec.buckets[3].label,
      amount: buckets.bucketOver90,
    ),
  ];
}
