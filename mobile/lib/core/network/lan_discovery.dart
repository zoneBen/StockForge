import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

/// UDP LAN discovery for StockForge servers.
///
/// Clients broadcast `STOCKFORGE_DISCOVER_V1 <nonce>` to port 47777 and collect
/// unicast JSON replies. Manual entry remains available for WAN, port-forwarded
/// and reverse-proxied deployments.
class DiscoveredServer {
  const DiscoveredServer({
    required this.name,
    required this.url,
    required this.urls,
    required this.serverVersion,
    required this.address,
  });

  final String name;
  final String url;
  final List<String> urls;
  final String serverVersion;
  final String address;
}

class LanDiscovery {
  const LanDiscovery._();

  static const int port = 47777;
  static const String probePrefix = 'STOCKFORGE_DISCOVER_V1';
  static const String protocol = 'stockforge-discovery';
  static const int protocolVersion = 1;

  /// Scans the local network. Never throws for network-level failures; an
  /// unreachable broadcast simply yields an empty list.
  static Future<List<DiscoveredServer>> scan({
    Duration timeout = const Duration(milliseconds: 2500),
  }) async {
    RawDatagramSocket? socket;
    StreamSubscription<RawSocketEvent>? subscription;
    final found = <String, DiscoveredServer>{};
    try {
      socket = await RawDatagramSocket.bind(
        InternetAddress.anyIPv4,
        0,
        reuseAddress: true,
      );
      socket.broadcastEnabled = true;
      final nonce = _newNonce();
      final probe = Uint8List.fromList(utf8.encode('$probePrefix $nonce'));
      subscription = socket.listen((event) {
        if (event != RawSocketEvent.read) return;
        final datagram = socket?.receive();
        if (datagram == null) return;
        final server = parseReply(
          datagram.data,
          nonce: nonce,
          address: datagram.address.address,
        );
        if (server != null) {
          found.putIfAbsent(server.url, () => server);
        }
      }, onError: (Object _) {});
      _trySend(socket, probe, InternetAddress('255.255.255.255'));
      _trySend(socket, probe, InternetAddress.loopbackIPv4);
      await Future<void>.delayed(timeout);
    } catch (_) {
      return const <DiscoveredServer>[];
    } finally {
      await subscription?.cancel();
      socket?.close();
    }
    final servers = found.values.toList(growable: false);
    servers.sort((a, b) => a.name.compareTo(b.name));
    return servers;
  }

  static void _trySend(
    RawDatagramSocket socket,
    Uint8List probe,
    InternetAddress target,
  ) {
    try {
      socket.send(probe, target, port);
    } on Object {
      // One unreachable broadcast target must not abort the scan.
    }
  }

  /// Parses a discovery reply. Pure so it can be unit tested.
  static DiscoveredServer? parseReply(
    Uint8List payload, {
    required String nonce,
    String address = '',
  }) {
    Object? decoded;
    try {
      decoded = jsonDecode(utf8.decode(payload, allowMalformed: true));
    } on FormatException {
      return null;
    }
    if (decoded is! Map<String, dynamic>) return null;
    if (decoded['service'] != 'stockforge') return null;
    if (decoded['protocol'] != protocol) return null;
    if (decoded['protocol_version'] != protocolVersion) return null;
    if (decoded['nonce'] != nonce) return null;

    final rawUrl = decoded['url'];
    if (rawUrl is! String) return null;
    final url = _normalize(rawUrl);
    if (!_isHttpUrl(url)) return null;

    final urls = <String>[];
    final rawUrls = decoded['urls'];
    if (rawUrls is List) {
      for (final value in rawUrls) {
        if (value is String) {
          final normalized = _normalize(value);
          if (_isHttpUrl(normalized) && !urls.contains(normalized)) {
            urls.add(normalized);
          }
        }
      }
    }
    if (!urls.contains(url)) urls.insert(0, url);

    final rawName = decoded['name'];
    final name = rawName is String && rawName.trim().isNotEmpty
        ? rawName.trim()
        : 'StockForge';
    final version = decoded['server_version'];

    return DiscoveredServer(
      name: name,
      url: url,
      urls: urls,
      serverVersion: version is String ? version : '',
      address: address,
    );
  }

  static String _normalize(String raw) {
    var value = raw.trim();
    while (value.endsWith('/')) {
      value = value.substring(0, value.length - 1);
    }
    if (value.toLowerCase().endsWith('/api/v1')) {
      value = value.substring(0, value.length - '/api/v1'.length);
    }
    return value;
  }

  static bool _isHttpUrl(String value) {
    final uri = Uri.tryParse(value);
    return uri != null &&
        (uri.scheme == 'http' || uri.scheme == 'https') &&
        uri.host.isNotEmpty;
  }

  static String _newNonce() {
    final micros = DateTime.now().microsecondsSinceEpoch.toRadixString(16);
    final pid = identityHashCode(Object()).toRadixString(16);
    return '$micros$pid';
  }
}
