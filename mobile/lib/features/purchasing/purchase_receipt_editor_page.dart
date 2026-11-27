import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/date_utils.dart';
import '../../core/utils/money.dart';
import '../../data/models/capabilities.dart';
import '../../data/models/document_status.dart';
import '../../data/models/document_type.dart';
import '../../data/repositories/meta_repository.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import '../masterdata/pickers.dart';
import 'purchase_receipt_editor_controller.dart';
import 'purchase_receipt_line_sheet.dart';
import 'purchase_receipt_list_controller.dart';
import 'purchase_receipt_ui.dart';
part 'purchase_receipt_editor_header.dart';
part 'purchase_receipt_editor_lines.dart';
part 'purchase_receipt_editor_actions.dart';

/// Metadata is optional: warehouse accounts can create receipts without
/// `meta.document_type.view`, in which case the page uses label fallbacks.
final purchaseReceiptMetaProvider = FutureProvider.autoDispose<DocumentType?>((
  ref,
) {
  final capabilities = ref.watch(capabilitiesProvider);
  if (capabilities == null || !capabilities.can(Perm.metaDocumentTypeView)) {
    return null;
  }
  return ref
      .watch(metaRepositoryProvider)
      .fetchDocumentType(PurchaseReceiptUi.docType);
});

class PurchaseReceiptEditorPage extends ConsumerWidget {
  const PurchaseReceiptEditorPage({super.key, this.documentId = ''});

  final String documentId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final provider = purchaseEditorControllerProvider(documentId);
    final state = ref.watch(provider);
    final controller = ref.read(provider.notifier);
    final meta = ref
        .watch(purchaseReceiptMetaProvider)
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

  final PurchaseEditorState state;
  final DocumentType? meta;
  final PurchaseEditorController controller;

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

        if (wide) {
          return SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 18),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  flex: 4,
                  child: Column(
                    children: [header, const SizedBox(height: 12), totals],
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
          ],
        );
      },
    );
  }
}
