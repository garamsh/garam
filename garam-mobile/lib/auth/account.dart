import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter/foundation.dart';

import 'device_key.dart';
import 'dpop.dart';
import 'token_vault.dart';

/// The client the issuer knows the phone app as.
const clientId = 'mobile';

/// The deployment a build signs in to.
const builtEndpoint = String.fromEnvironment(
  'GARAM_ENDPOINT',
  defaultValue: 'https://garam.sh',
);

/// garam was not reached, or did not answer as the issuer does.
class SignInFailed implements Exception {
  const SignInFailed(this.why);
  final String why;

  @override
  String toString() => 'sign-in failed: $why';
}

/// The session of the person on this phone: keeping its tokens, renewing
/// them and ending them.
class Account extends ChangeNotifier {
  Account({
    required String endpoint,
    required this.vault,
    required this.key,
    HttpClient? http,
    this.now = DateTime.now,
  }) : endpoint = _origin(endpoint),
       _http = http ?? HttpClient();

  /// The deployment's origin.
  final Uri endpoint;
  final TokenVault vault;
  final DeviceKey key;
  final DateTime Function() now;
  final HttpClient _http;

  final _random = Random.secure();
  String? _nonce;
  Tokens? _tokens;
  Future<String?>? _refreshing;

  bool get signedIn => _tokens != null;

  String get _issuer => '$endpoint/api';

  // Tokens cross it: https, or plain http to this machine alone.
  static Uri _origin(String raw) {
    final uri = Uri.parse(raw);
    final local = uri.host == 'localhost' || uri.host == '127.0.0.1';
    if (uri.host.isEmpty ||
        uri.userInfo.isNotEmpty ||
        uri.path.length > 1 ||
        uri.hasQuery ||
        !(uri.scheme == 'https' || (uri.scheme == 'http' && local))) {
      throw ArgumentError.value(raw, 'endpoint', 'is not an https origin');
    }
    return Uri.parse(uri.origin);
  }

  /// Reads what the phone keeps. On the [firstRun] after an install what
  /// an earlier one left in the key store is deleted first, since an
  /// iPhone keeps it past the app.
  Future<void> open({required bool firstRun}) async {
    if (firstRun) await _forget();
    _tokens = await vault.read();
    notifyListeners();
  }

  String _secret() =>
      base64Url64(List.generate(32, (_) => _random.nextInt(256)));

  /// An access token that does not lapse in flight, or null where nobody
  /// is signed in.
  Future<String?> accessToken() {
    final tokens = _tokens;
    if (tokens == null) return Future.value();
    if (tokens.accessEnds.isAfter(now().add(const Duration(minutes: 1)))) {
      return Future.value(tokens.access);
    }
    // One refresh at a time: a refresh token is spent once.
    return _refreshing ??= _refresh(tokens).whenComplete(() {
      _refreshing = null;
    });
  }

  Future<String?> _refresh(Tokens tokens) async {
    final (status, body) = await _token({
      'grant_type': 'refresh_token',
      'client_id': clientId,
      'refresh_token': tokens.refresh,
    });
    if (status == HttpStatus.ok) {
      await _keep(body);
      return _tokens!.access;
    }
    if (body['error'] == 'invalid_grant') {
      // The session is over: revoked, or unused for too long.
      await _forget();
      notifyListeners();
      return null;
    }
    throw SignInFailed('${body['error'] ?? status}');
  }

  /// Ends the session at garam and deletes what this phone keeps of it.
  /// The phone forgets it even where garam is not reached.
  Future<void> signOut() async {
    try {
      final access = await accessToken();
      if (access != null) {
        final request = await _http.postUrl(
          Uri.parse('$_issuer/v1/auth/logout'),
        );
        request.headers.set(HttpHeaders.authorizationHeader, 'Bearer $access');
        await (await request.close()).drain<void>();
      }
    } on Exception catch (error) {
      // The session lapses at garam by itself.
      debugPrint('sign-out did not reach garam: ${error.runtimeType}');
    } finally {
      await _forget();
      notifyListeners();
    }
  }

  Future<void> _forget() async {
    _tokens = null;
    await vault.clear();
    await key.delete();
  }

  Future<void> _keep(Map<String, Object?> body) async {
    final access = body['access_token'];
    final refresh = body['refresh_token'];
    final lasts = body['expires_in'];
    if (access is! String || refresh is! String || lasts is! int) {
      throw const SignInFailed('no tokens in the answer');
    }
    final tokens = Tokens(
      access: access,
      accessEnds: now().add(Duration(seconds: lasts)),
      refresh: refresh,
    );
    await vault.write(tokens);
    _tokens = tokens;
  }

  /// Posts [form] to the token endpoint with a proof of this phone's key,
  /// once more where the issuer asks for its nonce or refuses a proof that
  /// left late.
  Future<(int, Map<String, Object?>)> _token(Map<String, String> form) async {
    final target = Uri.parse('$_issuer/oauth/token');
    var nonced = false;
    var reproved = false;
    while (true) {
      final proof = await dpopProof(
        key,
        target: target,
        id: _secret(),
        now: now(),
        nonce: _nonce,
      );
      final request = await _http.postUrl(target);
      request.followRedirects = false;
      request.headers
        ..contentType = ContentType('application', 'x-www-form-urlencoded')
        ..set('DPoP', proof);
      request.write(Uri(queryParameters: form).query);
      final response = await request.close();
      final text = await utf8.decodeStream(response);
      final given = response.headers.value('DPoP-Nonce');
      _nonce = given ?? _nonce;
      final Object? json;
      try {
        json = jsonDecode(text);
      } on FormatException {
        throw SignInFailed('${response.statusCode}');
      }
      if (json is! Map<String, Object?>) {
        throw SignInFailed('${response.statusCode}');
      }
      if (json['error'] == 'use_dpop_nonce' && given != null && !nonced) {
        nonced = true;
      } else if (json['error'] == 'invalid_dpop_proof' && !reproved) {
        reproved = true;
      } else {
        return (response.statusCode, json);
      }
    }
  }
}
