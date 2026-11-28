import 'json_utils.dart';

/// Retail counter payment methods accepted by the server
/// (`CASH / WECHAT / ALIPAY / BANK`).
abstract final class RetailPaymentMethods {
  static const String cash = 'CASH';
  static const String wechat = 'WECHAT';
  static const String alipay = 'ALIPAY';
  static const String bank = 'BANK';

  static const List<String> all = <String>[cash, wechat, alipay, bank];

  static String labelOf(String? method) {
    return switch ((method ?? '').trim().toUpperCase()) {
      cash => '现金',
      wechat => '微信',
      alipay => '支付宝',
      bank => '银行',
      '' => '未指定',
      final other => other,
    };
  }

  /// Normalises a wire value, returning empty when unsupported.
  static String normalize(String? method) {
    final value = (method ?? '').trim().toUpperCase();
    return all.contains(value) ? value : '';
  }
}

/// One payment-method bucket of `GET /api/v1/retail/daily-close`.
class RetailPaymentMethodTotal {
  const RetailPaymentMethodTotal({
    required this.paymentMethod,
    required this.saleCount,
    required this.salesAmount,
    required this.returnCount,
    required this.returnAmount,
    required this.netAmount,
  });

  final String paymentMethod;
  final int saleCount;
  final String salesAmount;
  final int returnCount;
  final String returnAmount;
  final String netAmount;

  String get label => RetailPaymentMethods.labelOf(paymentMethod);

  factory RetailPaymentMethodTotal.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return RetailPaymentMethodTotal(
      paymentMethod: asJsonString(
        map['payment_method'],
        fallback: RetailPaymentMethods.cash,
      ).toUpperCase(),
      saleCount: asJsonInt(map['sale_count']),
      salesAmount: asJsonString(map['sales_amount'], fallback: '0'),
      returnCount: asJsonInt(map['return_count']),
      returnAmount: asJsonString(map['return_amount'], fallback: '0'),
      netAmount: asJsonString(map['net_amount'], fallback: '0'),
    );
  }
}

/// Overall totals of the retail daily close.
class RetailDailyCloseTotals {
  const RetailDailyCloseTotals({
    required this.saleCount,
    required this.salesAmount,
    required this.returnCount,
    required this.returnAmount,
    required this.netAmount,
    required this.cashExpected,
  });

  final int saleCount;
  final String salesAmount;
  final int returnCount;
  final String returnAmount;
  final String netAmount;

  /// Cash net (cash sales minus cash refunds) for drawer reconciliation.
  final String cashExpected;

  factory RetailDailyCloseTotals.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return RetailDailyCloseTotals(
      saleCount: asJsonInt(map['sale_count']),
      salesAmount: asJsonString(map['sales_amount'], fallback: '0'),
      returnCount: asJsonInt(map['return_count']),
      returnAmount: asJsonString(map['return_amount'], fallback: '0'),
      netAmount: asJsonString(map['net_amount'], fallback: '0'),
      cashExpected: asJsonString(map['cash_expected'], fallback: '0'),
    );
  }
}

/// `GET /api/v1/retail/daily-close?date=&warehouse_id=` payload.
class RetailDailyClose {
  const RetailDailyClose({
    required this.date,
    required this.methods,
    required this.totals,
    this.warehouseId,
  });

  final String date;
  final String? warehouseId;
  final List<RetailPaymentMethodTotal> methods;
  final RetailDailyCloseTotals totals;

  factory RetailDailyClose.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return RetailDailyClose(
      date: asJsonString(map['date']),
      warehouseId: asJsonStringOrNull(map['warehouse_id']),
      methods: List<RetailPaymentMethodTotal>.unmodifiable(
        asJsonList(map['methods']).map(RetailPaymentMethodTotal.fromJson),
      ),
      totals: RetailDailyCloseTotals.fromJson(map['totals']),
    );
  }
}
