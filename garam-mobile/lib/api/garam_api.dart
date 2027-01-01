/// garam's API as the person signed in, read for the screens. Nothing
/// read here is kept on the phone or written to a log.
library;

import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';

import '../host/bot_look.dart';
import 'gaps.dart';
import 'new_id.dart';

/// One call of the API, as `Account.callApi` answers it.
typedef ApiCall = Future<(int, Map<String, Object?>)> Function(
  String method,
  String path, [
  Object? body,
]);

/// No answer to read, so what was asked for may have been done.
class ApiUnanswered implements Exception {
  const ApiUnanswered();
}

/// An answer that refused. It carries no words of what was asked.
class ApiRefused implements Exception {
  const ApiRefused(this.status, [this.reason]);

  final int status;
  final String? reason;

  @override
  String toString() => 'ApiRefused($status)';
}

/// The body of an answer of [status] 2xx. What is thrown holds neither
/// the path nor anything of the answer, either of which may hold IDs
/// and words.
Future<Map<String, Object?>> ask(
  ApiCall call,
  String method,
  Uri path, [
  Object? body,
]) async {
  final int status;
  final Map<String, Object?> answer;
  try {
    (status, answer) = await call(method, '$path', body);
  } on Exception catch (error) {
    debugPrint('garam unanswered: ${error.runtimeType}');
    if (error is IOException || error is TimeoutException) {
      throw const ApiUnanswered();
    }
    throw const ApiRefused(0);
  }
  if (status >= 200 && status < 300) return answer;
  final reason = text(answer['reason']);
  // A server error that names no rule does not say that nothing was
  // done.
  if (status >= 500 && reason == null) throw const ApiUnanswered();
  throw ApiRefused(status, reason);
}

Uri apiPath(List<String> segments, [Map<String, String>? query]) => Uri(
  pathSegments: ['', 'v1', ...segments],
  queryParameters: query == null || query.isEmpty ? null : query,
);

String? text(Object? value) => switch (value) {
  final String text when text.isNotEmpty => text,
  _ => null,
};

DateTime? time(Object? value) => switch (value) {
  final String at => DateTime.tryParse(at)?.toLocal(),
  _ => null,
};

/// The objects of a list; what is not one is left out.
Iterable<Map<String, Object?>> objects(Object? value) => switch (value) {
  final List<Object?> list => list.whereType<Map<String, Object?>>(),
  _ => const [],
};

/// How each organization of an answer's `orgs` was read.
Gaps gapsOf(Object? orgs) {
  List<String> names(String state) => [
    for (final org in objects(orgs))
      if (org['state'] == state) ?text(org['name']),
  ];
  return Gaps(notYet: names('unavailable'), slow: names('slow'));
}

/// The reason garam refuses with while an organization's tasks are
/// being moved.
const tasksMoving = 'cowork.tasks_moving';

/// [gapsOf], with the organizations being moved told from those that
/// have no tasks yet. A list says `unavailable` of both, so each one's
/// own path is asked, for a task no one has.
Future<Gaps> readGaps(ApiCall call, Object? orgs) async {
  Future<bool> moving(String org) async {
    try {
      await ask(call, 'GET', apiPath(['orgs', org, 'tasks'], {'id': newId()}));
    } on ApiRefused catch (refused) {
      return refused.reason == tasksMoving;
    } on ApiUnanswered {
      return false;
    }
    return false;
  }

  final found = gapsOf(orgs);
  final unread = [
    for (final org in objects(orgs))
      if (org['state'] == 'unavailable') (text(org['org']), text(org['name'])),
  ];
  final busy = await Future.wait([
    for (final (org, _) in unread)
      org == null ? Future.value(false) : moving(org),
  ]);
  return Gaps(
    notYet: [
      for (final (i, (_, name)) in unread.indexed)
        if (!busy[i]) ?name,
    ],
    slow: found.slow,
    moving: [
      for (final (i, (_, name)) in unread.indexed)
        if (busy[i]) ?name,
    ],
  );
}

/// A bot's look as garam answers it, a part that is not known left out.
BotLook? lookOf(Object? value) {
  if (value is! Map) return null;
  return BotLook(
    BotColor.values.asNameMap()[value['color']] ?? BotColor.indigo,
    face: BotFace.values.asNameMap()[value['face']],
    head: BotHeadwear.values.asNameMap()[value['head']],
    tool: BotTool.values.asNameMap()[value['tool']],
  );
}

/// The bots on a cluster the signed-in person may chat with, less those
/// [listed] already: whoever may chat with a bot may give it work
/// (ADR-0481 decision 12). None where they cannot be read, which leaves
/// the others listed.
Future<List<Map<String, Object?>>> clusterBots(
  ApiCall call,
  String org,
  Iterable<Object?> listed,
) async {
  try {
    final body = await ask(call, 'GET', apiPath(['orgs', org, 'chat', 'bots']));
    final seen = listed.toSet();
    return [
      for (final bot in objects(body['bots']))
        if (seen.add(bot['grn'])) bot,
    ];
  } on Exception catch (error) {
    debugPrint('cluster bots unread: ${error.runtimeType}');
    return const [];
  }
}

/// The lists someone is watching, each read again as a whole: as many
/// pages as were asked for, and no more.
class Feeds<T> {
  Feeds(this._reader);

  /// A reader for one watcher, so that nothing read for one sign-in is
  /// held for the next.
  final Future<T> Function(int pages, int others) Function() _reader;

  final _live = <_Feed<T>>{};

  /// A list read by [reader] where it is not the usual one.
  Stream<T> watch([Future<T> Function(int pages, int others)? reader]) {
    final controller = StreamController<T>.broadcast();
    final feed = _Feed<T>(controller, reader ?? _reader());
    controller
      ..onListen = () {
        _live.add(feed);
        unawaited(feed.load());
      }
      ..onCancel = () {
        _live.remove(feed);
      };
    return controller.stream;
  }

  Future<void> refresh() => Future.wait([for (final f in _live) f.load()]);

  /// Reads one page further of the first list, or of the [other] one,
  /// where [has] says there is one.
  Future<void> more(bool Function(T) has, {bool other = false}) => Future.wait([
    for (final feed in _live)
      if (feed.last case final last? when !feed.loading && has(last))
        (feed..deeper(other)).load(),
  ]);
}

class _Feed<T> {
  _Feed(this._controller, this._read);

  final StreamController<T> _controller;
  final Future<T> Function(int pages, int others) _read;
  var _pages = 1;
  var _others = 0;
  var _asked = 0;
  var loading = false;
  T? last;

  void deeper(bool other) => other ? _others++ : _pages++;

  /// Only the answer of the latest read is told.
  Future<void> load() async {
    final asked = ++_asked;
    loading = true;
    try {
      final value = await _read(_pages, _others);
      if (asked == _asked && !_controller.isClosed) {
        _controller.add(last = value);
      }
    } on Exception catch (error) {
      if (asked == _asked && !_controller.isClosed) _controller.addError(error);
    } finally {
      if (asked == _asked) loading = false;
    }
  }
}
