import 'dart:async';
import 'dart:io';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_error.dart';
import '../../data/models/product_assets.dart';
import '../../data/repositories/product_assets_repository.dart';

/// Write-side product media/attachment operations.
///
/// All methods validate input, report Chinese error messages, and invalidate
/// the product media/attachment providers after a successful write so signed
/// URLs and lists are refreshed.
class ProductAssetActions {
  ProductAssetActions({required WidgetRef ref, required this.productId})
    : _repository = ref.read(productAssetsRepositoryProvider),
      _container = ProviderScope.containerOf(ref.context, listen: false);

  final String productId;
  final ProductAssetsRepository _repository;
  final ProviderContainer _container;

  Future<void> upload(BuildContext context, ProductAssetKind kind) async {
    final List<PlatformFile> picked;
    try {
      picked = await FilePicker.pickFiles(
        dialogTitle: '选择${kind.label}',
        type: FileType.custom,
        allowedExtensions: kind.allowedExtensions,
      );
    } on PlatformException {
      if (!context.mounted) return;
      _showMessage(context, '无法打开文件选择器，请检查系统权限');
      return;
    } on Exception {
      if (!context.mounted) return;
      _showMessage(context, '选择文件失败，请稍后重试');
      return;
    }
    if (picked.isEmpty) return;

    final candidates = <_UploadCandidate>[];
    final failures = <String>[];
    for (final file in picked) {
      final path = file.path;
      if (path == null || path.isEmpty) {
        failures.add('${file.name}：无法读取文件');
        continue;
      }
      if (!kind.allowedExtensions.contains(
        productAssetFileExtension(file.name),
      )) {
        failures.add('${file.name}：不支持的文件类型');
        continue;
      }
      final int? size;
      try {
        size = await file.length();
      } on Exception {
        failures.add('${file.name}：无法读取文件大小');
        continue;
      }
      if (size == null) {
        failures.add('${file.name}：无法读取文件大小');
        continue;
      }
      if (size <= 0) {
        failures.add('${file.name}：文件为空');
        continue;
      }
      if (size > kind.maxBytes) {
        failures.add('${file.name}：超过 ${kind.maxSizeLabel} 限制');
        continue;
      }
      candidates.add(_UploadCandidate(name: file.name, path: path));
    }

    if (!context.mounted) return;
    if (candidates.isEmpty) {
      _showUploadResult(context, const <String>[], failures);
      return;
    }

    final progress = ValueNotifier<_UploadProgress>(
      const _UploadProgress(label: '准备上传…'),
    );
    final navigator = Navigator.of(context, rootNavigator: true);
    var dialogOpen = true;
    unawaited(
      showDialog<void>(
        context: context,
        barrierDismissible: false,
        builder: (_) => _UploadProgressDialog(progress: progress),
      ).whenComplete(() => dialogOpen = false),
    );

    final successes = <String>[];
    var nextSortOrder = _nextMediaSortOrder(kind);
    try {
      for (var i = 0; i < candidates.length; i++) {
        final candidate = candidates[i];
        final label = '${i + 1}/${candidates.length} 正在上传 ${candidate.name}';
        progress.value = _UploadProgress(label: label);
        try {
          final asset = await _repository.uploadFile(
            File(candidate.path),
            kind: kind,
            onSendProgress: (sent, total) {
              if (total <= 0) return;
              progress.value = _UploadProgress(
                label: label,
                value: (sent / total).clamp(0.0, 1.0),
              );
            },
          );
          final mediaType = kind.mediaType;
          if (mediaType == null) {
            await _repository.createAttachment(
              productId,
              fileId: asset.id,
              title: candidate.name,
            );
          } else {
            await _repository.createMedia(
              productId,
              fileId: asset.id,
              mediaType: mediaType,
              title: productAssetTitleForFile(candidate.name),
              sortOrder: nextSortOrder,
            );
            nextSortOrder += 1;
          }
          successes.add(candidate.name);
        } on ApiException catch (error) {
          failures.add('${candidate.name}：${error.message}');
        } on FileSystemException {
          failures.add('${candidate.name}：读取文件失败');
        } on Exception {
          failures.add('${candidate.name}：上传失败，请稍后重试');
        }
      }
    } finally {
      if (dialogOpen && context.mounted) {
        navigator.pop();
      }
      progress.dispose();
    }

    if (successes.isNotEmpty) {
      _invalidate();
    }
    if (!context.mounted) return;
    _showUploadResult(context, successes, failures);
  }

  Future<void> setPrimary(BuildContext context, ProductMedia media) async {
    if (!media.isImage || media.isPrimary) return;
    await _runWrite(
      context,
      () => _repository.updateMedia(productId, media.id, isPrimary: true),
      successMessage: '已设为主图',
    );
  }

  Future<void> renameMedia(BuildContext context, ProductMedia media) async {
    final kindLabel = media.isVideo ? '视频' : '图片';
    final title = await _showTextInputDialog(
      context,
      title: '重命名$kindLabel',
      label: '名称',
      initialValue: media.displayTitle,
      required: true,
      maxLength: 128,
    );
    if (title == null || !context.mounted) return;
    await _runWrite(
      context,
      () => _repository.updateMedia(productId, media.id, title: title),
      successMessage: '已重命名',
    );
  }

  Future<void> deleteMedia(BuildContext context, ProductMedia media) async {
    final kindLabel = media.isVideo ? '视频' : '图片';
    final confirmed = await _confirmDelete(
      context,
      title: '删除$kindLabel',
      message: '确定删除“${media.displayTitle}”吗？此操作不可撤销。',
    );
    if (!confirmed || !context.mounted) return;
    await _runWrite(
      context,
      () => _repository.deleteMedia(productId, media.id),
      successMessage: '已删除$kindLabel',
    );
  }

  Future<void> renameAttachment(
    BuildContext context,
    ProductAttachment attachment,
  ) async {
    final title = await _showTextInputDialog(
      context,
      title: '重命名附件',
      label: '名称',
      initialValue: attachment.displayTitle,
      required: true,
      maxLength: 128,
    );
    if (title == null || !context.mounted) return;
    await _runWrite(
      context,
      () => _repository.updateAttachment(
        productId,
        attachment.id,
        title: title,
        remark: attachment.remark ?? '',
      ),
      successMessage: '已重命名附件',
    );
  }

  Future<void> editAttachmentRemark(
    BuildContext context,
    ProductAttachment attachment,
  ) async {
    final remark = await _showTextInputDialog(
      context,
      title: '编辑备注',
      label: '备注',
      initialValue: attachment.remark ?? '',
      required: false,
      maxLength: 500,
    );
    if (remark == null || !context.mounted) return;
    await _runWrite(
      context,
      () => _repository.updateAttachment(
        productId,
        attachment.id,
        title: attachment.displayTitle,
        remark: remark,
      ),
      successMessage: '已更新备注',
    );
  }

  Future<void> deleteAttachment(
    BuildContext context,
    ProductAttachment attachment,
  ) async {
    final confirmed = await _confirmDelete(
      context,
      title: '删除附件',
      message: '确定删除“${attachment.displayTitle}”吗？此操作不可撤销。',
    );
    if (!confirmed || !context.mounted) return;
    await _runWrite(
      context,
      () => _repository.deleteAttachment(productId, attachment.id),
      successMessage: '已删除附件',
    );
  }

  Future<void> _runWrite(
    BuildContext context,
    Future<Object?> Function() write, {
    required String successMessage,
  }) async {
    try {
      await write();
      _invalidate();
      if (!context.mounted) return;
      _showMessage(context, successMessage);
    } on ApiException catch (error) {
      if (context.mounted) _showMessage(context, error.message);
    } on Exception {
      if (context.mounted) _showMessage(context, '操作失败，请稍后重试');
    }
  }

  int _nextMediaSortOrder(ProductAssetKind kind) {
    final media =
        _container.read(productMediaProvider(productId)).asData?.value ??
        const <ProductMedia>[];
    var maxOrder = -1;
    for (final item in media) {
      final matches = kind == ProductAssetKind.video
          ? item.isVideo
          : item.isImage;
      if (matches && item.sortOrder > maxOrder) {
        maxOrder = item.sortOrder;
      }
    }
    return maxOrder + 1;
  }

  void _invalidate() {
    _container.invalidate(productMediaProvider(productId));
    _container.invalidate(productAttachmentsProvider(productId));
  }
}

class _UploadCandidate {
  const _UploadCandidate({required this.name, required this.path});

  final String name;
  final String path;
}

class _UploadProgress {
  const _UploadProgress({required this.label, this.value});

  final String label;
  final double? value;
}

class _UploadProgressDialog extends StatelessWidget {
  const _UploadProgressDialog({required this.progress});

  final ValueNotifier<_UploadProgress> progress;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return PopScope(
      canPop: false,
      child: AlertDialog(
        title: const Text('正在上传'),
        content: ValueListenableBuilder<_UploadProgress>(
          valueListenable: progress,
          builder: (context, value, _) {
            return Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                LinearProgressIndicator(value: value.value),
                const SizedBox(height: 14),
                Text(
                  value.label,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  '请勿关闭页面或退出应用',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            );
          },
        ),
      ),
    );
  }
}

Future<String?> _showTextInputDialog(
  BuildContext context, {
  required String title,
  required String label,
  required String initialValue,
  required bool required,
  required int maxLength,
}) {
  final controller = TextEditingController(text: initialValue);
  String? error;
  return showDialog<String>(
    context: context,
    builder: (dialogContext) {
      return StatefulBuilder(
        builder: (context, setState) {
          final theme = Theme.of(context);
          return AlertDialog(
            title: Text(title),
            content: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                TextField(
                  controller: controller,
                  autofocus: true,
                  maxLength: maxLength,
                  decoration: InputDecoration(
                    labelText: label,
                    border: const OutlineInputBorder(),
                    errorText: error,
                  ),
                ),
                if (!required)
                  Text(
                    '留空可清除$label',
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: theme.colorScheme.onSurfaceVariant,
                    ),
                  ),
              ],
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(dialogContext).pop(),
                child: const Text('取消'),
              ),
              FilledButton(
                onPressed: () {
                  final value = controller.text.trim();
                  if (required && value.isEmpty) {
                    setState(() => error = '$label不能为空');
                    return;
                  }
                  Navigator.of(dialogContext).pop(value);
                },
                child: const Text('保存'),
              ),
            ],
          );
        },
      );
    },
  ).whenComplete(controller.dispose);
}

Future<bool> _confirmDelete(
  BuildContext context, {
  required String title,
  required String message,
}) async {
  final confirmed = await showDialog<bool>(
    context: context,
    builder: (dialogContext) {
      final scheme = Theme.of(dialogContext).colorScheme;
      return AlertDialog(
        title: Text(title),
        content: Text(message),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(dialogContext).pop(false),
            child: const Text('取消'),
          ),
          FilledButton(
            style: FilledButton.styleFrom(
              backgroundColor: scheme.error,
              foregroundColor: scheme.onError,
            ),
            onPressed: () => Navigator.of(dialogContext).pop(true),
            child: const Text('删除'),
          ),
        ],
      );
    },
  );
  return confirmed ?? false;
}

void _showMessage(BuildContext context, String message) {
  if (!context.mounted) return;
  ScaffoldMessenger.of(context)
    ..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(message)));
}

void _showUploadResult(
  BuildContext context,
  List<String> successes,
  List<String> failures,
) {
  if (!context.mounted) return;
  final messenger = ScaffoldMessenger.of(context);
  for (final failure in failures) {
    messenger.showSnackBar(SnackBar(content: Text(failure)));
  }
  if (successes.isNotEmpty) {
    messenger.showSnackBar(
      SnackBar(
        content: Text('成功上传 ${successes.length} 个文件：${successes.join('、')}'),
      ),
    );
  }
  if (successes.isEmpty && failures.isEmpty) {
    messenger.showSnackBar(const SnackBar(content: Text('未选择文件')));
  }
}
