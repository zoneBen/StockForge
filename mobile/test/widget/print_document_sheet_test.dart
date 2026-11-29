import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/data/models/printing.dart';
import 'package:stockforge_mobile/data/repositories/printing_repository.dart';
import 'package:stockforge_mobile/features/printing/print_document_sheet.dart';

class _FakePrintingRepository implements PrintingRepository {
  _FakePrintingRepository(this.templates);

  final List<PrintTemplate> templates;
  int renderCalls = 0;
  PrintJob? createResult;
  PrintJob? pollResult;
  String? lastPrinterName;
  List<ServerPrinter> printers = const <ServerPrinter>[
    ServerPrinter(name: 'Office', isDefault: true),
    ServerPrinter(name: 'Reception', isDefault: false),
  ];

  @override
  Future<List<PrintTemplate>> listTemplates({String? docType}) async {
    return templates.where((template) => template.docType == docType).toList();
  }

  @override
  Future<List<ServerPrinter>> listPrinters() async => printers;

  @override
  Future<PrintRenderResult> render({
    required String docType,
    required String docId,
    String? templateId,
    int copies = 1,
  }) async {
    renderCalls += 1;
    throw StateError('render should not run in this test');
  }

  @override
  Future<PrintRenderResult> renderBatch({
    required String docType,
    required List<String> docIds,
    String? templateId,
  }) async {
    throw StateError('renderBatch should not run in this test');
  }

  @override
  Future<PrintJob> createJob({
    required String docType,
    required String docId,
    int copies = 1,
    String? templateId,
    String? printerName,
  }) async {
    lastPrinterName = printerName;
    final job = createResult;
    if (job == null) {
      throw StateError('createJob should not run in this test');
    }
    return job;
  }

  @override
  Future<PrintJob> getJob(String id) async {
    final job = pollResult;
    if (job == null) {
      throw StateError('getJob should not run in this test');
    }
    return job;
  }
}

void main() {
  final templates = <PrintTemplate>[
    PrintTemplate.fromJson(<String, Object?>{
      'id': '1',
      'code': 'SALES_DELIVERY',
      'name': '送货单（内置）',
      'doc_type': 'SALES_DELIVERY',
      'status': 'ACTIVE',
      'current_version': 1,
      'is_default': true,
      'page_size': 'A4',
      'orientation': 'PORTRAIT',
    }),
    PrintTemplate.fromJson(<String, Object?>{
      'id': '2',
      'code': 'OLD',
      'name': '旧版送货单',
      'doc_type': 'SALES_DELIVERY',
      'status': 'INACTIVE',
      'current_version': 4,
    }),
  ];

  Future<_FakePrintingRepository> pumpSheet(
    WidgetTester tester, {
    String docType = 'SALES_DELIVERY',
    String initialTemplateCode = '',
    List<PrintTemplate>? customTemplates,
  }) async {
    final repository = _FakePrintingRepository(customTemplates ?? templates);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [printingRepositoryProvider.overrideWithValue(repository)],
        child: MaterialApp(
          home: Scaffold(
            body: PrintDocumentSheet(
              docType: docType,
              docId: '42',
              docNo: 'XSCK-0001',
              initialTemplateCode: initialTemplateCode,
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    return repository;
  }

  testWidgets('lists only active templates and defaults to auto match', (
    tester,
  ) async {
    await pumpSheet(tester);

    expect(find.byKey(const ValueKey('print_template_select')), findsOneWidget);
    expect(find.text('自动匹配（客户绑定 → 默认 → 内置）'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('print_template_select')));
    await tester.pumpAndSettle();

    expect(find.text('送货单（内置） · v1 · 默认'), findsOneWidget);
    expect(find.textContaining('旧版送货单'), findsNothing);
  });

  testWidgets('preselects the active contract template by code', (
    tester,
  ) async {
    final salesTemplates = <PrintTemplate>[
      PrintTemplate.fromJson(<String, Object?>{
        'id': '11',
        'code': 'BUILTIN_SALES_CONTRACT',
        'name': '销售合同（内置）',
        'doc_type': 'SALES_ORDER',
        'status': 'ACTIVE',
        'current_version': 1,
        'is_default': false,
      }),
      PrintTemplate.fromJson(<String, Object?>{
        'id': '12',
        'code': 'OTHER',
        'name': '其他模板',
        'doc_type': 'SALES_ORDER',
        'status': 'ACTIVE',
        'current_version': 1,
        'is_default': true,
      }),
    ];
    await pumpSheet(
      tester,
      docType: 'SALES_ORDER',
      initialTemplateCode: 'BUILTIN_SALES_CONTRACT',
      customTemplates: salesTemplates,
    );

    expect(find.text('销售合同（内置） · v1'), findsOneWidget);
    expect(find.byKey(const ValueKey('print_preset_notice')), findsNothing);
  });

  testWidgets(
    'falls back to auto match when the contract template is missing',
    (tester) async {
      await pumpSheet(
        tester,
        docType: 'SALES_ORDER',
        initialTemplateCode: 'BUILTIN_SALES_CONTRACT',
        customTemplates: <PrintTemplate>[
          PrintTemplate.fromJson(<String, Object?>{
            'id': '12',
            'code': 'OTHER',
            'name': '其他模板',
            'doc_type': 'SALES_ORDER',
            'status': 'ACTIVE',
            'current_version': 1,
          }),
        ],
      );

      expect(find.byKey(const ValueKey('print_preset_notice')), findsOneWidget);
      expect(find.text('未找到销售合同模板，已回退默认模板'), findsOneWidget);
      expect(find.text('自动匹配（客户绑定 → 默认 → 内置）'), findsOneWidget);
    },
  );

  testWidgets('queues a server print job and shows its status', (tester) async {
    final repository = _FakePrintingRepository(templates);
    repository.createResult = PrintJob.fromJson(<String, Object?>{
      'id': '9',
      'status': 'PENDING',
      'doc_type': 'SALES_DELIVERY',
      'doc_id': '42',
      'doc_no': 'XSCK-0001',
      'copies': 1,
      'created_at': '2026-11-28T10:00:00Z',
    });
    repository.pollResult = PrintJob.fromJson(<String, Object?>{
      'id': '9',
      'status': 'SUCCESS',
      'doc_type': 'SALES_DELIVERY',
      'doc_id': '42',
      'doc_no': 'XSCK-0001',
      'copies': 1,
      'created_at': '2026-11-28T10:00:00Z',
    });
    await tester.pumpWidget(
      ProviderScope(
        overrides: [printingRepositoryProvider.overrideWithValue(repository)],
        child: const MaterialApp(
          home: Scaffold(
            body: PrintDocumentSheet(
              docType: 'SALES_DELIVERY',
              docId: '42',
              docNo: 'XSCK-0001',
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const ValueKey('print_server_job')));
    await tester.pump();
    expect(
      find.byKey(const ValueKey('print_server_job_status')),
      findsOneWidget,
    );
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpAndSettle();
    expect(find.textContaining('已发送到打印机'), findsOneWidget);
    // The server's default printer is selected by default.
    expect(repository.lastPrinterName, 'Office');
  });

  testWidgets('selects a template default printer when a template is chosen', (
    tester,
  ) async {
    final repository = _FakePrintingRepository(templates);
    final withDefault = PrintTemplate.fromJson(<String, Object?>{
      'id': '3',
      'code': 'SALES_DELIVERY_TEMPLATE',
      'name': '送货单（模板默认打印机）',
      'doc_type': 'SALES_DELIVERY',
      'status': 'ACTIVE',
      'current_version': 1,
      'is_default': false,
      'page_size': 'A4',
      'orientation': 'PORTRAIT',
      'default_printer': 'Reception',
    });
    repository.templates.add(withDefault);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [printingRepositoryProvider.overrideWithValue(repository)],
        child: const MaterialApp(
          home: Scaffold(
            body: PrintDocumentSheet(
              docType: 'SALES_DELIVERY',
              docId: '42',
              docNo: 'XSCK-0001',
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const ValueKey('print_template_select')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('送货单（模板默认打印机） · v1').last);
    await tester.pumpAndSettle();

    expect(
      find.byKey(const ValueKey('print_printer_select_2_Reception')),
      findsOneWidget,
    );
  });

  testWidgets('copies stay within 1..99', (tester) async {
    await pumpSheet(tester);

    expect(
      tester
          .widget<Text>(find.byKey(const ValueKey('print_copies_value')))
          .data,
      '1',
    );
    await tester.tap(find.byKey(const ValueKey('print_copies_plus')));
    await tester.pump();
    expect(
      tester
          .widget<Text>(find.byKey(const ValueKey('print_copies_value')))
          .data,
      '2',
    );

    await tester.tap(find.byKey(const ValueKey('print_copies_minus')));
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('print_copies_minus')));
    await tester.pump();
    expect(
      tester
          .widget<Text>(find.byKey(const ValueKey('print_copies_value')))
          .data,
      '1',
    );
  });
}
