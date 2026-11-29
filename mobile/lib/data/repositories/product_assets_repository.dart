import 'dart:io';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/network/api_client.dart';
import '../models/json_utils.dart';
import '../models/product_assets.dart';

/// Upload kind accepted by `POST /api/v1/files`.
///
/// The limits mirror the server so oversized files can be rejected before the
/// request is sent.
enum ProductAssetKind {
  image,
  video,
  attachment;

  String get wireName => name;

  /// Media type stored by `/products/{id}/media`; null for attachments.
  String? get mediaType => switch (this) {
    ProductAssetKind.image => 'IMAGE',
    ProductAssetKind.video => 'VIDEO',
    ProductAssetKind.attachment => null,
  };

  String get label => switch (this) {
    ProductAssetKind.image => '图片',
    ProductAssetKind.video => '视频',
    ProductAssetKind.attachment => '附件',
  };

  int get maxBytes => switch (this) {
    ProductAssetKind.image => 15 << 20,
    ProductAssetKind.video => 300 << 20,
    ProductAssetKind.attachment => 50 << 20,
  };

  String get maxSizeLabel => switch (this) {
    ProductAssetKind.image => '15 MB',
    ProductAssetKind.video => '300 MB',
    ProductAssetKind.attachment => '50 MB',
  };

  List<String> get allowedExtensions => switch (this) {
    ProductAssetKind.image => const <String>[
      'jpg',
      'jpeg',
      'png',
      'webp',
      'gif',
    ],
    ProductAssetKind.video => const <String>['mp4', 'webm', 'mov'],
    ProductAssetKind.attachment => const <String>[
      'pdf',
      'doc',
      'docx',
      'xls',
      'xlsx',
      'txt',
      'csv',
      'zip',
    ],
  };

  /// Picks a content type the server whitelist agrees with. Sending an
  /// explicit type avoids misleading `application/octet-stream` declarations
  /// for e.g. `.mov` files.
  String? contentTypeForExtension(String extension) {
    final ext = extension.toLowerCase();
    return switch (this) {
      ProductAssetKind.image => switch (ext) {
        'jpg' || 'jpeg' => 'image/jpeg',
        'png' => 'image/png',
        'webp' => 'image/webp',
        'gif' => 'image/gif',
        _ => null,
      },
      ProductAssetKind.video => switch (ext) {
        'mp4' => 'video/mp4',
        'webm' => 'video/webm',
        'mov' => 'video/quicktime',
        _ => null,
      },
      ProductAssetKind.attachment => switch (ext) {
        'pdf' => 'application/pdf',
        'doc' => 'application/msword',
        'docx' =>
          'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        'xls' => 'application/vnd.ms-excel',
        'xlsx' =>
          'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        'txt' => 'text/plain',
        'csv' => 'text/csv',
        'zip' => 'application/zip',
        _ => null,
      },
    };
  }
}

/// Access to product media and attachments: reads plus, for users with
/// `masterdata.product.edit`, uploads, edits and deletes.
class ProductAssetsRepository {
  const ProductAssetsRepository(this._api);

  final ApiClient _api;

  Future<List<ProductMedia>> listMedia(
    String productId, {
    CancelToken? cancelToken,
  }) async {
    final envelope = await _api.get<List<ProductMedia>>(
      '/api/v1/products/${Uri.encodeComponent(productId)}/media',
      decode: (data) => decodeJsonList(data, ProductMedia.fromJson),
      cancelToken: cancelToken,
    );
    return envelope.data;
  }

  Future<List<ProductAttachment>> listAttachments(
    String productId, {
    CancelToken? cancelToken,
  }) async {
    final envelope = await _api.get<List<ProductAttachment>>(
      '/api/v1/products/${Uri.encodeComponent(productId)}/attachments',
      decode: (data) => decodeJsonList(data, ProductAttachment.fromJson),
      cancelToken: cancelToken,
    );
    return envelope.data;
  }

  /// Uploads a local file to `/api/v1/files` and returns its server metadata.
  Future<FileAsset> uploadFile(
    File file, {
    required ProductAssetKind kind,
    CancelToken? cancelToken,
    ProgressCallback? onSendProgress,
  }) async {
    final fileName = _baseName(file.path);
    final extension = productAssetFileExtension(fileName);
    final contentType = kind.contentTypeForExtension(extension);

    Future<FormData> buildFormData() async {
      final multipart = await MultipartFile.fromFile(
        file.path,
        filename: fileName,
        contentType: contentType == null ? null : _mediaTypeOf(contentType),
      );
      return FormData.fromMap(<String, Object?>{
        'kind': kind.wireName,
        'file': multipart,
      });
    }

    final envelope = await _api.postMultipart<FileAsset>(
      '/api/v1/files',
      formData: await buildFormData(),
      rebuildFormData: buildFormData,
      decode: FileAsset.fromJson,
      cancelToken: cancelToken,
      onSendProgress: onSendProgress,
    );
    return envelope.data;
  }

  Future<ProductMedia> createMedia(
    String productId, {
    required String fileId,
    required String mediaType,
    String? title,
    int? sortOrder,
    bool? isPrimary,
  }) async {
    final envelope = await _api.post<ProductMedia>(
      '${_productPath(productId)}/media',
      body: <String, Object?>{
        'file_id': fileId,
        'media_type': mediaType,
        'title': ?title,
        'sort_order': ?sortOrder,
        'is_primary': ?isPrimary,
      },
      decode: ProductMedia.fromJson,
    );
    return envelope.data;
  }

  Future<ProductMedia> updateMedia(
    String productId,
    String mediaId, {
    String? title,
    int? sortOrder,
    bool? isPrimary,
  }) async {
    final envelope = await _api.put<ProductMedia>(
      '${_productPath(productId)}/media/${Uri.encodeComponent(mediaId)}',
      body: <String, Object?>{
        'title': ?title,
        'sort_order': ?sortOrder,
        'is_primary': ?isPrimary,
      },
      decode: ProductMedia.fromJson,
    );
    return envelope.data;
  }

  Future<void> deleteMedia(String productId, String mediaId) async {
    await _api.delete<void>(
      '${_productPath(productId)}/media/${Uri.encodeComponent(mediaId)}',
      decode: (_) {},
    );
  }

  Future<ProductAttachment> createAttachment(
    String productId, {
    required String fileId,
    required String title,
    String? remark,
  }) async {
    final envelope = await _api.post<ProductAttachment>(
      '${_productPath(productId)}/attachments',
      body: <String, Object?>{
        'file_id': fileId,
        'title': title,
        'remark': ?remark,
      },
      decode: ProductAttachment.fromJson,
    );
    return envelope.data;
  }

  Future<ProductAttachment> updateAttachment(
    String productId,
    String attachmentId, {
    required String title,
    required String remark,
  }) async {
    final envelope = await _api.put<ProductAttachment>(
      '${_productPath(productId)}/attachments/'
      '${Uri.encodeComponent(attachmentId)}',
      body: <String, Object?>{'title': title, 'remark': remark},
      decode: ProductAttachment.fromJson,
    );
    return envelope.data;
  }

  Future<void> deleteAttachment(String productId, String attachmentId) async {
    await _api.delete<void>(
      '${_productPath(productId)}/attachments/'
      '${Uri.encodeComponent(attachmentId)}',
      decode: (_) {},
    );
  }

  /// Turns a server-relative signed file URL into an absolute URL using the
  /// configured server base. Absolute URLs are returned unchanged.
  String resolveFileUrl(String rawUrl) {
    final trimmed = rawUrl.trim();
    if (trimmed.isEmpty) return '';
    final parsed = Uri.tryParse(trimmed);
    if (parsed != null && parsed.hasScheme) return trimmed;
    final base = _api.baseUrl.trim();
    if (base.isEmpty) return trimmed;
    return Uri.parse('$base/').resolve(trimmed).toString();
  }
}

String _productPath(String productId) =>
    '/api/v1/products/${Uri.encodeComponent(productId)}';

String _baseName(String path) {
  final normalized = path.replaceAll('\\', '/');
  return normalized.split('/').last;
}

DioMediaType _mediaTypeOf(String value) {
  final parts = value.split('/');
  if (parts.length != 2 || parts[0].isEmpty || parts[1].isEmpty) {
    return DioMediaType('application', 'octet-stream');
  }
  return DioMediaType(parts[0], parts[1]);
}

/// Lower-case extension without the leading dot, or an empty string.
String productAssetFileExtension(String fileName) {
  final index = fileName.lastIndexOf('.');
  if (index <= 0 || index == fileName.length - 1) return '';
  return fileName.substring(index + 1).toLowerCase();
}

/// Default media title: the file name with its extension removed.
String productAssetTitleForFile(String fileName) {
  final index = fileName.lastIndexOf('.');
  if (index <= 0) return fileName;
  return fileName.substring(0, index);
}

final productAssetsRepositoryProvider = Provider<ProductAssetsRepository>(
  (ref) => ProductAssetsRepository(ref.watch(apiClientProvider)),
);

/// Fetched when the product detail sheet opens.
final productMediaProvider = FutureProvider.autoDispose
    .family<List<ProductMedia>, String>((ref, productId) {
      return ref.watch(productAssetsRepositoryProvider).listMedia(productId);
    });

final productAttachmentsProvider = FutureProvider.autoDispose
    .family<List<ProductAttachment>, String>((ref, productId) {
      return ref
          .watch(productAssetsRepositoryProvider)
          .listAttachments(productId);
    });
