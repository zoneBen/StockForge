import 'json_utils.dart';

/// File descriptor embedded in product media and attachment payloads.
///
/// [url] is a server-relative signed URL such as
/// `/api/v1/files/{id}/content?token=...`. It must be resolved against the
/// configured server base URL and does not require an Authorization header.
class FileAsset {
  const FileAsset({
    required this.id,
    required this.fileName,
    required this.contentType,
    required this.sizeBytes,
    required this.url,
    this.sha256,
    this.expiresAt,
  });

  final String id;
  final String fileName;
  final String contentType;
  final int sizeBytes;
  final String url;
  final String? sha256;
  final String? expiresAt;

  bool get hasUrl => url.trim().isNotEmpty;

  String get sizeLabel {
    if (sizeBytes < 1024) return '$sizeBytes B';
    if (sizeBytes < 1024 * 1024) {
      return '${(sizeBytes / 1024).toStringAsFixed(1)} KB';
    }
    return '${(sizeBytes / (1024 * 1024)).toStringAsFixed(2)} MB';
  }

  factory FileAsset.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    return FileAsset(
      id: asJsonString(map['id']),
      fileName: asJsonString(map['file_name']),
      contentType: asJsonString(map['content_type']),
      sizeBytes: asJsonInt(map['size_bytes']),
      url: asJsonString(map['url']),
      sha256: asJsonStringOrNull(map['sha256']),
      expiresAt: asJsonStringOrNull(map['expires_at']),
    );
  }
}

/// `GET /api/v1/products/{id}/media` item.
class ProductMedia {
  const ProductMedia({
    required this.id,
    required this.productId,
    required this.mediaType,
    this.title,
    this.sortOrder = 0,
    this.isPrimary = false,
    this.createdAt,
    this.file,
  });

  final String id;
  final String productId;
  final String mediaType;
  final String? title;
  final int sortOrder;
  final bool isPrimary;
  final String? createdAt;
  final FileAsset? file;

  bool get isImage => mediaType == 'IMAGE';

  bool get isVideo => mediaType == 'VIDEO';

  bool get hasPlayableFile => file != null && file!.hasUrl;

  String get displayTitle {
    final value = title?.trim();
    if (value != null && value.isNotEmpty) return value;
    final fileName = file?.fileName.trim();
    if (fileName != null && fileName.isNotEmpty) return fileName;
    return isVideo ? '商品视频' : '商品图片';
  }

  factory ProductMedia.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    final rawFile = map['file'];
    return ProductMedia(
      id: asJsonString(map['id']),
      productId: asJsonString(map['product_id']),
      mediaType: asJsonString(map['media_type']),
      title: asJsonStringOrNull(map['title']),
      sortOrder: asJsonInt(map['sort_order']),
      isPrimary: asJsonBool(map['is_primary']),
      createdAt: asJsonStringOrNull(map['created_at']),
      file: rawFile == null ? null : FileAsset.fromJson(rawFile),
    );
  }
}

/// `GET /api/v1/products/{id}/attachments` item.
class ProductAttachment {
  const ProductAttachment({
    required this.id,
    required this.productId,
    this.title,
    this.remark,
    this.createdAt,
    this.file,
  });

  final String id;
  final String productId;
  final String? title;
  final String? remark;
  final String? createdAt;
  final FileAsset? file;

  bool get hasFile => file != null && file!.hasUrl;

  String get displayTitle {
    final value = title?.trim();
    if (value != null && value.isNotEmpty) return value;
    final fileName = file?.fileName.trim();
    if (fileName != null && fileName.isNotEmpty) return fileName;
    return '附件';
  }

  factory ProductAttachment.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    final rawFile = map['file'];
    return ProductAttachment(
      id: asJsonString(map['id']),
      productId: asJsonString(map['product_id']),
      title: asJsonStringOrNull(map['title']),
      remark: asJsonStringOrNull(map['remark']),
      createdAt: asJsonStringOrNull(map['created_at']),
      file: rawFile == null ? null : FileAsset.fromJson(rawFile),
    );
  }
}
