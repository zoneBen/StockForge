import 'package:flutter/foundation.dart';

import '../../data/models/document.dart';
import 'document_editor_models.dart';

/// Loaded upstream document used by delivery/return editors.
@immutable
class SourceDocInfo {
  const SourceDocInfo({
    required this.id,
    required this.docNo,
    required this.docType,
    this.status = '',
    this.partner,
    this.warehouse,
    this.lines = const <SourceLineOption>[],
    this.loaded = true,
    this.error,
  });

  final String id;
  final String docNo;
  final String docType;
  final String status;
  final NameRef? partner;
  final NameRef? warehouse;
  final List<SourceLineOption> lines;
  final bool loaded;
  final String? error;

  bool get hasRemaining => lines.any((line) => line.hasRemaining);

  static SourceDocInfo fromDetail(
    DocumentDetail detail, {
    required bool isReturn,
    bool loaded = true,
  }) {
    return SourceDocInfo(
      id: detail.id,
      docNo: detail.docNo,
      docType: detail.docType,
      status: detail.status,
      partner: detail.partner,
      warehouse: detail.warehouse,
      lines: List<SourceLineOption>.unmodifiable(
        detail.lines.map(
          (line) => SourceLineOption.fromDocumentLine(line, isReturn: isReturn),
        ),
      ),
      loaded: loaded,
    );
  }

  SourceDocInfo failure(String message) {
    return SourceDocInfo(
      id: id,
      docNo: docNo,
      docType: docType,
      status: status,
      partner: partner,
      warehouse: warehouse,
      lines: const <SourceLineOption>[],
      loaded: false,
      error: message,
    );
  }
}
