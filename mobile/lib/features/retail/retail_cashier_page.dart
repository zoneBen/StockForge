import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:stockforge_mobile/features/masterdata/pickers.dart';
import 'package:stockforge_mobile/features/printing/print_document_sheet.dart';

import '../../core/auth/capabilities_provider.dart';
import '../../core/network/api_error.dart';
import '../../core/permissions/permissions.dart';
import '../../core/utils/decimal_math.dart';
import '../../core/utils/money.dart';
import '../../data/models/document_spec.dart';
import '../../data/models/master_data.dart';
import '../../data/models/retail.dart';
import '../../data/repositories/masterdata_repository.dart';
import '../../shared/widgets/empty_state.dart';
import 'retail_cart.dart';
import 'retail_cashier_controller.dart';
import 'retail_line_sheet.dart';
import 'retail_ui.dart';

/// `/retail` — barcode driven counter sale.
class RetailCashierPage extends ConsumerStatefulWidget {
  const RetailCashierPage({super.key});

  @override
  ConsumerState<RetailCashierPage> createState() => _RetailCashierPageState();
}

class _RetailCashierPageState extends ConsumerState<RetailCashierPage> {
  final TextEditingController _scan = TextEditingController();
  bool _searching = false;

  @override
  void dispose() {
    _scan.dispose();
    super.dispose();
  }

  Future<void> _addByCode(String raw) async {
    final query = raw.trim();
    if (query.isEmpty || _searching) return;
    FocusScope.of(context).unfocus();
    setState(() => _searching = true);
    try {
      final results = await ref
          .read(masterDataRepositoryProvider)
          .searchProducts(q: query);
      if (!mounted) return;
      if (results.isEmpty) {
        _showMessage('未找到匹配商品：$query');
        return;
      }
      if (results.length == 1) {
        ref
            .read(retailCashierControllerProvider.notifier)
            .addProduct(results.first);
        _scan.clear();
        return;
      }
      final selected = await _showProductChoices(results);
      if (selected == null || !mounted) return;
      ref.read(retailCashierControllerProvider.notifier).addProduct(selected);
      _scan.clear();
    } on ApiException catch (error) {
      if (mounted) _showMessage(error.message);
    } on Exception catch (error) {
      if (mounted) _showMessage('搜索商品失败：$error');
    } finally {
      if (mounted) setState(() => _searching = false);
    }
  }

  Future<Product?> _showProductChoices(List<Product> products) {
    return showModalBottomSheet<Product>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (sheetContext) => SizedBox(
        height: MediaQuery.sizeOf(sheetContext).height * 0.7,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 18, 12, 8),
              child: Row(
                children: [
                  const Text(
                    '选择商品',
                    style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700),
                  ),
                  const Spacer(),
                  IconButton(
                    tooltip: '关闭',
                    onPressed: () => Navigator.of(sheetContext).pop(),
                    icon: const Icon(Icons.close),
                  ),
                ],
              ),
            ),
            const Divider(height: 1),
            Expanded(
              child: ListView.separated(
                padding: const EdgeInsets.symmetric(vertical: 4),
                itemCount: products.length,
                separatorBuilder: (_, _) => const Divider(height: 1),
                itemBuilder: (context, index) {
                  final product = products[index];
                  return ListTile(
                    key: ValueKey('retail_choice_${product.id}'),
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
                    trailing: Text(
                      product.retailPrice == null
                          ? '无零售价'
                          : '¥${Money.format(product.retailPrice)}',
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                    onTap: () => Navigator.of(sheetContext).pop(product),
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _pickProduct() async {
    final product = await pickProduct(context, ref);
    if (product == null || !mounted) return;
    ref.read(retailCashierControllerProvider.notifier).addProduct(product);
  }

  Future<void> _pickWarehouse() async {
    final warehouse = await pickWarehouse(context, ref);
    if (warehouse == null || !mounted) return;
    ref.read(retailCashierControllerProvider.notifier).setWarehouse(warehouse);
  }

  Future<void> _editLine(RetailCartLine line) async {
    final result = await showRetailLineEditor(context, line);
    if (result == null || !mounted) return;
    ref
        .read(retailCashierControllerProvider.notifier)
        .updateLineAmounts(
          line.key,
          quantity: result.quantity,
          unitPrice: result.unitPrice,
        );
  }

  Future<void> _checkout({required bool canApprove}) async {
    final outcome = await ref
        .read(retailCashierControllerProvider.notifier)
        .checkout(canApprove: canApprove);
    if (!mounted) return;
    _showMessage(
      outcome.traceId == null
          ? outcome.message
          : '${outcome.message} · ${outcome.traceId}',
    );
    if (!outcome.ok) return;
    final document = outcome.document;
    if (!outcome.approved || document == null) return;
    await showPrintDocumentSheet(
      context,
      docType: DocumentTypes.retailSale,
      docId: document.id,
      docNo: document.docNo,
    );
  }

  void _showMessage(String message) {
    ScaffoldMessenger.of(
      context,
    ).showSnackBar(SnackBar(content: Text(message)));
  }

  @override
  Widget build(BuildContext context) {
    final capabilities = ref.watch(capabilitiesProvider);
    final canView = capabilities?.can(Perm.retailSaleView) ?? false;
    if (!canView) {
      return const _RetailPermissionState(
        title: '没有零售收银权限',
        message: '需要 sales.retail_sale.view。',
      );
    }
    final canCreate = capabilities?.can(Perm.retailSaleCreate) ?? false;
    if (!canCreate) {
      return const _RetailPermissionState(
        title: '没有零售开单权限',
        message: '当前账号可查看零售单据，但收银需要 sales.retail_sale.create。',
      );
    }
    final canApprove = capabilities?.can(Perm.retailSaleApprove) ?? false;
    final state = ref.watch(retailCashierControllerProvider);
    final controller = ref.read(retailCashierControllerProvider.notifier);
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 6),
          child: Row(
            children: [
              Expanded(
                child: ActionChip(
                  key: const ValueKey('retail_warehouse'),
                  avatar: const Icon(Icons.storefront_outlined, size: 18),
                  label: Text(
                    state.warehouse?.name ??
                        (state.warehouseLoading ? '仓库加载中…' : '选择仓库'),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                  onPressed: state.warehouseLoading ? null : _pickWarehouse,
                ),
              ),
              if (state.warehouseError != null)
                IconButton(
                  tooltip: '重新加载仓库',
                  onPressed: controller.loadDefaultWarehouse,
                  icon: Icon(Icons.refresh, color: scheme.error),
                ),
            ],
          ),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 2, 12, 8),
          child: Row(
            children: [
              Expanded(
                child: TextField(
                  key: const ValueKey('retail_scan_input'),
                  controller: _scan,
                  textInputAction: TextInputAction.search,
                  autofocus: false,
                  onSubmitted: _addByCode,
                  decoration: InputDecoration(
                    hintText: '扫描条码 / 输入编码或名称，回车加入',
                    prefixIcon: const Icon(Icons.qr_code_scanner),
                    suffixIcon: _searching
                        ? const Padding(
                            padding: EdgeInsets.all(14),
                            child: SizedBox(
                              width: 18,
                              height: 18,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            ),
                          )
                        : null,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              IconButton.filled(
                key: const ValueKey('retail_add_product'),
                tooltip: '选择商品',
                onPressed: _searching ? null : _pickProduct,
                icon: const Icon(Icons.add),
              ),
            ],
          ),
        ),
        if (state.warehouseError != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 6),
            child: Align(
              alignment: Alignment.centerLeft,
              child: Text(
                state.warehouseError!,
                style: theme.textTheme.bodySmall?.copyWith(color: scheme.error),
              ),
            ),
          ),
        Expanded(
          child: state.lines.isEmpty
              ? const EmptyState(
                  icon: Icons.point_of_sale_outlined,
                  title: '购物车为空',
                  message: '扫描商品条码或点击 + 选择商品开始收银。',
                )
              : ListView.separated(
                  padding: const EdgeInsets.fromLTRB(12, 2, 12, 12),
                  itemCount: state.lines.length,
                  separatorBuilder: (_, _) => const SizedBox(height: 8),
                  itemBuilder: (context, index) {
                    final line = state.lines[index];
                    return _CartLineCard(
                      line: line,
                      availableQuantity:
                          state.availableByProduct[line.productId],
                      stockLoaded: state.stockLoaded,
                      stockLoading: state.stockLoading,
                      onTap: () => _editLine(line),
                      onIncrement: () => controller.incrementQuantity(line.key),
                      onDecrement: () => controller.decrementQuantity(line.key),
                      onRemove: () => controller.removeLine(line.key),
                    );
                  },
                ),
        ),
        _CheckoutPanel(
          state: state,
          canApprove: canApprove,
          onPaymentSelected: controller.setPaymentMethod,
          onCheckout: state.canCheckout
              ? () => _checkout(canApprove: canApprove)
              : null,
        ),
      ],
    );
  }
}

class _RetailPermissionState extends StatelessWidget {
  const _RetailPermissionState({required this.title, required this.message});

  final String title;
  final String message;

  @override
  Widget build(BuildContext context) {
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
      children: [
        SizedBox(
          height: 420,
          child: EmptyState(
            icon: Icons.lock_outline,
            title: title,
            message: message,
          ),
        ),
      ],
    );
  }
}

class _CartLineCard extends StatelessWidget {
  const _CartLineCard({
    required this.line,
    required this.availableQuantity,
    required this.stockLoaded,
    required this.stockLoading,
    required this.onTap,
    required this.onIncrement,
    required this.onDecrement,
    required this.onRemove,
  });

  final RetailCartLine line;
  final String? availableQuantity;
  final bool stockLoaded;
  final bool stockLoading;
  final VoidCallback onTap;
  final VoidCallback onIncrement;
  final VoidCallback onDecrement;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final amount = line.amount;
    final available = availableQuantity;
    final unitSuffix = line.unitName.isEmpty ? '' : line.unitName;
    String? stockLabel;
    Color? stockColor;
    if (stockLoading && available == null) {
      stockLabel = '库存检查中…';
    } else if (stockLoaded) {
      final quantity = available ?? '0';
      if (DecimalMath.isZero(quantity)) {
        stockLabel = '当前仓库无库存';
        stockColor = scheme.error;
      } else {
        final comparison = DecimalMath.compare(line.quantity, quantity);
        final exceeds = comparison != null && comparison > 0;
        stockLabel = '可用 $quantity$unitSuffix${exceeds ? '，购物车超出' : ''}';
        if (exceeds) stockColor = scheme.error;
      }
    }
    return Card(
      key: ValueKey('retail_cart_${line.productId}'),
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(12, 10, 8, 8),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      line.productName,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: theme.textTheme.titleSmall?.copyWith(
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  IconButton(
                    key: ValueKey('retail_remove_${line.productId}'),
                    tooltip: '移除',
                    visualDensity: VisualDensity.compact,
                    onPressed: onRemove,
                    icon: Icon(
                      Icons.delete_outline,
                      size: 20,
                      color: scheme.error,
                    ),
                  ),
                ],
              ),
              Text(
                <String>[
                  line.productCode,
                  if (line.spec?.isNotEmpty ?? false) line.spec!,
                  line.unitName,
                ].where((part) => part.isNotEmpty).join(' · '),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 6),
              Row(
                children: [
                  Text(
                    line.unitPrice.isEmpty
                        ? '设置单价'
                        : '¥${Money.format(line.unitPrice)}',
                    style: theme.textTheme.bodyMedium?.copyWith(
                      fontWeight: FontWeight.w600,
                      color: line.unitPrice.isEmpty ? scheme.error : null,
                      fontFeatures: const [FontFeature.tabularFigures()],
                    ),
                  ),
                  const Spacer(),
                  IconButton.outlined(
                    key: ValueKey('retail_qty_minus_${line.productId}'),
                    visualDensity: VisualDensity.compact,
                    onPressed: onDecrement,
                    icon: const Icon(Icons.remove, size: 17),
                  ),
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 10),
                    child: Text(
                      Money.formatQuantity(line.quantity),
                      style: theme.textTheme.titleSmall,
                    ),
                  ),
                  IconButton.outlined(
                    key: ValueKey('retail_qty_plus_${line.productId}'),
                    visualDensity: VisualDensity.compact,
                    onPressed: onIncrement,
                    icon: const Icon(Icons.add, size: 17),
                  ),
                  const SizedBox(width: 10),
                  ConstrainedBox(
                    constraints: const BoxConstraints(minWidth: 72),
                    child: Text(
                      amount.isEmpty ? '—' : '¥${Money.format(amount)}',
                      textAlign: TextAlign.right,
                      style: theme.textTheme.titleMedium?.copyWith(
                        fontWeight: FontWeight.w800,
                        fontFeatures: const [FontFeature.tabularFigures()],
                      ),
                    ),
                  ),
                ],
              ),
              if (stockLabel != null) ...[
                const SizedBox(height: 4),
                Align(
                  alignment: Alignment.centerRight,
                  child: Text(
                    stockLabel,
                    key: ValueKey('retail_stock_${line.productId}'),
                    style: theme.textTheme.bodySmall?.copyWith(
                      color: stockColor ?? scheme.onSurfaceVariant,
                      fontWeight: stockColor == null
                          ? FontWeight.w400
                          : FontWeight.w600,
                    ),
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _CheckoutPanel extends StatelessWidget {
  const _CheckoutPanel({
    required this.state,
    required this.canApprove,
    required this.onPaymentSelected,
    required this.onCheckout,
  });

  final RetailCashierState state;
  final bool canApprove;
  final ValueChanged<String> onPaymentSelected;
  final VoidCallback? onCheckout;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return SafeArea(
      top: false,
      child: Container(
        padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
        decoration: BoxDecoration(
          color: scheme.surfaceContainerLowest,
          border: Border(top: BorderSide(color: scheme.outlineVariant)),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SizedBox(
              height: 38,
              child: ListView(
                scrollDirection: Axis.horizontal,
                children: [
                  for (final method in RetailPaymentMethods.all)
                    Padding(
                      padding: const EdgeInsets.only(right: 8),
                      child: ChoiceChip(
                        key: ValueKey('retail_payment_$method'),
                        avatar: Icon(
                          RetailUi.paymentIcon(method),
                          size: 16,
                          color: state.paymentMethod == method
                              ? null
                              : RetailUi.paymentColor(method, scheme),
                        ),
                        label: Text(RetailPaymentMethods.labelOf(method)),
                        selected: state.paymentMethod == method,
                        showCheckmark: false,
                        onSelected: (_) => onPaymentSelected(method),
                      ),
                    ),
                ],
              ),
            ),
            const SizedBox(height: 8),
            Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '${state.lines.length} 项商品',
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                      Text(
                        '合计',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                Text(
                  '¥${Money.format(state.total)}',
                  key: const ValueKey('retail_total'),
                  style: theme.textTheme.headlineSmall?.copyWith(
                    fontWeight: FontWeight.w900,
                    fontFeatures: const [FontFeature.tabularFigures()],
                  ),
                ),
              ],
            ),
            if (state.stockLoading) ...[
              const SizedBox(height: 4),
              Text(
                '正在检查库存…',
                key: const ValueKey('retail_stock_loading'),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
            if (state.stockError != null) ...[
              const SizedBox(height: 4),
              Text(
                state.stockError!,
                key: const ValueKey('retail_stock_error'),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
            for (final hint in state.alternateHints.values) ...[
              const SizedBox(height: 4),
              Text(
                hint.message,
                key: ValueKey('retail_stock_hint_${hint.productId}'),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.tertiary,
                ),
              ),
            ],
            for (final shortage in state.stockShortages) ...[
              const SizedBox(height: 4),
              Text(
                shortage.message,
                key: ValueKey('retail_shortage_${shortage.line.productId}'),
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.error,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
            if (state.error != null) ...[
              const SizedBox(height: 4),
              Text(
                state.error!,
                style: theme.textTheme.bodySmall?.copyWith(color: scheme.error),
              ),
            ],
            const SizedBox(height: 8),
            SizedBox(
              height: 48,
              child: FilledButton.icon(
                key: const ValueKey('retail_checkout'),
                onPressed: state.busy ? null : onCheckout,
                icon: state.busy
                    ? const SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : Icon(
                        canApprove ? Icons.point_of_sale : Icons.send_outlined,
                      ),
                label: Text(
                  state.busy
                      ? '处理中…'
                      : canApprove
                      ? '收款并审核'
                      : '提交订单（待审核）',
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
