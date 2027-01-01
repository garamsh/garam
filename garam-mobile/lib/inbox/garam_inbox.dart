/// The Inbox read from garam's API.
library;

import 'dart:async';

import 'package:flutter/foundation.dart';

import '../api/garam_api.dart';
import '../api/gaps.dart';
import '../host/bot_look.dart';
import 'inbox_port.dart';

/// How many things a page of the Inbox holds: about two screens.
const inboxPageSize = 20;

class GaramInbox implements InboxPort {
  GaramInbox(this._call);

  final ApiCall _call;

  late final _feeds = Feeds<InboxList>(() {
    final looks = <String, Future<Map<String, BotLook>>>{};
    return (pages, _) => _read(pages, looks);
  });

  @override
  Stream<InboxList> watch({String? org}) {
    if (org == null) return _feeds.watch();
    final looks = <String, Future<Map<String, BotLook>>>{};
    return _feeds.watch((pages, _) => _read(pages, looks, org));
  }

  @override
  Future<void> more() => _feeds.more((list) => list.more);

  @override
  Future<void> refresh() => _feeds.refresh();

  @override
  Future<void> markRead(List<String> ids) async {
    if (ids.isEmpty) return;
    try {
      await ask(_call, 'POST', apiPath(['me', 'inbox']), {
        'ids': ids.take(100).toList(),
        'read': true,
      });
    } on Exception catch (error) {
      debugPrint('not marked read: ${error.runtimeType}');
    }
  }

  @override
  Future<void> putOff(List<String> ids, DateTime? until) =>
      _mark(ids, {'later': until?.toUtc().toIso8601String() ?? ''});

  @override
  Future<void> finish(List<String> ids) => _mark(ids, {'done': true});

  @override
  Future<void> markUnread(List<String> ids) => _mark(ids, {'read': false});

  /// garam takes 100 rows at a time.
  Future<void> _mark(List<String> ids, Map<String, Object> mark) async {
    try {
      for (var at = 0; at < ids.length; at += 100) {
        await ask(_call, 'POST', apiPath(['me', 'inbox']), {
          'ids': ids.skip(at).take(100).toList(),
          ...mark,
        });
      }
    } on ApiRefused catch (refused) {
      throw InboxUnchanged(moving: refused.reason == tasksMoving);
    } on ApiUnanswered {
      throw const InboxUnchanged();
    } finally {
      unawaited(_feeds.refresh());
    }
  }

  Future<InboxList> _read(
    int pages,
    Map<String, Future<Map<String, BotLook>>> looks, [
    String? org,
  ]) async {
    final rows = <Map<String, Object?>>[];
    var yours = 0;
    var gaps = const Gaps();
    var read = 0;
    String? token;
    do {
      final Map<String, Object?> body;
      try {
        body = await ask(
          _call,
          'GET',
          apiPath(
            ['me', 'inbox'],
            {'org': ?org, 'pageSize': '$inboxPageSize', 'pageToken': ?token},
          ),
        );
      } on ApiRefused catch (refused) {
        if (refused.reason == tasksMoving) {
          return const InboxList(gaps: Gaps(allMoving: true));
        }
        if (refused.status != 404) rethrow;
        return const InboxList(gaps: Gaps(absent: true));
      }
      // A garam that does not read `org` answers for every one.
      rows.addAll(
        objects(body['rows']).where((row) => org == null || row['org'] == org),
      );
      if (read == 0) {
        yours = switch (body['yours']) {
          final int count => count,
          _ => 0,
        };
        gaps = await readGaps(_call, body['orgs']);
      }
      token = text(body['nextPageToken']);
      read++;
    } while (token != null && read < pages);
    final bots = await _looks(rows, looks);
    return InboxList(
      rows: [for (final row in rows) ?_row(row, bots)],
      yours: yours,
      gaps: gaps,
      more: token != null,
      pages: read,
    );
  }

  /// A row names its sender without a look, which the organization's
  /// list of bots has. One that cannot be read leaves the bot plain.
  Future<Map<String, BotLook>> _looks(
    List<Map<String, Object?>> rows,
    Map<String, Future<Map<String, BotLook>>> held,
  ) async {
    final orgs = {
      for (final row in rows)
        if (row['from'] case {'bot': true}) ?text(row['org']),
    };
    Future<Map<String, BotLook>> read(String org) async {
      try {
        final body = await ask(
          _call,
          'GET',
          apiPath(['orgs', org, 'registered-bots']),
        );
        return {
          for (final bot in objects(body['bots']))
            ?text(bot['grn']): ?lookOf(bot['look']),
        };
      } on Exception catch (error) {
        debugPrint('looks unread: ${error.runtimeType}');
        held.remove(org)?.ignore();
        return const {};
      }
    }

    final each = await Future.wait([
      for (final org in orgs) held[org] ??= read(org),
    ]);
    return {for (final looks in each) ...looks};
  }

  static InboxRow? _row(Map<String, Object?> row, Map<String, BotLook> looks) {
    final id = text(row['id']);
    final link = text(row['link']);
    final at = time(row['at']);
    if (id == null || link == null || at == null) return null;
    final asked = row['ask'];
    final ended = row['outcome'] != null;
    return InboxRow(
      id: id,
      link: link,
      at: at,
      what: _what(row),
      title: row['preview'] == 'read' ? text(row['title']) ?? '' : '',
      from: switch (row['from']) {
        final Map<String, Object?> from => InboxSender(
          text(from['id']) ?? '',
          text(from['name']) ?? '',
          bot: from['bot'] == true,
          look: looks[from['id']],
        ),
        _ => null,
      },
      org: text(row['org']),
      orgName: text(row['orgName']) ?? text(row['org']),
      turn: row['turn'] == 'yours',
      read: row['read'] == true,
      settled: row['done'] == true || ended,
      asks: asked is Map && !ended,
      question: asked is Map && !ended ? text(asked['question']) : null,
      commentThread: switch (row['of']) {
        {'thread': final Object? thread} => text(thread),
        _ => null,
      },
      later: time(row['later']),
    );
  }

  static const _kinds = {
    'task',
    'question',
    'mail',
    'request',
    'event',
    'company',
  };

  static InboxWhat _what(Map<String, Object?> row) {
    final of = row['of'];
    if (!_kinds.contains(row['kind']) || of is! Map) return InboxWhat.unknown;
    return switch (of['type']) {
      'move' => switch (of['move']) {
        'return' => InboxWhat.sentBack,
        final String move =>
          InboxWhat.values.asNameMap()[move] ?? InboxWhat.unknown,
        _ => InboxWhat.unknown,
      },
      'comment' =>
        of['mentioned'] == true ? InboxWhat.mention : InboxWhat.comment,
      'event' => switch (of['event']) {
        'mentioned' => InboxWhat.mention,
        'replied' => InboxWhat.reply,
        'shared' => InboxWhat.shared,
        'gone' => InboxWhat.gone,
        _ => InboxWhat.unknown,
      },
      'question' || 'card' => InboxWhat.question,
      'mail' || 'email' => InboxWhat.mail,
      'request' => InboxWhat.permission,
      'email_send' => InboxWhat.send,
      'call' => InboxWhat.connector,
      'company' => InboxWhat.company,
      'email_notice' || 'connection_notice' => InboxWhat.notice,
      _ => InboxWhat.unknown,
    };
  }
}
