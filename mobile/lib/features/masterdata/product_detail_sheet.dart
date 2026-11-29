import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/money.dart';
import '../../data/models/master_data.dart';
import '../../data/models/product_assets.dart';
import '../../data/repositories/product_assets_repository.dart';
import '../../shared/widgets/money_text.dart';
import 'product_asset_actions.dart';

const String productPolicyResource = 'masterdata.product';

Future<void> showProductDetailSheet(
  BuildContext context,
  WidgetRef ref,
  Product product,
) {
  return showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    builder: (_) => _ProductDetailSheet(product: product),
  );
}

class _ProductDetailSheet extends ConsumerWidget {
  const _ProductDetailSheet({required this.product});

  final Product product;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final capabilities = ref.watch(capabilitiesProvider);

    FieldPolicy policy(String field) =>
        fieldPolicyOf(capabilities, productPolicyResource, field);

    final hasId = product.id.isNotEmpty;
    final canEdit =
        hasId && (capabilities?.can(Perm.masterdataProductEdit) ?? false);
    final assetActions = canEdit
        ? ProductAssetActions(ref: ref, productId: product.id)
        : null;
    final assetsRepository = ref.watch(productAssetsRepositoryProvider);
    final mediaAsync = hasId
        ? ref.watch(productMediaProvider(product.id))
        : null;
    final attachmentsAsync = hasId
        ? ref.watch(productAttachmentsProvider(product.id))
        : null;

    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.86,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 18, 12, 6),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Container(
                  width: 46,
                  height: 46,
                  decoration: BoxDecoration(
                    color: scheme.primaryContainer,
                    borderRadius: BorderRadius.circular(14),
                  ),
                  child: Icon(
                    Icons.widgets_outlined,
                    color: scheme.onPrimaryContainer,
                  ),
                ),
                const SizedBox(width: 14),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(product.name, style: theme.textTheme.titleLarge),
                      const SizedBox(height: 3),
                      Text(
                        '${product.code} · ${product.typeLabel}',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.of(context).pop(),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
          ),
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(20, 8, 20, 28),
              children: [
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    _Tag(label: '单位 ${product.baseUnitName}'),
                    if (product.categoryName?.isNotEmpty ?? false)
                      _Tag(label: product.categoryName!),
                    if (product.trackBatch) const _Tag(label: '批次管理'),
                    if (product.trackSerial) const _Tag(label: '序列号'),
                    _Tag(label: product.enabled ? '启用' : '停用'),
                  ],
                ),
                if (mediaAsync != null) ...[
                  const SizedBox(height: 18),
                  _MediaSection(
                    asyncValue: mediaAsync,
                    resolveUrl: assetsRepository.resolveFileUrl,
                    onRetry: () =>
                        ref.invalidate(productMediaProvider(product.id)),
                    canEdit: canEdit,
                    actions: assetActions,
                  ),
                  const SizedBox(height: 14),
                ] else
                  const SizedBox(height: 18),
                _Section(
                  title: '基础信息',
                  children: [
                    _InfoRow(label: '商品编码', value: product.code),
                    _InfoRow(label: '规格', value: product.spec ?? '—'),
                    _InfoRow(label: '品牌', value: product.brand ?? '—'),
                    _InfoRow(label: '型号', value: product.model ?? '—'),
                    _InfoRow(label: '条码', value: product.barcodeDefault ?? '—'),
                    _InfoRow(
                      label: '保质期',
                      value: product.shelfLifeDays == null
                          ? '—'
                          : '${product.shelfLifeDays} 天',
                    ),
                  ],
                ),
                const SizedBox(height: 14),
                _Section(
                  title: '安全库存',
                  children: [
                    _InfoRow(
                      label: '库存下限',
                      value: product.lowSafeStock == null
                          ? '—'
                          : Money.formatQuantity(product.lowSafeStock),
                    ),
                    _InfoRow(
                      label: '库存上限',
                      value: product.highSafeStock == null
                          ? '—'
                          : Money.formatQuantity(product.highSafeStock),
                    ),
                  ],
                ),
                const SizedBox(height: 14),
                _Section(
                  title: '价格',
                  caption: '按当前账号字段策略显示',
                  children: [
                    _PriceRow(
                      label: '采购价',
                      amount: product.purchasePrice,
                      policy: policy('purchase_price'),
                    ),
                    _PriceRow(
                      label: '零售价',
                      amount: product.retailPrice,
                      policy: policy('retail_price'),
                    ),
                    _PriceRow(
                      label: '批发价',
                      amount: product.wholesalePrice,
                      policy: policy('wholesale_price'),
                    ),
                    _PriceRow(
                      label: '最低价',
                      amount: product.minPrice,
                      policy: policy('min_price'),
                    ),
                  ],
                ),
                if (product.unitConversions.isNotEmpty) ...[
                  const SizedBox(height: 14),
                  _Section(
                    title: '单位换算',
                    children: [
                      for (final conversion in product.unitConversions)
                        _InfoRow(
                          label: conversion.unitName,
                          value:
                              '1 ${conversion.unitName} = '
                              '${Money.formatQuantity(conversion.ratioToBase)} '
                              '${product.baseUnitName}',
                        ),
                    ],
                  ),
                ],
                if (attachmentsAsync != null) ...[
                  const SizedBox(height: 14),
                  _AttachmentsSection(
                    asyncValue: attachmentsAsync,
                    resolveUrl: assetsRepository.resolveFileUrl,
                    onRetry: () =>
                        ref.invalidate(productAttachmentsProvider(product.id)),
                    canEdit: canEdit,
                    actions: assetActions,
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _Section extends StatelessWidget {
  const _Section({required this.title, required this.children, this.caption});

  final String title;
  final String? caption;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Text(title, style: theme.textTheme.titleMedium),
                if (caption != null) ...[
                  const SizedBox(width: 8),
                  Text(
                    caption!,
                    style: theme.textTheme.labelSmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ],
            ),
            const SizedBox(height: 6),
            ...children,
          ],
        ),
      ),
    );
  }
}

class _InfoRow extends StatelessWidget {
  const _InfoRow({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 7),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 92,
            child: Text(
              label,
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
          Expanded(
            child: Text(
              value,
              style: theme.textTheme.bodyMedium?.copyWith(
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PriceRow extends StatelessWidget {
  const _PriceRow({
    required this.label,
    required this.amount,
    required this.policy,
  });

  final String label;
  final String? amount;
  final FieldPolicy policy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 7),
      child: Row(
        children: [
          Expanded(
            child: Text(
              label,
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
          MoneyText(
            amount,
            policy: policy,
            symbol: '¥',
            style: theme.textTheme.bodyMedium?.copyWith(
              fontWeight: FontWeight.w700,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
        ],
      ),
    );
  }
}

class _Tag extends StatelessWidget {
  const _Tag({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 4),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(8),
      ),
      child: Text(
        label,
        style: theme.textTheme.labelSmall?.copyWith(
          color: scheme.onSurfaceVariant,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

class _MediaSection extends StatelessWidget {
  const _MediaSection({
    required this.asyncValue,
    required this.resolveUrl,
    required this.onRetry,
    required this.canEdit,
    required this.actions,
  });

  final AsyncValue<List<ProductMedia>> asyncValue;
  final String Function(String) resolveUrl;
  final VoidCallback onRetry;
  final bool canEdit;
  final ProductAssetActions? actions;

  @override
  Widget build(BuildContext context) {
    final content = asyncValue.when(
      loading: () => const _Section(
        title: '商品图片',
        children: [_PanelLoading(label: '正在加载商品图片与视频…')],
      ),
      error: (error, _) => _Section(
        title: '商品图片',
        children: [
          _PanelError(message: _errorMessage(error), onRetry: onRetry),
        ],
      ),
      data: (media) {
        final images =
            media.where((item) => item.isImage && item.hasPlayableFile).toList()
              ..sort(_compareMedia);
        final videos =
            media.where((item) => item.isVideo && item.hasPlayableFile).toList()
              ..sort(_compareMedia);
        if (images.isEmpty && videos.isEmpty) {
          return const _Section(
            title: '商品图片',
            children: [
              _PanelEmpty(
                icon: Icons.perm_media_outlined,
                message: '暂无商品图片或视频',
              ),
            ],
          );
        }
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (images.isNotEmpty)
              _Section(
                title: '商品图片',
                caption: '${images.length} 张',
                children: [
                  _ImageCarousel(
                    images: images,
                    resolveUrl: resolveUrl,
                    canEdit: canEdit,
                    actions: actions,
                  ),
                ],
              ),
            if (videos.isNotEmpty) ...[
              if (images.isNotEmpty) const SizedBox(height: 14),
              _Section(
                title: '商品视频',
                caption: '${videos.length} 个',
                children: [
                  for (final video in videos)
                    _VideoTile(
                      media: video,
                      url: resolveUrl(video.file!.url),
                      canEdit: canEdit,
                      actions: actions,
                    ),
                ],
              ),
            ],
          ],
        );
      },
    );

    final editor = actions;
    if (!canEdit || editor == null) return content;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _UploadBar(
          buttons: [
            OutlinedButton.icon(
              onPressed: () =>
                  unawaited(editor.upload(context, ProductAssetKind.image)),
              icon: const Icon(Icons.add_photo_alternate_outlined),
              label: const Text('上传图片'),
            ),
            OutlinedButton.icon(
              onPressed: () =>
                  unawaited(editor.upload(context, ProductAssetKind.video)),
              icon: const Icon(Icons.video_call_outlined),
              label: const Text('上传视频'),
            ),
          ],
        ),
        const SizedBox(height: 10),
        content,
      ],
    );
  }
}

class _AttachmentsSection extends StatelessWidget {
  const _AttachmentsSection({
    required this.asyncValue,
    required this.resolveUrl,
    required this.onRetry,
    required this.canEdit,
    required this.actions,
  });

  final AsyncValue<List<ProductAttachment>> asyncValue;
  final String Function(String) resolveUrl;
  final VoidCallback onRetry;
  final bool canEdit;
  final ProductAssetActions? actions;

  @override
  Widget build(BuildContext context) {
    final content = asyncValue.when(
      loading: () => const _Section(
        title: '附件',
        children: [_PanelLoading(label: '正在加载附件…')],
      ),
      error: (error, _) => _Section(
        title: '附件',
        children: [
          _PanelError(message: _errorMessage(error), onRetry: onRetry),
        ],
      ),
      data: (attachments) {
        final items = attachments.where((item) => item.hasFile).toList();
        if (items.isEmpty) {
          return const _Section(
            title: '附件',
            children: [_PanelEmpty(icon: Icons.attach_file, message: '暂无附件')],
          );
        }
        return _Section(
          title: '附件',
          caption: '${items.length} 个',
          children: [
            for (final attachment in items)
              _AttachmentTile(
                attachment: attachment,
                url: resolveUrl(attachment.file!.url),
                canEdit: canEdit,
                actions: actions,
              ),
          ],
        );
      },
    );

    final editor = actions;
    if (!canEdit || editor == null) return content;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _UploadBar(
          buttons: [
            OutlinedButton.icon(
              onPressed: () => unawaited(
                editor.upload(context, ProductAssetKind.attachment),
              ),
              icon: const Icon(Icons.attach_file),
              label: const Text('上传附件'),
            ),
          ],
        ),
        const SizedBox(height: 10),
        content,
      ],
    );
  }
}

class _ImageCarousel extends StatefulWidget {
  const _ImageCarousel({
    required this.images,
    required this.resolveUrl,
    required this.canEdit,
    required this.actions,
  });

  final List<ProductMedia> images;
  final String Function(String) resolveUrl;
  final bool canEdit;
  final ProductAssetActions? actions;

  @override
  State<_ImageCarousel> createState() => _ImageCarouselState();
}

class _ImageCarouselState extends State<_ImageCarousel> {
  final PageController _controller = PageController();
  int _index = 0;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final images = widget.images;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SizedBox(
          height: 220,
          child: PageView.builder(
            controller: _controller,
            itemCount: images.length,
            onPageChanged: (value) => setState(() => _index = value),
            itemBuilder: (context, index) {
              final media = images[index];
              final url = widget.resolveUrl(media.file!.url);
              return GestureDetector(
                onTap: () => _openViewer(context, index),
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(12),
                  child: Stack(
                    fit: StackFit.expand,
                    children: [
                      ColoredBox(
                        color: scheme.surfaceContainerHighest,
                        child: Image.network(
                          url,
                          fit: BoxFit.contain,
                          loadingBuilder: (context, child, progress) =>
                              _buildImageLoading(context, progress, child),
                          errorBuilder: (context, error, stackTrace) =>
                              _buildImageError(context),
                        ),
                      ),
                      if (media.isPrimary)
                        const Positioned(
                          top: 8,
                          left: 8,
                          child: _Badge(label: '主图'),
                        ),
                      if (widget.canEdit && widget.actions != null)
                        Positioned(
                          top: 4,
                          right: 4,
                          child: _MediaMenuButton(
                            media: media,
                            actions: widget.actions!,
                          ),
                        ),
                      if (images.length > 1)
                        Positioned(
                          bottom: 8,
                          right: 8,
                          child: _Badge(label: '${index + 1}/${images.length}'),
                        ),
                    ],
                  ),
                ),
              );
            },
          ),
        ),
        if (images.length > 1) ...[
          const SizedBox(height: 8),
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              for (var i = 0; i < images.length; i++)
                AnimatedContainer(
                  duration: const Duration(milliseconds: 180),
                  margin: const EdgeInsets.symmetric(horizontal: 3),
                  width: i == _index ? 16 : 6,
                  height: 6,
                  decoration: BoxDecoration(
                    color: i == _index ? scheme.primary : scheme.outlineVariant,
                    borderRadius: BorderRadius.circular(3),
                  ),
                ),
            ],
          ),
        ],
      ],
    );
  }

  void _openViewer(BuildContext context, int index) {
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        fullscreenDialog: true,
        builder: (_) => _PhotoViewerPage(
          images: widget.images,
          initialIndex: index,
          resolveUrl: widget.resolveUrl,
        ),
      ),
    );
  }
}

class _PhotoViewerPage extends StatefulWidget {
  const _PhotoViewerPage({
    required this.images,
    required this.initialIndex,
    required this.resolveUrl,
  });

  final List<ProductMedia> images;
  final int initialIndex;
  final String Function(String) resolveUrl;

  @override
  State<_PhotoViewerPage> createState() => _PhotoViewerPageState();
}

class _PhotoViewerPageState extends State<_PhotoViewerPage> {
  late final PageController _controller = PageController(
    initialPage: widget.initialIndex,
  );
  late int _index = widget.initialIndex;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final total = widget.images.length;
    return Scaffold(
      backgroundColor: Colors.black,
      appBar: AppBar(
        backgroundColor: Colors.black,
        foregroundColor: Colors.white,
        title: Text('${_index + 1} / $total'),
      ),
      body: PageView.builder(
        controller: _controller,
        itemCount: total,
        onPageChanged: (value) => setState(() => _index = value),
        itemBuilder: (context, index) {
          final media = widget.images[index];
          final url = widget.resolveUrl(media.file!.url);
          return InteractiveViewer(
            minScale: 0.8,
            maxScale: 5,
            child: Center(
              child: Image.network(
                url,
                fit: BoxFit.contain,
                loadingBuilder: (context, child, progress) {
                  if (progress == null) return child;
                  return const Center(
                    child: SizedBox(
                      width: 28,
                      height: 28,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: Colors.white70,
                      ),
                    ),
                  );
                },
                errorBuilder: (context, error, stackTrace) => const Center(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        Icons.broken_image_outlined,
                        color: Colors.white70,
                        size: 40,
                      ),
                      SizedBox(height: 8),
                      Text('图片加载失败', style: TextStyle(color: Colors.white70)),
                    ],
                  ),
                ),
              ),
            ),
          );
        },
      ),
    );
  }
}

class _VideoTile extends StatelessWidget {
  const _VideoTile({
    required this.media,
    required this.url,
    required this.canEdit,
    required this.actions,
  });

  final ProductMedia media;
  final String url;
  final bool canEdit;
  final ProductAssetActions? actions;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final file = media.file!;
    final editor = actions;
    return ListTile(
      contentPadding: EdgeInsets.zero,
      leading: CircleAvatar(
        backgroundColor: scheme.secondaryContainer,
        child: Icon(Icons.play_arrow, color: scheme.onSecondaryContainer),
      ),
      title: Text(
        media.displayTitle,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
      subtitle: Text(
        '视频 · 时长未知 · ${file.fileName}',
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          const Icon(Icons.open_in_new, size: 20),
          if (canEdit && editor != null)
            _MediaMenuButton(media: media, actions: editor, overlay: false),
        ],
      ),
      onTap: () => unawaited(_openSignedUrl(context, url)),
    );
  }
}

class _AttachmentTile extends StatelessWidget {
  const _AttachmentTile({
    required this.attachment,
    required this.url,
    required this.canEdit,
    required this.actions,
  });

  final ProductAttachment attachment;
  final String url;
  final bool canEdit;
  final ProductAssetActions? actions;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final file = attachment.file!;
    final editor = actions;
    final fileName = file.fileName.trim().isEmpty ? '未知文件' : file.fileName;
    final remark = attachment.remark?.trim();
    final hasRemark = remark != null && remark.isNotEmpty;
    final subtitle = hasRemark
        ? '$fileName · ${file.sizeLabel}\n$remark'
        : '$fileName · ${file.sizeLabel}';
    return ListTile(
      contentPadding: EdgeInsets.zero,
      isThreeLine: hasRemark,
      leading: CircleAvatar(
        backgroundColor: scheme.tertiaryContainer,
        child: Icon(
          Icons.description_outlined,
          color: scheme.onTertiaryContainer,
        ),
      ),
      title: Text(
        attachment.displayTitle,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
      subtitle: Text(subtitle, maxLines: 2, overflow: TextOverflow.ellipsis),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          IconButton(
            tooltip: '打开/下载',
            onPressed: () => unawaited(_openSignedUrl(context, url)),
            icon: const Icon(Icons.download_outlined),
          ),
          if (canEdit && editor != null)
            _AttachmentMenuButton(attachment: attachment, actions: editor),
        ],
      ),
      onTap: () => unawaited(_openSignedUrl(context, url)),
    );
  }
}

enum _MediaMenuAction { setPrimary, rename, delete }

enum _AttachmentMenuAction { rename, remark, delete }

class _MediaMenuButton extends StatelessWidget {
  const _MediaMenuButton({
    required this.media,
    required this.actions,
    this.overlay = true,
  });

  final ProductMedia media;
  final ProductAssetActions actions;
  final bool overlay;

  @override
  Widget build(BuildContext context) {
    final button = PopupMenuButton<_MediaMenuAction>(
      tooltip: media.isVideo ? '视频操作' : '图片操作',
      icon: overlay
          ? const Icon(Icons.more_vert, color: Colors.white, size: 20)
          : const Icon(Icons.more_vert),
      onSelected: (action) {
        switch (action) {
          case _MediaMenuAction.setPrimary:
            unawaited(actions.setPrimary(context, media));
          case _MediaMenuAction.rename:
            unawaited(actions.renameMedia(context, media));
          case _MediaMenuAction.delete:
            unawaited(actions.deleteMedia(context, media));
        }
      },
      itemBuilder: (context) => [
        if (media.isImage && !media.isPrimary)
          const PopupMenuItem(
            value: _MediaMenuAction.setPrimary,
            child: Text('设为主图'),
          ),
        const PopupMenuItem(value: _MediaMenuAction.rename, child: Text('重命名')),
        const PopupMenuItem(value: _MediaMenuAction.delete, child: Text('删除')),
      ],
    );
    if (!overlay) return button;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: Colors.black.withValues(alpha: 0.42),
        shape: BoxShape.circle,
      ),
      child: button,
    );
  }
}

class _AttachmentMenuButton extends StatelessWidget {
  const _AttachmentMenuButton({
    required this.attachment,
    required this.actions,
  });

  final ProductAttachment attachment;
  final ProductAssetActions actions;

  @override
  Widget build(BuildContext context) {
    return PopupMenuButton<_AttachmentMenuAction>(
      tooltip: '附件操作',
      icon: const Icon(Icons.more_vert),
      onSelected: (action) {
        switch (action) {
          case _AttachmentMenuAction.rename:
            unawaited(actions.renameAttachment(context, attachment));
          case _AttachmentMenuAction.remark:
            unawaited(actions.editAttachmentRemark(context, attachment));
          case _AttachmentMenuAction.delete:
            unawaited(actions.deleteAttachment(context, attachment));
        }
      },
      itemBuilder: (context) => const [
        PopupMenuItem(value: _AttachmentMenuAction.rename, child: Text('重命名')),
        PopupMenuItem(value: _AttachmentMenuAction.remark, child: Text('编辑备注')),
        PopupMenuItem(value: _AttachmentMenuAction.delete, child: Text('删除')),
      ],
    );
  }
}

class _UploadBar extends StatelessWidget {
  const _UploadBar({required this.buttons});

  final List<Widget> buttons;

  @override
  Widget build(BuildContext context) {
    return Wrap(spacing: 8, runSpacing: 8, children: buttons);
  }
}

class _PanelLoading extends StatelessWidget {
  const _PanelLoading({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 16),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          const SizedBox(
            width: 16,
            height: 16,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
          const SizedBox(width: 10),
          Flexible(
            child: Text(
              label,
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PanelEmpty extends StatelessWidget {
  const _PanelEmpty({required this.icon, required this.message});

  final IconData icon;
  final String message;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 12),
      child: Row(
        children: [
          Icon(icon, size: 20, color: scheme.onSurfaceVariant),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              message,
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PanelError extends StatelessWidget {
  const _PanelError({required this.message, required this.onRetry});

  final String message;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(
        children: [
          Icon(Icons.error_outline, size: 20, color: scheme.error),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              '加载失败：$message',
              style: theme.textTheme.bodySmall?.copyWith(color: scheme.error),
            ),
          ),
          TextButton(onPressed: onRetry, child: const Text('重试')),
        ],
      ),
    );
  }
}

class _Badge extends StatelessWidget {
  const _Badge({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: Colors.black.withValues(alpha: 0.55),
        borderRadius: BorderRadius.circular(10),
      ),
      child: Text(
        label,
        style: const TextStyle(
          color: Colors.white,
          fontSize: 11,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

Widget _buildImageLoading(
  BuildContext context,
  ImageChunkEvent? progress,
  Widget child,
) {
  if (progress == null) return child;
  return const Center(
    child: SizedBox(
      width: 24,
      height: 24,
      child: CircularProgressIndicator(strokeWidth: 2),
    ),
  );
}

Widget _buildImageError(BuildContext context) {
  final theme = Theme.of(context);
  final scheme = theme.colorScheme;
  return Center(
    child: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          Icons.broken_image_outlined,
          size: 32,
          color: scheme.onSurfaceVariant,
        ),
        const SizedBox(height: 6),
        Text(
          '图片加载失败',
          style: theme.textTheme.bodySmall?.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
      ],
    ),
  );
}

Future<void> _openSignedUrl(BuildContext context, String rawUrl) async {
  final uri = Uri.tryParse(rawUrl.trim());
  final isHttp =
      uri != null &&
      (uri.scheme == 'http' || uri.scheme == 'https') &&
      uri.host.isNotEmpty;
  if (!isHttp) {
    _showOpenError(context, '文件链接无效，无法打开');
    return;
  }
  var opened = false;
  try {
    opened = await launchUrl(uri, mode: LaunchMode.externalApplication);
  } on Exception {
    opened = false;
  }
  if (!context.mounted) return;
  if (!opened) {
    _showOpenError(context, '无法打开文件，请稍后重试');
  }
}

void _showOpenError(BuildContext context, String message) {
  ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(message)));
}

String _errorMessage(Object error) {
  if (error is ApiException) return error.message;
  return '请稍后重试';
}

int _compareMedia(ProductMedia a, ProductMedia b) {
  if (a.isPrimary != b.isPrimary) return a.isPrimary ? -1 : 1;
  final bySort = a.sortOrder.compareTo(b.sortOrder);
  if (bySort != 0) return bySort;
  return (a.createdAt ?? '').compareTo(b.createdAt ?? '');
}
