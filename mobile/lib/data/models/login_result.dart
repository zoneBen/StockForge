import 'capabilities.dart';
import 'json_utils.dart';
import 'user_summary.dart';

/// `POST /api/v1/auth/login` and `/auth/refresh` payload.
class LoginResult {
  const LoginResult({
    required this.accessToken,
    this.refreshToken,
    this.expiresIn,
    this.capabilities,
    this.user,
  });

  final String accessToken;
  final String? refreshToken;
  final int? expiresIn;
  final Capabilities? capabilities;
  final UserSummary? user;

  factory LoginResult.fromJson(Object? json) {
    final map = asJsonMap(json) ?? const <String, dynamic>{};
    final accessToken = asJsonString(map['access_token'] ?? map['accessToken']);
    if (accessToken.isEmpty) {
      throw const FormatException('登录响应缺少 access_token');
    }
    final rawCapabilities = map['capabilities'];
    final rawUser = map['user'];
    return LoginResult(
      accessToken: accessToken,
      refreshToken: asJsonStringOrNull(
        map['refresh_token'] ?? map['refreshToken'],
      ),
      expiresIn: asJsonIntOrNull(map['expires_in'] ?? map['expiresIn']),
      capabilities: rawCapabilities == null
          ? null
          : Capabilities.fromJson(rawCapabilities),
      user: rawUser == null ? null : UserSummary.fromJson(rawUser),
    );
  }
}
