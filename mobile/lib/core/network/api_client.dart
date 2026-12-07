import 'dart:io';
import 'dart:math';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../data/models/envelope.dart';
import '../../data/models/json_utils.dart';
import '../../data/models/login_result.dart';
import '../config/app_config.dart';
import 'api_error.dart';

typedef JsonDecoder<T> = T Function(Object? data);

/// Dio-backed API client with envelope parsing, trace ids, auth injection,
/// and single-flight refresh on 401.
class ApiClient {
  ApiClient({required String baseUrl, String clientId = 'unknown', Dio? dio})
    : _dio = dio ?? Dio() {
    _dio.options.baseUrl = AppConfig.normalizeServerUrl(baseUrl);
    _dio.options.connectTimeout = const Duration(seconds: 10);
    _dio.options.receiveTimeout = const Duration(seconds: 30);
    _dio.options.sendTimeout = const Duration(seconds: 30);
    _dio.options.headers['Accept'] = 'application/json';
    _dio.options.headers['X-Client'] = 'stockforge-mobile';
    _dio.options.headers['X-Client-ID'] = clientId;
    _dio.options.headers['X-Client-Type'] = 'mobile';
    _dio.options.headers['X-Client-Name'] = 'StockForge Mobile';
    _dio.options.headers['X-Client-Version'] = AppConfig.clientVersion;
    _dio.options.headers['X-Client-OS'] = Platform.operatingSystem;
    _dio.interceptors.add(
      InterceptorsWrapper(onRequest: _onRequest, onError: _onError),
    );
  }

  static const String _skipRefreshKey = 'sf.skip_auth_refresh';
  static const String _retriedKey = 'sf.auth_retried';

  final Dio _dio;
  final Random _random = Random();

  String? _accessToken;
  String? _lastTraceId;
  Future<bool>? _refreshInFlight;

  /// Set by the session controller; returns true when a new access token is
  /// available. The refresh call itself uses [skipAuthRefresh].
  Future<bool> Function()? onRefresh;

  /// Called when a 401 cannot be recovered; the session should return to login.
  void Function()? onUnauthorized;

  String get baseUrl => _dio.options.baseUrl;
  String? get lastTraceId => _lastTraceId;

  void updateBaseUrl(String baseUrl) {
    _dio.options.baseUrl = AppConfig.normalizeServerUrl(baseUrl);
  }

  void setAccessToken(String? token) {
    _accessToken = token;
  }

  void dispose() {
    onRefresh = null;
    onUnauthorized = null;
    _dio.close(force: true);
  }

  Future<Envelope<T>> get<T>(
    String path, {
    required JsonDecoder<T> decode,
    Map<String, dynamic>? query,
    CancelToken? cancelToken,
  }) {
    return _send(
      () => _dio.get<Object?>(
        path,
        queryParameters: query,
        cancelToken: cancelToken,
      ),
      decode,
    );
  }

  Future<Envelope<T>> post<T>(
    String path, {
    required JsonDecoder<T> decode,
    Object? body,
    Map<String, dynamic>? query,
    CancelToken? cancelToken,
    bool skipAuthRefresh = false,
    String? idempotencyKey,
  }) {
    return _send(
      () => _dio.post<Object?>(
        path,
        data: body,
        queryParameters: query,
        cancelToken: cancelToken,
        options: Options(
          extra: <String, Object?>{if (skipAuthRefresh) _skipRefreshKey: true},
          headers: <String, Object?>{'Idempotency-Key': ?idempotencyKey},
        ),
      ),
      decode,
    );
  }

  Future<Envelope<T>> put<T>(
    String path, {
    required JsonDecoder<T> decode,
    Object? body,
    Map<String, dynamic>? query,
    CancelToken? cancelToken,
  }) {
    return _send(
      () => _dio.put<Object?>(
        path,
        data: body,
        queryParameters: query,
        cancelToken: cancelToken,
      ),
      decode,
    );
  }

  Future<Envelope<T>> delete<T>(
    String path, {
    required JsonDecoder<T> decode,
    Object? body,
    Map<String, dynamic>? query,
    CancelToken? cancelToken,
  }) {
    return _send(
      () => _dio.delete<Object?>(
        path,
        data: body,
        queryParameters: query,
        cancelToken: cancelToken,
      ),
      decode,
    );
  }

  /// Multipart upload with a longer send timeout for large product media.
  ///
  /// Authorization is still injected by [onRequest], so tokens never appear in
  /// the URL. 401 handling and error mapping match the JSON helpers. Because a
  /// [FormData] stream can only be consumed once, an expired token is handled
  /// here with a fresh [rebuildFormData] instead of the generic interceptor
  /// retry.
  Future<Envelope<T>> postMultipart<T>(
    String path, {
    required FormData formData,
    required JsonDecoder<T> decode,
    Future<FormData> Function()? rebuildFormData,
    CancelToken? cancelToken,
    ProgressCallback? onSendProgress,
  }) async {
    Future<Envelope<T>> send(FormData data) {
      return _send(
        () => _dio.post<Object?>(
          path,
          data: data,
          cancelToken: cancelToken,
          onSendProgress: onSendProgress,
          options: Options(
            sendTimeout: _multipartTimeout,
            receiveTimeout: _multipartTimeout,
            extra: <String, Object?>{_skipRefreshKey: true},
          ),
        ),
        decode,
      );
    }

    try {
      return await send(formData);
    } on ApiException catch (error) {
      if (error.statusCode != 401 || rebuildFormData == null) rethrow;
      final refreshed = await _refreshOnce();
      final token = _accessToken;
      if (!refreshed || token == null || token.isEmpty) {
        onUnauthorized?.call();
        rethrow;
      }
      return send(await rebuildFormData());
    }
  }

  static const Duration _multipartTimeout = Duration(minutes: 10);

  /// Refresh tokens use a dedicated call that is exempt from auto-refresh.
  Future<LoginResult> refreshAccessToken(String refreshToken) async {
    final envelope = await post<LoginResult>(
      '/api/v1/auth/refresh',
      body: <String, Object?>{'refresh_token': refreshToken},
      decode: LoginResult.fromJson,
      skipAuthRefresh: true,
    );
    return envelope.data;
  }

  Future<Envelope<T>> _send<T>(
    Future<Response<Object?>> Function() request,
    JsonDecoder<T> decode,
  ) async {
    try {
      final response = await request();
      return _parseEnvelope(response, decode);
    } on DioException catch (error) {
      throw _mapDioException(error);
    } on ApiException {
      rethrow;
    } on FormatException catch (error) {
      throw ApiException(message: '服务器返回的数据格式不正确', details: error.message);
    }
  }

  Envelope<T> _parseEnvelope<T>(
    Response<Object?> response,
    JsonDecoder<T> decode,
  ) {
    final body = response.data;
    final map = asJsonMap(body);
    if (map != null) {
      final rawError = map['error'];
      if (rawError != null) {
        final error = ApiErrorBody.fromJson(rawError);
        throw ApiException(
          message: error.message,
          code: error.code,
          statusCode: response.statusCode,
          traceId: error.traceId ?? _traceFrom(response),
          details: error.details,
        );
      }
      if (map.containsKey('data')) {
        return Envelope<T>(
          data: decode(map['data']),
          meta: EnvelopeMeta.fromJson(map['meta']),
        );
      }
      // Tolerate endpoints that return a bare object.
      return Envelope<T>(data: decode(map));
    }
    return Envelope<T>(data: decode(body));
  }

  void _onRequest(RequestOptions options, RequestInterceptorHandler handler) {
    final headerTrace = options.headers['X-Trace-Id']?.toString();
    final traceId = (headerTrace == null || headerTrace.isEmpty)
        ? _newTraceId()
        : headerTrace;
    options.headers['X-Trace-Id'] = traceId;
    _lastTraceId = traceId;

    final token = _accessToken;
    if (token != null &&
        token.isNotEmpty &&
        !options.headers.containsKey('Authorization')) {
      options.headers['Authorization'] = 'Bearer $token';
    }
    handler.next(options);
  }

  Future<void> _onError(
    DioException error,
    ErrorInterceptorHandler handler,
  ) async {
    final options = error.requestOptions;
    final isUnauthorized = error.response?.statusCode == 401;
    final isAuthEndpoint =
        options.path.contains('/auth/login') ||
        options.path.contains('/auth/refresh');
    final canRetry =
        isUnauthorized &&
        !isAuthEndpoint &&
        options.extra[_skipRefreshKey] != true &&
        options.extra[_retriedKey] != true;

    if (!canRetry) {
      handler.next(error);
      return;
    }

    final refreshed = await _refreshOnce();
    final token = _accessToken;
    if (!refreshed || token == null || token.isEmpty) {
      onUnauthorized?.call();
      handler.next(error);
      return;
    }

    options.extra[_retriedKey] = true;
    options.headers['Authorization'] = 'Bearer $token';
    try {
      final response = await _dio.fetch<Object?>(options);
      handler.resolve(response);
    } on DioException catch (retryError) {
      handler.next(retryError);
    }
  }

  Future<bool> _refreshOnce() {
    final existing = _refreshInFlight;
    if (existing != null) return existing;
    final future = _runRefresh().whenComplete(() {
      _refreshInFlight = null;
    });
    _refreshInFlight = future;
    return future;
  }

  Future<bool> _runRefresh() async {
    final callback = onRefresh;
    if (callback == null) return false;
    try {
      return await callback();
    } on ApiException {
      return false;
    } on Exception {
      return false;
    }
  }

  ApiException _mapDioException(DioException error) {
    final response = error.response;
    final traceId =
        _traceFrom(response) ??
        error.requestOptions.headers['X-Trace-Id']?.toString() ??
        _lastTraceId;

    if (response != null) {
      final body = asJsonMap(response.data);
      final rawError = body?['error'];
      if (rawError != null) {
        final parsed = ApiErrorBody.fromJson(rawError);
        return ApiException(
          message: parsed.message,
          code: parsed.code,
          statusCode: response.statusCode,
          traceId: parsed.traceId ?? traceId,
          details: parsed.details,
        );
      }
      return ApiException(
        message: _statusMessage(response.statusCode),
        statusCode: response.statusCode,
        traceId: traceId,
      );
    }

    return ApiException(message: _networkMessage(error), traceId: traceId);
  }

  String _newTraceId() {
    final timestamp = DateTime.now().microsecondsSinceEpoch.toRadixString(16);
    final random = _random.nextInt(1 << 32).toRadixString(16).padLeft(8, '0');
    return '$timestamp-$random';
  }

  String? _traceFrom(Response<Object?>? response) {
    final header = response?.headers.value('x-trace-id');
    if (header != null && header.isNotEmpty) return header;
    final body = asJsonMap(response?.data);
    final rawError = asJsonMap(body?['error']);
    final bodyTrace = rawError?['trace_id'] ?? rawError?['traceId'];
    return bodyTrace?.toString();
  }

  String _statusMessage(int? statusCode) {
    return switch (statusCode) {
      400 => '请求参数不正确',
      401 => '登录已过期，请重新登录',
      403 => '没有权限执行此操作',
      404 => '请求的资源不存在',
      409 => '数据已被修改，请刷新后重试',
      422 => '提交的数据未通过校验',
      429 => '操作过于频繁，请稍后再试',
      500 => '服务器内部错误',
      502 || 503 || 504 => '服务暂时不可用，请稍后再试',
      _ => '请求失败（HTTP ${statusCode ?? '未知'}）',
    };
  }

  String _networkMessage(DioException error) {
    return switch (error.type) {
      DioExceptionType.connectionTimeout ||
      DioExceptionType.sendTimeout ||
      DioExceptionType.receiveTimeout => '连接服务器超时，请检查网络',
      DioExceptionType.connectionError => '无法连接服务器，请检查地址与网络',
      DioExceptionType.badCertificate => '服务器证书校验失败',
      DioExceptionType.cancel => '请求已取消',
      _ => '网络请求失败，请稍后重试',
    };
  }
}

final apiClientProvider = Provider<ApiClient>((ref) {
  final config = ref.watch(appConfigProvider);
  final client = ApiClient(
    baseUrl: config.serverUrl,
    clientId: config.clientId,
  );
  ref.onDispose(client.dispose);
  return client;
});
