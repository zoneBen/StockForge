import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/json_utils.dart';
import '../models/master_data.dart';
import '../models/paged_result.dart';

/// Typed access to master data endpoints (units, categories, warehouses,
/// partners, products).
class MasterDataRepository {
  const MasterDataRepository(this._api);

  final ApiClient _api;

  Future<PageResult<UnitOfMeasure>> listUnits({
    int page = 1,
    int pageSize = 200,
    CancelToken? cancelToken,
  }) async {
    final envelope = await _api.get<List<UnitOfMeasure>>(
      '/api/v1/units',
      query: <String, dynamic>{'page': page, 'page_size': pageSize},
      decode: (data) => decodeJsonList(data, UnitOfMeasure.fromJson),
      cancelToken: cancelToken,
    );
    return PageResult.fromEnvelope(envelope);
  }

  Future<PageResult<Category>> listCategories({
    int page = 1,
    int pageSize = 200,
    CancelToken? cancelToken,
  }) async {
    final envelope = await _api.get<List<Category>>(
      '/api/v1/categories',
      query: <String, dynamic>{'page': page, 'page_size': pageSize},
      decode: (data) => decodeJsonList(data, Category.fromJson),
      cancelToken: cancelToken,
    );
    return PageResult.fromEnvelope(envelope);
  }

  Future<PageResult<Warehouse>> listWarehouses({
    int page = 1,
    int pageSize = 200,
    CancelToken? cancelToken,
  }) async {
    final envelope = await _api.get<List<Warehouse>>(
      '/api/v1/warehouses',
      query: <String, dynamic>{'page': page, 'page_size': pageSize},
      decode: (data) => decodeJsonList(data, Warehouse.fromJson),
      cancelToken: cancelToken,
    );
    return PageResult.fromEnvelope(envelope);
  }

  Future<PageResult<Partner>> listPartners({
    String? partnerType,
    String? q,
    bool? enabled,
    int page = 1,
    int pageSize = 50,
    CancelToken? cancelToken,
  }) async {
    final envelope = await _api.get<List<Partner>>(
      '/api/v1/partners',
      query: <String, dynamic>{
        if (partnerType != null && partnerType.isNotEmpty)
          'partner_type': partnerType,
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        if (enabled != null) 'enabled': enabled ? 'true' : 'false',
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, Partner.fromJson),
      cancelToken: cancelToken,
    );
    return PageResult.fromEnvelope(envelope);
  }

  Future<PageResult<Product>> listProducts({
    String? q,
    String? categoryId,
    bool? enabled,
    int page = 1,
    int pageSize = 20,
    CancelToken? cancelToken,
  }) async {
    final envelope = await _api.get<List<Product>>(
      '/api/v1/products',
      query: <String, dynamic>{
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        if (categoryId != null && categoryId.isNotEmpty)
          'category_id': categoryId,
        if (enabled != null) 'enabled': enabled ? 'true' : 'false',
        'page': page,
        'page_size': pageSize,
      },
      decode: (data) => decodeJsonList(data, Product.fromJson),
      cancelToken: cancelToken,
    );
    return PageResult.fromEnvelope(envelope);
  }

  Future<List<Product>> searchProducts({
    String? q,
    String? barcode,
    CancelToken? cancelToken,
  }) async {
    final envelope = await _api.get<List<Product>>(
      '/api/v1/products/search',
      query: <String, dynamic>{
        if (q != null && q.trim().isNotEmpty) 'q': q.trim(),
        if (barcode != null && barcode.trim().isNotEmpty)
          'barcode': barcode.trim(),
      },
      decode: (data) => decodeJsonList(data, Product.fromJson),
      cancelToken: cancelToken,
    );
    return envelope.data;
  }

  Future<Product> getProduct(String id, {CancelToken? cancelToken}) async {
    final envelope = await _api.get<Product>(
      '/api/v1/products/${Uri.encodeComponent(id)}',
      decode: Product.fromJson,
      cancelToken: cancelToken,
    );
    return envelope.data;
  }

  Future<ProductDetail> getProductDetail(
    String id, {
    CancelToken? cancelToken,
  }) async {
    final envelope = await _api.get<ProductDetail>(
      '/api/v1/products/${Uri.encodeComponent(id)}/detail',
      decode: ProductDetail.fromJson,
      cancelToken: cancelToken,
    );
    return envelope.data;
  }
}

final masterDataRepositoryProvider = Provider<MasterDataRepository>(
  (ref) => MasterDataRepository(ref.watch(apiClientProvider)),
);
