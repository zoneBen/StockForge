import 'json_utils.dart';

abstract final class AccountAdjustmentStatus {
  static const String approved = 'APPROVED';
  static const String reversed = 'REVERSED';

  static String label(String status) => switch (status) {
    approved => '已生效',
    reversed => '已冲正',
    _ => status,
  };
}

/// One immutable signed balance correction.
class AccountAdjustment {
  const AccountAdjustment({
    required this.id,
    required this.docNo,
    required this.accountId,
    required this.accountName,
    required this.amount,
    required this.direction,
    required this.balanceBefore,
    required this.balanceAfter,
    required this.reason,
    required this.status,
    required this.reversesId,
    required this.reversedBy,
    required this.createdBy,
    required this.createdAt,
  });

  final String id;
  final String docNo;
  final String accountId;
  final String accountName;
  final String amount;
  final String direction; // IN / OUT
  final String balanceBefore;
  final String balanceAfter;
  final String reason;
  final String status;
  final String? reversesId;
  final String? reversedBy;
  final String createdBy;
  final String createdAt;

  bool get isIn => direction == 'IN';
  bool get isReversed => status == AccountAdjustmentStatus.reversed;
  bool get isReversal => reversesId != null;
  String get statusLabel => AccountAdjustmentStatus.label(status);

  factory AccountAdjustment.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return AccountAdjustment(
      id: asJsonString(map['id']),
      docNo: asJsonString(map['doc_no']),
      accountId: asJsonString(map['account_id']),
      accountName: asJsonString(map['account_name']),
      amount: asJsonString(map['amount']),
      direction: asJsonString(map['direction'], fallback: 'IN'),
      balanceBefore: asJsonString(map['balance_before']),
      balanceAfter: asJsonString(map['balance_after']),
      reason: asJsonString(map['reason']),
      status: asJsonString(map['status']),
      reversesId: asJsonStringOrNull(map['reverses_id']),
      reversedBy: asJsonStringOrNull(map['reversed_by']),
      createdBy: asJsonString(map['created_by']),
      createdAt: asJsonString(map['created_at']),
    );
  }
}
