import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_error.dart';
import '../../core/utils/date_utils.dart';
import '../../core/utils/decimal_math.dart';
import '../../core/utils/money.dart';
import '../../data/models/document.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/document_status.dart';
import '../../data/models/master_data.dart';
import '../../data/repositories/documents_repository.dart';
import 'document_editor_models.dart';
import 'document_source_models.dart';

class DocumentEditorController extends Notifier<DocumentEditorState> {
  DocumentEditorController(this.args);

  final DocumentEditorArgs args;
  bool _disposed = false;
  int _lineSeq = 0;

  DocumentTypeSpec get spec => DocumentTypes.of(args.docType);

  @override
  DocumentEditorState build() {
    ref.onDispose(() => _disposed = true);
    final state = DocumentEditorState(
      docType: spec.code,
      documentId: args.documentId,
      docDate: _today(),
      loading: args.documentId.isNotEmpty,
    );
    if (args.documentId.isNotEmpty) {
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
      final source = await _loadSourceForDetail(detail);
      if (_disposed) return;
      _applyDetail(detail, loading: false, source: source);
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

  Future<SourceDocInfo?> _loadSourceForDetail(DocumentDetail detail) async {
    final sourceId = detail.sourceDocId;
    if (sourceId == null || sourceId.isEmpty) return null;
    final placeholder = SourceDocInfo(
      id: sourceId,
      docNo: detail.sourceDocNo,
      docType: spec.sourceType,
      status: '',
    );
    try {
      final sourceDetail = await _repository.getDocument(sourceId);
      return SourceDocInfo.fromDetail(sourceDetail, isReturn: spec.isReturn);
    } on ApiException catch (error) {
      return placeholder.failure(error.message);
    } on Exception catch (error) {
      return placeholder.failure(error.toString());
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

  /// Null sets the server default (current user).
  void setSalesperson(NameRef? salesperson) {
    state = state.copyWith(
      salesperson: salesperson,
      clearSalesperson: salesperson == null,
      dirty: true,
      clearError: true,
    );
  }

  /// Null sets the server default (current user).
  void setHandler(NameRef? handler) {
    state = state.copyWith(
      handler: handler,
      clearHandler: handler == null,
      dirty: true,
      clearError: true,
    );
  }

  /// Null clears the account so the server auto-matches the payment method.
  void setAccount(NameRef? account) {
    state = state.copyWith(
      accountId: account?.id ?? '',
      accountName: account?.name ?? '',
      clearAccount: account == null,
      dirty: true,
      clearError: true,
    );
  }

  void upsertLine(DocLineDraft line) {
    final key = line.localKey.isEmpty
        ? 'n:${DateTime.now().microsecondsSinceEpoch}:${_lineSeq++}'
        : line.localKey;
    final updated = line.copyWith(localKey: key);
    final index = state.lines.indexWhere((item) => item.localKey == key);
    final lines = <DocLineDraft>[...state.lines];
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

  /// Links an approved source document and prefills remaining source lines.
  Future<EditorActionOutcome> selectSource(
    DocumentSummary summary, {
    bool replaceLines = true,
  }) async {
    if (state.busy) {
      return const EditorActionOutcome.failure('正在处理，请稍候');
    }
    if (!spec.hasSource) {
      return const EditorActionOutcome.failure('该单据不支持关联源单');
    }
    state = state.copyWith(busy: true, clearError: true);
    try {
      final detail = await _repository.getDocument(summary.id);
      if (_disposed) return const EditorActionOutcome.failure('页面已关闭');
      if (detail.docType != spec.sourceType) {
        return _failureMessage('源单类型不正确');
      }
      const usableStatuses = <String>{
        DocumentStatus.approved,
        'COMPLETED',
        'PARTIALLY_COMPLETED',
      };
      if (!usableStatuses.contains(detail.status)) {
        return _failureMessage('源单必须已审核');
      }
      final source = SourceDocInfo.fromDetail(detail, isReturn: spec.isReturn);
      final prefills = _prefillSourceLines(source);
      state = state.copyWith(
        sourceDoc: source,
        partner: source.partner,
        warehouse: source.warehouse,
        lines: replaceLines ? prefills : state.lines,
        warnings: const <String>[],
        busy: false,
        dirty: true,
        clearError: true,
      );
      if (prefills.isEmpty) {
        return const EditorActionOutcome.success('已关联源单，但源单已无可操作数量');
      }
      return EditorActionOutcome.success('已关联源单，预填 ${prefills.length} 行');
    } on ApiException catch (error) {
      return _failure(error);
    } on Exception catch (error) {
      return _failureMessage(error.toString());
    }
  }

  void clearSource() {
    state = state.copyWith(
      sourceDoc: null,
      lines: state.lines
          .where((line) => !line.isSourceLinked)
          .toList(growable: false),
      warnings: const <String>[],
      dirty: true,
      clearError: true,
      clearSource: true,
    );
  }

  EditorActionOutcome addSourceLine(String sourceLineId) {
    final source = state.sourceDoc;
    if (source == null) {
      return const EditorActionOutcome.failure('请先选择源单');
    }
    SourceLineOption? option;
    for (final line in source.lines) {
      if (line.id == sourceLineId) {
        option = line;
        break;
      }
    }
    if (option == null) {
      return const EditorActionOutcome.failure('源单行不存在');
    }
    if (state.lines.any((line) => line.sourceLineId == sourceLineId)) {
      return const EditorActionOutcome.failure('该源单行已添加');
    }
    if (!option.hasRemaining) {
      return const EditorActionOutcome.failure('该源单行已无剩余数量');
    }
    upsertLine(option.toDraft());
    return const EditorActionOutcome.success('已添加源单行');
  }

  EditorActionOutcome addAllRemainingSourceLines() {
    final source = state.sourceDoc;
    if (source == null) {
      return const EditorActionOutcome.failure('请先选择源单');
    }
    final existing = state.lines
        .map((line) => line.sourceLineId)
        .where((id) => id.isNotEmpty)
        .toSet();
    final additions = <DocLineDraft>[];
    for (final option in source.lines) {
      if (!option.hasRemaining || existing.contains(option.id)) continue;
      additions.add(option.toDraft());
    }
    if (additions.isEmpty) {
      return const EditorActionOutcome.success('没有可添加的剩余源单行');
    }
    state = state.copyWith(
      lines: <DocLineDraft>[...state.lines, ...additions],
      dirty: true,
      clearError: true,
    );
    return EditorActionOutcome.success('已添加 ${additions.length} 行');
  }

  List<DocLineDraft> _prefillSourceLines(SourceDocInfo source) {
    return <DocLineDraft>[
      for (final option in source.lines)
        if (option.hasRemaining) option.toDraft(),
    ];
  }

  String defaultPriceFor(Product product) {
    if (!spec.priced) return '';
    return switch (spec.code) {
      DocumentTypes.purchaseReceipt ||
      DocumentTypes.purchaseReturn => product.purchasePrice ?? '',
      DocumentTypes.salesOrder ||
      DocumentTypes.salesDelivery ||
      DocumentTypes.salesReturn => DocLineDraft.sellingPrice(product),
      DocumentTypes.retailSale ||
      DocumentTypes.retailReturn => product.retailPrice ?? '',
      _ => '',
    };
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
      // The server bumps the stored version on PUT but has returned 0 in some
      // builds; reconcile locally so the next save uses the real version.
      _applyDetail(
        detail,
        loading: false,
        minimumVersion: wasNew ? null : expectedVersion + 1,
        source: state.sourceDoc,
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
      _applyDetail(detail, loading: false, source: state.sourceDoc);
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
    SourceDocInfo? source,
  }) {
    final resolvedVersion =
        minimumVersion != null && detail.version < minimumVersion
        ? minimumVersion
        : detail.version;
    final enriched = _enrichLines(detail.lines, source);
    state = DocumentEditorState(
      docType: spec.code,
      documentId: detail.id,
      docNo: detail.docNo,
      status: detail.status,
      fulfillmentStatus: detail.fulfillmentStatus,
      version: resolvedVersion,
      docDate: DateFmt.parseDocDate(detail.docDate),
      partner: detail.partner,
      warehouse: detail.warehouse,
      sourceDoc: source,
      paymentMethod: detail.paymentMethod,
      salesperson: detail.salesperson,
      handler: detail.handler,
      accountId: detail.accountId ?? '',
      accountName: detail.accountName,
      createdByName: detail.createdByName,
      approvedByName: detail.approvedByName,
      canUnapprove: detail.canUnapprove,
      unapproveBlockedReason: detail.unapproveBlockedReason,
      remark: detail.remark,
      lines: enriched,
      warnings: detail.warnings,
      loading: loading,
      busy: false,
      dirty: false,
      traceId: state.traceId,
    );
  }

  List<DocLineDraft> _enrichLines(
    List<DocumentLine> lines,
    SourceDocInfo? source,
  ) {
    return List<DocLineDraft>.unmodifiable(
      lines.map((line) {
        final draft = DocLineDraft.fromDocument(line, counted: spec.counted);
        if (source == null || draft.sourceLineId.isEmpty) return draft;
        for (final option in source.lines) {
          if (option.id != draft.sourceLineId) continue;
          return draft.copyWith(
            sourceOrdered: option.quantity,
            sourceFulfilled: option.fulfilledQuantity,
            sourceReturned: option.returnedQuantity,
            sourceRemaining: option.remainingQuantity,
          );
        }
        return draft;
      }),
    );
  }

  /// Only version/state conflicts show the reload panel; inventory shortages
  /// and downstream blockers share HTTP 409 but are ordinary business errors.
  bool _isDocumentConflict(String? code) =>
      code == 'VERSION_CONFLICT' || code == 'INVALID_STATE';

  EditorActionOutcome _failure(ApiException error) {
    state = state.copyWith(
      busy: false,
      error: error.message,
      traceId: error.traceId,
    );
    return EditorActionOutcome.failure(
      error.message,
      conflict: _isDocumentConflict(error.code),
      traceId: error.traceId,
    );
  }

  EditorActionOutcome _failureMessage(String message) {
    state = state.copyWith(busy: false, error: message);
    return EditorActionOutcome.failure(message);
  }

  String? _validate() {
    if (spec.hasPartner && state.partner == null) {
      return '请选择${spec.partnerFieldLabel}';
    }
    if (state.warehouse == null) {
      return '请选择${spec.warehouseFieldLabel}';
    }
    if (state.lines.isEmpty) return '请至少添加一条明细';
    final counted = <String>{};
    for (var index = 0; index < state.lines.length; index++) {
      final line = state.lines[index];
      final no = index + 1;
      if (!line.hasProduct) return '第 $no 行尚未选择商品';
      if (spec.counted) {
        if (!DecimalMath.isValid(line.countedQuantity)) {
          return '第 $no 行实盘数量格式不正确';
        }
        if (DecimalMath.isNegative(line.countedQuantity)) {
          return '第 $no 行实盘数量不能为负数';
        }
        final key = '${line.productId}:${line.skuId}';
        if (!counted.add(key)) {
          return '第 $no 行商品重复，盘点单同一商品只能出现一次';
        }
      } else {
        if (!DecimalMath.isPositive(line.quantity)) {
          return '第 $no 行数量必须大于 0';
        }
      }
      if (spec.priced) {
        if (line.unitPrice.isNotEmpty && !DecimalMath.isValid(line.unitPrice)) {
          return '第 $no 行单价格式不正确';
        }
        if (DecimalMath.isNegative(line.unitPrice)) {
          return '第 $no 行单价不能为负数';
        }
      }
      if (spec.nextWarehouse) {
        final target = line.targetWarehouse;
        if (target == null || target.id.isEmpty) {
          return '第 $no 行请选择调入仓库';
        }
        if (target.id == state.warehouse?.id) {
          return '第 $no 行调入仓库不能与调出仓库相同';
        }
      }
      if (state.hasSource && !line.isSourceLinked) {
        return '第 $no 行必须关联源单行';
      }
      if (line.isSourceLinked && line.sourceRemaining.isNotEmpty) {
        final over = DecimalMath.compare(line.quantity, line.sourceRemaining);
        if (over != null && over > 0) {
          return '第 $no 行数量 ${Money.formatQuantity(line.quantity)} '
              '超过源单剩余 ${Money.formatQuantity(line.sourceRemaining)}';
        }
      }
    }
    return null;
  }

  DocumentPayload _payload({required int? version}) {
    return DocumentPayload(
      docType: spec.code,
      docDate: DateFmt.formatDocDate(state.docDate),
      partnerId: state.partner?.id ?? '',
      warehouseId: state.warehouse?.id ?? '',
      sourceDocId: state.sourceDoc?.id ?? '',
      paymentMethod: state.paymentMethod,
      salespersonId: state.salesperson?.id ?? '',
      handlerId: state.handler?.id ?? '',
      accountId: state.accountId,
      remark: state.remark.trim(),
      version: version,
      lines: state.lines
          .map(
            (line) => line.toInput(counted: spec.counted, priced: spec.priced),
          )
          .toList(growable: false),
    );
  }

  static DateTime _today() {
    final now = DateTime.now();
    return DateTime(now.year, now.month, now.day);
  }
}

final documentEditorControllerProvider = NotifierProvider.autoDispose
    .family<DocumentEditorController, DocumentEditorState, DocumentEditorArgs>(
      DocumentEditorController.new,
    );
