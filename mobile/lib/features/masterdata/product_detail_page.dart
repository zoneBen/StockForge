import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/capabilities.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/date_utils.dart';
import '../../core/utils/money.dart';
import '../../data/models/master_data.dart';
import '../../data/models/product_assets.dart';
import '../../data/models/stock.dart';
import '../../data/repositories/inventory_repository.dart';
import '../../data/repositories/product_assets_repository.dart';
import '../../shared/widgets/empty_state.dart';
import '../../shared/widgets/money_text.dart';
import 'master_data_providers.dart';

/// Full-screen product detail: media carousel, attachments, detail note, active
/// BOM components and recent approved sales.
class ProductDetailPage extends ConsumerWidget {
  const ProductDetailPage({super.key, required this.productId});

  final String productId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final detailAsync = ref.watch(productDetailProvider(productId));
    final repository = ref.watch(productAssetsRepositoryProvider);

    return detailAsync.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (error, _) => ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
        children: [
          SizedBox(
            height: 360,
            child: EmptyState(
              icon: Icons.cloud_off_outlined,
              title: '无法加载商品详情',
              message: _errorMessage(error),
              actionLabel: '重试',
              onAction: () => ref.invalidate(productDetailProvider(productId)),
            ),
          ),
        ],
      ),
      data: (detail) {
        final product = detail.product;
        return ListView(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
          children: [
            _HeaderCard(product: product, repository: repository),
            if (detail.stockVisible) ...[
              const SizedBox(height: 16),
              _StockCard(detail: detail),
            ],
            if ((product.detailNote ?? '').trim().isNotEmpty) ...[
              const SizedBox(height: 16),
              _SectionCard(
                title: '详情说明',
                child: Text(
                  product.detailNote!.trim(),
                  style: Theme.of(
                    context,
                  ).textTheme.bodyMedium?.copyWith(height: 1.7),
                ),
              ),
            ],
            const SizedBox(height: 16),
            _MediaCard(productId: productId, repository: repository),
            const SizedBox(height: 16),
            _AttachmentsCard(productId: productId, repository: repository),
            if (detail.components.isNotEmpty) ...[
              const SizedBox(height: 16),
              _SectionCard(
                title: 'BOM 组件',
                caption: '${detail.components.length} 行',
                child: Column(
                  children: [
                    for (final component in detail.components)
                      _ComponentRow(component: component),
                  ],
                ),
              ),
            ],
            const SizedBox(height: 16),
            _ActivityCard(productId: productId, sales: detail.recentSales),
          ],
        );
      },
    );
  }
}

class _HeaderCard extends StatelessWidget {
  const _HeaderCard({required this.product, required this.repository});

  final Product product;
  final ProductAssetsRepository repository;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final rawImage = product.primaryImageUrl?.trim() ?? '';
    final imageUrl = rawImage.isEmpty
        ? ''
        : repository.resolveFileUrl(rawImage);

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            ClipRRect(
              borderRadius: BorderRadius.circular(14),
              child: SizedBox(
                width: 92,
                height: 92,
                child: imageUrl.isEmpty
                    ? _ImageFallback(scheme: scheme)
                    : Image.network(
                        imageUrl,
                        fit: BoxFit.cover,
                        errorBuilder: (context, error, stackTrace) =>
                            _ImageFallback(scheme: scheme),
                        loadingBuilder: (context, child, progress) =>
                            progress == null
                            ? child
                            : Center(
                                child: SizedBox(
                                  width: 20,
                                  height: 20,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                    color: scheme.primary,
                                  ),
                                ),
                              ),
                      ),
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
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: [
                      if (product.spec?.isNotEmpty ?? false)
                        _Tag(label: product.spec!),
                      if (product.brand?.isNotEmpty ?? false)
                        _Tag(label: product.brand!),
                      if (product.model?.isNotEmpty ?? false)
                        _Tag(label: product.model!),
                      _Tag(label: '单位 ${product.baseUnitName}'),
                      if (product.categoryName?.isNotEmpty ?? false)
                        _Tag(label: product.categoryName!),
                      _Tag(label: product.enabled ? '启用' : '停用'),
                    ],
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _MediaCard extends ConsumerWidget {
  const _MediaCard({required this.productId, required this.repository});

  final String productId;
  final ProductAssetsRepository repository;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final mediaAsync = ref.watch(productMediaProvider(productId));
    return mediaAsync.when(
      loading: () => const _SectionCard(
        title: '商品图片',
        child: _PanelLoading(label: '正在加载图片与视频…'),
      ),
      error: (error, _) => _SectionCard(
        title: '商品图片',
        child: _PanelError(
          message: _errorMessage(error),
          onRetry: () => ref.invalidate(productMediaProvider(productId)),
        ),
      ),
      data: (media) {
        final images =
            media.where((item) => item.isImage && item.hasPlayableFile).toList()
              ..sort(_compareMedia);
        final videos =
            media.where((item) => item.isVideo && item.hasPlayableFile).toList()
              ..sort(_compareMedia);
        if (images.isEmpty && videos.isEmpty) {
          return const _SectionCard(
            title: '商品图片',
            child: _PanelEmpty(
              icon: Icons.perm_media_outlined,
              message: '暂无商品图片或视频',
            ),
          );
        }
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (images.isNotEmpty)
              _SectionCard(
                title: '商品图片',
                caption: '${images.length} 张',
                child: _ImageCarousel(
                  images: images,
                  resolveUrl: repository.resolveFileUrl,
                ),
              ),
            if (videos.isNotEmpty) ...[
              if (images.isNotEmpty) const SizedBox(height: 12),
              _SectionCard(
                title: '商品视频',
                caption: '${videos.length} 个',
                child: Column(
                  children: [
                    for (final video in videos)
                      _VideoRow(
                        media: video,
                        url: repository.resolveFileUrl(video.file?.url ?? ''),
                      ),
                  ],
                ),
              ),
            ],
          ],
        );
      },
    );
  }
}

class _AttachmentsCard extends ConsumerWidget {
  const _AttachmentsCard({required this.productId, required this.repository});

  final String productId;
  final ProductAssetsRepository repository;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final attachmentsAsync = ref.watch(productAttachmentsProvider(productId));
    return attachmentsAsync.when(
      loading: () => const _SectionCard(
        title: '附件资料',
        child: _PanelLoading(label: '正在加载附件…'),
      ),
      error: (error, _) => _SectionCard(
        title: '附件资料',
        child: _PanelError(
          message: _errorMessage(error),
          onRetry: () => ref.invalidate(productAttachmentsProvider(productId)),
        ),
      ),
      data: (attachments) {
        final items = attachments.where((item) => item.hasFile).toList();
        if (items.isEmpty) {
          return const _SectionCard(
            title: '附件资料',
            child: _PanelEmpty(icon: Icons.attach_file, message: '暂无附件资料'),
          );
        }
        return _SectionCard(
          title: '附件资料',
          caption: '${items.length} 个',
          child: Column(
            children: [
              for (final attachment in items)
                _AttachmentRow(
                  attachment: attachment,
                  url: repository.resolveFileUrl(attachment.file?.url ?? ''),
                ),
            ],
          ),
        );
      },
    );
  }
}

class _ImageCarousel extends StatefulWidget {
  const _ImageCarousel({required this.images, required this.resolveUrl});

  final List<ProductMedia> images;
  final String Function(String) resolveUrl;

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
    final scheme = Theme.of(context).colorScheme;
    final images = widget.images;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SizedBox(
          height: 240,
          child: PageView.builder(
            controller: _controller,
            itemCount: images.length,
            onPageChanged: (value) => setState(() => _index = value),
            itemBuilder: (context, index) {
              final url = widget.resolveUrl(images[index].file?.url ?? '');
              return ClipRRect(
                borderRadius: BorderRadius.circular(12),
                child: ColoredBox(
                  color: scheme.surfaceContainerHighest,
                  child: Image.network(
                    url,
                    fit: BoxFit.contain,
                    loadingBuilder: (context, child, progress) =>
                        progress == null
                        ? child
                        : const Center(
                            child: SizedBox(
                              width: 24,
                              height: 24,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            ),
                          ),
                    errorBuilder: (context, error, stackTrace) =>
                        _ImageFallback(scheme: scheme),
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
}

class _VideoRow extends StatelessWidget {
  const _VideoRow({required this.media, required this.url});

  final ProductMedia media;
  final String url;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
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
        media.file?.fileName ?? '',
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      ),
      trailing: const Icon(Icons.open_in_new, size: 20),
      onTap: () => unawaited(_openSignedUrl(context, url)),
    );
  }
}

class _AttachmentRow extends StatelessWidget {
  const _AttachmentRow({required this.attachment, required this.url});

  final ProductAttachment attachment;
  final String url;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return ListTile(
      contentPadding: EdgeInsets.zero,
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
      subtitle: Text(
        <String>[
          if (attachment.file?.fileName.isNotEmpty ?? false)
            attachment.file!.fileName,
          if (attachment.remark?.isNotEmpty ?? false) attachment.remark!,
        ].join(' · '),
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
      ),
      trailing: const Icon(Icons.download_outlined, size: 20),
      onTap: () => unawaited(_openSignedUrl(context, url)),
    );
  }
}

class _ComponentRow extends StatelessWidget {
  const _ComponentRow({required this.component});

  final ProductComponent component;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return InkWell(
      onTap: component.productId.isEmpty
          ? null
          : () => context.push('/products/${component.productId}'),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 9),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Flexible(
                        child: Text(
                          component.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.textTheme.bodyMedium?.copyWith(
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ),
                      if (component.isOptional) ...[
                        const SizedBox(width: 6),
                        _Tag(label: '可选'),
                      ],
                    ],
                  ),
                  const SizedBox(height: 2),
                  Text(
                    <String>[
                      component.code,
                      if (component.spec?.isNotEmpty ?? false) component.spec!,
                    ].join(' · '),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 10),
            Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Text(
                  '${Money.formatQuantity(component.qtyPer)} '
                  '${component.unit}',
                  style: theme.textTheme.bodySmall?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
                Text(
                  '损耗 ${component.scrapRate}',
                  style: theme.textTheme.labelSmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _StockCard extends StatelessWidget {
  const _StockCard({required this.detail});

  final ProductDetail detail;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final unit = detail.stockUnit.trim();
    final total = unit.isEmpty
        ? Money.formatQuantity(detail.stockTotal)
        : '${Money.formatQuantity(detail.stockTotal)} $unit';
    return _SectionCard(
      title: '库存分布',
      caption: detail.stockScopeLimited ? '可见库存合计' : null,
      trailing: Text(
        total,
        style: theme.textTheme.titleSmall?.copyWith(
          fontWeight: FontWeight.w800,
          fontFeatures: const [FontFeature.tabularFigures()],
        ),
      ),
      child: detail.stockByWarehouse.isEmpty
          ? const _PanelEmpty(icon: Icons.inventory_2_outlined, message: '暂无库存')
          : Column(
              children: [
                for (final row in detail.stockByWarehouse)
                  _StockRow(row: row, unit: unit),
              ],
            ),
    );
  }
}

class _StockRow extends StatelessWidget {
  const _StockRow({required this.row, required this.unit});

  final ProductStockRow row;
  final String unit;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 7),
      child: Row(
        children: [
          Icon(
            Icons.warehouse_outlined,
            size: 16,
            color: scheme.onSurfaceVariant,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              row.warehouseName,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.bodyMedium,
            ),
          ),
          const SizedBox(width: 10),
          Text(
            unit.isEmpty
                ? Money.formatQuantity(row.quantity)
                : '${Money.formatQuantity(row.quantity)} $unit',
            style: theme.textTheme.bodyMedium?.copyWith(
              fontFamily: 'monospace',
              fontWeight: FontWeight.w700,
              fontFeatures: const [FontFeature.tabularFigures()],
            ),
          ),
        ],
      ),
    );
  }
}

class _ActivityCard extends ConsumerStatefulWidget {
  const _ActivityCard({required this.productId, required this.sales});

  final String productId;
  final List<ProductRecentSale> sales;

  @override
  ConsumerState<_ActivityCard> createState() => _ActivityCardState();
}

class _ActivityCardState extends ConsumerState<_ActivityCard> {
  static const int _pageSize = 20;

  bool _inbound = false;
  bool _loaded = false;
  bool _loading = false;
  bool _loadingMore = false;
  int _page = 0;
  int _total = 0;
  String? _error;
  final List<LedgerEntry> _entries = <LedgerEntry>[];

  bool get _hasMore => _entries.length < _total;

  Future<void> _loadInbound({bool more = false}) async {
    if (_loading || _loadingMore) return;
    final page = more ? _page + 1 : 1;
    setState(() {
      if (more) {
        _loadingMore = true;
      } else {
        _loading = true;
        _error = null;
      }
    });
    try {
      final result = await ref
          .read(inventoryRepositoryProvider)
          .listLedger(
            productId: widget.productId,
            direction: 1,
            page: page,
            pageSize: _pageSize,
          );
      if (!mounted) return;
      setState(() {
        _page = result.page;
        _total = result.total;
        if (more) {
          _entries.addAll(result.items);
        } else {
          _entries
            ..clear()
            ..addAll(result.items);
        }
        _loaded = true;
      });
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _error = error.message);
    } on Exception catch (error) {
      if (!mounted) return;
      setState(() => _error = error.toString());
    } finally {
      if (mounted) {
        setState(() {
          _loading = false;
          _loadingMore = false;
        });
      }
    }
  }

  void _select(bool inbound) {
    if (_inbound == inbound) return;
    setState(() => _inbound = inbound);
    if (inbound && !_loaded) unawaited(_loadInbound());
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final canViewLedger = ref.watch(canProvider(Perm.ledgerView));
    final capabilities = ref.watch(capabilitiesProvider);
    final costPolicy = fieldPolicyOf(
      capabilities,
      'inventory.ledger',
      'unit_cost',
    );
    final amountPolicy = fieldPolicyOf(
      capabilities,
      'inventory.ledger',
      'amount',
    );

    final content = _inbound
        ? _buildInbound(context, costPolicy, amountPolicy)
        : _buildSales(context);

    if (!canViewLedger) {
      return _SectionCard(
        title: '近期销售',
        caption: widget.sales.isEmpty ? null : '最近 ${widget.sales.length} 行',
        child: content,
      );
    }

    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 10),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Text('商品动态', style: theme.textTheme.titleMedium),
                const Spacer(),
                SegmentedButton<bool>(
                  key: const ValueKey('product_activity_segments'),
                  showSelectedIcon: false,
                  style: const ButtonStyle(
                    visualDensity: VisualDensity.compact,
                  ),
                  segments: const <ButtonSegment<bool>>[
                    ButtonSegment<bool>(value: false, label: Text('近期销售')),
                    ButtonSegment<bool>(value: true, label: Text('入库流水')),
                  ],
                  selected: <bool>{_inbound},
                  onSelectionChanged: (selection) => _select(selection.first),
                ),
              ],
            ),
            const SizedBox(height: 4),
            if (_inbound && _loading && _entries.isEmpty)
              const _PanelLoading(label: '正在加载入库流水…')
            else
              content,
          ],
        ),
      ),
    );
  }

  Widget _buildSales(BuildContext context) {
    if (widget.sales.isEmpty) {
      return const _PanelEmpty(icon: Icons.sell_outlined, message: '暂无近期销售');
    }
    return Column(
      children: [for (final sale in widget.sales) _SaleRow(sale: sale)],
    );
  }

  Widget _buildInbound(
    BuildContext context,
    FieldPolicy costPolicy,
    FieldPolicy amountPolicy,
  ) {
    if (_loading && _entries.isEmpty) {
      return const _PanelLoading(label: '正在加载入库流水…');
    }
    if (_error != null && _entries.isEmpty) {
      return _PanelError(message: _error!, onRetry: () => _loadInbound());
    }
    if (_entries.isEmpty) {
      return const _PanelEmpty(
        icon: Icons.move_to_inbox_outlined,
        message: '暂无入库流水',
      );
    }
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final entry in _entries)
          _LedgerRow(
            entry: entry,
            costPolicy: costPolicy,
            amountPolicy: amountPolicy,
          ),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Text(
              '加载失败：$_error',
              style: theme.textTheme.labelSmall?.copyWith(color: scheme.error),
            ),
          ),
        if (_hasMore)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 6),
            child: OutlinedButton(
              onPressed: _loadingMore ? null : () => _loadInbound(more: true),
              child: _loadingMore
                  ? const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : Text('加载更多（${_entries.length}/$_total）'),
            ),
          ),
      ],
    );
  }
}

class _LedgerRow extends StatelessWidget {
  const _LedgerRow({
    required this.entry,
    required this.costPolicy,
    required this.amountPolicy,
  });

  final LedgerEntry entry;
  final FieldPolicy costPolicy;
  final FieldPolicy amountPolicy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return InkWell(
      onTap: () => _openLedgerDocument(context, entry),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    entry.docNo.isEmpty ? entry.bizType : entry.docNo,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                Text(
                  Money.formatQuantity(entry.quantity),
                  style: theme.textTheme.bodySmall?.copyWith(
                    fontWeight: FontWeight.w700,
                    color: scheme.tertiary,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 2),
            Text(
              <String>[
                DateFmt.formatDateTimeShort(entry.occurredAt),
                _ledgerDocTypeLabel(entry.docType),
                if (entry.warehouseName.isNotEmpty) entry.warehouseName,
                if (entry.batchNo.isNotEmpty) '批次 ${entry.batchNo}',
              ].join(' · '),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.textTheme.labelSmall?.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 2),
            Wrap(
              spacing: 12,
              runSpacing: 2,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      '单位成本 ',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    MoneyText(
                      entry.unitCost,
                      policy: costPolicy,
                      symbol: '¥',
                      style: theme.textTheme.labelSmall,
                    ),
                  ],
                ),
                Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      '金额 ',
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                    MoneyText(
                      entry.amount,
                      policy: amountPolicy,
                      symbol: '¥',
                      style: theme.textTheme.labelSmall,
                    ),
                  ],
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

String _ledgerDocTypeLabel(String docType) => switch (docType) {
  'PURCHASE_RECEIPT' => '采购入库',
  'SALES_RETURN' => '销售退货',
  'RETAIL_RETURN' => '零售退货',
  'PRODUCTION_RECEIPT' => '完工入库',
  'PRODUCTION_RETURN' => '生产退料',
  'PRODUCTION_ISSUE' => '生产领料',
  'OTHER_IN' => '其他入库',
  'TRANSFER' => '调拨',
  'STOCKTAKE_ADJUST' => '盘点调整',
  _ => docType,
};

void _openLedgerDocument(BuildContext context, LedgerEntry entry) {
  final docType = entry.docType.toUpperCase();
  if (docType.isEmpty || entry.documentId.isEmpty) return;
  if (docType.startsWith('PRODUCTION_')) {
    context.push('/documents/production/${entry.documentId}?doc_type=$docType');
    return;
  }
  context.push(
    '/documents/$docType/${Uri.encodeComponent(entry.documentId)}/edit',
  );
}

class _SaleRow extends StatelessWidget {
  const _SaleRow({required this.sale});

  final ProductRecentSale sale;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  sale.docNo,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  <String>[
                    sale.docDate,
                    if (sale.partnerName.isNotEmpty) sale.partnerName,
                  ].join(' · '),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(width: 10),
          Column(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Text(
                '${Money.formatQuantity(sale.quantity)} ${sale.unit}',
                style: theme.textTheme.bodySmall?.copyWith(
                  fontWeight: FontWeight.w600,
                ),
              ),
              Text(
                Money.formatWithSymbol(sale.amount),
                style: theme.textTheme.labelSmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _SectionCard extends StatelessWidget {
  const _SectionCard({
    required this.title,
    required this.child,
    this.caption,
    this.trailing,
  });

  final String title;
  final String? caption;
  final Widget? trailing;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 10),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              children: [
                Flexible(
                  child: Text(
                    title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.textTheme.titleMedium,
                  ),
                ),
                if (caption != null) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      caption!,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.labelSmall?.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ),
                ],
                if (trailing != null) ...[const Spacer(), trailing!],
              ],
            ),
            const SizedBox(height: 8),
            child,
          ],
        ),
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
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(7),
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

class _ImageFallback extends StatelessWidget {
  const _ImageFallback({required this.scheme});

  final ColorScheme scheme;

  @override
  Widget build(BuildContext context) {
    return ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Icon(
        Icons.inventory_2_outlined,
        size: 30,
        color: scheme.onSurfaceVariant,
      ),
    );
  }
}

class _PanelLoading extends StatelessWidget {
  const _PanelLoading({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 14),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          const SizedBox(
            width: 16,
            height: 16,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
          const SizedBox(width: 10),
          Text(
            label,
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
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
      padding: const EdgeInsets.symmetric(vertical: 10),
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
