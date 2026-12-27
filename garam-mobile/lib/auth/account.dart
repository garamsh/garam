import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter/foundation.dart';

import 'package:url_launcher/url_launcher.dart';

import 'device_key.dart';
import 'dpop.dart';
import 'identity_port.dart';
import 'session_port.dart';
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
class Account extends ChangeNotifier implements SessionPort {
  Account({
    required String endpoint,
    required this.vault,
    required this.key,
    required this.identity,
    HttpClient? http,
    this.now = DateTime.now,
    this.deviceName = 'iPhone',
  }) : endpoint = _origin(endpoint),
       _http = http ?? HttpClient();

  /// The deployment's origin.
  final Uri endpoint;
  final TokenVault vault;
  final DeviceKey key;
  final IdentityProviders identity;
  final DateTime Function() now;

  /// The name the session is listed under at garam.
  final String deviceName;
  final HttpClient _http;

  final _random = Random.secure();
  String? _nonce;
  Tokens? _tokens;
  var _opened = false;
  Future<String?>? _refreshing;

  @override
  bool? get signedIn => _opened ? _tokens != null : null;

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
    try {
      _tokens = await vault.read();
    } catch (error) {
      // What cannot be read is no session.
      debugPrint('session unreadable: ${error.runtimeType}');
      await _forget();
    }
    _opened = true;
    notifyListeners();
  }

  @override
  Future<void> signIn(String username, String password) async {
    final refused = await _open({
      'password': {'username': username, 'password': password},
    });
    if (refused != null) throw SignInRefused(refused.why);
  }

  @override
  Future<Set<SignInWith>> offers() async {
    try {
      final names = await _providers().timeout(const Duration(seconds: 15));
      return {
        for (final way in SignInWith.values)
          if (names.contains(way.name) && identity.supports(way)) way,
      };
    } on Exception catch (error) {
      debugPrint('providers unread: ${error.runtimeType}');
      throw const SignInRefused(SignInRefusal.unreachable);
    }
  }

  Future<List<Object?>> _providers() async {
    final request = await _http.getUrl(Uri.parse('$_issuer/v1/auth/providers'));
    final response = await request.close();
    final text = await utf8.decodeStream(response);
    final names = response.statusCode == HttpStatus.ok
        ? jsonDecode(text)
        : null;
    if (names is! List<Object?>) {
      throw SignInFailed('${response.statusCode}');
    }
    return names;
  }

  @override
  Future<NewAccount?> signInWith(SignInWith way) async {
    final IdCredential? given;
    try {
      given = await identity.ask(
        way,
        nonce: appNonce(way.name, await key.publicPoint()),
      );
    } on Exception catch (error) {
      // Only the kind of failure: a message could quote a token.
      debugPrint('${way.name} did not finish: ${error.runtimeType}');
      throw const SignInRefused(SignInRefusal.expired);
    }
    if (given == null) return null;
    final sent = {
      'idToken': given.idToken,
      // garam reads a Google name from the token and takes Apple's here.
      if (way == SignInWith.apple) 'nickname': ?given.name,
    };
    final refused = await _open({way.name: sent});
    if (refused == null) return null;
    if (refused.reason != 'age_unconfirmed') {
      throw SignInRefused(refused.why);
    }
    return _Unmade(given.name, () async {
      final refused = await _open({
        way.name: {...sent, 'ageConfirmed': true},
      });
      if (refused != null) throw SignInRefused(refused.why);
    });
  }

  /// Opens a session with [credential]. Null once it is kept; otherwise
  /// why garam opened none.
  Future<({SignInRefusal why, Object? reason})?> _open(
    Map<String, Object?> credential,
  ) async {
    final int status;
    final Map<String, Object?> body;
    try {
      (status, body) = await _appSession(credential)
          .timeout(const Duration(seconds: 30));
      if (status == HttpStatus.ok) {
        await _keep(body);
        final known = body['known'];
        if (known is String) await vault.writeKnown(known);
      }
    } on Exception catch (error) {
      // Only the kind of failure: a message could quote the request.
      debugPrint('sign-in failed: ${error.runtimeType}');
      return (why: SignInRefusal.unreachable, reason: null);
    }
    if (status == HttpStatus.ok) {
      notifyListeners();
      return null;
    }
    final reason = body['reason'];
    return (
      why: switch (status) {
        HttpStatus.unauthorized when reason == 'id_token_rejected' =>
          SignInRefusal.expired,
        HttpStatus.unauthorized => SignInRefusal.wrong,
        HttpStatus.tooManyRequests => SignInRefusal.tooMany,
        HttpStatus.conflict when reason == 'account_erasing' =>
          SignInRefusal.erasing,
        _ => SignInRefusal.unreachable,
      },
      reason: reason,
    );
  }

  @override
  Future<void> read(LegalPage page, {required bool korean}) async {
    await launchUrl(
      endpoint.replace(path: '/${page.name}${korean ? '/ko' : ''}'),
      mode: LaunchMode.inAppBrowserView,
    );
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

  /// Sends [credential] to the app's sign-in with a proof of this phone's
  /// key, once more where garam asks for its nonce or refuses a proof
  /// that left late (ADR-0452 of garam-server).
  Future<(int, Map<String, Object?>)> _appSession(
    Map<String, Object?> credential,
  ) async {
    final known = await vault.readKnown();
    final body = utf8.encode(
      jsonEncode({
        'client': clientId,
        'deviceName': deviceName,
        'known': ?known,
        ...credential,
      }),
    );
    return _proved(
      '/v1/auth/app/session',
      ContentType.json,
      body,
      (json) => json['reason'],
    );
  }

  /// Ends the session at garam and deletes what this phone keeps of it.
  /// The phone forgets it even where garam is not reached.
  @override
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

  Future<(int, Map<String, Object?>)> _token(Map<String, String> form) =>
      _proved(
        '/oauth/token',
        ContentType('application', 'x-www-form-urlencoded'),
        utf8.encode(Uri(queryParameters: form).query),
        (json) => json['error'],
      );

  /// Posts [body] to [path] with a DPoP proof. [refusal] reads the code
  /// an answer refuses a proof with, which the token endpoint and the
  /// rest of the API carry in different members.
  Future<(int, Map<String, Object?>)> _proved(
    String path,
    ContentType type,
    List<int> body,
    Object? Function(Map<String, Object?> json) refusal,
  ) async {
    final target = Uri.parse('$_issuer$path');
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
        ..contentType = type
        ..set('DPoP', proof);
      request.add(body);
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
      final refused = refusal(json);
      if (refused == 'use_dpop_nonce' && given != null && !nonced) {
        nonced = true;
      } else if (refused == 'invalid_dpop_proof' && !reproved) {
        reproved = true;
      } else {
        return (response.statusCode, json);
      }
    }
  }
}

class _Unmade implements NewAccount {
  const _Unmade(this.name, this._create);

  @override
  final String? name;
  final Future<void> Function() _create;

  @override
  Future<void> create() => _create();
}
