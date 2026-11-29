import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/data/repositories/product_assets_repository.dart';

void main() {
  group('ProductAssetKind', () {
    test('mirrors server upload limits', () {
      expect(ProductAssetKind.image.maxBytes, 15 * 1024 * 1024);
      expect(ProductAssetKind.video.maxBytes, 300 * 1024 * 1024);
      expect(ProductAssetKind.attachment.maxBytes, 50 * 1024 * 1024);
    });

    test('exposes picker extensions and wire values', () {
      expect(ProductAssetKind.image.wireName, 'image');
      expect(ProductAssetKind.image.mediaType, 'IMAGE');
      expect(ProductAssetKind.video.mediaType, 'VIDEO');
      expect(ProductAssetKind.attachment.mediaType, isNull);
      expect(
        ProductAssetKind.image.allowedExtensions,
        containsAll(<String>['jpg', 'jpeg', 'png', 'webp', 'gif']),
      );
      expect(
        ProductAssetKind.video.allowedExtensions,
        containsAll(<String>['mp4', 'webm', 'mov']),
      );
      expect(
        ProductAssetKind.attachment.allowedExtensions,
        containsAll(<String>['pdf', 'docx', 'xlsx', 'txt', 'csv', 'zip']),
      );
    });

    test('maps extensions to server-whitelisted content types', () {
      expect(
        ProductAssetKind.image.contentTypeForExtension('JPG'),
        'image/jpeg',
      );
      expect(
        ProductAssetKind.video.contentTypeForExtension('mov'),
        'video/quicktime',
      );
      expect(
        ProductAssetKind.attachment.contentTypeForExtension('docx'),
        'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
      );
      expect(
        ProductAssetKind.attachment.contentTypeForExtension('exe'),
        isNull,
      );
    });
  });

  group('file name helpers', () {
    test('extracts a lower-case extension', () {
      expect(productAssetFileExtension('manual.PDF'), 'pdf');
      expect(productAssetFileExtension('archive.tar.gz'), 'gz');
      expect(productAssetFileExtension('no-extension'), '');
      expect(productAssetFileExtension('.gitignore'), '');
    });

    test('defaults media titles to the file name without extension', () {
      expect(productAssetTitleForFile('front-view.jpg'), 'front-view');
      expect(productAssetTitleForFile('clip.mp4'), 'clip');
      expect(productAssetTitleForFile('no-extension'), 'no-extension');
      expect(productAssetTitleForFile('.hidden'), '.hidden');
    });
  });
}
