/// What the phone asks of garam about the account's list of devices
/// (specs/remote-devices, the routes of `/v1/me/remote`). garam only
/// carries what the devices signed: nothing here is taken on its word.
library;

import 'dart:async';
import 'dart:io';

import 'package:garam_remote/garam_remote.dart';

import 'link_port.dart';
import 'phone_keys.dart';

/// One request of the API as the person signed in.
typedef ApiCall = Future<(int, Map<String, Object?>)> Function(
  String method,
  String path, [
  Object? body,
]);

/// Where the account's list stands at garam.
typedef RelayState = ({
  String account,
  String session,
  Hash? listId,
  Hash? listHash,
  int sequence,
});

/// A PC with remote use off that is on, by garam's word alone.
typedef AskablePc = ({String session, String name, String? device});

/// Whether [error] may be gone by the next try.
bool relayMayPass(Exception error) =>
    error is IOException ||
    error is TimeoutException ||
    // The screen may go off while the PC is waited for.
    error is KeyRefused && error.why == KeyRefusal.locked ||
    error is RelayRefused &&
        (error.status >= HttpStatus.internalServerError ||
            error.status == HttpStatus.tooManyRequests);

/// garam answered other than the request asks for.
class RelayRefused implements Exception {
  const RelayRefused(this.status, [this.reason, this.retryAfter]);

  final int status;
  final Object? reason;

  /// How long garam asked to be left alone, where it did.
  final Duration? retryAfter;

  @override
  String toString() => 'RelayRefused($status, $reason)';
}

class Relay {
  const Relay(this._call);

  final ApiCall _call;

  static const _root = '/v1/me/remote';
  static const _maxPages = 100;

  static RelayRefused _form(int status) => RelayRefused(status, 'form');

  /// Null where the deployment has not turned remote devices on.
  Future<RelayState?> state() async {
    final (status, body) = await _call('GET', _root);
    if (status == HttpStatus.notFound) return null;
    _expect(status, HttpStatus.ok, body);
    final account = body['account'];
    final session = body['session'];
    final list = body['list'];
    if (account is! String || session is! String) throw _form(status);
    Hash? id, hash;
    var sequence = 0;
    if (list != null) {
      if (list case {
        'id': final String listId,
        'hash': final String listHash,
        'sequence': final int listSequence,
      }) {
        try {
          (id, hash) = (Hash.read(listId), Hash.read(listHash));
        } on Refusal {
          throw _form(status);
        }
        sequence = listSequence;
      } else {
        throw _form(status);
      }
    }
    return (
      account: account,
      session: session,
      listId: id,
      listHash: hash,
      sequence: sequence,
    );
  }

  /// The entries of [list] after the sequence [after], the first first.
  Future<List<Signed>> entries(Hash list, {required int after}) => _pages(
    '$_root/lists/${list.text}/entries?after=$after',
    'entries',
    Signed.of,
  );

  /// The IDs of the devices that are connected now.
  Future<Set<String>> connected() async {
    final of = await _pages('$_root/devices', 'devices', (value) {
      if (value case {
        'device': final String device,
        'connected': final bool connected,
      }) {
        return connected ? device : null;
      }
      throw Refusal.form;
    });
    return of.nonNulls.toSet();
  }

  /// The PCs with remote use off that can be asked now, or null where
  /// garam takes no requests.
  Future<List<AskablePc>?> askable() async {
    final (status, body) = await _call('GET', '$_root/requests/pcs');
    if (status == HttpStatus.notFound) return null;
    _expect(status, HttpStatus.ok, body);
    final pcs = body['pcs'];
    if (pcs is! List<Object?>) throw _form(status);
    return [
      for (final pc in pcs)
        if (pc case {'session': final String session})
          (
            session: session,
            name: switch (pc['name']) {
              final String name => name,
              _ => '',
            },
            device: switch (pc['device']) {
              final String device => device,
              _ => null,
            },
          )
        else
          throw _form(status),
    ];
  }

  /// Asks one PC, by [device] or by [session], to show its approval
  /// code, under the ID [ask]. garam waits a few seconds for the PC's
  /// answer.
  Future<AskAnswer> ask(String ask, {String? device, String? session}) async {
    final (status, body) = await _call('POST', '$_root/asks', {
      'ask': ask,
      'way': Way.qr.name,
      'device': ?device,
      'session': ?session,
    });
    if (body['reason'] == 'remote.pc_off') return AskAnswer.off;
    if (body['reason'] == 'remote.ask_limit') return AskAnswer.limit;
    _expect(status, HttpStatus.ok, body);
    return switch (body['answer']) {
      'opened' => AskAnswer.opened,
      'locked' => AskAnswer.locked,
      'refused' => AskAnswer.refused,
      _ => throw _form(status),
    };
  }

  /// Says that the caller's session is the device [device].
  Future<void> claim(Hash device, Signed claim) async {
    final (status, body) = await _call(
      'PUT',
      '$_root/devices/${device.text}/session',
      claim.json,
    );
    _expect(status, HttpStatus.noContent, body);
  }

  /// Begins a list with [entry] as its first. [replaces] is the last
  /// entry of the list it takes the place of, null where there is none.
  Future<void> begin(Signed entry, {Hash? replaces}) async {
    final (status, body) = await _call('POST', '$_root/lists', {
      'entry': entry.json,
      if (replaces != null) 'replaces': replaces.text,
    });
    _expect(status, HttpStatus.created, body);
  }

  /// Adds [entry] to [list], which has to go on from what garam has.
  Future<void> append(Hash list, Signed entry) async {
    final (status, body) = await _call(
      'POST',
      '$_root/lists/${list.text}/entries',
      entry.json,
    );
    _expect(status, HttpStatus.created, body);
  }

  /// Begins an approval by [way] under the ID [approval]. A new device
  /// picks the approval it takes part in by the kind [adds] it names.
  Future<void> beginApproval(
    String approval,
    Kind adds, {
    Way way = Way.qr,
  }) async {
    final (status, body) = await _call('POST', '$_root/approvals', {
      'approval': approval,
      'way': way.name,
      'adds': adds.name,
    });
    _expect(status, HttpStatus.created, body);
  }

  /// The approval that is open now with the parts given so far, or null.
  Future<Map<String, Object?>?> approval() async {
    final (status, body) = await _call('GET', '$_root/approvals');
    if (status == HttpStatus.notFound) return null;
    _expect(status, HttpStatus.ok, body);
    return body;
  }

  /// Gives the part [part] of an approval. It is given once.
  Future<void> give(
    String approval,
    String part,
    Map<String, Object?> value,
  ) async {
    final (status, body) = await _call(
      'PUT',
      '$_root/approvals/${Uri.encodeComponent(approval)}/parts/$part',
      value,
    );
    _expect(status, HttpStatus.ok, body);
  }

  Future<void> endApproval(String approval) async {
    final (status, body) = await _call(
      'DELETE',
      '$_root/approvals/${Uri.encodeComponent(approval)}',
    );
    _expect(status, HttpStatus.noContent, body);
  }

  /// Says where [device] is woken, from the session that claimed it.
  /// garam words the push in [language], `ko` or `en`.
  Future<void> givePushToken(
    Hash device, {
    required String platform,
    required String token,
    required String language,
  }) async {
    final (status, body) = await _call(
      'PUT',
      '$_root/devices/${device.text}/push-token',
      {'platform': platform, 'token': token, 'language': language},
    );
    _expect(status, HttpStatus.noContent, body);
  }

  Future<void> dropPushToken(Hash device) async {
    final (status, body) = await _call(
      'DELETE',
      '$_root/devices/${device.text}/push-token',
    );
    _expect(status, HttpStatus.noContent, body);
  }

  Future<List<T>> _pages<T>(
    String path,
    String member,
    T Function(Object? value) read,
  ) async {
    final all = <T>[];
    final first = Uri.parse(path);
    String? token;
    var pages = 0;
    do {
      final (status, body) = await _call(
        'GET',
        '${first.replace(queryParameters: {...first.queryParameters, 'pageToken': ?token})}',
      );
      _expect(status, HttpStatus.ok, body);
      final page = body[member];
      final next = body['nextPageToken'];
      if (page is! List<Object?> || next is! String?) throw _form(status);
      try {
        all.addAll(page.map(read));
      } on Refusal {
        throw _form(status);
      }
      // As many as the desktop app takes, so no answer is asked for
      // without end.
      if (++pages == _maxPages && next != null && next.isNotEmpty) {
        throw RelayRefused(status, 'page');
      }
      token = next;
    } while (token != null && token.isNotEmpty);
    return all;
  }

  void _expect(int status, int wanted, Map<String, Object?> body) {
    if (status == wanted) return;
    throw RelayRefused(status, body['reason'], switch (body['retryAfter']) {
      final int seconds => Duration(seconds: seconds),
      _ => null,
    });
  }
}
