/// What the phone asks of garam about the account's list of devices
/// (specs/remote-devices, the routes of `/v1/me/remote`). garam only
/// carries what the devices signed: nothing here is taken on its word.
library;

import 'dart:io';

import 'package:garam_remote/garam_remote.dart';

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
  String? listId,
  String? listHash,
  int sequence,
});

/// garam answered other than the request asks for.
class RelayRefused implements Exception {
  const RelayRefused(this.status, [this.reason]);

  final int status;
  final Object? reason;

  @override
  String toString() => 'RelayRefused($status, $reason)';
}

class Relay {
  const Relay(this._call);

  final ApiCall _call;

  static const _root = '/v1/me/remote';

  /// Null where the deployment has not turned remote devices on.
  Future<RelayState?> state() async {
    final (status, body) = await _call('GET', _root);
    if (status == HttpStatus.notFound) return null;
    _expect(status, HttpStatus.ok, body);
    final list = body['list'];
    final listed = list is Map<String, Object?> ? list : null;
    return (
      account: body['account']! as String,
      session: body['session']! as String,
      listId: listed?['id'] as String?,
      listHash: listed?['hash'] as String?,
      sequence: listed?['sequence'] as int? ?? 0,
    );
  }

  /// The entries of [list] after the sequence [after], the first first.
  Future<List<Signed>> entries(String list, {required int after}) =>
      _pages('$_root/lists/$list/entries?after=$after', 'entries', Signed.of);

  /// Says that the caller's session is the device [device].
  Future<void> claim(Hash device, Signed claim) async {
    final (status, body) = await _call(
      'PUT',
      '$_root/devices/${device.text}/session',
      claim.json,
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
    do {
      final (status, body) = await _call(
        'GET',
        '${first.replace(queryParameters: {...first.queryParameters, 'pageToken': ?token})}',
      );
      _expect(status, HttpStatus.ok, body);
      all.addAll((body[member]! as List<Object?>).map(read));
      final next = body['nextPageToken'] as String?;
      // A token given again would be asked for without end.
      if (next == token && next != null) throw RelayRefused(status, 'page');
      token = next;
    } while (token != null && token.isNotEmpty);
    return all;
  }

  void _expect(int status, int wanted, Map<String, Object?> body) {
    if (status != wanted) throw RelayRefused(status, body['reason']);
  }
}
