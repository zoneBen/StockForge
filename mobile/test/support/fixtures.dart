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

/// Minimal fake used by widget tests; only the read paths exercised by the
/// tests are implemented.
class FakeDocumentsRepository implements DocumentsRepository {
  FakeDocumentsRepository({
    this.detail,
    this.updateDetail,
    this.page,
    this.updateFailure,
  });

  DocumentDetail? detail;
  DocumentDetail? updateDetail;
  PageResult<DocumentSummary>? page;
  ApiException? updateFailure;
  int listCalls = 0;
  final List<String> transitions = <String>[];
  final List<int?> updateVersions = <int?>[];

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
    return detail ?? fixtureDetail();
  }

  @override
  Future<DocumentDetail> createDocument(DocumentPayload payload) async {
    return detail ?? fixtureDetail();
  }

  @override
  Future<DocumentDetail> updateDocument(
    String id,
    DocumentPayload payload,
  ) async {
    updateVersions.add(payload.version);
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
