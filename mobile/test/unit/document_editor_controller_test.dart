import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/network/api_error.dart';
import 'package:stockforge_mobile/data/models/document.dart';
import 'package:stockforge_mobile/data/models/document_spec.dart';
import 'package:stockforge_mobile/data/models/document_status.dart';
import 'package:stockforge_mobile/data/models/master_data.dart';
import 'package:stockforge_mobile/data/repositories/documents_repository.dart';
import 'package:stockforge_mobile/features/documents/document_editor_controller.dart';
import 'package:stockforge_mobile/features/documents/document_editor_models.dart';

import '../support/fixtures.dart';

void main() {
  const transferProvider = (docType: DocumentTypes.transfer, documentId: '');
  const stocktakeProvider = (
    docType: DocumentTypes.stocktakeEntry,
    documentId: '',
  );
  const deliveryProvider = (
    docType: DocumentTypes.salesDelivery,
    documentId: '',
  );
  const editProvider = (docType: DocumentTypes.salesOrder, documentId: '500');

  ProviderContainer containerFor(FakeDocumentsRepository repository) {
    final container = ProviderContainer(
      overrides: [documentsRepositoryProvider.overrideWithValue(repository)],
    );
    addTearDown(container.dispose);
    return container;
  }

  Future<void> waitForLoad(
    ProviderContainer container,
    DocumentEditorArgs args,
  ) async {
    final provider = documentEditorControllerProvider(args);
    for (var attempt = 0; attempt < 50; attempt++) {
      if (!container.read(provider).loading) return;
      await Future<void>.delayed(Duration.zero);
    }
    fail('editor did not finish loading');
  }

  test('transfer requires a target warehouse on every line', () async {
    final repository = FakeDocumentsRepository(
      createDetail: fixtureDocDetail(
        id: '600',
        docType: DocumentTypes.transfer,
        docNo: 'DB-202611-00001',
        partner: null,
      ),
    );
    final container = containerFor(repository);
    final provider = documentEditorControllerProvider(transferProvider);
    final sub = container.listen(provider, (_, _) {});
    addTearDown(sub.close);
    final controller = container.read(provider.notifier);

    controller.setWarehouse(
      const Warehouse(id: '20', code: 'WH01', name: '主仓'),
    );
    controller.upsertLine(
      const DocLineDraft(
        productId: '11',
        productName: '成品 A',
        quantity: '2',
        unitName: '件',
      ),
    );

    final missingTarget = await controller.saveDraft();
    expect(missingTarget.ok, isFalse);
    expect(missingTarget.message, contains('调入仓库'));

    final line = container.read(provider).lines.single;
    controller.upsertLine(
      line.copyWith(
        targetWarehouse: const NameRef(id: '21', name: '分仓'),
      ),
    );
    final saved = await controller.saveDraft();
    expect(saved.ok, isTrue);
    final payload = repository.createdPayloads.single;
    expect(payload.docType, DocumentTypes.transfer);
    expect(payload.partnerId, isEmpty);
    expect(payload.lines.single.targetWarehouseId, '21');
    expect(payload.lines.single.quantity, '2');
  });

  test('stocktake sends counted_quantity and allows zero', () async {
    final repository = FakeDocumentsRepository(
      createDetail: fixtureDocDetail(
        id: '601',
        docType: DocumentTypes.stocktakeEntry,
        docNo: 'PD-202611-00001',
        partner: null,
      ),
    );
    final container = containerFor(repository);
    final provider = documentEditorControllerProvider(stocktakeProvider);
    final sub = container.listen(provider, (_, _) {});
    addTearDown(sub.close);
    final controller = container.read(provider.notifier);

    controller.setWarehouse(
      const Warehouse(id: '20', code: 'WH01', name: '主仓'),
    );
    controller.upsertLine(
      const DocLineDraft(
        productId: '11',
        productName: '成品 A',
        countedQuantity: '0',
        unitName: '件',
      ),
    );

    final saved = await controller.saveDraft();
    expect(saved.ok, isTrue);
    final line = repository.createdPayloads.single.lines.single;
    expect(line.countedQuantity, '0');
    expect(line.quantity, isEmpty);
    expect(line.unitPrice, isEmpty);
  });

  test(
    'selecting an approved order prefills remaining and validates limits',
    () async {
      final sourceDetail = fixtureDocDetail(
        id: '900',
        docType: DocumentTypes.salesOrder,
        docNo: 'XS-202611-00009',
        status: DocumentStatus.approved,
        fulfillmentStatus: 'PARTIAL',
        lines: <DocumentLine>[
          fixtureDocLine(
            id: '901',
            fulfilledQuantity: '4',
            quantity: '10',
            baseQuantity: '10',
          ),
        ],
      );
      final repository = FakeDocumentsRepository(
        documentsById: <String, DocumentDetail>{'900': sourceDetail},
        createDetail: fixtureDocDetail(
          id: '700',
          docType: DocumentTypes.salesDelivery,
          docNo: 'XSCK-202611-00001',
          sourceDocId: '900',
          sourceDocNo: 'XS-202611-00009',
          fulfillmentStatus: 'PARTIAL',
        ),
      );
      final container = containerFor(repository);
      final provider = documentEditorControllerProvider(deliveryProvider);
      final sub = container.listen(provider, (_, _) {});
      addTearDown(sub.close);
      final controller = container.read(provider.notifier);

      final outcome = await controller.selectSource(
        fixtureDocSummary(
          id: '900',
          docType: DocumentTypes.salesOrder,
          docNo: 'XS-202611-00009',
          status: DocumentStatus.approved,
        ),
      );
      expect(outcome.ok, isTrue);
      final state = container.read(provider);
      expect(state.sourceDoc?.docNo, 'XS-202611-00009');
      expect(state.partner?.name, '示例客户');
      expect(state.warehouse?.name, '主仓');
      expect(state.lines.single.quantity, '6');
      expect(state.lines.single.unitPrice, '12.00');
      expect(state.lines.single.sourceRemaining, '6');

      controller.upsertLine(state.lines.single.copyWith(quantity: '7'));
      final over = await controller.saveDraft();
      expect(over.ok, isFalse);
      expect(over.message, contains('超过源单剩余'));
      expect(repository.createdPayloads, isEmpty);

      controller.upsertLine(
        container.read(provider).lines.single.copyWith(quantity: '5'),
      );
      final saved = await controller.saveDraft();
      expect(saved.ok, isTrue);
      final payload = repository.createdPayloads.single;
      expect(payload.docType, DocumentTypes.salesDelivery);
      expect(payload.sourceDocId, '900');
      expect(payload.lines.single.sourceLineId, '901');
      expect(payload.lines.single.quantity, '5');
    },
  );

  test('salesperson, handler and account flow into the payload', () async {
    final repository = FakeDocumentsRepository(
      createDetail: fixtureDocDetail(
        id: '703',
        docType: DocumentTypes.retailSale,
        docNo: 'LS-202611-00001',
        partner: null,
      ),
    );
    final container = containerFor(repository);
    const retailProvider = (docType: DocumentTypes.retailSale, documentId: '');
    final provider = documentEditorControllerProvider(retailProvider);
    final sub = container.listen(provider, (_, _) {});
    addTearDown(sub.close);
    final controller = container.read(provider.notifier);

    controller.setWarehouse(
      const Warehouse(id: '20', code: 'WH01', name: '主仓'),
    );
    controller.upsertLine(
      const DocLineDraft(
        productId: '11',
        productName: '成品 A',
        quantity: '2',
        unitPrice: '5',
        unitName: '件',
      ),
    );
    controller.setSalesperson(const NameRef(id: '2', name: '王五'));
    controller.setHandler(const NameRef(id: '3', name: '赵六'));
    controller.setAccount(const NameRef(id: '9', name: '门店现金'));

    final saved = await controller.saveDraft();
    expect(saved.ok, isTrue);
    final payload = repository.createdPayloads.single;
    expect(payload.salespersonId, '2');
    expect(payload.handlerId, '3');
    expect(payload.accountId, '9');
    expect(payload.toJson()['salesperson_id'], '2');
    expect(payload.toJson()['account_id'], '9');
  });

  test('loads can_unapprove, blocked reason and people from detail', () async {
    final detail = fixtureDocDetail(
      id: '500',
      docType: DocumentTypes.salesOrder,
      status: DocumentStatus.approved,
      createdByName: '张三',
      approvedByName: '李四',
      salesperson: const NameRef(id: '2', name: '王五'),
      handler: const NameRef(id: '3', name: '赵六'),
      accountId: '9',
      accountName: '门店现金',
      canUnapprove: false,
      unapproveBlockedReason: 'FINANCE',
    );
    final repository = FakeDocumentsRepository(
      detail: detail,
      documentsById: <String, DocumentDetail>{'500': detail},
    );
    final container = containerFor(repository);
    final provider = documentEditorControllerProvider(editProvider);
    final sub = container.listen(provider, (_, _) {});
    addTearDown(sub.close);
    await waitForLoad(container, editProvider);

    final state = container.read(provider);
    expect(state.createdByName, '张三');
    expect(state.approvedByName, '李四');
    expect(state.salesperson?.name, '王五');
    expect(state.handler?.name, '赵六');
    expect(state.accountId, '9');
    expect(state.accountName, '门店现金');
    expect(state.canUnapprove, isFalse);
    expect(state.unapproveBlockedReason, 'FINANCE');
  });

  test('maps 409 to a conflict outcome for any document type', () async {
    final repository = FakeDocumentsRepository(
      detail: fixtureDocDetail(
        id: '500',
        docType: DocumentTypes.salesOrder,
        status: DocumentStatus.draft,
      ),
      updateFailure: const ApiException(
        message: '版本冲突',
        code: 'VERSION_CONFLICT',
        statusCode: 409,
        traceId: 'trace-409',
      ),
    );
    final container = containerFor(repository);
    final provider = documentEditorControllerProvider(editProvider);
    final sub = container.listen(provider, (_, _) {});
    addTearDown(sub.close);
    await waitForLoad(container, editProvider);

    final controller = container.read(provider.notifier);
    final outcome = await controller.saveDraft();
    expect(outcome.ok, isFalse);
    expect(outcome.conflict, isTrue);
    expect(outcome.traceId, 'trace-409');
    expect(container.read(provider).version, 3);
  });
}
