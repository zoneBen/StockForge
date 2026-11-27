import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import '../config/app_config.dart';

/// Wraps platform secure storage. Only the refresh token is persisted here;
/// the access token lives in memory for the lifetime of the process.
class SecureStore {
  SecureStore({FlutterSecureStorage? storage})
    : _storage = storage ?? const FlutterSecureStorage();

  final FlutterSecureStorage _storage;

  Future<String?> readRefreshToken() =>
      _storage.read(key: AppConfig.refreshTokenKey);

  Future<void> writeRefreshToken(String token) =>
      _storage.write(key: AppConfig.refreshTokenKey, value: token);

  Future<void> deleteRefreshToken() =>
      _storage.delete(key: AppConfig.refreshTokenKey);
}

final secureStoreProvider = Provider<SecureStore>((ref) => SecureStore());
