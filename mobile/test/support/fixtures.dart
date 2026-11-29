import 'package:stockforge_mobile/core/network/api_error.dart';
import 'package:stockforge_mobile/core/permissions/capabilities.dart';
import 'package:stockforge_mobile/data/models/capabilities.dart';
import 'package:stockforge_mobile/data/models/document.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/models/user_summary.dart';
import 'package:stockforge_mobile/data/repositories/documents_repository.dart';

Capabilities fixtureCapabilities({
  Set<String> permissions = const <String>{},
  Map<String, Map<String, FieldPolicy>> fieldPolicies =
      const <String, Map<String, FieldPolicy>>{},
}) {
  return Capabilities(
    user: const UserSummary(
      id: '1',
      displayName: '测试用户',
      roles: <String>['测试'],
    ),
    capabilitySet: CapabilitySet(
      permissions: permissions,
      dataScopes: const <String, DataScope>{},
      fieldPolicies: fieldPolicies,
    ),
  );
}

const NameRef supplierRef = NameRef(id: '10', name: '示例供应商');
const NameRef warehouseRef = NameRef(id: '20', name: '主仓');

DocumentSummary fixtureSummary({
  String id = '100',
  String status = 'DRAFT',
  String? totalAmount = '12.50',
}) {
  return DocumentSummary(
    id: id,
    docNo: 'CG-202611-00001',
    docType: 'PURCHASE_RECEIPT',
    docDate: '2026-11-27',
    partner: supplierRef,
    warehouse: warehouseRef,
    status: status,
    version: 2,
    totalQty: '3.000000',
    totalAmount: totalAmount,
  );
}

DocumentDetail fixtureDetail({
  String id = '100',
  String status = 'DRAFT',
  int version = 2,
  String? unitPrice = '4.10',
  String? amount = '12.30',
  String? totalAmount = '12.30',
}) {
  return DocumentDetail(
    id: id,
    docNo: 'CG-202611-00001',
    docType: 'PURCHASE_RECEIPT',
    docDate: '2026-11-27',
    partner: supplierRef,
    warehouse: warehouseRef,
    status: status,
    version: version,
    totalQty: '3.000000',
    totalAmount: totalAmount,
    lines: <DocumentLine>[
      DocumentLine(
        id: '900',
        lineNo: 1,
        productId: '1',
        productCode: 'FIN-BM-001',
        productName: '标准标签',
        spec: '标准规格',
        skuId: '2',
        unitId: '3',
        unitName: '张',
        quantity: '3.000000',
        baseQuantity: '3.000000',
        unitPrice: unitPrice,
        amount: amount,
        batchNo: 'B001',
      ),
    ],
  );
}

DocumentSummary fixtureDocSummary({
  String id = '500',
  String docType = 'SALES_ORDER',
  String docNo = 'XS-202611-00001',
  String status = 'APPROVED',
  String fulfillmentStatus = 'PARTIAL',
  String sourceDocNo = '',
  String? sourceDocId,
  String? debtAmount = '88.00',
  String? totalAmount = '120.00',
  String? totalQty = '10',
  NameRef? partner,
  NameRef? warehouse,
  String createdByName = '',
  String approvedByName = '',
  NameRef? salesperson,
  NameRef? handler,
  String? accountId,
  String accountName = '',
  bool canUnapprove = false,
  String? unapproveBlockedReason,
}) {
  return DocumentSummary(
    id: id,
    docNo: docNo,
    docType: docType,
    docDate: '2026-11-28',
    partner: partner ?? const NameRef(id: '30', name: '示例客户'),
    warehouse: warehouse ?? warehouseRef,
    status: status,
    fulfillmentStatus: fulfillmentStatus,
    sourceDocId: sourceDocId,
    sourceDocNo: sourceDocNo,
    version: 3,
    totalQty: totalQty,
    totalAmount: totalAmount,
    debtAmount: debtAmount,
    createdByName: createdByName,
    approvedByName: approvedByName,
    salesperson: salesperson,
    handler: handler,
    accountId: accountId,
    accountName: accountName,
    canUnapprove: canUnapprove,
    unapproveBlockedReason: unapproveBlockedReason,
  );
}

DocumentLine fixtureDocLine({
  String id = '700',
  int lineNo = 1,
  String productId = '11',
  String productName = '成品 A',
  String productCode = 'FIN-A',
  String quantity = '10',
  String baseQuantity = '10',
  String unitId = '3',
  String unitName = '件',
  String unitPrice = '12.00',
  String amount = '120.00',
  String fulfilledQuantity = '4',
  String returnedQuantity = '0',
  String? sourceLineId = '900',
  String? countedQuantity,
  String? targetWarehouseId,
  String targetWarehouseName = '',
}) {
  return DocumentLine(
    id: id,
    lineNo: lineNo,
    productId: productId,
    productCode: productCode,
    productName: productName,
    spec: '标准',
    skuId: '2',
    unitId: unitId,
    unitName: unitName,
    quantity: quantity,
    baseQuantity: baseQuantity,
    unitPrice: unitPrice,
    amount: amount,
    warehouseId: '20',
    targetWarehouseId: targetWarehouseId,
    targetWarehouseName: targetWarehouseName,
    sourceLineId: sourceLineId,
    fulfilledQuantity: fulfilledQuantity,
    returnedQuantity: returnedQuantity,
    countedQuantity: countedQuantity,
  );
}

DocumentDetail fixtureDocDetail({
  String id = '500',
  String docType = 'SALES_ORDER',
  String docNo = 'XS-202611-00001',
  String status = 'DRAFT',
  String fulfillmentStatus = 'NONE',
  int version = 3,
  String? sourceDocId,
  String sourceDocNo = '',
  NameRef? partner,
  NameRef? warehouse,
  List<DocumentLine>? lines,
  List<String> warnings = const <String>[],
  String createdByName = '',
  String approvedByName = '',
  NameRef? salesperson,
  NameRef? handler,
  String? accountId,
  String accountName = '',
  bool canUnapprove = false,
  String? unapproveBlockedReason,
}) {
  return DocumentDetail(
    id: id,
    docNo: docNo,
    docType: docType,
    docDate: '2026-11-28',
    partner: partner ?? const NameRef(id: '30', name: '示例客户'),
    warehouse: warehouse ?? warehouseRef,
    status: status,
    fulfillmentStatus: fulfillmentStatus,
    version: version,
    sourceDocId: sourceDocId,
    sourceDocNo: sourceDocNo,
    totalQty: '10',
    totalAmount: '120.00',
    debtAmount: '120.00',
    lines: lines ?? <DocumentLine>[fixtureDocLine()],
    warnings: warnings,
    createdByName: createdByName,
    approvedByName: approvedByName,
    salesperson: salesperson,
    handler: handler,
    accountId: accountId,
    accountName: accountName,
    canUnapprove: canUnapprove,
    unapproveBlockedReason: unapproveBlockedReason,
  );
}

/// Minimal fake used by widget tests; only the read paths exercised by the
/// tests are implemented.
class FakeDocumentsRepository implements DocumentsRepository {
  FakeDocumentsRepository({
    this.detail,
    this.updateDetail,
    this.createDetail,
    this.page,
    this.updateFailure,
    this.pagesByType = const <String, PageResult<DocumentSummary>>{},
    this.documentsById = const <String, DocumentDetail>{},
  });

  DocumentDetail? detail;
  DocumentDetail? updateDetail;
  DocumentDetail? createDetail;
  PageResult<DocumentSummary>? page;
  ApiException? updateFailure;
  Map<String, PageResult<DocumentSummary>> pagesByType;
  Map<String, DocumentDetail> documentsById;
  int listCalls = 0;
  final List<String> transitions = <String>[];
  final List<int?> updateVersions = <int?>[];
  final List<({String docType, String? status, String? q})> listQueries =
      <({String docType, String? status, String? q})>[];
  final List<DocumentPayload> createdPayloads = <DocumentPayload>[];
  final List<DocumentPayload> updatedPayloads = <DocumentPayload>[];

  @override
  Future<PageResult<DocumentSummary>> listDocuments({
    String docType = 'PURCHASE_RECEIPT',
    String? status,
    String? q,
    String? partnerId,
    String? warehouseId,
    String? from,
    String? to,
    int page = 1,
    int pageSize = 20,
  }) async {
    listCalls++;
    listQueries.add((docType: docType, status: status, q: q));
    final typed = pagesByType[docType];
    if (typed != null) return typed;
    return this.page ??
        PageResult<DocumentSummary>(
          items: <DocumentSummary>[fixtureSummary()],
          page: 1,
          pageSize: pageSize,
          total: 1,
        );
  }

  @override
  Future<DocumentDetail> getDocument(String id) async {
    return documentsById[id] ?? detail ?? fixtureDetail();
  }

  @override
  Future<DocumentDetail> createDocument(DocumentPayload payload) async {
    createdPayloads.add(payload);
    return createDetail ?? detail ?? fixtureDetail();
  }

  @override
  Future<DocumentDetail> updateDocument(
    String id,
    DocumentPayload payload,
  ) async {
    updateVersions.add(payload.version);
    updatedPayloads.add(payload);
    final failure = updateFailure;
    if (failure != null) throw failure;
    return updateDetail ?? detail ?? fixtureDetail();
  }

  @override
  Future<DocumentDetail> submit(String id) async {
    transitions.add('submit');
    return detail ?? fixtureDetail(status: 'SUBMITTED');
  }

  @override
  Future<DocumentDetail> approve(String id) async {
    transitions.add('approve');
    return detail ?? fixtureDetail(status: 'APPROVED');
  }

  @override
  Future<DocumentDetail> unapprove(String id) async {
    transitions.add('unapprove');
    return detail ?? fixtureDetail(status: 'DRAFT');
  }

  @override
  Future<DocumentDetail> voidDocument(String id) async {
    transitions.add('void');
    return detail ?? fixtureDetail(status: 'VOID');
  }
}
