import 'package:flutter/foundation.dart';

import '../../core/utils/decimal_math.dart';
import '../../core/utils/money.dart';
import '../../data/models/document.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/document_status.dart';
import '../../data/models/master_data.dart';
import 'document_source_models.dart';

/// Riverpod family key for the generic document editor.
typedef DocumentEditorArgs = ({String docType, String documentId});

/// Unit option available for an editor line.
@immutable
class DocUnitChoice {
  const DocUnitChoice({
    required this.id,
    required this.name,
    this.ratioToBase = '1',
  });

  final String id;
  final String name;
  final String ratioToBase;
}

/// One editable line in the generic document editor.
@immutable
class DocLineDraft {
  const DocLineDraft({
    this.localKey = '',
    this.sourceLineId = '',
    this.productId = '',
    this.productCode = '',
    this.productName = '',
    this.spec,
    this.skuId = '',
    this.unitId = '',
    this.unitName = '',
    this.unitChoices = const <DocUnitChoice>[],
    this.quantity = '',
    this.countedQuantity = '',
    this.unitPrice = '',
    this.targetWarehouse,
    this.batchNo = '',
    this.remark = '',
    this.trackBatch = false,
    this.sourceOrdered = '',
    this.sourceFulfilled = '',
    this.sourceReturned = '',
    this.sourceRemaining = '',
  });

  final String localKey;
  final String sourceLineId;
  final String productId;
  final String productCode;
  final String productName;
  final String? spec;
  final String skuId;
  final String unitId;
  final String unitName;
  final List<DocUnitChoice> unitChoices;
  final String quantity;
  final String countedQuantity;
  final String unitPrice;
  final NameRef? targetWarehouse;
  final String batchNo;
  final String remark;
  final bool trackBatch;

  /// Source line snapshots, used to show fulfilled/returned/remaining.
  final String sourceOrdered;
  final String sourceFulfilled;
  final String sourceReturned;
  final String sourceRemaining;

  String get amount => DecimalMath.multiply(quantity, unitPrice);
  bool get hasProduct => productId.isNotEmpty;
  bool get isSourceLinked => sourceLineId.isNotEmpty;
  String get displayQuantity =>
      countedQuantity.isNotEmpty ? countedQuantity : quantity;

  DocLineDraft copyWith({
    String? localKey,
    String? sourceLineId,
    String? productId,
    String? productCode,
    String? productName,
    String? spec,
    String? skuId,
    String? unitId,
    String? unitName,
    List<DocUnitChoice>? unitChoices,
    String? quantity,
    String? countedQuantity,
    String? unitPrice,
    NameRef? targetWarehouse,
    String? batchNo,
    String? remark,
    bool? trackBatch,
    String? sourceOrdered,
    String? sourceFulfilled,
    String? sourceReturned,
    String? sourceRemaining,
    bool clearTarget = false,
  }) {
    return DocLineDraft(
      localKey: localKey ?? this.localKey,
      sourceLineId: sourceLineId ?? this.sourceLineId,
      productId: productId ?? this.productId,
      productCode: productCode ?? this.productCode,
      productName: productName ?? this.productName,
      spec: spec ?? this.spec,
      skuId: skuId ?? this.skuId,
      unitId: unitId ?? this.unitId,
      unitName: unitName ?? this.unitName,
      unitChoices: unitChoices ?? this.unitChoices,
      quantity: quantity ?? this.quantity,
      countedQuantity: countedQuantity ?? this.countedQuantity,
      unitPrice: unitPrice ?? this.unitPrice,
      targetWarehouse: clearTarget
          ? null
          : targetWarehouse ?? this.targetWarehouse,
      batchNo: batchNo ?? this.batchNo,
      remark: remark ?? this.remark,
      trackBatch: trackBatch ?? this.trackBatch,
      sourceOrdered: sourceOrdered ?? this.sourceOrdered,
      sourceFulfilled: sourceFulfilled ?? this.sourceFulfilled,
      sourceReturned: sourceReturned ?? this.sourceReturned,
      sourceRemaining: sourceRemaining ?? this.sourceRemaining,
    );
  }

  factory DocLineDraft.fromProduct(Product product, {String price = ''}) {
    final choices = <DocUnitChoice>[
      DocUnitChoice(id: product.baseUnitId, name: product.baseUnitName),
      for (final conversion in product.unitConversions)
        DocUnitChoice(
          id: conversion.unitId,
          name: conversion.unitName,
          ratioToBase: conversion.ratioToBase,
        ),
    ];
    return DocLineDraft(
      productId: product.id,
      productCode: product.code,
      productName: product.name,
      spec: product.spec,
      skuId: product.defaultSkuId,
      unitId: product.baseUnitId,
      unitName: product.baseUnitName,
      unitChoices: choices,
      unitPrice: price,
      trackBatch: product.trackBatch,
    );
  }

  factory DocLineDraft.fromDocument(
    DocumentLine line, {
    required bool counted,
  }) {
    return DocLineDraft(
      localKey: 'd:${line.id}',
      sourceLineId: line.sourceLineId ?? '',
      productId: line.productId,
      productCode: line.productCode,
      productName: line.productName,
      spec: line.spec,
      skuId: line.skuId,
      unitId: line.unitId,
      unitName: line.unitName,
      unitChoices: line.unitId.isEmpty
          ? const <DocUnitChoice>[]
          : <DocUnitChoice>[
              DocUnitChoice(id: line.unitId, name: line.unitName),
            ],
      quantity: counted ? '' : line.quantity,
      countedQuantity: counted ? (line.countedQuantity ?? line.quantity) : '',
      unitPrice: line.unitPrice ?? '',
      targetWarehouse: (line.targetWarehouseId ?? '').isEmpty
          ? null
          : NameRef(
              id: line.targetWarehouseId!,
              name: line.targetWarehouseName,
            ),
      batchNo: line.batchNo,
      remark: line.remark,
    );
  }

  DocumentLineInput toInput({required bool counted, required bool priced}) {
    return DocumentLineInput(
      productId: productId,
      skuId: skuId,
      unitId: unitId,
      quantity: counted ? '' : quantity,
      countedQuantity: counted ? countedQuantity : '',
      unitPrice: priced ? unitPrice : '',
      sourceLineId: sourceLineId,
      targetWarehouseId: targetWarehouse?.id ?? '',
      batchNo: batchNo,
      remark: remark,
    );
  }

  /// Default selling price for order/delivery/return lines.
  static String sellingPrice(Product product) {
    final wholesale = product.wholesalePrice;
    if (wholesale != null && DecimalMath.isPositive(wholesale)) {
      return wholesale;
    }
    return product.retailPrice ?? '';
  }
}

/// A selectable source-document line with its remaining quantity.
@immutable
class SourceLineOption {
  const SourceLineOption({
    required this.id,
    required this.productId,
    required this.productCode,
    required this.productName,
    this.spec,
    this.skuId = '',
    this.unitId = '',
    this.unitName = '',
    required this.quantity,
    required this.baseQuantity,
    this.unitPrice = '',
    this.fulfilledQuantity = '0',
    this.returnedQuantity = '0',
    this.isReturn = false,
  });

  final String id;
  final String productId;
  final String productCode;
  final String productName;
  final String? spec;
  final String skuId;
  final String unitId;
  final String unitName;
  final String quantity;
  final String baseQuantity;
  final String unitPrice;
  final String fulfilledQuantity;
  final String returnedQuantity;
  final bool isReturn;

  String get alreadyUsed => isReturn ? returnedQuantity : fulfilledQuantity;

  String get remainingBase => DecimalMath.subtract(baseQuantity, alreadyUsed);

  /// Remaining quantity converted back to the source line unit.
  String get remainingQuantity {
    if (!DecimalMath.isPositive(quantity) ||
        !DecimalMath.isPositive(baseQuantity)) {
      return remainingBase;
    }
    final scaled = DecimalMath.multiply(remainingBase, quantity);
    // Truncate so prefilled quantities never round above the server limit.
    return DecimalMath.divide(
      scaled,
      baseQuantity,
      scale: 6,
      roundHalfUp: false,
    );
  }

  bool get hasRemaining => (DecimalMath.compare(remainingBase, '0') ?? 0) > 0;

  DocLineDraft toDraft() {
    return DocLineDraft(
      localKey: 's:$id',
      sourceLineId: id,
      productId: productId,
      productCode: productCode,
      productName: productName,
      spec: spec,
      skuId: skuId,
      unitId: unitId,
      unitName: unitName,
      unitChoices: unitId.isEmpty
          ? const <DocUnitChoice>[]
          : <DocUnitChoice>[DocUnitChoice(id: unitId, name: unitName)],
      quantity: remainingQuantity,
      unitPrice: unitPrice,
      sourceOrdered: quantity,
      sourceFulfilled: fulfilledQuantity,
      sourceReturned: returnedQuantity,
      sourceRemaining: remainingQuantity,
    );
  }

  factory SourceLineOption.fromDocumentLine(
    DocumentLine line, {
    required bool isReturn,
  }) {
    return SourceLineOption(
      id: line.id,
      productId: line.productId,
      productCode: line.productCode,
      productName: line.productName,
      spec: line.spec,
      skuId: line.skuId,
      unitId: line.unitId,
      unitName: line.unitName,
      quantity: line.quantity,
      baseQuantity: line.baseQuantity ?? line.quantity,
      unitPrice: line.unitPrice ?? '',
      fulfilledQuantity: line.fulfilledQuantity,
      returnedQuantity: line.returnedQuantity,
      isReturn: isReturn,
    );
  }
}

/// Immutable editor state for one document.
@immutable
class DocumentEditorState {
  const DocumentEditorState({
    required this.docType,
    required this.documentId,
    required this.docDate,
    this.docNo = '',
    this.status = DocumentStatus.draft,
    this.fulfillmentStatus = 'NONE',
    this.version = 0,
    this.partner,
    this.warehouse,
    this.sourceDoc,
    this.paymentMethod = '',
    this.salesperson,
    this.handler,
    this.accountId = '',
    this.accountName = '',
    this.createdByName = '',
    this.approvedByName = '',
    this.canUnapprove = false,
    this.unapproveBlockedReason,
    this.remark = '',
    this.lines = const <DocLineDraft>[],
    this.warnings = const <String>[],
    this.loading = false,
    this.busy = false,
    this.dirty = false,
    this.error,
    this.traceId,
  });

  final String docType;
  final String documentId;
  final String docNo;
  final String status;
  final String fulfillmentStatus;
  final int version;
  final DateTime docDate;
  final NameRef? partner;
  final NameRef? warehouse;
  final SourceDocInfo? sourceDoc;

  /// Retail payment method preserved from the loaded detail. Non-retail
  /// documents keep this empty so the payload omits the field.
  final String paymentMethod;

  /// Optional salesperson / outbound handler, null means server default.
  final NameRef? salesperson;
  final NameRef? handler;

  /// Retail settlement account; empty means auto-match.
  final String accountId;
  final String accountName;

  /// Read-only display names for the document people.
  final String createdByName;
  final String approvedByName;

  /// False when the server blocks unapproval (downstream or finance).
  final bool canUnapprove;
  final String? unapproveBlockedReason;

  final String remark;
  final List<DocLineDraft> lines;
  final List<String> warnings;
  final bool loading;
  final bool busy;
  final bool dirty;
  final String? error;
  final String? traceId;

  DocumentTypeSpec get spec => DocumentTypes.of(docType);
  bool get isNew => documentId.isEmpty;
  bool get editable => DocumentStatus.isEditable(status);
  bool get hasSource => sourceDoc != null;

  String get totalQty =>
      DecimalMath.sum(lines.map((line) => line.displayQuantity));

  String get totalAmount => DecimalMath.sum(lines.map((line) => line.amount));

  /// Client-side warnings shown above the action bar.
  List<String> get visibleWarnings {
    final result = <String>[...warnings];
    for (var index = 0; index < lines.length; index++) {
      final line = lines[index];
      if (!line.isSourceLinked || line.sourceRemaining.isEmpty) continue;
      final over = DecimalMath.compare(line.quantity, line.sourceRemaining);
      if (over != null && over > 0) {
        result.add(
          '第 ${index + 1} 行数量 ${Money.formatQuantity(line.quantity)} '
          '超过源单剩余 ${Money.formatQuantity(line.sourceRemaining)}',
        );
      }
    }
    return List<String>.unmodifiable(result);
  }

  DocumentEditorState copyWith({
    String? documentId,
    String? docNo,
    String? status,
    String? fulfillmentStatus,
    int? version,
    DateTime? docDate,
    NameRef? partner,
    NameRef? warehouse,
    SourceDocInfo? sourceDoc,
    String? paymentMethod,
    NameRef? salesperson,
    NameRef? handler,
    String? accountId,
    String? accountName,
    String? createdByName,
    String? approvedByName,
    bool? canUnapprove,
    String? unapproveBlockedReason,
    String? remark,
    List<DocLineDraft>? lines,
    List<String>? warnings,
    bool? loading,
    bool? busy,
    bool? dirty,
    String? error,
    String? traceId,
    bool clearPartner = false,
    bool clearWarehouse = false,
    bool clearSource = false,
    bool clearSalesperson = false,
    bool clearHandler = false,
    bool clearAccount = false,
    bool clearError = false,
  }) {
    return DocumentEditorState(
      docType: docType,
      documentId: documentId ?? this.documentId,
      docNo: docNo ?? this.docNo,
      status: status ?? this.status,
      fulfillmentStatus: fulfillmentStatus ?? this.fulfillmentStatus,
      version: version ?? this.version,
      docDate: docDate ?? this.docDate,
      partner: clearPartner ? null : partner ?? this.partner,
      warehouse: clearWarehouse ? null : warehouse ?? this.warehouse,
      sourceDoc: clearSource ? null : sourceDoc ?? this.sourceDoc,
      paymentMethod: paymentMethod ?? this.paymentMethod,
      salesperson: clearSalesperson ? null : salesperson ?? this.salesperson,
      handler: clearHandler ? null : handler ?? this.handler,
      accountId: clearAccount ? '' : accountId ?? this.accountId,
      accountName: clearAccount ? '' : accountName ?? this.accountName,
      createdByName: createdByName ?? this.createdByName,
      approvedByName: approvedByName ?? this.approvedByName,
      canUnapprove: canUnapprove ?? this.canUnapprove,
      unapproveBlockedReason:
          unapproveBlockedReason ?? this.unapproveBlockedReason,
      remark: remark ?? this.remark,
      lines: lines ?? this.lines,
      warnings: warnings ?? this.warnings,
      loading: loading ?? this.loading,
      busy: busy ?? this.busy,
      dirty: dirty ?? this.dirty,
      error: clearError ? null : error ?? this.error,
      traceId: traceId ?? this.traceId,
    );
  }
}

/// Result of save/submit/approve/void.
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
