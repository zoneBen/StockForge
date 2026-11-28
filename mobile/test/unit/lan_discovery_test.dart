import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:stockforge_mobile/core/network/lan_discovery.dart';

Uint8List _payload(Map<String, Object?> overrides) {
  final base = <String, Object?>{
    'service': 'stockforge',
    'protocol': 'stockforge-discovery',
    'protocol_version': 1,
    'name': 'Main Warehouse',
    'server_version': '1.2.3',
    'url': 'http://192.168.1.5:8080',
    'urls': ['http://192.168.1.5:8080', 'http://10.0.0.5:8080'],
    'api_prefix': '/api/v1',
    'nonce': 'nonce-1',
  };
  return Uint8List.fromList(utf8.encode(jsonEncode({...base, ...overrides})));
}

void main() {
  group('LanDiscovery.parseReply', () {
    test('parses a valid reply', () {
      final server = LanDiscovery.parseReply(
        _payload(const {}),
        nonce: 'nonce-1',
        address: '192.168.1.5',
      );
      expect(server, isNotNull);
      expect(server!.name, 'Main Warehouse');
      expect(server.url, 'http://192.168.1.5:8080');
      expect(server.urls, contains('http://10.0.0.5:8080'));
      expect(server.serverVersion, '1.2.3');
      expect(server.address, '192.168.1.5');
    });

    test('rejects a mismatched nonce', () {
      final server = LanDiscovery.parseReply(
        _payload(const {}),
        nonce: 'other',
      );
      expect(server, isNull);
    });

    test('rejects foreign services', () {
      final server = LanDiscovery.parseReply(
        _payload(const {'service': 'other'}),
        nonce: 'nonce-1',
      );
      expect(server, isNull);
    });

    test('rejects unsupported protocol versions', () {
      final server = LanDiscovery.parseReply(
        _payload(const {'protocol_version': 2}),
        nonce: 'nonce-1',
      );
      expect(server, isNull);
    });

    test('rejects non-http URLs', () {
      final server = LanDiscovery.parseReply(
        _payload(const {'url': 'ftp://192.168.1.5'}),
        nonce: 'nonce-1',
      );
      expect(server, isNull);
    });

    test('rejects malformed JSON', () {
      final server = LanDiscovery.parseReply(
        Uint8List.fromList(utf8.encode('not json')),
        nonce: 'nonce-1',
      );
      expect(server, isNull);
    });

    test('falls back to a default name', () {
      final server = LanDiscovery.parseReply(
        _payload(const {'name': '  '}),
        nonce: 'nonce-1',
      );
      expect(server?.name, 'StockForge');
    });
  });
}
