import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../data/models/capabilities.dart';
import '../../data/models/login_result.dart';
import '../config/app_config.dart';
import '../network/api_client.dart';
import '../network/api_error.dart';
import '../storage/secure_store.dart';

enum SessionStatus { unauthenticated, authenticated }

@immutable
class SessionState {
  const SessionState({
    required this.status,
    required this.serverUrl,
    this.capabilities,
    this.accessToken,
    this.busy = false,
    this.errorMessage,
  });

  final SessionStatus status;
  final String serverUrl;
  final Capabilities? capabilities;

  /// Stored in memory only. Never persisted.
  final String? accessToken;
  final bool busy;
  final String? errorMessage;

  bool get isAuthenticated => status == SessionStatus.authenticated;

  String get displayName => capabilities?.user.displayName ?? '未登录';

  bool can(String permission) => capabilities?.can(permission) ?? false;

  SessionState copyWith({
    SessionStatus? status,
    String? serverUrl,
    Capabilities? capabilities,
    String? accessToken,
    bool? busy,
    String? errorMessage,
    bool clearError = false,
    bool clearAuth = false,
  }) {
    return SessionState(
      status: status ?? this.status,
      serverUrl: serverUrl ?? this.serverUrl,
      capabilities: clearAuth ? null : capabilities ?? this.capabilities,
      accessToken: clearAuth ? null : accessToken ?? this.accessToken,
      busy: busy ?? this.busy,
      errorMessage: clearError ? null : errorMessage ?? this.errorMessage,
    );
  }
}

/// Owns login/logout, in-memory access token, refresh token persistence,
/// and the capability set used for UI affordances.
class SessionController extends Notifier<SessionState> {
  late ApiClient _api;
  late SecureStore _secure;
  late SharedPreferences _prefs;
  String _clientId = 'unknown';
  bool _refreshing = false;

  @override
  SessionState build() {
    final config = ref.watch(appConfigProvider);
    _clientId = config.clientId;
    _api = ref.watch(apiClientProvider);
    _secure = ref.watch(secureStoreProvider);
    _prefs = ref.watch(sharedPreferencesProvider);

    _api.onRefresh = _refreshToken;
    _api.onUnauthorized = _handleUnauthorized;
    ref.onDispose(() {
      _api.onRefresh = null;
      _api.onUnauthorized = null;
    });

    return SessionState(
      status: SessionStatus.unauthenticated,
      serverUrl: config.serverUrl,
    );
  }

  /// Called once before `runApp`. Restores a session from the stored refresh
  /// token, if any.
  Future<void> restore() async {
    final refreshToken = await _readRefreshToken();
    if (refreshToken == null) return;
    final restored = await _refreshToken();
    if (!restored) {
      await _discardCredentials();
    }
  }

  Future<bool> login({
    required String serverUrl,
    required String username,
    required String password,
  }) async {
    final normalized = AppConfig.normalizeServerUrl(serverUrl);
    state = state.copyWith(busy: true, clearError: true);

    try {
      if (normalized != state.serverUrl) {
        _api.updateBaseUrl(normalized);
        await _prefs.setString(AppConfig.serverUrlKey, normalized);
      }

      final result = (await _api.post<LoginResult>(
        '/api/v1/auth/login',
        body: <String, Object?>{
          'login_name': username.trim(),
          'password': password,
          'device_id': _clientId,
          'device_name': 'StockForge Mobile',
        },
        decode: LoginResult.fromJson,
      )).data;

      final refreshToken = result.refreshToken;
      if (refreshToken == null || refreshToken.isEmpty) {
        throw const ApiException(message: '服务器未返回刷新令牌');
      }

      _api.setAccessToken(result.accessToken);
      await _secure.writeRefreshToken(refreshToken);
      final capabilities = result.capabilities ?? await _fetchCapabilities();

      state = SessionState(
        status: SessionStatus.authenticated,
        serverUrl: normalized,
        capabilities: capabilities,
        accessToken: result.accessToken,
      );
      return true;
    } on ApiException catch (error) {
      _api.setAccessToken(null);
      await _discardCredentials();
      state = SessionState(
        status: SessionStatus.unauthenticated,
        serverUrl: normalized,
        errorMessage: error.message,
      );
      return false;
    } on Exception catch (error) {
      _api.setAccessToken(null);
      await _discardCredentials();
      state = SessionState(
        status: SessionStatus.unauthenticated,
        serverUrl: normalized,
        errorMessage: '登录失败：$error',
      );
      return false;
    }
  }

  Future<void> logout() async {
    if (state.accessToken != null) {
      try {
        await _api.post<Object?>(
          '/api/v1/auth/logout',
          decode: (data) => data,
          skipAuthRefresh: true,
        );
      } on Exception catch (error) {
        // Best effort: local logout must proceed if the server is unreachable.
        debugPrint('Server logout failed (ignored): $error');
      }
    }
    await _discardCredentials();
    _api.setAccessToken(null);
    state = SessionState(
      status: SessionStatus.unauthenticated,
      serverUrl: state.serverUrl,
    );
  }

  /// Changes the server address. Tokens are bound to a server, so the current
  /// session is intentionally ended.
  Future<void> updateServerUrl(String serverUrl) async {
    final normalized = AppConfig.normalizeServerUrl(serverUrl);
    await _prefs.setString(AppConfig.serverUrlKey, normalized);
    _api.updateBaseUrl(normalized);
    await _discardCredentials();
    _api.setAccessToken(null);
    state = SessionState(
      status: SessionStatus.unauthenticated,
      serverUrl: normalized,
    );
  }

  Future<bool> _refreshToken() async {
    if (_refreshing) return false;
    _refreshing = true;
    try {
      final refreshToken = await _readRefreshToken();
      if (refreshToken == null) return false;

      final result = await _api.refreshAccessToken(refreshToken);
      final rotated = result.refreshToken;
      if (rotated != null && rotated.isNotEmpty) {
        await _secure.writeRefreshToken(rotated);
      }
      _api.setAccessToken(result.accessToken);
      final capabilities = result.capabilities ?? await _fetchCapabilities();

      state = state.copyWith(
        status: SessionStatus.authenticated,
        capabilities: capabilities,
        accessToken: result.accessToken,
        busy: false,
        clearError: true,
      );
      return true;
    } on ApiException catch (error) {
      debugPrint('Token refresh failed: ${error.message}');
      _api.setAccessToken(null);
      return false;
    } on Exception catch (error) {
      debugPrint('Token refresh failed: $error');
      _api.setAccessToken(null);
      return false;
    } finally {
      _refreshing = false;
    }
  }

  Future<Capabilities> _fetchCapabilities() async {
    final envelope = await _api.get<Capabilities>(
      '/api/v1/me/capabilities',
      decode: Capabilities.fromJson,
    );
    return envelope.data;
  }

  Future<String?> _readRefreshToken() async {
    try {
      final token = await _secure.readRefreshToken();
      if (token == null || token.isEmpty) return null;
      return token;
    } on Exception catch (error) {
      debugPrint('Unable to read refresh token: $error');
      return null;
    }
  }

  Future<void> _discardCredentials() async {
    try {
      await _secure.deleteRefreshToken();
    } on Exception catch (error) {
      debugPrint('Unable to delete refresh token: $error');
    }
  }

  void _handleUnauthorized() {
    if (state.status == SessionStatus.unauthenticated) return;
    _api.setAccessToken(null);
    unawaited(_discardCredentials());
    state = SessionState(
      status: SessionStatus.unauthenticated,
      serverUrl: state.serverUrl,
      errorMessage: '登录已过期，请重新登录',
    );
  }
}

final sessionControllerProvider =
    NotifierProvider<SessionController, SessionState>(SessionController.new);
