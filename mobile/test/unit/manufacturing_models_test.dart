import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/data/models/manufacturing.dart';

void main() {
  test('parses work order summary and detail', () {
    final detail = WorkOrderDetail.fromJson(<String, Object?>{
      'id': '10',
      'doc_no': 'GD-202611-00001',
      'product_id': '1',
      'product_code': 'FIN-BM-001',
      'product_name': '金属书签',
      'status': 'IN_PROGRESS',
      'planned_qty': '10.000000',
      'completed_qty': '4.000000',
      'bom_version': 'V1',
      'source_doc_no': 'XS-202611-00001',
      'version': 3,
      'custom_fields': <String, Object?>{'laser_text': 'A 公司'},
      'materials': <Object?>[
        <String, Object?>{
          'id': '20',
          'product_id': '2',
          'product_code': 'RAW-METAL-001',
          'product_name': '金属片',
          'unit_name': '张',
          'required_qty': '10.200000',
          'issued_qty': '10.200000',
          'remaining_qty': '0.000000',
          'warehouse_id': '9',
        },
      ],
      'operations': <Object?>[
        <String, Object?>{
          'id': '30',
          'seq_no': 10,
          'operation_type': 'ASSEMBLY',
          'name': '组装',
          'status': 'DONE',
          'good_qty': '10.000000',
          'scrap_qty': '0',
          'cost': '10.0000',
        },
      ],
      'cost': <String, Object?>{
        'material_cost': '20.4000',
        'operation_cost': '10.0000',
        'total_cost': '30.4000',
        'unit_cost': '3.040000',
      },
      'production_docs': <Object?>[
        <String, Object?>{
          'id': '40',
          'doc_type': 'PRODUCTION_ISSUE',
          'doc_type_name': '生产领料',
          'doc_no': 'GDL-202611-00001',
          'doc_date': '2026-11-28',
          'total_qty': '10.200000',
        },
      ],
    });

    expect(detail.summary.docNo, 'GD-202611-00001');
    expect(detail.summary.isOpen, isTrue);
    expect(detail.laserText, 'A 公司');
    expect(detail.materials.single.remainingQty, '0.000000');
    expect(detail.materials.single.warehouseId, '9');
    expect(detail.operations.single.isDone, isTrue);
    expect(detail.totalCost, '30.4000');
    expect(detail.productionDocs.single.docTypeName, '生产领料');
  });

  test('rejects malformed payloads', () {
    expect(() => WorkOrderSummary.fromJson(null), throwsFormatException);
    expect(() => WorkOrderDetail.fromJson('nope'), throwsFormatException);
  });

  test('maps work order statuses', () {
    expect(WorkOrderStatuses.label('IN_PROGRESS'), '生产中');
    expect(WorkOrderStatuses.label('COMPLETED'), '已完工');
    expect(WorkOrderStatuses.all.length, 5);
  });
}
