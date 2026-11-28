import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/app/theme.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/document.dart';
import 'package:stockforge_mobile/data/models/manufacturing.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/repositories/manufacturing_repository.dart';
import 'package:stockforge_mobile/features/manufacturing/production_documents_page.dart';
import 'package:stockforge_mobile/features/manufacturing/work_order_page.dart';
import 'package:stockforge_mobile/features/manufacturing/work_orders_page.dart';

import '../support/fixtures.dart';

WorkOrderSummary _summary({
  required String id,
  required String status,
  String planned = '10.000000',
  String completed = '4.000000',
}) {
  return WorkOrderSummary.fromJson(<String, Object?>{
    'id': id,
    'doc_no': 'GD-202611-0000$id',
    'product_id': '1',
    'product_code': 'FIN-BM-001',
    'product_name': '金属书签',
    'status': status,
    'planned_qty': planned,
    'completed_qty': completed,
    'bom_version': 'V1',
    'version': 1,
  });
}

WorkOrderDetail _detail({String status = 'IN_PROGRESS'}) {
  return WorkOrderDetail.fromJson(<String, Object?>{
    ..._summary(id: '1', status: status).toJsonForTest(),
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
        'status': 'PENDING',
        'good_qty': '0',
        'scrap_qty': '0',
        'cost': '0',
      },
    ],
    'cost': <String, Object?>{
      'material_cost': '20.4000',
      'operation_cost': '0',
      'total_cost': '20.4000',
      'unit_cost': '2.040000',
    },
    'production_docs': <Object?>[],
  });
}

extension on WorkOrderSummary {
  Map<String, Object?> toJsonForTest() => <String, Object?>{
    'id': id,
    'doc_no': docNo,
    'product_id': productId,
    'product_code': productCode,
    'product_name': productName,
    'status': status,
    'planned_qty': plannedQty,
    'completed_qty': completedQty,
    'bom_version': bomVersion,
    'version': version,
  };
}

class _FakeManufacturingRepository implements ManufacturingRepository {
  _FakeManufacturingRepository({
    required this.orders,
    required this.detail,
    this.productionDocuments = const <DocumentSummary>[],
    this.productionDetail,
  });

  final List<WorkOrderSummary> orders;
  final WorkOrderDetail detail;
  final List<DocumentSummary> productionDocuments;
  final DocumentDetail? productionDetail;
  int issued = 0;
  int reported = 0;

  @override
  Future<List<WorkOrderSummary>> listWorkOrders({
    String? status,
    String? q,
  }) async {
    return orders
        .where(
          (order) => status == null || status.isEmpty || order.status == status,
        )
        .toList(growable: false);
  }

  @override
  Future<WorkOrderDetail> getWorkOrder(String id) async => detail;

  @override
  Future<WorkOrderDetail> release(String id) async => detail;

  @override
  Future<WorkOrderDetail> complete(
    String id, {
    required String quantity,
    required String warehouseId,
    String? batchNo,
    String? remark,
  }) async {
    return detail;
  }

  @override
  Future<WorkOrderDetail> issue(
    String id, {
    required List<IssueLineDraft> lines,
    String? warehouseId,
    String? remark,
  }) async {
    issued += 1;
    return detail;
  }

  @override
  Future<PageResult<DocumentSummary>> listProductionDocuments({
    String? docType,
    String? status,
    String? warehouseId,
    String? q,
    int page = 1,
    int pageSize = 20,
  }) async {
    final items = productionDocuments
        .where((doc) => docType == null || doc.docType == docType)
        .toList(growable: false);
    return PageResult<DocumentSummary>(
      items: items,
      page: page,
      pageSize: pageSize,
      total: items.length,
    );
  }

  @override
  Future<DocumentDetail> getProductionDocument(
    String id,
    String docType,
  ) async {
    final detail = productionDetail;
    if (detail == null) throw UnimplementedError();
    return detail;
  }

  @override
  Future<WorkOrderDetail> report(
    String id, {
    required String operationId,
    required String goodQty,
    required String scrapQty,
    String? remark,
  }) async {
    reported += 1;
    return detail;
  }
}

void main() {
  Future<void> pumpList(
    WidgetTester tester,
    _FakeManufacturingRepository repository,
  ) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(
              permissions: <String>{Perm.manufacturingWorkOrderView},
            ),
          ),
          manufacturingRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(body: WorkOrdersPage()),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  testWidgets('work order list renders status and progress', (tester) async {
    final repository = _FakeManufacturingRepository(
      orders: <WorkOrderSummary>[
        _summary(id: '1', status: 'IN_PROGRESS'),
        _summary(id: '2', status: 'COMPLETED', completed: '10.000000'),
      ],
      detail: _detail(),
    );
    await pumpList(tester, repository);

    expect(find.text('GD-202611-00001'), findsOneWidget);
    expect(find.text('生产中'), findsWidgets);
    expect(find.text('已完工'), findsWidgets);
    expect(find.text('4.000000 / 10.000000'), findsOneWidget);
  });

  testWidgets('work order detail shows actions and opens report sheet', (
    tester,
  ) async {
    final repository = _FakeManufacturingRepository(
      orders: <WorkOrderSummary>[_summary(id: '1', status: 'IN_PROGRESS')],
      detail: _detail(),
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(
              permissions: <String>{
                Perm.manufacturingWorkOrderView,
                Perm.manufacturingWorkOrderIssue,
                Perm.manufacturingWorkOrderReport,
                Perm.manufacturingWorkOrderComplete,
                Perm.manufacturingBomViewCost,
              },
            ),
          ),
          manufacturingRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(body: WorkOrderPage(workOrderId: '1')),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('wo_issue')), findsOneWidget);
    expect(find.byKey(const ValueKey('wo_report')), findsOneWidget);
    expect(find.byKey(const ValueKey('wo_complete')), findsOneWidget);
    expect(find.text('¥20.4000'), findsWidgets);

    await tester.tap(find.byKey(const ValueKey('wo_report')));
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('report_submit')), findsOneWidget);
  });

  testWidgets('production document center lists read-only rows', (
    tester,
  ) async {
    final repository = _FakeManufacturingRepository(
      orders: const <WorkOrderSummary>[],
      detail: _detail(),
      productionDocuments: <DocumentSummary>[
        DocumentSummary.fromJson(<String, Object?>{
          'id': '100',
          'doc_no': 'GDL-202611-00001',
          'doc_type': 'PRODUCTION_ISSUE',
          'doc_date': '2026-11-28',
          'status': 'APPROVED',
          'warehouse': <String, Object?>{'id': '9', 'name': '主仓'},
          'total_qty': '10.200000',
          'total_amount': null,
        }),
      ],
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(
              permissions: <String>{Perm.manufacturingWorkOrderView},
            ),
          ),
          manufacturingRepositoryProvider.overrideWithValue(repository),
        ],
        child: MaterialApp(
          theme: stockForgeLightTheme(),
          home: const Scaffold(
            body: ProductionDocumentsPage(docType: 'PRODUCTION_ISSUE'),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('GDL-202611-00001'), findsOneWidget);
    expect(find.textContaining('主仓'), findsOneWidget);
    expect(find.text('10.200000'), findsOneWidget);
    expect(find.byKey(const ValueKey('prod_doc_100')), findsOneWidget);
  });
}
