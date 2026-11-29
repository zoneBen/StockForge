import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../data/models/master_data.dart';
import '../../data/repositories/masterdata_repository.dart';

final unitsProvider = FutureProvider.autoDispose<List<UnitOfMeasure>>((ref) {
  return ref
      .watch(masterDataRepositoryProvider)
      .listUnits()
      .then((page) => page.items);
});

final categoriesProvider = FutureProvider.autoDispose<List<Category>>((ref) {
  return ref
      .watch(masterDataRepositoryProvider)
      .listCategories()
      .then((page) => page.items);
});

final warehousesProvider = FutureProvider.autoDispose<List<Warehouse>>((ref) {
  return ref
      .watch(masterDataRepositoryProvider)
      .listWarehouses()
      .then((page) => page.items);
});

/// [partnerType] is `SUPPLIER`, `CUSTOMER`, `BOTH`, or empty for all.
final partnersProvider = FutureProvider.autoDispose
    .family<List<Partner>, String>((ref, partnerType) {
      return ref
          .watch(masterDataRepositoryProvider)
          .listPartners(partnerType: partnerType, pageSize: 200)
          .then((page) => page.items);
    });

/// Product search used by pickers and the receipt line editor. Empty query
/// returns the first page so users can pick without typing.
final productSearchProvider = FutureProvider.autoDispose
    .family<List<Product>, String>((ref, query) async {
      final repository = ref.watch(masterDataRepositoryProvider);
      final trimmed = query.trim();
      if (trimmed.isEmpty) {
        final page = await repository.listProducts(pageSize: 20);
        return page.items;
      }
      return repository.searchProducts(q: trimmed);
    });

/// Full product detail: profile, active-BOM components and recent sales.
final productDetailProvider = FutureProvider.autoDispose
    .family<ProductDetail, String>((ref, productId) {
      return ref
          .watch(masterDataRepositoryProvider)
          .getProductDetail(productId);
    });
