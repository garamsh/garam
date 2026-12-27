import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:garam_mobile/auth/device_key.dart';
import 'package:garam_mobile/auth/token_vault.dart';

/// A key that signs nothing real: a DER signature of r = 1 and s = 2.
class FakeKey implements DeviceKey {
  bool deleted = false;

  @override
  Future<Uint8List> publicPoint() async =>
      Uint8List.fromList([4, ...List.filled(32, 1), ...List.filled(32, 2)]);

  @override
  Future<Uint8List> sign(Uint8List message) async =>
      Uint8List.fromList([0x30, 6, 2, 1, 1, 2, 1, 2]);

  @override
  Future<void> delete() async => deleted = true;
}

class MemoryVault implements TokenVault {
  Tokens? kept;

  @override
  Future<Tokens?> read() async => kept;

  @override
  Future<void> write(Tokens tokens) async => kept = tokens;

  @override
  Future<void> clear() async => kept = null;
}

/// What one request to the fake issuer said.
class Received {
  Received(this.path, this.headers, this.form);

  final String path;
  final HttpHeaders headers;
  final Map<String, String> form;

  Map<String, Object?> get proof {
    final claims = headers.value('DPoP')!.split('.')[1];
    return jsonDecode(
      utf8.decode(base64Url.decode(base64Url.normalize(claims))),
    ) as Map<String, Object?>;
  }
}

/// garam's token and logout endpoints on this machine.
class FakeIssuer {
  FakeIssuer._(this._server);

  final HttpServer _server;
  final received = <Received>[];

  /// The nonce every proof has to name.
  String nonce = 'first';

  /// The refusal the next token requests get, or null to answer tokens.
  String? refusal;
  int _issued = 0;

  String get origin => 'http://127.0.0.1:${_server.port}';

  static Future<FakeIssuer> start() async {
    final issuer = FakeIssuer._(
      await HttpServer.bind(InternetAddress.loopbackIPv4, 0),
    );
    issuer._server.listen(issuer._answer);
    return issuer;
  }

  Future<void> stop() => _server.close(force: true);

  Future<void> _answer(HttpRequest request) async {
    final body = await utf8.decodeStream(request);
    final got = Received(
      request.uri.path,
      request.headers,
      Uri.splitQueryString(body),
    );
    received.add(got);
    final response = request.response;
    if (got.path == '/api/v1/auth/logout') {
      response.statusCode = HttpStatus.noContent;
    } else if (got.proof['nonce'] != nonce) {
      response.headers.set('DPoP-Nonce', nonce);
      response.statusCode = HttpStatus.badRequest;
      response.write(jsonEncode({'error': 'use_dpop_nonce'}));
    } else if (refusal != null) {
      response.statusCode = HttpStatus.badRequest;
      response.write(jsonEncode({'error': refusal}));
    } else {
      _issued++;
      response.write(
        jsonEncode({
          'access_token': 'access-$_issued',
          'refresh_token': 'refresh-$_issued',
          'expires_in': 3600,
        }),
      );
    }
    await response.close();
  }
}
