import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_error.dart';
import '../../core/utils/decimal_math.dart';
import '../../data/models/document.dart';
import '../../data/models/document_status.dart';
import '../../data/models/master_data.dart';
import '../../data/repositories/documents_repository.dart';
import 'purchase_receipt_ui.dart';

/// Unit option available for a line (base unit or a product conversion).
@immutable
class UnitChoice {
  const UnitChoice({
    required this.id,
    required this.name,
    this.ratioToBase = '1',
  });

  final String id;
  final String name;
  final String ratioToBase;
}

@immutable
class EditorLine {
  const EditorLine({
    this.localKey = '',
    this.productId = '',
    this.productCode = '',
    this.productName = '',
    this.spec,
    this.skuId = '',
    this.unitId = '',
    this.unitName = '',
    this.unitChoices = const <UnitChoice>[],
    this.quantity = '',
    this.unitPrice = '',
    this.batchNo = '',
    this.remark = '',
    this.trackBatch = false,
  });

  final String localKey;
  final String productId;
  final String productCode;
  final String productName;
  final String? spec;
  final String skuId;
  final String unitId;
  final String unitName;
  final List<UnitChoice> unitChoices;
  final String quantity;
  final String unitPrice;
  final String batchNo;
  final String remark;
  final bool trackBatch;

  String get amount => DecimalMath.multiply(quantity, unitPrice);

  bool get hasProduct => productId.isNotEmpty;

  EditorLine copyWith({
    String? localKey,
    String? productId,
    String? productCode,
    String? productName,
    String? spec,
    String? skuId,
    String? unitId,
    String? unitName,
    List<UnitChoice>? unitChoices,
    String? quantity,
    String? unitPrice,
    String? batchNo,
    String? remark,
    bool? trackBatch,
  }) {
    return EditorLine(
      localKey: localKey ?? this.localKey,
      productId: productId ?? this.productId,
      productCode: productCode ?? this.productCode,
      productName: productName ?? this.productName,
      spec: spec ?? this.spec,
      skuId: skuId ?? this.skuId,
      unitId: unitId ?? this.unitId,
      unitName: unitName ?? this.unitName,
      unitChoices: unitChoices ?? this.unitChoices,
      quantity: quantity ?? this.quantity,
      unitPrice: unitPrice ?? this.unitPrice,
      batchNo: batchNo ?? this.batchNo,
      remark: remark ?? this.remark,
      trackBatch: trackBatch ?? this.trackBatch,
    );
  }

  factory EditorLine.fromProduct(Product product) {
    final choices = <UnitChoice>[
      UnitChoice(id: product.baseUnitId, name: product.baseUnitName),
      for (final conversion in product.unitConversions)
        UnitChoice(
          id: conversion.unitId,
          name: conversion.unitName,
          ratioToBase: conversion.ratioToBase,
        ),
    ];
    return EditorLine(
      productId: product.id,
      productCode: product.code,
      productName: product.name,
      spec: product.spec,
      skuId: product.defaultSkuId,
      unitId: product.baseUnitId,
      unitName: product.baseUnitName,
      unitChoices: choices,
      unitPrice: product.purchasePrice ?? '',
      trackBatch: product.trackBatch,
    );
  }

  factory EditorLine.fromDocument(DocumentLine line) {
    return EditorLine(
      localKey: 'd:${line.id}',
      productId: line.productId,
      productCode: line.productCode,
      productName: line.productName,
      spec: line.spec,
      skuId: line.skuId,
      unitId: line.unitId,
      unitName: line.unitName,
      unitChoices: line.unitId.isEmpty
          ? const <UnitChoice>[]
          : <UnitChoice>[UnitChoice(id: line.unitId, name: line.unitName)],
      quantity: line.quantity,
      unitPrice: line.unitPrice ?? '',
      batchNo: line.batchNo,
      remark: line.remark,
    );
  }

  DocumentLineInput toInput() {
    return DocumentLineInput(
      productId: productId,
      skuId: skuId,
      unitId: unitId,
      quantity: quantity,
      unitPrice: unitPrice,
      batchNo: batchNo,
      remark: remark,
    );
  }
}

@immutable
class PurchaseEditorState {
  const PurchaseEditorState({
    required this.documentId,
    required this.docDate,
    this.docNo = '',
    this.status = DocumentStatus.draft,
    this.version = 0,
    this.partner,
    this.warehouse,
    this.remark = '',
    this.lines = const <EditorLine>[],
    this.loading = false,
    this.busy = false,
    this.dirty = false,
    this.error,
    this.traceId,
  });

  final String documentId;
  final String docNo;
  final String status;
  final int version;
  final DateTime docDate;
  final NameRef? partner;
  final NameRef? warehouse;
  final String remark;
  final List<EditorLine> lines;
  final bool loading;
  final bool busy;
  final bool dirty;
  final String? error;
  final String? traceId;

  bool get isNew => documentId.isEmpty;
  bool get editable => DocumentStatus.isEditable(status);

  String get totalQty => DecimalMath.sum(lines.map((line) => line.quantity));
  String get totalAmount => DecimalMath.sum(lines.map((line) => line.amount));

  PurchaseEditorState copyWith({
    String? documentId,
    String? docNo,
    String? status,
    int? version,
    DateTime? docDate,
    NameRef? partner,
    NameRef? warehouse,
    String? remark,
    List<EditorLine>? lines,
    bool? loading,
    bool? busy,
    bool? dirty,
    String? error,
    String? traceId,
    bool clearPartner = false,
    bool clearWarehouse = false,
    bool clearError = false,
  }) {
    return PurchaseEditorState(
      documentId: documentId ?? this.documentId,
      docNo: docNo ?? this.docNo,
      status: status ?? this.status,
      version: version ?? this.version,
      docDate: docDate ?? this.docDate,
      partner: clearPartner ? null : partner ?? this.partner,
      warehouse: clearWarehouse ? null : warehouse ?? this.warehouse,
      remark: remark ?? this.remark,
      lines: lines ?? this.lines,
      loading: loading ?? this.loading,
      busy: busy ?? this.busy,
      dirty: dirty ?? this.dirty,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

@immutable
class EditorActionOutcome {
  const EditorActionOutcome._({
    required this.ok,
    this.conflict = false,
    this.message,
    this.traceId,
  });

  const EditorActionOutcome.success([String? message])
    : this._(ok: true, message: message);

  const EditorActionOutcome.failure(
    String message, {
    bool conflict = false,
    String? traceId,
  }) : this._(
         ok: false,
         message: message,
         conflict: conflict,
         traceId: traceId,
       );

  final bool ok;
  final bool conflict;
  final String? message;
  final String? traceId;
}

class PurchaseEditorController extends Notifier<PurchaseEditorState> {
  PurchaseEditorController(this.initialDocumentId);

  final String initialDocumentId;
  bool _disposed = false;
  int _lineSeq = 0;

  @override
  PurchaseEditorState build() {
    ref.onDispose(() => _disposed = true);
    final state = PurchaseEditorState(
      documentId: initialDocumentId,
      docDate: _today(),
      loading: initialDocumentId.isNotEmpty,
    );
    if (initialDocumentId.isNotEmpty) {
      Future<void>.microtask(load);
    }
    return state;
  }

  DocumentsRepository get _repository => ref.read(documentsRepositoryProvider);

  Future<void> load() async {
    final id = state.documentId;
    if (id.isEmpty) return;
    state = state.copyWith(loading: true, clearError: true);
    try {
      final detail = await _repository.getDocument(id);
      if (_disposed) return;
      _applyDetail(detail, loading: false);
    } on ApiException catch (error) {
      if (_disposed) return;
      state = state.copyWith(
        loading: false,
        error: error.message,
        traceId: error.traceId,
      );
    } on Exception catch (error) {
      if (_disposed) return;
      state = state.copyWith(loading: false, error: error.toString());
    }
  }

  void setDate(DateTime date) {
    state = state.copyWith(docDate: date, dirty: true, clearError: true);
  }

  void setPartner(Partner partner) {
    state = state.copyWith(
      partner: NameRef(id: partner.id, name: partner.name),
      dirty: true,
      clearError: true,
    );
  }

  void setWarehouse(Warehouse warehouse) {
    state = state.copyWith(
      warehouse: NameRef(id: warehouse.id, name: warehouse.name),
      dirty: true,
      clearError: true,
    );
  }

  void setRemark(String remark) {
    state = state.copyWith(remark: remark, dirty: true);
  }

  void upsertLine(EditorLine line) {
    final key = line.localKey.isEmpty
        ? 'n:${DateTime.now().microsecondsSinceEpoch}:${_lineSeq++}'
        : line.localKey;
    final updated = line.copyWith(localKey: key);
    final index = state.lines.indexWhere((item) => item.localKey == key);
    final lines = <EditorLine>[...state.lines];
    if (index >= 0) {
      lines[index] = updated;
    } else {
      lines.add(updated);
    }
    state = state.copyWith(lines: lines, dirty: true, clearError: true);
  }

  void removeLine(String localKey) {
    state = state.copyWith(
      lines: state.lines
          .where((line) => line.localKey != localKey)
          .toList(growable: false),
      dirty: true,
      clearError: true,
    );
  }

  Future<EditorActionOutcome> saveDraft() async {
    if (state.busy) {
      return const EditorActionOutcome.failure('正在处理，请稍候');
    }
    final validation = _validate();
    if (validation != null) {
      state = state.copyWith(error: validation);
      return EditorActionOutcome.failure(validation);
    }

    state = state.copyWith(busy: true, clearError: true);
    final wasNew = state.isNew;
    final expectedVersion = state.version;
    try {
      final detail = wasNew
          ? await _repository.createDocument(_payload(version: null))
          : await _repository.updateDocument(
              state.documentId,
              _payload(version: expectedVersion),
            );
      if (_disposed) return const EditorActionOutcome.failure('页面已关闭');
      // The M1 server bumps the stored version on PUT but returns the zero
      // value in the response DTO. Reconcile locally so the next save uses the
      // real optimistic-lock version instead of false-conflicting.
      _applyDetail(
        detail,
        loading: false,
        minimumVersion: wasNew ? null : expectedVersion + 1,
      );
      return const EditorActionOutcome.success('草稿已保存');
    } on ApiException catch (error) {
      return _failure(error);
    } on Exception catch (error) {
      return _failureMessage(error.toString());
    }
  }

  Future<EditorActionOutcome> submit() => _saveThen('submit');

  Future<EditorActionOutcome> approve() => _transition('approve', '已审核');

  Future<EditorActionOutcome> unapprove() => _transition('unapprove', '已反审核');

  Future<EditorActionOutcome> voidDocument() => _transition('void', '已作废');

  Future<EditorActionOutcome> _saveThen(String action) async {
    if (state.isNew || state.dirty) {
      final saved = await saveDraft();
      if (!saved.ok) return saved;
    }
    return _transition(action, action == 'submit' ? '已提交' : '操作成功');
  }

  Future<EditorActionOutcome> _transition(
    String action,
    String successMessage,
  ) async {
    if (state.busy) {
      return const EditorActionOutcome.failure('正在处理，请稍候');
    }
    if (state.documentId.isEmpty) {
      return const EditorActionOutcome.failure('请先保存草稿');
    }
    state = state.copyWith(busy: true, clearError: true);
    try {
      final detail = switch (action) {
        'submit' => await _repository.submit(state.documentId),
        'approve' => await _repository.approve(state.documentId),
        'unapprove' => await _repository.unapprove(state.documentId),
        'void' => await _repository.voidDocument(state.documentId),
        _ => throw StateError('unknown action $action'),
      };
      if (_disposed) return const EditorActionOutcome.failure('页面已关闭');
      _applyDetail(detail, loading: false);
      return EditorActionOutcome.success(successMessage);
    } on ApiException catch (error) {
      return _failure(error);
    } on Exception catch (error) {
      return _failureMessage(error.toString());
    }
  }

  void _applyDetail(
    DocumentDetail detail, {
    required bool loading,
    int? minimumVersion,
  }) {
    final resolvedVersion =
        minimumVersion != null && detail.version < minimumVersion
        ? minimumVersion
        : detail.version;
    state = PurchaseEditorState(
      documentId: detail.id,
      docNo: detail.docNo,
      status: detail.status,
      version: resolvedVersion,
      docDate: _parseDate(detail.docDate),
      partner: detail.partner,
      warehouse: detail.warehouse,
      remark: detail.remark,
      lines: List<EditorLine>.unmodifiable(
        detail.lines.map(EditorLine.fromDocument),
      ),
      loading: loading,
      busy: false,
      dirty: false,
      traceId: state.traceId,
    );
  }

  EditorActionOutcome _failure(ApiException error) {
    state = state.copyWith(
      busy: false,
      error: error.message,
      traceId: error.traceId,
    );
    return EditorActionOutcome.failure(
      error.message,
      conflict: error.statusCode == 409,
      traceId: error.traceId,
    );
  }

  EditorActionOutcome _failureMessage(String message) {
    state = state.copyWith(busy: false, error: message);
    return EditorActionOutcome.failure(message);
  }

  String? _validate() {
    if (state.partner == null) return '请选择供应商';
    if (state.warehouse == null) return '请选择仓库';
    if (state.lines.isEmpty) return '请至少添加一条明细';
    for (var index = 0; index < state.lines.length; index++) {
      final line = state.lines[index];
      final no = index + 1;
      if (!line.hasProduct) return '第 $no 行尚未选择商品';
      if (!DecimalMath.isPositive(line.quantity)) {
        return '第 $no 行数量必须大于 0';
      }
      if (line.unitPrice.isNotEmpty && !DecimalMath.isValid(line.unitPrice)) {
        return '第 $no 行单价格式不正确';
      }
      if (DecimalMath.isNegative(line.unitPrice)) {
        return '第 $no 行单价不能为负数';
      }
    }
    return null;
  }

  DocumentPayload _payload({required int? version}) {
    return DocumentPayload(
      docType: PurchaseReceiptUi.docType,
      docDate: _formatDate(state.docDate),
      partnerId: state.partner?.id ?? '',
      warehouseId: state.warehouse?.id ?? '',
      remark: state.remark.trim(),
      version: version,
      lines: state.lines.map((line) => line.toInput()).toList(growable: false),
    );
  }

  static DateTime _today() {
    final now = DateTime.now();
    return DateTime(now.year, now.month, now.day);
  }

  static DateTime _parseDate(String raw) {
    final parsed = DateTime.tryParse(raw);
    return parsed == null
        ? _today()
        : DateTime(parsed.year, parsed.month, parsed.day);
  }

  static String _formatDate(DateTime date) {
    final month = date.month.toString().padLeft(2, '0');
    final day = date.day.toString().padLeft(2, '0');
    return '${date.year}-$month-$day';
  }
}

final purchaseEditorControllerProvider = NotifierProvider.autoDispose
    .family<PurchaseEditorController, PurchaseEditorState, String>(
      PurchaseEditorController.new,
    );
