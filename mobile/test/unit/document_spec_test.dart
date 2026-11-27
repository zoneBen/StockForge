import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/utils/decimal_math.dart';
import 'package:stockforge_mobile/data/models/document.dart';
import 'package:stockforge_mobile/data/models/document_spec.dart';
import 'package:stockforge_mobile/data/models/document_status.dart';
import 'package:stockforge_mobile/features/documents/document_editor_models.dart';

void main() {
  group('DocumentTypes spec', () {
    test('maps partner, source and warehouse rules per type', () {
      final delivery = DocumentTypes.of(DocumentTypes.salesDelivery);
      expect(delivery.partnerKind, DocumentPartnerKind.customer);
      expect(delivery.sourceType, DocumentTypes.salesOrder);
      expect(delivery.nextWarehouse, isFalse);

      final purchaseReturn = DocumentTypes.of(DocumentTypes.purchaseReturn);
      expect(purchaseReturn.partnerKind, DocumentPartnerKind.supplier);
      expect(purchaseReturn.sourceType, DocumentTypes.purchaseReceipt);

      final transfer = DocumentTypes.of(DocumentTypes.transfer);
      expect(transfer.hasPartner, isFalse);
      expect(transfer.nextWarehouse, isTrue);
      expect(transfer.priced, isFalse);

      final stocktake = DocumentTypes.of(DocumentTypes.stocktakeAdjust);
      expect(stocktake.hasPartner, isFalse);
      expect(stocktake.counted, isTrue);
      expect(stocktake.sourceType, isEmpty);
    });

    test('derives permission codes and create/edit split', () {
      final spec = DocumentTypes.of(DocumentTypes.salesReturn);
      expect(spec.viewPermission, 'sales.sales_return.view');
      expect(
        spec.permissionFor('save_draft', isNew: true),
        'sales.sales_return.create',
      );
      expect(
        spec.permissionFor('save_draft', isNew: false),
        'sales.sales_return.edit',
      );
      expect(
        spec.permissionFor('approve', isNew: false),
        'sales.sales_return.approve',
      );
      expect(
        spec.permissionFor('void', isNew: false),
        'sales.sales_return.void',
      );
    });

    test('every navigation type resolves in the registry', () {
      for (final spec in DocumentTypes.navigation) {
        expect(DocumentTypes.tryOf(spec.code)?.code, spec.code);
        expect(spec.label, isNotEmpty);
      }
    });

    test('status actions remain generic and mapped per document type', () {
      expect(DocumentStatus.actionsFor(DocumentStatus.draft), <String>[
        'save_draft',
        'submit',
        'void',
      ]);
      expect(
        DocumentStatus.permissionForDoc(
          DocumentTypes.transfer,
          'approve',
          isNew: false,
        ),
        'inventory.transfer.approve',
      );
      expect(DocumentStatus.fulfillmentLabel('PARTIAL'), '部分履约');
    });
  });

  group('source remaining and line prefill', () {
    test('computes remaining in the source line unit', () {
      final option = SourceLineOption.fromDocumentLine(
        fixtureLine(quantity: '10', baseQuantity: '20', fulfilledQuantity: '8'),
        isReturn: false,
      );
      // 20 base - 8 fulfilled = 12 base = 6 in a 2:1 line unit.
      expect(option.remainingBase, '12');
      expect(option.remainingQuantity, '6');
      expect(option.hasRemaining, isTrue);

      final draft = option.toDraft();
      expect(draft.quantity, '6');
      expect(draft.unitPrice, '12.00');
      expect(draft.sourceLineId, '900');
      expect(draft.sourceRemaining, '6');
    });

    test('returns use returned_quantity instead of fulfilled_quantity', () {
      final option = SourceLineOption.fromDocumentLine(
        fixtureLine(fulfilledQuantity: '9', returnedQuantity: '3'),
        isReturn: true,
      );
      expect(option.remainingBase, '7');
      final exhausted = SourceLineOption.fromDocumentLine(
        fixtureLine(returnedQuantity: '10'),
        isReturn: true,
      );
      expect(exhausted.hasRemaining, isFalse);
    });
  });

  group('decimal helpers', () {
    test('subtract, divide and compare align scales', () {
      expect(DecimalMath.subtract('10.5', '0.25'), '10.25');
      expect(DecimalMath.subtract('3', '5'), '-2');
      expect(DecimalMath.divide('12', '2', scale: 2), '6');
      expect(DecimalMath.divide('1', '3', scale: 6), '0.333333');
      expect(
        DecimalMath.divide('2', '3', scale: 2, roundHalfUp: false),
        '0.66',
      );
      expect(DecimalMath.compare('10.25', '10.2'), greaterThan(0));
      expect(DecimalMath.compare('2', '2.000'), 0);
    });
  });

  group('payload serialization', () {
    test('omits empty partner and includes M2-A line fields', () {
      const payload = DocumentPayload(
        docType: DocumentTypes.transfer,
        docDate: '2026-11-28',
        warehouseId: '20',
        lines: <DocumentLineInput>[
          DocumentLineInput(
            productId: '11',
            quantity: '2',
            targetWarehouseId: '21',
          ),
        ],
      );
      final json = payload.toJson();
      expect(json.containsKey('partner_id'), isFalse);
      expect(json['warehouse_id'], '20');
      final line = (json['lines'] as List).single as Map<String, Object?>;
      expect(line['target_warehouse_id'], '21');
      expect(line.containsKey('counted_quantity'), isFalse);
    });

    test('counted lines omit quantity and send counted_quantity', () {
      const line = DocumentLineInput(
        productId: '11',
        countedQuantity: '0',
        sourceLineId: '900',
      );
      final json = line.toJson();
      expect(json.containsKey('quantity'), isFalse);
      expect(json['counted_quantity'], '0');
      expect(json['source_line_id'], '900');
    });
  });
}

DocumentLine fixtureLine({
  String quantity = '10',
  String baseQuantity = '10',
  String fulfilledQuantity = '0',
  String returnedQuantity = '0',
  String unitPrice = '12.00',
}) {
  return DocumentLine(
    id: '900',
    lineNo: 1,
    productId: '11',
    productCode: 'FIN-A',
    productName: '成品 A',
    skuId: '2',
    unitId: '3',
    unitName: '件',
    quantity: quantity,
    baseQuantity: baseQuantity,
    unitPrice: unitPrice,
    amount: '120.00',
    fulfilledQuantity: fulfilledQuantity,
    returnedQuantity: returnedQuantity,
  );
}
