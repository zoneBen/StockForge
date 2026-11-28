import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/data/models/finance.dart';

void main() {
  group('Finance model parsing', () {
    test('parses an account and keeps masked balance null', () {
      final account = FinanceAccount.fromJson(<String, Object?>{
        'id': '2126465147810615296',
        'name': '现金账户',
        'account_type': 'CASH',
        'initial_amount': '1000.0000',
        'balance': null,
        'enabled': true,
      });

      expect(account.id, '2126465147810615296');
      expect(account.accountType, FinanceAccountTypes.cash);
      expect(account.typeLabel, '现金');
      expect(account.initialAmount, '1000.0000');
      expect(account.balance, isNull);
      expect(account.enabled, isTrue);
    });

    test('parses a payment summary with refs and nullable amount', () {
      final payment = FinancePaymentSummary.fromJson(<String, Object?>{
        'id': '2126465148263600128',
        'doc_no': 'SK-202611-00002',
        'payment_type': 'RECEIPT',
        'partner': <String, Object?>{'id': '3001', 'name': '示例客户'},
        'account': <String, Object?>{'id': '1001', 'name': '现金账户'},
        'target_account': null,
        'amount': null,
        'doc_date': '2026-11-28',
        'status': 'DRAFT',
        'created_by': '1',
        'approved_by': null,
        'approved_at': null,
        'created_at': '2026-11-27T23:56:13Z',
        'version': 2,
      });

      expect(payment.paymentType, FinanceTypes.receipt);
      expect(payment.typeLabel, '收款');
      expect(payment.statusLabel, '草稿');
      expect(payment.partner?.name, '示例客户');
      expect(payment.account?.name, '现金账户');
      expect(payment.targetAccount, isNull);
      expect(payment.amount, isNull);
      expect(payment.version, 2);
    });

    test('parses a transfer detail and its allocations', () {
      final detail = FinancePaymentDetail.fromJson(<String, Object?>{
        'id': '2002',
        'doc_no': 'ZZ-202611-00002',
        'payment_type': 'TRANSFER_FUND',
        'partner': null,
        'account': <String, Object?>{'id': '1001', 'name': '现金账户'},
        'target_account': <String, Object?>{'id': '1002', 'name': '银行账户'},
        'amount': '100.0000',
        'doc_date': '2026-11-28',
        'status': 'APPROVED',
        'remark': '',
        'created_by': '1',
        'approved_by': '1',
        'approved_at': '2026-11-27T23:56:13Z',
        'created_at': '2026-11-27T23:56:13Z',
        'version': 1,
        'allocations': <Object?>[
          <String, Object?>{
            'id': '4001',
            'bill_id': '5001',
            'bill_doc_no': 'XSCK-202611-00001',
            'bill_doc_type': 'SALES_DELIVERY',
            'bill_date': '2026-11-20',
            'bill_total': '120.0000',
            'bill_paid': '40.0000',
            'bill_open_debt': '80.0000',
            'amount': '40.0000',
          },
        ],
      });

      expect(detail.isTransfer, isTrue);
      expect(detail.docNo, 'ZZ-202611-00002');
      expect(detail.targetAccount?.name, '银行账户');
      expect(detail.allocations, hasLength(1));
      expect(detail.allocations.first.billId, '5001');
      expect(detail.allocations.first.billOpenDebt, '80.0000');
      expect(detail.allocations.first.amount, '40.0000');
    });

    test('parses AR/AP rows, totals and aging buckets', () {
      final page = FinanceArapPage.fromJson(<String, Object?>{
        'rows': <Object?>[
          <String, Object?>{
            'id': '5001',
            'doc_no': 'XSCK-202611-00034',
            'doc_type': 'SALES_DELIVERY',
            'doc_date': '2026-11-28',
            'partner': <String, Object?>{'id': '3001', 'name': '示例客户'},
            'total_amount': '120.0000',
            'paid_amount': '40.0000',
            'open_debt': '80.0000',
            'due_date': '2026-12-28',
            'status': 'APPROVED',
          },
        ],
        'totals': <String, Object?>{
          'total_amount': '120.0000',
          'paid_amount': '40.0000',
          'open_debt': '80.0000',
        },
      });

      expect(page.rows.single.docType, 'SALES_DELIVERY');
      expect(page.rows.single.typeLabel, '销售出库');
      expect(page.rows.single.dueDate, '2026-12-28');
      expect(page.totals.openDebt, '80.0000');

      final aging = FinanceAgingResult.fromJson(<String, Object?>{
        'as_of': '2026-11-28',
        'type': 'AR',
        'partners': <Object?>[
          <String, Object?>{
            'partner': <String, Object?>{'id': '3001', 'name': '示例客户'},
            'buckets': <String, Object?>{
              'bucket_0_30': '80.0000',
              'bucket_31_60': '0.0000',
              'bucket_61_90': '0.0000',
              'bucket_over_90': '0.0000',
              'total': '80.0000',
            },
          },
        ],
        'totals': <String, Object?>{
          'bucket_0_30': '80.0000',
          'bucket_31_60': '0.0000',
          'bucket_61_90': '0.0000',
          'bucket_over_90': '0.0000',
          'total': '80.0000',
        },
      });

      expect(aging.partners.single.partner?.name, '示例客户');
      expect(aging.partners.single.buckets.bucket0To30, '80.0000');
      expect(aging.totals.total, '80.0000');
    });

    test('maps bill doc types to AR/AP families', () {
      expect(financeFamilyForDocType('SALES_DELIVERY'), FinanceFamilies.ar);
      expect(financeFamilyForDocType('SALES_RETURN'), FinanceFamilies.ar);
      expect(financeFamilyForDocType('RETAIL_SALE'), FinanceFamilies.ar);
      expect(financeFamilyForDocType('PURCHASE_RECEIPT'), FinanceFamilies.ap);
      expect(financeFamilyForDocType('PURCHASE_RETURN'), FinanceFamilies.ap);
      expect(financeFamilyForDocType('UNKNOWN'), isNull);
      expect(FinanceTypes.familyForPayment(FinanceTypes.receipt), 'AR');
      expect(FinanceTypes.familyForPayment(FinanceTypes.payment), 'AP');
      expect(FinanceTypes.familyForPayment(FinanceTypes.transfer), isNull);
    });
  });
}
