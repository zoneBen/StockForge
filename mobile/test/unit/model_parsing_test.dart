import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/data/models/document.dart';
import 'package:stockforge_mobile/data/models/document_trace.dart';
import 'package:stockforge_mobile/data/models/envelope.dart';
import 'package:stockforge_mobile/data/models/master_data.dart';
import 'package:stockforge_mobile/data/models/paged_result.dart';
import 'package:stockforge_mobile/data/models/stock.dart';
import 'package:stockforge_mobile/data/models/user_option.dart';

void main() {
  group('Document parsing', () {
    test('parses a summary and keeps masked amounts as null', () {
      final summary = DocumentSummary.fromJson(<String, Object?>{
        'id': '100',
        'doc_no': 'CG-1',
        'doc_type': 'PURCHASE_RECEIPT',
        'doc_date': '2026-11-27',
        'partner': <String, Object?>{'id': '10', 'name': '示例供应商'},
        'warehouse': <String, Object?>{'id': '20', 'name': '主仓'},
        'status': 'DRAFT',
        'version': 4,
        'total_qty': '3.000000',
        'total_amount': null,
        'discount_amount': null,
        'tax_amount': null,
        'remark': '',
        'created_by': '1',
      });

      expect(summary.docNo, 'CG-1');
      expect(summary.partner?.name, '示例供应商');
      expect(summary.totalQty, '3.000000');
      expect(summary.totalAmount, isNull);
      expect(summary.version, 4);
    });

    test('parses detail lines and nullable prices', () {
      final detail = DocumentDetail.fromJson(<String, Object?>{
        'id': '100',
        'doc_no': 'CG-1',
        'doc_type': 'PURCHASE_RECEIPT',
        'doc_date': '2026-11-27',
        'partner': <String, Object?>{'id': '10', 'name': '示例供应商'},
        'warehouse': <String, Object?>{'id': '20', 'name': '主仓'},
        'status': 'APPROVED',
        'version': 2,
        'total_qty': '3.000000',
        'total_amount': null,
        'lines': <Object?>[
          <String, Object?>{
            'id': '900',
            'line_no': 1,
            'product_id': '1',
            'product_code': 'FIN-BM-001',
            'product_name': '标准标签',
            'spec': null,
            'sku_id': '2',
            'unit_id': '3',
            'unit_name': '张',
            'quantity': '3.000000',
            'base_quantity': '3.000000',
            'unit_price': null,
            'amount': null,
            'batch_no': 'B001',
            'remark': '',
          },
        ],
      });

      expect(detail.status, 'APPROVED');
      expect(detail.lines, hasLength(1));
      expect(detail.lines.first.unitPrice, isNull);
      expect(detail.lines.first.batchNo, 'B001');
    });

    test('parses M2-A source, fulfillment, debt and line fields', () {
      final detail = DocumentDetail.fromJson(<String, Object?>{
        'id': '500',
        'doc_no': 'XSCK-202611-00001',
        'doc_type': 'SALES_DELIVERY',
        'doc_date': '2026-11-28',
        'source_doc_id': '900',
        'source_doc_no': 'XS-202611-00009',
        'status': 'APPROVED',
        'fulfillment_status': 'PARTIAL',
        'version': 3,
        'total_qty': '6.000000',
        'total_amount': '72.0000',
        'debt_amount': '72.0000',
        'warnings': <Object?>['源单剩余数量已更新'],
        'lines': <Object?>[
          <String, Object?>{
            'id': '701',
            'line_no': 1,
            'product_id': '11',
            'product_code': 'FIN-A',
            'product_name': '成品 A',
            'sku_id': '2',
            'unit_id': '3',
            'unit_name': '件',
            'quantity': '6.000000',
            'base_quantity': '6.000000',
            'unit_price': null,
            'amount': null,
            'warehouse_id': '20',
            'target_warehouse_id': '21',
            'target_warehouse_name': '分仓',
            'source_line_id': '901',
            'fulfilled_quantity': '0.000000',
            'returned_quantity': '0.000000',
            'counted_quantity': '5.000000',
            'batch_no': '',
            'remark': '',
          },
        ],
      });

      expect(detail.sourceDocId, '900');
      expect(detail.sourceDocNo, 'XS-202611-00009');
      expect(detail.fulfillmentStatus, 'PARTIAL');
      expect(detail.debtAmount, '72.0000');
      expect(detail.warnings.single, contains('源单'));
      final line = detail.lines.single;
      expect(line.targetWarehouseId, '21');
      expect(line.targetWarehouseName, '分仓');
      expect(line.sourceLineId, '901');
      expect(line.fulfilledQuantity, '0.000000');
      expect(line.returnedQuantity, '0.000000');
      expect(line.countedQuantity, '5.000000');
    });

    test('parses people, account and unapprove flags', () {
      final detail = DocumentDetail.fromJson(<String, Object?>{
        'id': '500',
        'doc_no': 'XS-202611-00001',
        'doc_type': 'SALES_ORDER',
        'doc_date': '2026-11-28',
        'status': 'APPROVED',
        'created_by': '1',
        'created_by_name': '张三',
        'approved_by_name': '李四',
        'salesperson': <String, Object?>{'id': '2', 'name': '王五'},
        'handler': <String, Object?>{'id': '3', 'name': '赵六'},
        'account_id': '9',
        'account_name': '门店现金',
        'can_unapprove': false,
        'unapprove_blocked_reason': 'INVENTORY',
        'lines': <Object?>[],
      });

      expect(detail.createdByName, '张三');
      expect(detail.approvedByName, '李四');
      expect(detail.salesperson?.name, '王五');
      expect(detail.handler?.name, '赵六');
      expect(detail.accountId, '9');
      expect(detail.accountName, '门店现金');
      expect(detail.canUnapprove, isFalse);
      expect(detail.unapproveBlockedReason, 'INVENTORY');
    });

    test('payload serializes non-empty people and account ids', () {
      const line = DocumentLineInput(productId: '1', quantity: '2');
      const payload = DocumentPayload(
        docType: 'SALES_ORDER',
        docDate: '2026-11-28',
        warehouseId: '20',
        salespersonId: '2',
        handlerId: '',
        accountId: '9',
        lines: <DocumentLineInput>[line],
      );
      final json = payload.toJson();
      expect(json['salesperson_id'], '2');
      expect(json.containsKey('handler_id'), isFalse);
      expect(json['account_id'], '9');

      const empty = DocumentPayload(
        docType: 'SALES_ORDER',
        docDate: '2026-11-28',
        warehouseId: '20',
        lines: <DocumentLineInput>[line],
      );
      final emptyJson = empty.toJson();
      expect(emptyJson.containsKey('salesperson_id'), isFalse);
      expect(emptyJson.containsKey('handler_id'), isFalse);
      expect(emptyJson.containsKey('account_id'), isFalse);
    });

    test('payload omits version on create and includes it on update', () {
      const line = DocumentLineInput(
        productId: '1',
        quantity: '2',
        unitId: '3',
        unitPrice: '4.5',
      );
      const create = DocumentPayload(
        docType: 'PURCHASE_RECEIPT',
        docDate: '2026-11-27',
        partnerId: '10',
        warehouseId: '20',
        lines: <DocumentLineInput>[line],
      );
      expect(create.toJson().containsKey('version'), isFalse);

      const update = DocumentPayload(
        docType: 'PURCHASE_RECEIPT',
        docDate: '2026-11-27',
        partnerId: '10',
        warehouseId: '20',
        version: 3,
        lines: <DocumentLineInput>[line],
      );
      expect(update.toJson()['version'], 3);
      final lines = update.toJson()['lines'] as List<Object?>;
      final first = lines.first as Map<String, Object?>;
      expect(first['unit_price'], '4.5');
      expect(first.containsKey('batch_no'), isFalse);
    });
  });

  group('Master data parsing', () {
    test('parses a product with masked prices as null', () {
      final product = Product.fromJson(<String, Object?>{
        'id': '1',
        'code': 'FIN-BM-001',
        'name': '标准标签',
        'category_name': '金属制品',
        'product_type': 'FINISHED',
        'base_unit_id': '3',
        'base_unit_name': '张',
        'spec': '标准规格',
        'track_batch': true,
        'low_safe_stock': '0.000000',
        'enabled': true,
        'default_sku_id': '2',
        'purchase_price': null,
        'retail_price': null,
        'wholesale_price': null,
        'min_price': null,
        'unit_conversions': <Object?>[
          <String, Object?>{
            'unit_id': '4',
            'unit_name': '箱',
            'ratio_to_base': '100',
          },
        ],
      });

      expect(product.typeLabel, '成品');
      expect(product.purchasePrice, isNull);
      expect(product.trackBatch, isTrue);
      expect(product.unitConversions.single.unitName, '箱');
    });

    test('parses product detail stock distribution', () {
      final detail = ProductDetail.fromJson(<String, Object?>{
        'product': <String, Object?>{
          'id': '1',
          'code': 'FIN-1',
          'name': '成品',
          'base_unit_id': '3',
          'base_unit_name': '件',
        },
        'stock_by_warehouse': <Object?>[
          <String, Object?>{
            'warehouse_id': '20',
            'warehouse_name': '主仓',
            'quantity': '12.000000',
          },
          <String, Object?>{
            'warehouse_id': '21',
            'warehouse_name': '分仓',
            'quantity': '3.000000',
          },
        ],
        'stock_total': '15.000000',
        'stock_unit': '件',
        'stock_visible': true,
        'stock_scope_limited': true,
      });

      expect(detail.stockByWarehouse, hasLength(2));
      expect(detail.stockByWarehouse.first.warehouseName, '主仓');
      expect(detail.stockByWarehouse.first.quantity, '12.000000');
      expect(detail.stockTotal, '15.000000');
      expect(detail.stockUnit, '件');
      expect(detail.stockVisible, isTrue);
      expect(detail.stockScopeLimited, isTrue);
    });

    test('parses partner type helpers', () {
      final partner = Partner.fromJson(<String, Object?>{
        'id': '10',
        'code': 'SUP-001',
        'name': '示例供应商',
        'partner_type': 'BOTH',
        'enabled': true,
        'credit_limit': '0.0000',
        'payment_days': 30,
      });
      expect(partner.isSupplier, isTrue);
      expect(partner.isCustomer, isTrue);
      expect(partner.typeLabel, '客户/供应商');
    });
  });

  group('Inventory parsing', () {
    test('parses stock and ledger with masked costs', () {
      final stock = StockItem.fromJson(<String, Object?>{
        'product_id': '1',
        'product_code': 'RAW-METAL-001',
        'product_name': '金属片',
        'sku_id': '2',
        'warehouse_id': '20',
        'warehouse_code': 'MAIN',
        'warehouse_name': '主仓',
        'unit_id': '3',
        'unit_name': '个',
        'quantity': '12.000000',
        'avg_cost': null,
        'stock_amount': null,
        'updated_at': '2026-11-27T14:28:35Z',
      });
      expect(stock.quantity, '12.000000');
      expect(stock.avgCost, isNull);

      final ledger = LedgerEntry.fromJson(<String, Object?>{
        'id': '5',
        'occurred_at': '2026-11-27T14:28:35Z',
        'document_id': '100',
        'doc_no': 'CG-1',
        'doc_type': 'PURCHASE_RECEIPT',
        'product_id': '1',
        'product_code': 'RAW-METAL-001',
        'product_name': '金属片',
        'sku_id': '2',
        'warehouse_id': '20',
        'warehouse_name': '主仓',
        'biz_type': 'PURCHASE_RECEIPT',
        'direction': -1,
        'quantity': '-3.000000',
        'unit_cost': null,
        'amount': null,
        'batch_no': '',
      });
      expect(ledger.isInbound, isFalse);
      expect(ledger.directionLabel, '出');
      expect(ledger.amount, isNull);
    });
  });

  group('Inventory trace parsing', () {
    test('parses sources, nested upstream and nullable costs', () {
      final trace = DocumentTrace.fromJson(<String, Object?>{
        'document': <String, Object?>{
          'id': '100',
          'doc_no': 'XSCK-202611-00001',
          'doc_type': 'SALES_DELIVERY',
          'doc_date': '2026-11-28',
          'status': 'APPROVED',
          'warehouse_id': '20',
          'warehouse_name': '主仓',
          'direction': 'OUT',
        },
        'lines': <Object?>[
          <String, Object?>{
            'line_id': '701',
            'line_no': 1,
            'product_id': '11',
            'product_code': 'FIN-A',
            'product_name': '成品 A',
            'sku_id': '2',
            'unit_name': '件',
            'quantity': '6',
            'batch_no': 'B1',
            'direction': 'OUT',
            'has_source_data': true,
            'no_source_reason': '',
            'sources': <Object?>[
              <String, Object?>{
                'lot_id': '77',
                'quantity': '6',
                'batch_no': 'B0',
                'unit_cost': null,
                'amount': null,
                'origin_type': 'TRANSFER',
                'document': <String, Object?>{
                  'id': '90',
                  'doc_no': 'DB-202611-00001',
                  'doc_type': 'TRANSFER',
                  'doc_date': '2026-11-27',
                },
                'line_id': '902',
                'depth': 1,
                'upstream': <Object?>[
                  <String, Object?>{
                    'lot_id': '66',
                    'quantity': '6',
                    'batch_no': 'B-RAW',
                    'unit_cost': '2.500000',
                    'amount': '15.000000',
                    'origin_type': 'PURCHASE_RECEIPT',
                    'document': <String, Object?>{
                      'id': '80',
                      'doc_no': 'CG-202611-00001',
                      'doc_type': 'PURCHASE_RECEIPT',
                      'doc_date': '2026-11-26',
                    },
                    'depth': 2,
                    'upstream': <Object?>[],
                  },
                ],
              },
            ],
            'consumed_by': <Object?>[],
          },
        ],
        'truncated': true,
        'node_count': 3,
      });

      expect(trace.document.direction, 'OUT');
      expect(trace.truncated, isTrue);
      expect(trace.nodeCount, 3);
      final line = trace.lines.single;
      expect(line.hasSourceData, isTrue);
      expect(line.sources.single.originType, 'TRANSFER');
      expect(line.sources.single.unitCost, isNull);
      expect(line.sources.single.amount, isNull);
      expect(line.sources.single.document?.docNo, 'DB-202611-00001');
      final upstream = line.sources.single.upstream.single;
      expect(upstream.originType, 'PURCHASE_RECEIPT');
      expect(upstream.unitCost, '2.500000');
      expect(upstream.document?.docNo, 'CG-202611-00001');
    });

    test('parses consumed_by for inbound lots', () {
      final trace = DocumentTrace.fromJson(<String, Object?>{
        'document': <String, Object?>{
          'id': '100',
          'doc_no': 'CGRK-1',
          'doc_type': 'PURCHASE_RECEIPT',
          'doc_date': '2026-11-28',
          'status': 'APPROVED',
          'warehouse_id': '20',
          'warehouse_name': '主仓',
          'direction': 'IN',
        },
        'lines': <Object?>[
          <String, Object?>{
            'line_id': '701',
            'line_no': 1,
            'product_id': '11',
            'product_code': 'FIN-A',
            'product_name': '成品 A',
            'sku_id': '2',
            'unit_name': '件',
            'quantity': '6',
            'batch_no': 'B1',
            'direction': 'IN',
            'has_source_data': true,
            'no_source_reason': '',
            'sources': <Object?>[],
            'consumed_by': <Object?>[
              <String, Object?>{
                'document': <String, Object?>{
                  'id': '700',
                  'doc_no': 'XSCK-202611-00001',
                  'doc_type': 'SALES_DELIVERY',
                  'doc_date': '2026-11-29',
                },
                'line_id': '801',
                'quantity': '6',
                'amount': '120.00',
                'date': '2026-11-29',
              },
            ],
          },
        ],
        'truncated': false,
        'node_count': 2,
      });

      final consumer = trace.lines.single.consumedBy.single;
      expect(consumer.document?.docNo, 'XSCK-202611-00001');
      expect(consumer.quantity, '6');
      expect(consumer.amount, '120.00');
      expect(consumer.date, '2026-11-29');
    });
  });

  group('User directory parsing', () {
    test('parses user options', () {
      final option = UserOption.fromJson(<String, Object?>{
        'id': '2',
        'display_name': '王五',
      });
      expect(option.id, '2');
      expect(option.displayName, '王五');
    });
  });

  group('PageResult', () {
    test('reads pagination and trace id from the envelope', () {
      final envelope = Envelope<List<DocumentSummary>>(
        data: <DocumentSummary>[],
        meta: EnvelopeMeta.fromJson(<String, Object?>{
          'page': 2,
          'page_size': 20,
          'total': 45,
          'trace_id': 'trace-1',
        }),
      );
      final page = PageResult.fromEnvelope(envelope);
      expect(page.page, 2);
      expect(page.pageSize, 20);
      expect(page.total, 45);
      expect(page.traceId, 'trace-1');
      expect(page.hasMore, isTrue);
    });
  });
}
