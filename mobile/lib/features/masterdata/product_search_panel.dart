import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_error.dart';
import '../../data/models/master_data.dart';
import 'master_data_providers.dart';

/// Reusable product search / scanner input. Hardware scanners type the code
/// and press Enter, which triggers an immediate search.
class ProductSearchPanel extends ConsumerStatefulWidget {
  const ProductSearchPanel({
    super.key,
    required this.onSelected,
    this.hintText = '搜索或扫码：编码 / 名称 / 条码，回车搜索',
    this.autoFocus = false,
  });

  final ValueChanged<Product> onSelected;
  final String hintText;
  final bool autoFocus;

  @override
  ConsumerState<ProductSearchPanel> createState() => _ProductSearchPanelState();
}

class _ProductSearchPanelState extends ConsumerState<ProductSearchPanel> {
  final TextEditingController _controller = TextEditingController();
  Timer? _debounce;
  String _query = '';

  @override
  void dispose() {
    _debounce?.cancel();
    _controller.dispose();
    super.dispose();
  }

  void _scheduleSearch(String value) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 320), () {
      if (!mounted) return;
      setState(() => _query = value);
    });
  }

  void _searchNow(String value) {
    _debounce?.cancel();
    setState(() => _query = value);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final results = ref.watch(productSearchProvider(_query));

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        TextField(
          key: const ValueKey('product_search_input'),
          controller: _controller,
          autofocus: widget.autoFocus,
          textInputAction: TextInputAction.search,
          onChanged: _scheduleSearch,
          onSubmitted: _searchNow,
          decoration: InputDecoration(
            hintText: widget.hintText,
            prefixIcon: const Icon(Icons.search),
            suffixIcon: IconButton(
              tooltip: '清空',
              onPressed: () {
                _controller.clear();
                _searchNow('');
              },
              icon: const Icon(Icons.close),
            ),
          ),
        ),
        const SizedBox(height: 10),
        Expanded(
          child: results.when(
            loading: () => const Center(child: CircularProgressIndicator()),
            error: (error, _) => Center(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Text(
                  _errorMessage(error),
                  textAlign: TextAlign.center,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: scheme.error,
                  ),
                ),
              ),
            ),
            data: (items) {
              if (items.isEmpty) {
                return Center(
                  child: Text(
                    '没有匹配的商品',
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                  ),
                );
              }
              return ListView.separated(
                itemCount: items.length,
                separatorBuilder: (_, _) => Divider(
                  height: 1,
                  color: scheme.outlineVariant.withValues(alpha: 0.6),
                ),
                itemBuilder: (context, index) {
                  final product = items[index];
                  return ListTile(
                    contentPadding: const EdgeInsets.symmetric(
                      horizontal: 4,
                      vertical: 2,
                    ),
                    title: Text(
                      product.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    subtitle: Text(
                      <String>[
                        product.code,
                        if (product.spec?.isNotEmpty ?? false) product.spec!,
                        product.baseUnitName,
                      ].join(' · '),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    trailing: Row(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        _TypeTag(label: product.typeLabel),
                        const SizedBox(width: 4),
                        Icon(
                          Icons.add_circle_outline,
                          color: scheme.primary,
                          size: 20,
                        ),
                      ],
                    ),
                    onTap: () {
                      FocusScope.of(context).unfocus();
                      widget.onSelected(product);
                    },
                  );
                },
              );
            },
          ),
        ),
      ],
    );
  }

  static String _errorMessage(Object error) {
    if (error is ApiException) {
      final trace = error.traceId;
      return trace == null ? error.message : '${error.message}\nTrace: $trace';
    }
    return error.toString();
  }
}

class _TypeTag extends StatelessWidget {
  const _TypeTag({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(6),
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
