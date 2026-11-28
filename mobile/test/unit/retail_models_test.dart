import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/data/models/master_data.dart';
import 'package:stockforge_mobile/data/models/retail.dart';
import 'package:stockforge_mobile/features/retail/retail_cart.dart';

void main() {
  group('RetailPaymentMethods', () {
    test('labels every supported method', () {
      expect(RetailPaymentMethods.labelOf('CASH'), '现金');
      expect(RetailPaymentMethods.labelOf('WECHAT'), '微信');
      expect(RetailPaymentMethods.labelOf('ALIPAY'), '支付宝');
      expect(RetailPaymentMethods.labelOf('BANK'), '银行');
      expect(RetailPaymentMethods.labelOf('wechat'), '微信');
      expect(RetailPaymentMethods.labelOf(null), '未指定');
      expect(RetailPaymentMethods.labelOf('CHEQUE'), 'CHEQUE');
    });

    test('normalizes only supported wire values', () {
      expect(RetailPaymentMethods.normalize(' cash '), 'CASH');
      expect(RetailPaymentMethods.normalize('Alipay'), 'ALIPAY');
      expect(RetailPaymentMethods.normalize('CHEQUE'), '');
      expect(RetailPaymentMethods.normalize(''), '');
    });
  });

  group('RetailDailyClose', () {
    test('parses methods and totals with cash_expected', () {
      final report = RetailDailyClose.fromJson(<String, Object?>{
        'date': '2026-11-28',
        'methods': <Object?>[
          <String, Object?>{
            'payment_method': 'CASH',
            'sale_count': 3,
            'sales_amount': '1250.00',
            'return_count': 1,
            'return_amount': '15.50',
            'net_amount': '1234.50',
          },
          <String, Object?>{
            'payment_method': 'WECHAT',
            'sale_count': 2,
            'sales_amount': '88.00',
            'return_count': 0,
            'return_amount': '0',
            'net_amount': '88.00',
          },
        ],
        'totals': <String, Object?>{
          'sale_count': 5,
          'sales_amount': '1338.00',
          'return_count': 1,
          'return_amount': '15.50',
          'net_amount': '1322.50',
          'cash_expected': '1234.50',
        },
      });

      expect(report.date, '2026-11-28');
      expect(report.warehouseId, isNull);
      expect(report.methods, hasLength(2));
      expect(report.methods.first.label, '现金');
      expect(report.methods.first.saleCount, 3);
      expect(report.methods.first.netAmount, '1234.50');
      expect(report.methods.last.label, '微信');
      expect(report.totals.saleCount, 5);
      expect(report.totals.returnCount, 1);
      expect(report.totals.cashExpected, '1234.50');
      expect(report.totals.netAmount, '1322.50');
    });

    test('defaults missing totals and methods safely', () {
      final report = RetailDailyClose.fromJson(<String, Object?>{
        'date': '2026-11-28',
        'warehouse_id': '20',
      });

      expect(report.methods, isEmpty);
      expect(report.warehouseId, '20');
      expect(report.totals.cashExpected, '0');
      expect(report.totals.saleCount, 0);
    });
  });

  group('Retail cart totals', () {
    Product product({String? retailPrice = '3.50'}) {
      return Product(
        id: 'p1',
        code: 'SKU-1',
        name: '示例可乐',
        baseUnitId: 'u1',
        baseUnitName: '瓶',
        defaultSkuId: 's1',
        retailPrice: retailPrice,
      );
    }

    test('uses exact decimal strings for line amount and cart total', () {
      final line = RetailCartLine.fromProduct(product(), key: 'k1');
      expect(line.quantity, '1');
      expect(line.unitPrice, '3.5');
      expect(line.amount, '3.5');

      final three = line.copyWith(quantity: '3');
      expect(three.amount, '10.5');

      final other = RetailCartLine(
        key: 'k2',
        productId: 'p2',
        productCode: 'SKU-2',
        productName: '示例面包',
        quantity: '0.1',
        unitPrice: '0.2',
      );
      expect(other.amount, '0.02');
      expect(retailCartTotal(<RetailCartLine>[three, other]), '10.52');
    });

    test('ignores invalid line amounts instead of using doubles', () {
      final missingPrice = RetailCartLine.fromProduct(
        product(retailPrice: null),
        key: 'k1',
      );
      expect(missingPrice.unitPrice, '');
      expect(missingPrice.amount, '');
      expect(missingPrice.hasValidPrice, isFalse);
      expect(
        retailCartTotal(<RetailCartLine>[
          missingPrice,
          RetailCartLine(
            key: 'k2',
            productId: 'p2',
            productCode: 'SKU-2',
            productName: '正常商品',
            quantity: '2',
            unitPrice: '1.25',
          ),
        ]),
        '2.5',
      );
    });
  });
}
