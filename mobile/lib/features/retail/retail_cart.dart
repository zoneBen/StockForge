import 'package:flutter/foundation.dart';

import '../../core/utils/decimal_math.dart';
import '../../data/models/document.dart';
import '../../data/models/master_data.dart';

/// One pending cashier line. Money and quantity stay decimal strings; every
/// derived value goes through [DecimalMath] instead of [double].
@immutable
class RetailCartLine {
  const RetailCartLine({
    required this.key,
    required this.productId,
    required this.productCode,
    required this.productName,
    required this.quantity,
    required this.unitPrice,
    this.spec,
    this.skuId = '',
    this.unitId = '',
    this.unitName = '',
  });

  factory RetailCartLine.fromProduct(Product product, {required String key}) {
    return RetailCartLine(
      key: key,
      productId: product.id,
      productCode: product.code,
      productName: product.name,
      spec: product.spec,
      skuId: product.defaultSkuId,
      unitId: product.baseUnitId,
      unitName: product.baseUnitName,
      quantity: '1',
      unitPrice: DecimalMath.normalize(product.retailPrice),
    );
  }

  final String key;
  final String productId;
  final String productCode;
  final String productName;
  final String? spec;
  final String skuId;
  final String unitId;
  final String unitName;
  final String quantity;
  final String unitPrice;

  /// `quantity × unit_price`, or empty when either operand is invalid.
  String get amount => DecimalMath.multiply(quantity, unitPrice);

  bool get hasValidPrice => DecimalMath.isPositive(unitPrice);

  RetailCartLine copyWith({
    String? quantity,
    String? unitPrice,
    String? unitName,
  }) {
    return RetailCartLine(
      key: key,
      productId: productId,
      productCode: productCode,
      productName: productName,
      spec: spec,
      skuId: skuId,
      unitId: unitId,
      unitName: unitName ?? this.unitName,
      quantity: quantity ?? this.quantity,
      unitPrice: unitPrice ?? this.unitPrice,
    );
  }

  DocumentLineInput toInput() {
    return DocumentLineInput(
      productId: productId,
      quantity: quantity,
      skuId: skuId,
      unitId: unitId,
      unitPrice: unitPrice,
    );
  }
}

/// Exact cart total. Invalid line amounts are ignored by [DecimalMath.sum].
String retailCartTotal(Iterable<RetailCartLine> lines) {
  return DecimalMath.sum(lines.map((line) => line.amount));
}
