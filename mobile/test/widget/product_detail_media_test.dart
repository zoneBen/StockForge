import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/auth/capabilities_provider.dart';
import 'package:stockforge_mobile/core/network/api_client.dart';
import 'package:stockforge_mobile/core/permissions/permissions.dart';
import 'package:stockforge_mobile/data/models/master_data.dart';
import 'package:stockforge_mobile/data/models/product_assets.dart';
import 'package:stockforge_mobile/data/repositories/product_assets_repository.dart';
import 'package:stockforge_mobile/features/masterdata/product_detail_sheet.dart';

import '../support/fixtures.dart';

class _FakeProductAssetsRepository extends ProductAssetsRepository {
  _FakeProductAssetsRepository()
    : super(ApiClient(baseUrl: 'http://localhost:8080'));

  @override
  Future<List<ProductMedia>> listMedia(
    String productId, {
    CancelToken? cancelToken,
  }) async {
    return const <ProductMedia>[];
  }

  @override
  Future<List<ProductAttachment>> listAttachments(
    String productId, {
    CancelToken? cancelToken,
  }) async {
    return const <ProductAttachment>[];
  }
}

class _Host extends ConsumerWidget {
  const _Host({required this.product});

  final Product product;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Scaffold(
      body: Center(
        child: ElevatedButton(
          onPressed: () => showProductDetailSheet(context, ref, product),
          child: const Text('打开商品'),
        ),
      ),
    );
  }
}

void main() {
  const product = Product(
    id: 'p1',
    code: 'SKU-1',
    name: '示例商品',
    baseUnitId: 'u1',
    baseUnitName: '件',
    defaultSkuId: 's1',
  );

  Future<void> pumpSheet(
    WidgetTester tester, {
    required Set<String> permissions,
  }) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          capabilitiesProvider.overrideWithValue(
            fixtureCapabilities(permissions: permissions),
          ),
          productAssetsRepositoryProvider.overrideWithValue(
            _FakeProductAssetsRepository(),
          ),
        ],
        child: const MaterialApp(home: _Host(product: product)),
      ),
    );
    await tester.tap(find.text('打开商品'));
    await tester.pumpAndSettle();
  }

  testWidgets('shows upload actions only with product edit permission', (
    tester,
  ) async {
    await pumpSheet(
      tester,
      permissions: const <String>{Perm.masterdataProductEdit},
    );

    expect(find.text('上传图片'), findsOneWidget);
    expect(find.text('上传视频'), findsOneWidget);
    expect(find.text('上传附件'), findsOneWidget);
  });

  testWidgets('keeps the read-only view without product edit permission', (
    tester,
  ) async {
    await pumpSheet(tester, permissions: const <String>{Perm.productView});

    expect(find.text('上传图片'), findsNothing);
    expect(find.text('上传视频'), findsNothing);
    expect(find.text('上传附件'), findsNothing);
    expect(find.text('暂无商品图片或视频'), findsOneWidget);
    expect(find.text('暂无附件'), findsOneWidget);
  });
}
