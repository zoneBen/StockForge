import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/data/models/finance.dart';
import 'package:stockforge_mobile/data/models/finance_allocation.dart';

void main() {
  AllocationDraft draft(
    String billId,
    String amount, {
    String openDebt = '100.0000',
    String docNo = 'BILL-1',
  }) {
    return AllocationDraft(
      billId: billId,
      docNo: docNo,
      openDebt: openDebt,
      amount: amount,
    );
  }

  group('allocation math', () {
    test('sums positive rows as exact decimal strings', () {
      final allocations = <AllocationDraft>[
        draft('1', '10.10'),
        draft('2', '20.20'),
        draft('3', '0'),
        draft('4', ''),
      ];
      expect(allocatedTotal(allocations), '30.3');
      expect(remainingAmount('100', allocations), '69.7');
    });

    test('remaining is empty when the payment amount is invalid', () {
      expect(remainingAmount('', <AllocationDraft>[]), '');
      expect(remainingAmount('abc', <AllocationDraft>[]), '');
    });

    test('accepts a partial allocation below the payment amount', () {
      expect(
        validateAllocationDrafts('60', <AllocationDraft>[
          draft('1', '40', openDebt: '80'),
        ]),
        isNull,
      );
    });

    test('rejects allocations above the payment amount', () {
      expect(
        validateAllocationDrafts('30', <AllocationDraft>[
          draft('1', '20'),
          draft('2', '20'),
        ]),
        contains('不能超过'),
      );
    });

    test('rejects an allocation above the bill open debt', () {
      expect(
        validateAllocationDrafts('100', <AllocationDraft>[
          draft('1', '90', openDebt: '80'),
        ]),
        contains('超过未结金额'),
      );
    });

    test('rejects duplicate bills and non-positive rows', () {
      expect(
        validateAllocationDrafts('100', <AllocationDraft>[
          draft('1', '10'),
          draft('1', '10'),
        ]),
        contains('重复'),
      );
      expect(
        validateAllocationDrafts('100', <AllocationDraft>[draft('1', '0')]),
        contains('必须大于 0'),
      );
    });

    test('drafts serialize only bill_id and amount', () {
      expect(draft('9', '12.50').toJson(), <String, Object?>{
        'bill_id': '9',
        'amount': '12.50',
      });
    });
  });

  group('aging labels', () {
    test('maps day boundaries to the server buckets', () {
      expect(AgingBucketSpec.forDays(0).label, '0-30天');
      expect(AgingBucketSpec.forDays(30).label, '0-30天');
      expect(AgingBucketSpec.forDays(31).label, '31-60天');
      expect(AgingBucketSpec.forDays(60).label, '31-60天');
      expect(AgingBucketSpec.forDays(61).label, '61-90天');
      expect(AgingBucketSpec.forDays(90).label, '61-90天');
      expect(AgingBucketSpec.forDays(91).label, '90天以上');
      expect(AgingBucketSpec.forDays(365).label, '90天以上');
    });

    test('returns bucket rows in display order', () {
      final buckets = FinanceAgingBuckets(
        bucket0To30: '1',
        bucket31To60: '2',
        bucket61To90: '3',
        bucketOver90: '4',
        total: '10',
      );
      final rows = agingBucketRows(buckets);
      expect(rows.map((row) => row.label).toList(), <String>[
        '0-30天',
        '31-60天',
        '61-90天',
        '90天以上',
      ]);
      expect(rows.map((row) => row.amount).toList(), <String?>[
        '1',
        '2',
        '3',
        '4',
      ]);
    });
  });
}
