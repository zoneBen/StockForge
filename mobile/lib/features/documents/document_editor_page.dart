import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/date_utils.dart';
import '../../core/utils/money.dart';
import '../../data/models/capabilities.dart';
import '../../data/models/document.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/document_status.dart';
import '../../data/models/document_type.dart';
import '../../data/models/finance.dart';
import '../../data/models/user_option.dart';
import '../../data/repositories/finance_repository.dart';
import '../../data/repositories/meta_repository.dart';
import '../../data/repositories/user_directory_repository.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import '../masterdata/pickers.dart';
import '../printing/print_document_sheet.dart';
import 'document_editor_controller.dart';
import 'document_editor_models.dart';
import 'document_line_sheet.dart';
import 'document_lineage.dart';
import 'document_source_models.dart';
import 'document_source_pickers.dart';
import 'document_type_ui.dart';
import 'documents_list_controller.dart';

part 'document_editor_header.dart';
part 'document_editor_lines.dart';
part 'document_editor_actions.dart';

/// Metadata is optional: accounts without `meta.document_type.view` fall back
/// to built-in labels.
final documentMetaProvider = FutureProvider.autoDispose
    .family<DocumentType?, DocumentEditorArgs>((ref, args) {
      final capabilities = ref.watch(capabilitiesProvider);
      if (capabilities == null ||
          !capabilities.can(Perm.metaDocumentTypeView)) {
        return null;
      }
      return ref.watch(metaRepositoryProvider).fetchDocumentType(args.docType);
    });

class DocumentEditorPage extends ConsumerWidget {
  const DocumentEditorPage({
    super.key,
    required this.docType,
    this.documentId = '',
  });

  final String docType;
  final String documentId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final capabilities = ref.watch(capabilitiesProvider);
    final spec = DocumentTypes.tryOf(docType);
    if (spec == null) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: const [
          SizedBox(
            height: 400,
            child: EmptyState(
              icon: Icons.help_outline,
              title: '未知单据类型',
              message: '请从单据中心进入有效单据。',
            ),
          ),
        ],
      );
    }
    if (!DocumentTypeUi.canView(capabilities, spec)) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          SizedBox(
            height: 400,
            child: EmptyState(
              icon: Icons.lock_outline,
              title: '没有${spec.label}查看权限',
              message: '需要 ${spec.viewPermission}。',
            ),
          ),
        ],
      );
    }

    final args = (docType: spec.code, documentId: documentId);
    final provider = documentEditorControllerProvider(args);
    final state = ref.watch(provider);
    final controller = ref.read(provider.notifier);
    final meta = ref
        .watch(documentMetaProvider(args))
        .when(
          data: (value) => value,
          error: (_, _) => null,
          loading: () => null,
        );

    if (!state.isNew && state.loading && state.docNo.isEmpty) {
      return const Center(child: CircularProgressIndicator());
    }
    if (!state.isNew &&
        state.error != null &&
        state.docNo.isEmpty &&
        state.lines.isEmpty) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          SizedBox(
            height: 400,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载单据',
              message: state.traceId == null
                  ? state.error!
                  : '${state.error!}\nTrace: ${state.traceId}',
              actionLabel: '重新加载',
              onAction: controller.load,
            ),
          ),
        ],
      );
    }

    return Column(
      children: [
        Expanded(
          child: _EditorBody(state: state, meta: meta, controller: controller),
        ),
        _ActionBar(state: state, meta: meta, controller: controller),
      ],
    );
  }
}

class _EditorBody extends StatelessWidget {
  const _EditorBody({
    required this.state,
    required this.meta,
    required this.controller,
  });

  final DocumentEditorState state;
  final DocumentType? meta;
  final DocumentEditorController controller;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final wide = constraints.maxWidth >= 760;
        final header = _DocumentHeaderCard(
          state: state,
          meta: meta,
          controller: controller,
        );
        final lines = _LinesCard(
          state: state,
          meta: meta,
          controller: controller,
        );
        final totals = _TotalsCard(state: state);
        final showLineage =
            !state.isNew && DocumentTypes.hasInventoryEffect(state.docType);
        final lineage = showLineage
            ? DocumentLineageSection(
                documentId: state.documentId,
                docType: state.docType,
              )
            : null;

        if (wide) {
          return SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 18),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  flex: 4,
                  child: Column(
                    children: [
                      header,
                      const SizedBox(height: 12),
                      totals,
                      if (lineage != null) ...[
                        const SizedBox(height: 12),
                        lineage,
                      ],
                    ],
                  ),
                ),
                const SizedBox(width: 14),
                Expanded(flex: 5, child: lines),
              ],
            ),
          );
        }
        return ListView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 18),
          children: [
            header,
            const SizedBox(height: 12),
            lines,
            const SizedBox(height: 12),
            totals,
            if (lineage != null) ...[const SizedBox(height: 12), lineage],
          ],
        );
      },
    );
  }
}
