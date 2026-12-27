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
    this.patience = const Duration(seconds: 10),
    this.signInPatience = const Duration(seconds: 30),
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

  /// How long garam is waited for to refresh or to end a session.
  final Duration patience;

  /// How long a sign-in is waited on before it is cut.
  final Duration signInPatience;

  /// The sign-ins started. Only the latest one's answer is taken: one
  /// left behind may be for another account.
  var _turn = 0;
  final HttpClient _http;

  final _random = Random.secure();
  String? _nonce;
  Tokens? _tokens;
  var _opened = false;
  Future<String?>? _refreshing;
  Future<void>? _signingOut;

  /// Counts the sessions opened and ended, so that what was asked for one
  /// changes nothing of a later one.
  var _session = 0;

  /// The last change asked of the vault: they are made one at a time.
  Future<void> _vaultTurn = Future.value();

  /// How far garam's clock is ahead of the phone's.
  var _skew = Duration.zero;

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
    if (firstRun) {
      await _forget();
      await _inTurn(vault.forgetKnown);
    }
    _tokens = await _read();
    _opened = true;
    notifyListeners();
  }

  Future<Tokens?> _read() async {
    for (var tried = 1; ; tried++) {
      try {
        return await vault.read();
      } on FormatException catch (error) {
        // Read, and not a session: nothing will make it one.
        debugPrint('session unreadable: ${error.runtimeType}');
        await _forget();
        return null;
      } catch (error) {
        debugPrint('session not read: ${error.runtimeType}');
        // It stays for a later launch: the fault may pass.
        if (tried == 3) return null;
        await Future<void>.delayed(const Duration(milliseconds: 200));
      }
    }
  }

  @override
  Future<void> signIn(String username, String password) async {
    final refused = await _open({
      'password': {'username': username, 'password': password},
    });
    if (refused != null) throw SignInRefused(refused.why);
  }

  @override
  Future<Offers> offers() async {
    try {
      final names = await _providers().timeout(const Duration(seconds: 15));
      return Offers(
        ways: {
          for (final way in SignInWith.values)
            if (names.contains(way.name) && identity.supports(way)) way,
        },
        email: names.contains('email'),
      );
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
  Future<void> register(String username, String password) async {
    final refused = await _open({
      'register': {
        'username': username,
        'password': password,
        'ageConfirmed': true,
      },
    }, makes: true);
    if (refused == null) return;
    // The one conflict a username's registration names no reason for.
    throw SignInRefused(
      refused.status == HttpStatus.conflict && refused.reason == null
          ? SignInRefusal.nameTaken
          : refused.why,
    );
  }

  @override
  Future<MailedCode> mailCode(String email) async {
    final int status;
    final Object? json;
    try {
      (status, json) = await _askCode(email)
          .timeout(const Duration(seconds: 30));
    } on Exception catch (error) {
      debugPrint('no code asked: ${error.runtimeType}');
      throw const SignInRefused(SignInRefusal.unreachable);
    }
    final body = json is Map<String, Object?>
        ? json
        : const <String, Object?>{};
    final flow = body['flow'];
    if (status == HttpStatus.accepted && flow is String) {
      return _Mailed((code, password, name, separate) async {
        final refused = await _open({
          'emailCode': {
            'email': email,
            'flow': flow,
            'code': code,
            'password': password,
            'nickname': ?name,
            'ageConfirmed': true,
            if (separate) 'separate': true,
          },
        }, makes: name != null);
        if (refused != null) {
          throw SignInRefused(refused.why, accounts: refused.accounts);
        }
      });
    }
    throw SignInRefused(switch (status) {
      HttpStatus.tooManyRequests => SignInRefusal.tooMany,
      HttpStatus.conflict when body['reason'] == 'mail_suppressed' =>
        SignInRefusal.mailSuppressed,
      _ => SignInRefusal.unreachable,
    });
  }

  Future<(int, Object?)> _askCode(String email) async {
    String? known;
    try {
      known = await vault.readKnown();
    } on Exception catch (error) {
      debugPrint('known mark not read: ${error.runtimeType}');
    }
    final request = await _http.postUrl(
      Uri.parse('$_issuer/v1/auth/email/code'),
    );
    request.followRedirects = false;
    request.headers.contentType = ContentType.json;
    request.add(utf8.encode(jsonEncode({'email': email, 'known': ?known})));
    final response = await request.close();
    return (response.statusCode, jsonDecode(await utf8.decodeStream(response)));
  }

  @override
  Future<NewAccount?> signInWith(SignInWith way, {bool aged = false}) async {
    final turn = ++_turn;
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
    final refused = await _open(
      {
        way.name: {...sent, if (aged) 'ageConfirmed': true},
      },
      turn: turn,
      makes: aged,
    );
    if (refused == null) return null;
    if (refused.reason != 'age_unconfirmed') {
      throw SignInRefused(refused.why);
    }
    return _Unmade(given.name, () async {
      final refused = await _open({
        way.name: {...sent, 'ageConfirmed': true},
      }, makes: true);
      if (refused != null) throw SignInRefused(refused.why);
    });
  }

  /// Opens a session with [credential]. Null once it is kept; otherwise
  /// why garam opened none. [makes] says the request can make an account,
  /// which an answer that never arrives leaves in doubt. A [turn] a later
  /// sign-in has overtaken keeps nothing.
  Future<_Refused?> _open(
    Map<String, Object?> credential, {
    int? turn,
    bool makes = false,
  }) async {
    final mine = turn ?? ++_turn;
    final attempt = _Attempt();
    _Refused unanswered() => (
      why: makes && attempt.sent
          ? SignInRefusal.unanswered
          : SignInRefusal.unreachable,
      status: null,
      reason: null,
      accounts: const <SignInWith>{},
    );
    final int status;
    final Map<String, Object?> body;
    try {
      (status, body) = await _appSession(
        credential,
        attempt,
      ).timeout(signInPatience, onTimeout: () => attempt.giveUp());
      if (mine != _turn) {
        final access = body['access_token'];
        if (status == HttpStatus.ok && access is String) {
          await _endAccess(access);
        }
        return unanswered();
      }
      if (status == HttpStatus.ok) {
        _session++;
        _refreshing = null;
        await _keep(body, _session);
        await _keepKnown(body['known']);
      }
    } on Exception catch (error) {
      // Only the kind of failure: a message could quote the request.
      debugPrint('sign-in failed: ${error.runtimeType}');
      return unanswered();
    }
    if (status == HttpStatus.ok) {
      notifyListeners();
      return null;
    }
    final reason = body['reason'];
    final accounts = body['accounts'];
    return (
      // A kind this app does not know has no button here.
      accounts: <SignInWith>{
        if (accounts is List)
          for (final way in SignInWith.values)
            if (accounts.contains(way.name)) way,
      },
      why: switch (status) {
        HttpStatus.badRequest when reason == null => SignInRefusal.notTaken,
        HttpStatus.unauthorized when reason == 'id_token_rejected' =>
          SignInRefusal.expired,
        HttpStatus.unauthorized when reason == 'code_rejected' =>
          SignInRefusal.codeRejected,
        HttpStatus.unauthorized => SignInRefusal.wrong,
        HttpStatus.badRequest when reason == 'invalid_dpop_proof' =>
          SignInRefusal.clock,
        HttpStatus.tooManyRequests => SignInRefusal.tooMany,
        HttpStatus.conflict when reason == 'account_erasing' =>
          SignInRefusal.erasing,
        HttpStatus.conflict when reason == 'account_exists' =>
          SignInRefusal.accountExists,
        HttpStatus.conflict when reason == 'account_elsewhere' =>
          SignInRefusal.elsewhere,
        HttpStatus.forbidden when reason == 'way_added_recently' =>
          SignInRefusal.addedRecently,
        >= HttpStatus.internalServerError when makes =>
          SignInRefusal.unanswered,
        _ => SignInRefusal.unreachable,
      },
      status: status,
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
    if (_refreshing case final running?) return running;
    late final Future<String?> started;
    started = _refresh(tokens, _session).whenComplete(() {
      if (identical(_refreshing, started)) _refreshing = null;
    });
    return _refreshing = started;
  }

  Future<String?> _refresh(Tokens tokens, int session) async {
    // Cut where it is given up on: one that reaches garam after the next
    // try would end the pair that try was answered.
    final attempt = _Attempt();
    final (status, body) = await _token({
      'grant_type': 'refresh_token',
      'client_id': clientId,
      'refresh_token': tokens.refresh,
    }, attempt).timeout(patience, onTimeout: () => attempt.giveUp());
    // Signed out, or in again, while garam was asked.
    if (session != _session) return null;
    if (status == HttpStatus.ok) {
      await _keep(body, session);
      return session == _session ? _tokens!.access : null;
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
    _Attempt attempt,
  ) async {
    String? known;
    try {
      known = await vault.readKnown();
    } on Exception catch (error) {
      debugPrint('known mark not read: ${error.runtimeType}');
    }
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
      attempt,
    );
  }

  /// Ends the session at garam and deletes what this phone keeps of it.
  /// The phone forgets it even where garam is not reached.
  @override
  Future<void> signOut() =>
      _signingOut ??= _signOut().whenComplete(() => _signingOut = null);

  Future<void> _signOut() async {
    final session = _session;
    try {
      await _endAtGaram().timeout(patience);
    } on Exception catch (error) {
      // The session lapses at garam by itself.
      debugPrint('sign-out did not reach garam: ${error.runtimeType}');
    } finally {
      if (session == _session) {
        await _forget();
        notifyListeners();
      }
    }
  }

  Future<void> _endAtGaram() async {
    final access = await accessToken();
    if (access != null) await _end(access);
  }

  /// Ends a session that is not kept; it lapses by itself otherwise.
  Future<void> _endAccess(String access) async {
    try {
      await _end(access).timeout(patience);
    } on Exception catch (error) {
      debugPrint('a session was not ended: ${error.runtimeType}');
    }
  }

  Future<void> _end(String access) async {
    final request = await _http.postUrl(Uri.parse('$_issuer/v1/auth/logout'));
    request.headers.set(HttpHeaders.authorizationHeader, 'Bearer $access');
    await (await request.close()).drain<void>();
  }

  Future<void> _inTurn(Future<void> Function() change) {
    final done = _vaultTurn.then((_) => change());
    _vaultTurn = done.catchError((Object _) {});
    return done;
  }

  Future<void> _forget() {
    _session++;
    _refreshing = null;
    _tokens = null;
    return _inTurn(() async {
      await vault.clear();
      await key.delete();
    });
  }

  Future<void> _keep(Map<String, Object?> body, int session) async {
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
    await _inTurn(() async {
      if (session != _session) return;
      try {
        await vault.write(tokens);
      } on Exception catch (error) {
        // Storage that takes no write holds nothing worth keeping.
        debugPrint('session not written: ${error.runtimeType}');
        await vault.reset();
        await vault.write(tokens);
      }
      _tokens = tokens;
    });
  }

  /// The mark is a convenience: signing in does not rest on it.
  Future<void> _keepKnown(Object? known) async {
    if (known is! String) return;
    try {
      await vault.writeKnown(known);
    } on Exception catch (error) {
      debugPrint('known mark not written: ${error.runtimeType}');
    }
  }

  Future<(int, Map<String, Object?>)> _token(
    Map<String, String> form,
    _Attempt attempt,
  ) => _proved(
    '/oauth/token',
    ContentType('application', 'x-www-form-urlencoded'),
    utf8.encode(Uri(queryParameters: form).query),
    (json) => json['error'],
    attempt,
  );

  /// Posts [body] to [path] with a DPoP proof. [refusal] reads the code
  /// an answer refuses a proof with, which the token endpoint and the
  /// rest of the API carry in different members.
  Future<(int, Map<String, Object?>)> _proved(
    String path,
    ContentType type,
    List<int> body,
    Object? Function(Map<String, Object?> json) refusal, [
    _Attempt? attempt,
  ]) async {
    final target = Uri.parse('$_issuer$path');
    var nonced = false;
    var reproved = false;
    while (true) {
      final proof = await dpopProof(
        key,
        target: target,
        id: _secret(),
        now: now().add(_skew),
        nonce: _nonce,
      );
      final request = await _http.postUrl(target);
      attempt?.take(request);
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
        // A phone's clock may be off by more than a proof is taken for.
        if (response.headers.date case final theirs?) {
          _skew = theirs.difference(now());
        }
      } else {
        return (response.statusCode, json);
      }
    }
  }
}

/// The request a call is on, so that giving the call up cuts it.
class _Attempt {
  HttpClientRequest? _request;
  var _givenUp = false;

  /// Whether a request was opened, so garam may have acted on it.
  bool get sent => _request != null;

  /// Throws, and cuts [request], where the call was given up on already.
  void take(HttpClientRequest request) {
    _request = request;
    if (_givenUp) giveUp();
  }

  Never giveUp() {
    _givenUp = true;
    _request?.abort();
    throw TimeoutException('given up');
  }
}

typedef _Refused = ({
  SignInRefusal why,
  int? status,
  Object? reason,
  Set<SignInWith> accounts,
});

class _Unmade implements NewAccount {
  const _Unmade(this.name, this._create);

  @override
  final String? name;
  final Future<void> Function() _create;

  @override
  Future<void> create() => _create();
}

class _Mailed implements MailedCode {
  const _Mailed(this._use);

  final Future<void> Function(
    String code,
    String password,
    String? name,
    bool separate,
  )
  _use;

  @override
  Future<void> use(
    String code, {
    required String password,
    String? name,
    bool separate = false,
  }) => _use(code, password, name, separate);
}
