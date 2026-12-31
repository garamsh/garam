import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:garam_mobile/auth/device_key.dart';
import 'package:garam_mobile/auth/identity_port.dart';
import 'package:garam_mobile/auth/session_port.dart';
import 'package:garam_mobile/auth/token_vault.dart';

/// A key that signs nothing real: a DER signature of r = 1 and s = 2.
class FakeKey implements DeviceKey {
  bool deleted = false;

  /// Set, nothing is signed until it is completed.
  Completer<void>? held;

  @override
  Future<Uint8List> publicPoint() async =>
      Uint8List.fromList([4, ...List.filled(32, 1), ...List.filled(32, 2)]);

  @override
  Future<Uint8List> sign(Uint8List message) async {
    await held?.future;
    return Uint8List.fromList([0x30, 6, 2, 1, 1, 2, 1, 2]);
  }

  @override
  Future<void> delete() async => deleted = true;
}

/// The providers' own sign-ins: [given] is what the person comes back
/// with, null where they gave up.
class FakeIdentity implements IdentityProviders {
  IdCredential? given = const IdCredential('id-token', name: '샘');
  Set<SignInWith> supported = {...SignInWith.values};
  bool fails = false;
  final nonces = <String>[];

  @override
  bool supports(SignInWith way) => supported.contains(way);

  @override
  Future<IdCredential?> ask(SignInWith way, {required String nonce}) async {
    nonces.add(nonce);
    if (fails) throw const FormatException('no');
    return given;
  }
}

class MemoryVault implements TokenVault {
  Tokens? kept;

  /// How many reads and writes fail before one works.
  int unread = 0;
  int unwritten = 0;
  Object readFault = Exception('locked');
  bool knownFails = false;

  @override
  Future<Tokens?> read() async {
    if (unread-- > 0) throw readFault;
    return kept;
  }

  @override
  Future<void> write(Tokens tokens) async {
    if (unwritten-- > 0) throw Exception('broken');
    kept = tokens;
  }

  @override
  Future<void> reset() async => kept = null;

  @override
  Future<void> clear() async {
    if (uncleared-- > 0) throw Exception('broken');
    kept = null;
  }

  String? known;

  @override
  Future<String?> readKnown() async => known;

  @override
  Future<void> writeKnown(String known) async {
    if (knownFails) throw Exception('broken');
    this.known = known;
  }

  @override
  Future<void> forgetKnown() async => known = null;

  var leaving = false;
  var usable = true;

  /// How many deletions of the session fail before one works.
  int uncleared = 0;

  @override
  Future<bool> readLeaving() async {
    if (!usable) throw readFault;
    return leaving;
  }

  var unmarkable = false;

  @override
  Future<void> writeLeaving() async {
    if (unmarkable) throw Exception('broken');
    leaving = true;
  }

  @override
  Future<void> forgetLeaving() async => leaving = false;

  @override
  Future<bool> readable() async => usable;
}

/// What one request to the fake issuer said.
class Received {
  Received(this.path, this.headers, this.body, {this.method = 'POST'});

  final String method;

  final String path;
  final HttpHeaders headers;
  final String body;

  Map<String, String> get form => Uri.splitQueryString(body);
  Map<String, Object?> get json => jsonDecode(body) as Map<String, Object?>;

  Map<String, Object?> get proof {
    final claims = headers.value('DPoP')!.split('.')[1];
    return jsonDecode(
      utf8.decode(base64Url.decode(base64Url.normalize(claims))),
    ) as Map<String, Object?>;
  }
}

/// garam's sign-in, token and logout endpoints on this machine.
class FakeIssuer {
  FakeIssuer._(this._server);

  final HttpServer _server;
  final received = <Received>[];

  /// The nonce every proof has to name.
  String nonce = 'first';

  /// The refusal the next token requests get, or null to answer tokens.
  String? refusal;
  int _issued = 0;

  /// The paths that get no answer until [release] is completed.
  final held = <String>{};
  final release = Completer<void>();

  /// Waited on before the app's sign-in answers a proof with the nonce.
  Future<void> Function(Received got)? before;

  /// The access token the app's sign-in answers.
  String access = 'access-app';

  /// Set, a proof made more than a minute from it is refused, and every
  /// answer is dated by it.
  DateTime? clock;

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
      body,
      method: request.method,
    );
    received.add(got);
    final response = request.response;
    if (held.contains(got.path)) await release.future;
    if (clock case final time?) {
      response.headers.date = time;
      final made = got.headers.value('DPoP') == null
          ? null
          : got.proof['iat']! as int;
      final at = time.millisecondsSinceEpoch ~/ 1000;
      if (made != null && (made - at).abs() > 60) {
        response.statusCode = HttpStatus.badRequest;
        response.write(
          jsonEncode({
            'reason': 'invalid_dpop_proof',
            'error': 'invalid_dpop_proof',
          }),
        );
        await response.close();
        return;
      }
    }
    final bearer = got.headers.value('authorization');
    final mine = got.path.startsWith('/api/v1/me');
    if (mine && (over.contains(bearer) || broken.contains(bearer))) {
      response.statusCode = over.contains(bearer)
          ? HttpStatus.unauthorized
          : HttpStatus.internalServerError;
    } else if (got.path == '/api/v1/me') {
      final who = people[got.headers.value('authorization')];
      if (who == null) {
        response.statusCode = HttpStatus.forbidden;
        response.write(jsonEncode({'reason': 'account_closing'}));
      } else {
        response.write(
          jsonEncode({
            'grn': who,
            'nickname': '샘',
            if (signInChanges.isNotEmpty) 'signInChanges': signInChanges,
          }),
        );
      }
    } else if (got.path == '/api/v1/me/sign-ins' && got.method == 'POST') {
      final (status, reason) = addition;
      response.statusCode = status;
      if (reason != null) response.write(jsonEncode({'reason': reason}));
    } else if (got.path == '/api/v1/me/sign-ins') {
      response.statusCode = ways.$1;
      response.write(jsonEncode(ways.$2));
    } else if (got.path.startsWith('/api/v1/me/sign-ins/')) {
      final (status, reason) = removal;
      response.statusCode = status;
      if (reason != null) response.write(jsonEncode({'reason': reason}));
    } else if (got.path == '/api/v1/me/sessions') {
      response.statusCode = sessions.$1;
      response.write(jsonEncode(sessions.$2));
    } else if (got.path.startsWith('/api/v1/me/sessions/')) {
      response.statusCode = sessionEnd;
    } else if (got.path == '/api/v1/me/deletion') {
      if (deletionDropped) {
        final socket = await response.detachSocket(writeHeaders: false);
        socket.destroy();
        return;
      }
      final (status, answer) = deletion[got.method]!;
      response.statusCode = status;
      if (answer != null) response.write(jsonEncode(answer));
    } else if (got.path == '/api/v1/orgs') {
      response.write(jsonEncode({'organizations': organizations}));
    } else if (got.path == '/api/v1/auth/logout') {
      response.statusCode = HttpStatus.noContent;
    } else if (got.path == '/api/v1/auth/providers') {
      response.write(jsonEncode(providers));
    } else if (got.path == '/api/v1/auth/email/code') {
      if (codeRefused case (final status, final reason)?) {
        response.statusCode = status;
        response.write(jsonEncode({'reason': reason}));
      } else {
        response.statusCode = HttpStatus.accepted;
        response.write(jsonEncode({'flow': 'flow-1'}));
      }
    } else if (got.path == '/api/v1/auth/app/session') {
      if (got.proof['nonce'] == nonce) await before?.call(got);
      _appSession(got, response);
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

  /// The bearers garam has ended, and those it fails on, where asked who
  /// they are or about their deletion.
  final over = <String>{};
  final broken = <String>{};

  /// Who each bearer is; one that is absent is an account being deleted.
  final people = <String?, String>{
    'Bearer access-0': 'grn:person:sam',
    'Bearer access-app': 'grn:person:sam',
  };

  /// What each method of the account's deletion answers.
  final deletion = <String, (int, Object?)>{
    'GET': (
      HttpStatus.ok,
      {
        'nickname': '샘',
        'offered': true,
        'handOver': <Object>[],
        'connections': 2,
      },
    ),
  };

  /// What listing the signed-in devices, and signing one out, answer.
  (int, Object) sessions = (HttpStatus.ok, const <Object>[]);
  int sessionEnd = HttpStatus.noContent;

  /// What listing the account's ways, and taking one off, answer.
  (int, Object) ways = (
    HttpStatus.ok,
    {
      'ways': [
        {'kind': 'google', 'current': true},
        {'kind': 'email', 'current': false},
      ],
    },
  );
  (int, String?) removal = (HttpStatus.noContent, null);

  /// The changes of the ways `/v1/me` tells of.
  var signInChanges = <Map<String, Object?>>[];

  /// What adding a way is answered with.
  (int, String?) addition = (HttpStatus.created, null);

  /// Whether a deletion's request gets its connection cut and no answer.
  bool deletionDropped = false;

  List<Object> organizations = [];

  /// What the providers' list answers.
  Object providers = ['google', 'apple', 'email', 'later'];

  /// Whether a provider's sign-in finds no account until the person
  /// confirms their age.
  bool unmade = false;

  /// The status the app's sign-in refuses with, or null to answer tokens.
  (int, String?)? refused;

  /// The status a code is refused with, or null to mail it.
  (int, String)? codeRefused;

  /// What the refusal names as the accounts' ways.
  List<String>? accounts;

  void _appSession(Received got, HttpResponse response) {
    void problem(int status, String? reason) {
      response.statusCode = status;
      response.write(
        jsonEncode({
          'status': status,
          'reason': ?reason,
          'accounts': ?accounts,
        }),
      );
    }

    if (got.proof['nonce'] != nonce) {
      response.headers.set('DPoP-Nonce', nonce);
      problem(HttpStatus.badRequest, 'use_dpop_nonce');
    } else if (refused case (final status, final reason)?) {
      problem(status, reason);
    } else if (unmade && !got.body.contains('"ageConfirmed":true')) {
      problem(HttpStatus.badRequest, 'age_unconfirmed');
    } else {
      response.write(
        jsonEncode({
          'access_token': access,
          'refresh_token': 'refresh-app',
          'token_type': 'Bearer',
          'expires_in': 3600,
          'known': 'known-1',
        }),
      );
    }
  }
}
