import 'dart:async';
import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Compile-time defaults, persisted keys, and URL helpers.
class AppConfig {
  const AppConfig({required this.serverUrl, this.clientId = 'unknown'});

  static const String appName = 'StockForge';
  static const String clientVersion = '1.25.0';
  static const String apiPrefix = '/api/v1';

  /// Default server address. Override with
  /// `--dart-define=STOCKFORGE_SERVER_URL=https://host`.
  static const String defaultServerUrl = String.fromEnvironment(
    'STOCKFORGE_SERVER_URL',
    defaultValue: 'http://localhost:8080',
  );

  /// Non-sensitive preferences.
  static const String serverUrlKey = 'sf.server_url';
  static const String clientIdKey = 'sf.client_id';

  /// Secure storage key (Android Keystore / iOS Keychain).
  static const String refreshTokenKey = 'sf.refresh_token';

  final String serverUrl;

  /// Stable per-installation id sent to the server's license registry.
  final String clientId;

  /// Loads or creates the stable installation id. Called once in main().
  static String ensureClientId(SharedPreferences prefs) {
    final stored = prefs.getString(clientIdKey)?.trim() ?? '';
    if (RegExp(r'^[A-Za-z0-9._:-]{4,128}$').hasMatch(stored)) {
      return stored;
    }
    final random = Random.secure();
    final bytes = List<int>.generate(16, (_) => random.nextInt(256));
    final id = bytes
        .map((value) => value.toRadixString(16).padLeft(2, '0'))
        .join();
    unawaited(prefs.setString(clientIdKey, id));
    return id;
  }

  /// Removes surrounding whitespace and trailing slashes.
  static String normalizeServerUrl(String raw) {
    var value = raw.trim();
    while (value.endsWith('/')) {
      value = value.substring(0, value.length - 1);
    }
    return value;
  }

  /// Accepts absolute http(s) URLs only. Production deployments must use HTTPS.
  static bool isValidServerUrl(String raw) {
    final uri = Uri.tryParse(raw.trim());
    if (uri == null) return false;
    return (uri.scheme == 'http' || uri.scheme == 'https') &&
        uri.host.isNotEmpty;
  }
}

/// Overridden in `main()` after [SharedPreferences] is loaded.
final sharedPreferencesProvider = Provider<SharedPreferences>(
  (ref) => throw StateError(
    'sharedPreferencesProvider must be overridden in main()',
  ),
);

/// Current configuration. The server URL is persisted on successful edits.
final appConfigProvider = Provider<AppConfig>((ref) {
  final prefs = ref.watch(sharedPreferencesProvider);
  final stored = prefs.getString(AppConfig.serverUrlKey);
  return AppConfig(
    serverUrl: stored == null || stored.isEmpty
        ? AppConfig.defaultServerUrl
        : stored,
    clientId: AppConfig.ensureClientId(prefs),
  );
});
