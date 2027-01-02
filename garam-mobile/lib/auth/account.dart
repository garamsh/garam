import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'dart:typed_data';

import 'package:flutter/foundation.dart';

import 'package:url_launcher/url_launcher.dart';

import '../deletion/deletion_port.dart';
import '../cowork/draft_store.dart';
import '../inbox/mail_marks.dart';
import '../sign_ins/closed_changes.dart';
import '../sign_ins/sessions_port.dart';
import '../sign_ins/ways_port.dart';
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

/// The longest answer taken, as the desktop app's.
const _maxAnswer = 5 << 20;

/// garam was not reached, or did not answer as the issuer does.
class SignInFailed implements Exception {
  const SignInFailed(this.why);
  final String why;

  @override
  String toString() => 'sign-in failed: $why';
}

/// garam answered a request for a stream with something else.
class StreamRefused implements Exception {
  const StreamRefused(this.status);

  final int status;

  @override
  String toString() => 'StreamRefused($status)';
}

/// The session of the person on this phone: keeping its tokens, renewing
/// them and ending them.
class Account extends ChangeNotifier implements WaysPort {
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
    this.openPatience = const Duration(seconds: 30),
    this.forgetDevice,
    this.sessionChanged,
    this.closedChanges = const ClosedChanges(),
    this.mailMarks = const MailMarks(),
    this.drafts,
  }) : endpoint = _origin(endpoint),
       _http = http ?? HttpClient();

  /// The deployment's origin.
  final Uri endpoint;
  final TokenVault vault;
  final ClosedChanges closedChanges;

  /// What was done with organizations' mail, gone at a sign-out.
  final MailMarks mailMarks;

  /// The words not saved yet, which go with the session.
  final DraftStore? drafts;
  final DeviceKey key;
  final IdentityProviders identity;
  final DateTime Function() now;

  /// The name the session is listed under at garam.
  final String deviceName;

  /// How long garam is waited for to refresh or to end a session.
  final Duration patience;

  /// How long a sign-in is waited on before it is cut.
  final Duration signInPatience;

  /// How long garam is waited for to open a stream.
  final Duration openPatience;

  /// Deletes what makes this phone one of the person's devices, where the
  /// person signs out or deletes the account and on a new install.
  final Future<void> Function()? forgetDevice;

  /// Run as a session begins or ends, before anything is asked in the next.
  final void Function()? sessionChanged;

  /// The sign-ins started. Only the latest one's answer is taken: one
  /// left behind may be for another account.
  var _turn = 0;

  @override
  bool get deletionUnsure => _unsure;
  var _unsure = false;
  final HttpClient _http;

  final _random = Random.secure();
  String? _nonce;
  Tokens? _tokens;
  var _opened = false;

  /// Who is signed in, once read: what a sign-in again is held against.
  String? _who;
  Future<String?>? _refreshing;
  Future<void>? _signingOut;

  /// Counts the sessions opened and ended, so that what was asked for one
  /// changes nothing of a later one.
  var _session = 0;

  /// Another number once somebody signed out or in.
  int get session => _session;

  /// The last change asked of the vault: they are made one at a time.
  Future<void> _vaultTurn = Future.value();

  /// How far garam's clock is ahead of the phone's.
  var _skew = Duration.zero;

  @override
  bool? get signedIn => _opened ? _tokens != null : null;

  var _leaving = false;

  @override
  bool get leaving => _leaving;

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

  /// Runs before the next sign-in, where the key store could not be used
  /// at the open of what may be a first run.
  Future<void> Function()? _unsettled;
  Future<void>? _settling;

  /// Opens with nothing read. [settle] is run before a sign-in, which is
  /// refused while it fails.
  void openUnread(Future<void> Function() settle) {
    _unsettled = settle;
    _opened = true;
    notifyListeners();
  }

  Future<void> _settle() async {
    final settle = _unsettled;
    if (settle == null) return;
    // Once: a second run would delete what the first sign-in kept.
    await (_settling ??= settle()
        .then((_) => _unsettled = null)
        .whenComplete(() => _settling = null));
  }

  /// Reads what the phone keeps. On the [firstRun] after an install what
  /// an earlier one left in the key store is deleted first, since an
  /// iPhone keeps it past the app.
  Future<void> open({required bool firstRun}) async {
    if (firstRun) {
      await _forget();
      await _inTurn(vault.forgetKnown);
      await _inTurn(vault.forgetLeaving);
      await _forgetDevice();
    }
    _tokens = await _read();
    _opened = true;
    notifyListeners();
  }

  Future<Tokens?> _read() async {
    for (var tried = 1; ; tried++) {
      try {
        if (!await vault.readLeaving()) return await vault.read();
        // A sign-out that the app did not live through.
        await _leave();
        return null;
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
        final refused = await _open(
          {
            'emailCode': {
              'email': email,
              'flow': flow,
              'code': code,
              'password': password,
              'nickname': ?name,
              'ageConfirmed': true,
              if (separate) 'separate': true,
            },
          },
          makes: name != null,
          replaces: name == null,
        );
        if (refused != null) {
          throw SignInRefused(refused.why, accounts: refused.accounts);
        }
      });
    }
    throw SignInRefused(switch (status) {
      HttpStatus.tooManyRequests => SignInRefusal.tooMany,
      HttpStatus.conflict when body['reason'] == 'mail_suppressed' =>
        SignInRefusal.mailSuppressed,
      HttpStatus.conflict when body['reason'] == 'mail_unconfigured' =>
        SignInRefusal.mailOff,
      HttpStatus.badRequest => SignInRefusal.notAddress,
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

  /// What [way] gives for this phone's key, or null where the person gave
  /// up. The second is what the sign-in sends.
  Future<(IdCredential, Map<String, Object?>)?> _ask(SignInWith way) async {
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
    return (
      given,
      <String, Object?>{
        'idToken': given.idToken,
        // garam reads a Google name from the token and takes Apple's here.
        if (way == SignInWith.apple) 'nickname': ?given.name,
      },
    );
  }

  @override
  Future<NewAccount?> signInWith(SignInWith way, {bool aged = false}) async {
    final turn = ++_turn;
    final asked = await _ask(way);
    if (asked == null) return null;
    final (given, sent) = asked;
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
  /// which an answer that never arrives leaves in doubt, as [replaces]
  /// says of one that sets a password anew. A [turn] a later
  /// sign-in has overtaken keeps nothing. With [only], a session of anybody
  /// else is ended and not kept.
  Future<_Refused?> _open(
    Map<String, Object?> credential, {
    int? turn,
    bool makes = false,
    bool replaces = false,
    String? only,
  }) async {
    final mine = turn ?? ++_turn;
    final attempt = _Attempt();
    _Refused unanswered() => (
      why: !attempt.sent
          ? SignInRefusal.unreachable
          : makes
          ? SignInRefusal.unanswered
          : replaces
          ? SignInRefusal.passwordUnsure
          : SignInRefusal.unreachable,
      status: null,
      reason: null,
      accounts: const <SignInWith>{},
    );
    final int status;
    final Map<String, Object?> body;
    try {
      await _settle();
      (status, body) = await _appSession(
        credential,
        attempt,
      ).timeout(signInPatience, onTimeout: () => attempt.giveUp());
      if (status == HttpStatus.ok && only != null) {
        final access = body['access_token'];
        if (access is! String) {
          throw const SignInFailed('no tokens in the answer');
        }
        final String? who;
        try {
          who = await _whoIs(access);
        } on Exception {
          await _endAccess(access);
          rethrow;
        }
        // Null is an account being deleted, which says no more of itself:
        // nobody can tell that it is this person's.
        if (who != only) {
          await _endAccess(access);
          // Where it is this person's, the request ended the session the
          // phone holds. It is forgotten, to sign in from the start.
          if (who == null) await _checkSession();
          return const (
            why: SignInRefusal.otherAccount,
            status: null,
            reason: null,
            accounts: <SignInWith>{},
          );
        }
      }
      // Asked last: the reads above give a later sign-in time to start.
      if (mine != _turn) {
        final access = body['access_token'];
        if (status == HttpStatus.ok && access is String) {
          await _endAccess(access);
        }
        return unanswered();
      }
      if (status == HttpStatus.ok) {
        final replaced = only == null ? null : _tokens?.access;
        _session++;
        _refreshing = null;
        sessionChanged?.call();
        // Another may be signing in. Signing in again is the same person.
        if (only == null) await drafts?.clear();
        await _finishLeaving();
        await _keep(body, _session);
        _unsure = false;
        if (replaced != null) unawaited(_endAccess(replaced));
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
        HttpStatus.conflict when reason == 'account_absent' =>
          SignInRefusal.accountAbsent,
        HttpStatus.conflict when reason == 'account_elsewhere' =>
          SignInRefusal.elsewhere,
        HttpStatus.forbidden when reason == 'way_added_recently' =>
          SignInRefusal.addedRecently,
        >= HttpStatus.internalServerError when makes =>
          SignInRefusal.unanswered,
        >= HttpStatus.internalServerError when replaces =>
          SignInRefusal.passwordUnsure,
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
    return _refreshOnce(tokens);
  }

  Future<String?> _refreshOnce(Tokens tokens) {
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
    // A sign-in still out opens nothing after this.
    _turn++;
    _unsure = false;
    final session = _session;
    // The screen is cleared at once; ending it takes as long as it takes.
    _leaving = true;
    notifyListeners();
    // Kept before garam is asked, so that an app closed while it waits
    // is still signed out at its next launch.
    await _markLeaving();
    try {
      await _endAtGaram().timeout(patience);
    } on Exception catch (error) {
      // The session lapses at garam by itself.
      debugPrint('sign-out did not reach garam: ${error.runtimeType}');
    } finally {
      try {
        if (session == _session) await _leave();
      } finally {
        _leaving = false;
        notifyListeners();
      }
    }
  }

  Future<void> _markLeaving() async {
    try {
      await _inTurn(vault.writeLeaving);
    } on Exception catch (error) {
      debugPrint('sign-out not marked: ${error.runtimeType}');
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

  /// Calls [path] of the API as the person signed in, with [body] as
  /// JSON. Where garam says how long to wait before asking again, the
  /// answer has it in seconds as `retryAfter`. The session's token is renewed once where garam answers 401.
  /// It fails where nobody is signed in, garam is not reached or another
  /// session takes the place of the one the call began in.
  Future<(int, Map<String, Object?>)> callApi(
    String method,
    String path, [
    Object? body,
  ]) async {
    final session = _session;

    // A renewal that fails while the session holds is an error that passes.
    Future<String?> renewing(Future<String?> Function() renew) async {
      try {
        return await renew();
      } on SignInFailed {
        if (session != _session) rethrow;
        throw const HttpException('the session was not renewed');
      }
    }

    final access = await renewing(accessToken);
    if (access == null) throw const SignInFailed('nobody is signed in');
    final answer = await _call(method, path, access, body);
    // A 401 that names its reason refuses what was sent, a mailed code
    // or a provider's token, and sending it again would spend another
    // try. One that names none says the session's token ran out.
    if (answer.$1 != HttpStatus.unauthorized || answer.$2['reason'] != null) {
      return answer;
    }
    final tokens = _tokens;
    final renewed = await renewing(
      tokens == null || tokens.access != access
          ? accessToken
          : () => _refreshOnce(tokens),
    );
    // What one person was about to say is not sent with another's token.
    if (renewed == null || session != _session) {
      throw const SignInFailed('the session has ended');
    }
    return _call(method, path, renewed, body);
  }

  /// Follows a stream of events as the person signed in, and ends where
  /// garam ends it. It fails as [callApi] does, and with a
  /// [StreamRefused] where garam gives no stream. The stream holds its
  /// connection until it is cancelled.
  Future<Stream<List<int>>> openStream(String path) async {
    // Cut where it is given up on, with the connection it holds.
    Future<HttpClientResponse> open(String access) {
      HttpClientRequest? asked;
      var givenUp = false;
      Future<HttpClientResponse> ask() async {
        final request = asked = await _http.getUrl(Uri.parse('$_issuer$path'));
        if (givenUp) request.abort();
        request.followRedirects = false;
        request.headers
          ..set(HttpHeaders.authorizationHeader, 'Bearer $access')
          ..set(HttpHeaders.acceptHeader, 'text/event-stream');
        return request.close();
      }

      return ask().timeout(
        openPatience,
        onTimeout: () {
          givenUp = true;
          asked?.abort();
          throw const HttpException('no stream was opened in time');
        },
      );
    }

    // An answer that is not wanted is let go of unread: it may not end.
    Future<void> drop(HttpClientResponse response) =>
        response.listen(null).cancel();

    final session = _session;
    var access = await accessToken();
    if (access == null) throw const SignInFailed('nobody is signed in');
    var response = await open(access);
    if (response.statusCode == HttpStatus.unauthorized) {
      await drop(response);
      final tokens = _tokens;
      access = tokens == null || tokens.access != access
          ? await accessToken()
          : await _refreshOnce(tokens);
      if (access == null || session != _session) {
        throw const SignInFailed('the session has ended');
      }
      response = await open(access);
    }
    if (session != _session) {
      await drop(response);
      throw const SignInFailed('the session has ended');
    }
    if (response.statusCode != HttpStatus.ok) {
      await drop(response);
      throw StreamRefused(response.statusCode);
    }
    return response;
  }

  /// Calls the API with [access]. The second is the answer's JSON object,
  /// empty where it has none.
  Future<(int, Map<String, Object?>)> _call(
    String method,
    String path,
    String access, [
    Object? body,
  ]) async {
    Future<(int, Map<String, Object?>)> call() async {
      final request = await _http.openUrl(method, Uri.parse('$_issuer$path'));
      request.followRedirects = false;
      request.headers.set(HttpHeaders.authorizationHeader, 'Bearer $access');
      if (body != null) {
        request.headers.contentType = ContentType.json;
        request.add(utf8.encode(jsonEncode(body)));
      }
      final response = await request.close();
      final read = BytesBuilder(copy: false);
      await for (final chunk in response) {
        read.add(chunk);
        if (read.length > _maxAnswer) {
          throw const SignInFailed('the answer is too long');
        }
      }
      final text = utf8.decode(read.takeBytes());
      Object? json;
      try {
        json = text.isEmpty ? null : jsonDecode(text);
      } on FormatException {
        json = null;
      }
      // A list is answered under `items`.
      final answered = json is Map<String, Object?>
          ? json
          : json is List<Object?>
          ? <String, Object?>{'items': json}
          : const <String, Object?>{};
      final wait = int.tryParse(response.headers.value('retry-after') ?? '');
      return (
        response.statusCode,
        wait == null ? answered : {...answered, 'retryAfter': wait},
      );
    }

    return call().timeout(const Duration(seconds: 30));
  }

  @override
  Future<SignInMethods> signInMethods() async {
    final (status, me) = await _wayCall('GET', '/v1/me');
    final (listed, body) = await _wayCall('GET', '/v1/me/sign-ins');
    final nickname = me['nickname'];
    final ways = body['ways'];
    if (status != HttpStatus.ok ||
        listed != HttpStatus.ok ||
        nickname is! String ||
        ways is! List<Object?>) {
      throw const MethodRefused(MethodRefusal.unreachable);
    }
    return SignInMethods(
      nickname: nickname,
      ways: [
        for (final way in ways)
          if (way case {'kind': final String kind, 'current': final current})
            SignInMethod(kind, current: current == true),
      ],
    );
  }

  @override
  Future<List<SignInChange>> signInChanges() async {
    final (status, me) = await _wayCall('GET', '/v1/me');
    if (status != HttpStatus.ok) {
      throw const MethodRefused(MethodRefusal.unreachable);
    }
    final told = me['signInChanges'];
    if (told is! List<Object?>) return const [];
    final closed = await closedChanges.read();
    return [
      for (final change in told)
        if (change
            case {
              'id': final String id,
              'kind': final String kind,
              'change': final String what,
              'at': final String at,
            }
            when !closed.contains(id))
          if (DateTime.tryParse(at) case final moment?)
            SignInChange(
              id: id,
              kind: kind,
              added: what == 'added',
              at: moment,
            ),
    ]..sort((a, b) => b.at.compareTo(a.at));
  }

  @override
  Future<void> closeSignInChange(SignInChange change) async {
    final closed = await closedChanges.read();
    final kept = [...closed, change.id];
    // garam tells of a change for thirty days, so the latest are enough.
    await closedChanges.write(
      kept.sublist(kept.length > 50 ? kept.length - 50 : 0),
    );
  }

  @override
  Future<ProvenWay?> proveProvider(SignInWith way) async {
    final (IdCredential, Map<String, Object?>)? asked;
    try {
      asked = await _ask(way);
    } on SignInRefused {
      throw const MethodRefused(MethodRefusal.proof);
    }
    if (asked == null) return null;
    final given = asked.$1;
    return _Proven(
      way,
      given.name,
      () => _addWay({
        way.name: {'idToken': given.idToken},
      }),
    );
  }

  @override
  Future<MailedWay> mailWayCode(String email) async {
    final int status;
    final Object? json;
    try {
      (status, json) = await _askCode(email)
          .timeout(const Duration(seconds: 30));
    } on Exception catch (error) {
      debugPrint('no code asked: ${error.runtimeType}');
      throw const MethodRefused(MethodRefusal.unreachable);
    }
    final body = json is Map<String, Object?>
        ? json
        : const <String, Object?>{};
    final flow = body['flow'];
    if (status == HttpStatus.accepted && flow is String) {
      return _MailedForWay(
        (code, password) => _addWay({
          'email': {
            'email': email,
            'flow': flow,
            'code': code,
            'password': ?password,
          },
        }),
      );
    }
    throw MethodRefused(switch (status) {
      HttpStatus.badRequest => MethodRefusal.notAddress,
      HttpStatus.tooManyRequests => MethodRefusal.tooMany,
      HttpStatus.conflict when body['reason'] == 'mail_suppressed' =>
        MethodRefusal.mailSuppressed,
      HttpStatus.conflict when body['reason'] == 'mail_unconfigured' =>
        MethodRefusal.mailOff,
      _ => MethodRefusal.unreachable,
    });
  }

  Future<void> _addWay(Map<String, Object?> proven) async {
    final (status, body) = await _wayCall('POST', '/v1/me/sign-ins', proven);
    if (status == HttpStatus.created) return;
    final reason = body['reason'];
    throw MethodRefused(switch (status) {
      HttpStatus.badRequest when reason == null => MethodRefusal.notTaken,
      HttpStatus.unauthorized when reason == 'code_rejected' =>
        MethodRefusal.codeRejected,
      HttpStatus.unauthorized when reason == 'id_token_rejected' =>
        MethodRefusal.proof,
      HttpStatus.forbidden when reason == 'sign_in_again' =>
        MethodRefusal.signInAgain,
      HttpStatus.conflict when reason == 'way_elsewhere' =>
        MethodRefusal.elsewhere,
      HttpStatus.conflict when reason == 'way_exists' => MethodRefusal.exists,
      HttpStatus.tooManyRequests => MethodRefusal.tooMany,
      _ => MethodRefusal.unreachable,
    });
  }

  @override
  Future<void> removeSignInMethod(String kind) async {
    final (status, body) = await _wayCall(
      'DELETE',
      '/v1/me/sign-ins/${Uri.encodeComponent(kind)}',
    );
    final reason = body['reason'];
    if (status == HttpStatus.noContent || status == HttpStatus.notFound) {
      return;
    }
    throw MethodRefused(switch (status) {
      HttpStatus.forbidden when reason == 'sign_in_again' =>
        MethodRefusal.signInAgain,
      HttpStatus.forbidden when reason == 'sign_in_other_way' =>
        MethodRefusal.otherWay,
      HttpStatus.forbidden when reason == 'way_added_recently' =>
        MethodRefusal.addedRecently,
      HttpStatus.conflict when reason == 'last_way' => MethodRefusal.last,
      HttpStatus.tooManyRequests => MethodRefusal.tooMany,
      _ => MethodRefusal.unreachable,
    });
  }

  @override
  Future<List<SignedInDevice>> signedInDevices() async {
    final (status, body) = await _sessionsCall('GET', '/v1/me/sessions');
    final listed = body['items'];
    if (status != HttpStatus.ok || listed is! List<Object?>) {
      throw const SessionsFailed();
    }
    final devices = <SignedInDevice>[];
    for (final one in listed) {
      if (one case {
        'id': final String id,
        'kind': final String kind,
        'createdAt': final String created,
        'current': final bool current,
      }) {
        final at = DateTime.tryParse(created);
        if (at == null) throw const SessionsFailed();
        final name = one['name'];
        final used = one['lastUsedAt'];
        devices.add(
          SignedInDevice(
            id: id,
            browser: kind == 'browser',
            name: name is String ? name : '',
            createdAt: at,
            usedAt: used is String ? DateTime.tryParse(used) : null,
            current: current,
          ),
        );
      } else {
        throw const SessionsFailed();
      }
    }
    return devices;
  }

  @override
  Future<void> signOutDevice(String id) async {
    final (status, _) = await _sessionsCall(
      'DELETE',
      '/v1/me/sessions/${Uri.encodeComponent(id)}',
    );
    if (status != HttpStatus.noContent && status != HttpStatus.notFound) {
      throw const SessionsFailed();
    }
  }

  Future<(int, Map<String, Object?>)> _sessionsCall(
    String method,
    String path,
  ) async {
    try {
      return await callApi(method, path);
    } on Exception catch (error) {
      debugPrint('sessions unanswered: ${error.runtimeType}');
      throw const SessionsFailed();
    }
  }

  Future<(int, Map<String, Object?>)> _wayCall(
    String method,
    String path, [
    Object? body,
  ]) async {
    try {
      return await callApi(method, path, body);
    } on Exception catch (error) {
      debugPrint('ways unanswered: ${error.runtimeType}');
      throw const MethodRefused(MethodRefusal.unreachable);
    }
  }

  /// The token a deletion's call is made with. Nothing has been asked
  /// where there is none.
  Future<String> _asking() async {
    String? access;
    try {
      access = await accessToken();
    } on Exception catch (error) {
      debugPrint('no access: ${error.runtimeType}');
    }
    if (access == null) {
      throw const DeletionRefused(DeletionRefusal.unreachable);
    }
    return access;
  }

  /// Reads [path] with the session's token, which is renewed once where
  /// garam answers 401. Renewing an ended session forgets it, so the first
  /// screen is shown. The last member is the token that was answered.
  Future<(int, Map<String, Object?>, String)> _get(String path) async {
    var access = await _asking();
    var (status, body) = await _call('GET', path, access);
    if (status == HttpStatus.unauthorized) {
      final tokens = _tokens;
      final renewed = tokens == null || tokens.access != access
          ? await accessToken()
          : await _refreshOnce(tokens);
      if (renewed == null) {
        throw const DeletionRefused(DeletionRefusal.unreachable);
      }
      access = renewed;
      (status, body) = await _call('GET', path, access);
    }
    return (status, body, access);
  }

  /// Forgets the session where garam has ended it.
  Future<void> _checkSession() async {
    try {
      await _get('/v1/me');
    } on Exception catch (error) {
      debugPrint('session unchecked: ${error.runtimeType}');
    }
  }

  /// Who [access] is, or null for an account being deleted.
  Future<String?> _whoIs(String access) async {
    final (status, body) = await _call('GET', '/v1/me', access);
    return _person(status, body);
  }

  static String? _person(int status, Map<String, Object?> body) {
    final grn = body['grn'];
    if (status == HttpStatus.ok && grn is String) return grn;
    if (status == HttpStatus.forbidden && body['reason'] == 'account_closing') {
      return null;
    }
    throw SignInFailed('$status');
  }

  @override
  Future<AccountDeletion> deletion() async {
    try {
      final (status, body, access) = await _get('/v1/me/deletion');
      if (status == HttpStatus.forbidden || status == HttpStatus.notFound) {
        throw const DeletionRefused(DeletionRefusal.off);
      }
      if (status == HttpStatus.serviceUnavailable) {
        throw const DeletionRefused(DeletionRefusal.unavailable);
      }
      final nickname = body['nickname'];
      if (status != HttpStatus.ok || nickname is! String) {
        throw SignInFailed('$status');
      }
      final due = body['dueAt'];
      final connections = body['connections'];
      final read = AccountDeletion(
        nickname: nickname,
        offered: body['offered'] == true,
        dueAt: due is String ? DateTime.parse(due) : null,
        handOver: _owned(body['handOver']),
        connections: connections is int ? connections : 0,
        appleByHand: body['appleByHand'] == true,
      );
      if (read.dueAt == null && _who == null) {
        try {
          final asked = _session;
          final who = await _whoIs(access);
          // Another may have signed in meanwhile.
          if (asked == _session) _who = who;
        } on Exception catch (error) {
          debugPrint('person unread: ${error.runtimeType}');
        }
      }
      _unsure = false;
      return read;
    } on DeletionRefused {
      rethrow;
    } on Exception catch (error) {
      debugPrint('deletion unread: ${error.runtimeType}');
      throw const DeletionRefused(DeletionRefusal.unreachable);
    }
  }

  static List<OwnedOrganization> _owned(Object? json) => [
    if (json is List)
      for (final each in json)
        if (each case {'slug': final String slug, 'name': final String name})
          (slug: slug, name: name),
  ];

  @override
  Future<bool> inOrganization() async {
    try {
      final (status, body) = await _call('GET', '/v1/orgs', await _asking());
      final list = body['organizations'];
      return status != HttpStatus.ok || list is! List || list.isNotEmpty;
    } on Exception catch (error) {
      debugPrint('organizations unread: ${error.runtimeType}');
      return true;
    }
  }

  /// The person to sign in again. Unread, nobody can be held against it.
  Future<String> _same() async {
    if (_who == null) {
      try {
        final asked = _session;
        final (status, body, _) = await _get('/v1/me');
        // Another may have signed in meanwhile.
        if (asked == _session) _who = _person(status, body);
      } on Exception catch (error) {
        debugPrint('person unread: ${error.runtimeType}');
      }
    }
    return _who ?? (throw const SignInRefused(SignInRefusal.unreachable));
  }

  @override
  Future<void> signInAgain(String username, String password) async {
    final refused = await _open({
      'password': {'username': username, 'password': password},
    }, only: await _same());
    if (refused != null) throw SignInRefused(refused.why);
  }

  @override
  Future<bool> signInAgainWith(SignInWith way) async {
    final only = await _same();
    final asked = await _ask(way);
    if (asked == null) return false;
    final refused = await _open({way.name: asked.$2}, only: only);
    if (refused == null) return true;
    // No account yet is not this person's account, and none is made.
    throw SignInRefused(
      refused.reason == 'age_unconfirmed'
          ? SignInRefusal.otherAccount
          : refused.why,
    );
  }

  @override
  Future<void> requestDeletion() async {
    final access = await _asking();
    final session = _session;
    final int status;
    final Map<String, Object?> body;
    try {
      (status, body) = await _call('PUT', '/v1/me/deletion', access);
    } on Exception catch (error) {
      debugPrint('deletion unanswered: ${error.runtimeType}');
      _unsure = true;
      throw const DeletionRefused(DeletionRefusal.unanswered);
    }
    final reason = body['reason'];
    if (status == HttpStatus.ok && body['dueAt'] is String) {
      // A session taken since is not the one the request ends.
      if (session != _session) return;
      // The deletion is taken, so the phone's part goes either way.
      await _markLeaving();
      await _leave();
      notifyListeners();
      return;
    }
    final refused = switch (status) {
      HttpStatus.forbidden when reason == 'sign_in_again' =>
        const DeletionRefused(DeletionRefusal.signInAgain),
      HttpStatus.forbidden => const DeletionRefused(DeletionRefusal.off),
      HttpStatus.conflict when reason == 'last_owner' => DeletionRefused(
        DeletionRefusal.lastOwner,
        organizations: _owned(body['organizations']),
      ),
      HttpStatus.conflict when reason == 'account_erasing' =>
        const DeletionRefused(DeletionRefusal.erasing),
      _ => const DeletionRefused(DeletionRefusal.unanswered),
    };
    if (refused.why == DeletionRefusal.unanswered) _unsure = true;
    throw refused;
  }

  @override
  Future<void> keepAccount() async {
    final access = await _asking();
    final session = _session;
    final int status;
    final Map<String, Object?> body;
    try {
      (status, body) = await _call('DELETE', '/v1/me/deletion', access);
    } on Exception catch (error) {
      debugPrint('account not kept: ${error.runtimeType}');
      throw const DeletionRefused(DeletionRefusal.unreachable);
    }
    if (status == HttpStatus.noContent) {
      notifyListeners();
    } else if (status == HttpStatus.unauthorized) {
      // The session is over: the person signs in again from the start.
      if (session != _session) return;
      await _forget();
      notifyListeners();
    } else if (status == HttpStatus.conflict &&
        body['reason'] == 'account_erasing') {
      throw const DeletionRefused(DeletionRefusal.erasing);
    } else {
      throw const DeletionRefused(DeletionRefusal.unreachable);
    }
  }

  @override
  Future<void> openProfile() async {
    await launchUrl(
      endpoint.replace(pathSegments: ['console', 'settings', 'profile']),
      mode: LaunchMode.externalApplication,
    );
  }

  @override
  Future<void> openOrganization(String slug, OrganizationPage page) async {
    await launchUrl(
      endpoint.replace(pathSegments: ['console', 'orgs', slug, ...page.path]),
      mode: LaunchMode.externalApplication,
    );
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
    _who = null;
    sessionChanged?.call();
    // At once, so that no screen still open writes one again.
    final dropped = drafts?.clear();
    return _inTurn(() async {
      await dropped;
      await vault.clear();
      await key.delete();
      try {
        await mailMarks.clear();
      } catch (error) {
        debugPrint('mail marks not cleared: ${error.runtimeType}');
      }
    });
  }

  /// Deletes what a sign-out deletes: the session, and what makes this
  /// phone a device, each whether or not the other goes. The mark goes
  /// last and only once both are gone, so one cut short is finished at
  /// the next launch.
  Future<void> _leave() async {
    final bool gone;
    try {
      await _forget();
    } finally {
      gone = await _forgetDevice();
    }
    if (gone) await _inTurn(vault.forgetLeaving);
  }

  /// Finishes a sign-out that a new session overtook, before that one is
  /// kept. The key the new one is bound to stays. The mark goes even
  /// where the device's keys stay, or the next launch would end the new
  /// session; they are destroyed before new ones are made.
  Future<void> _finishLeaving() => _inTurn(() async {
    if (!await vault.readLeaving()) return;
    _tokens = null;
    _who = null;
    await vault.clear();
    await _forgetDevice();
    await vault.forgetLeaving();
  });

  /// Whether nothing of the device is left.
  Future<bool> _forgetDevice() async {
    try {
      await forgetDevice?.call();
      return true;
    } on Exception catch (error) {
      // Neither a sign-out nor a first run waits for it.
      debugPrint('device not forgotten: ${error.runtimeType}');
      return false;
    }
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

class _Proven implements ProvenWay {
  _Proven(this.way, this.name, this._add);

  @override
  final SignInWith way;

  @override
  final String? name;

  final Future<void> Function() _add;

  @override
  Future<void> add() => _add();
}

class _MailedForWay implements MailedWay {
  _MailedForWay(this._add);

  final Future<void> Function(String code, String? password) _add;

  @override
  Future<void> add(String code, {String? password}) => _add(code, password);
}
