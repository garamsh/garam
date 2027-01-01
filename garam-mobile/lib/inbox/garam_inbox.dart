/// The Inbox read from garam's API.
library;

import 'dart:async';

import 'package:flutter/foundation.dart';

import '../api/garam_api.dart';
import '../api/gaps.dart';
import '../host/bot_look.dart';
import 'inbox_port.dart';
import 'mail_marks.dart';

/// How many things a page of the Inbox holds: about two screens.
const inboxPageSize = 20;

/// The start of the identifier of an organization mail's row.
const _mailRow = 'pc:orgmail:';

/// How many pages of the organizations' mail one list reads at most.
const _mailPages = 5;

class GaramInbox implements InboxPort {
  GaramInbox(
    this._call, {
    this.marks = const MailMarks(),
    this.now = DateTime.now,
  });

  final ApiCall _call;
  final MailMarks marks;
  final DateTime Function() now;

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
    final (mail, kept) = _split(ids);
    try {
      if (mail.isNotEmpty) {
        await marks.mark(mail, {'read': true});
        unawaited(_feeds.refresh());
      }
      if (kept.isNotEmpty) {
        await ask(_call, 'POST', apiPath(['me', 'inbox']), {
          'ids': kept.take(100).toList(),
          'read': true,
        });
      }
    } on Exception catch (error) {
      debugPrint('not marked read: ${error.runtimeType}');
    }
  }

  @override
  Future<void> putOff(List<String> ids, DateTime? until) =>
      _mark(ids, {'later': until?.toUtc().toIso8601String() ?? ''});

  /// What is put away is read too, so that nothing unread is hidden.
  @override
  Future<void> finish(List<String> ids) =>
      _mark(ids, {'done': true, 'read': true});

  @override
  Future<void> markUnread(List<String> ids) => _mark(ids, {'read': false});

  @override
  Future<bool> owns(String org) async {
    try {
      String? token;
      do {
        final body = await ask(
          _call,
          'GET',
          apiPath(['orgs'], {'pageToken': ?token}),
        );
        for (final one in objects(body['organizations'])) {
          if (text(one['grn'])?.split('/').last == org) {
            return one['role'] == 'owner';
          }
        }
        token = text(body['nextPageToken']);
      } while (token != null);
    } on Exception catch (error) {
      debugPrint('role unread: ${error.runtimeType}');
    }
    return false;
  }

  /// The rows of mail, which garam is never sent, and the rest.
  static (List<String>, List<String>) _split(List<String> ids) => (
    [
      for (final id in ids)
        if (id.startsWith(_mailRow)) id,
    ],
    [
      for (final id in ids)
        if (!id.startsWith(_mailRow)) id,
    ],
  );

  /// garam takes 100 rows at a time.
  Future<void> _mark(List<String> ids, Map<String, Object> mark) async {
    final (mail, kept) = _split(ids);
    try {
      if (mail.isNotEmpty) await marks.mark(mail, mark);
      for (var at = 0; at < kept.length; at += 100) {
        await ask(_call, 'POST', apiPath(['me', 'inbox']), {
          'ids': kept.skip(at).take(100).toList(),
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

  /// The rows of the organizations' mail of the last year, and whether
  /// some of it could not be read. A garam without the list has none.
  Future<({List<InboxRow> rows, bool unread})> _mail(String? org) async {
    final today = now();
    final since = DateTime(today.year - 1, today.month, today.day);
    final found = <Map<String, Object?>>[];
    var unread = false;
    try {
      String? token;
      for (var page = 0; page < _mailPages; page++) {
        final body = await ask(
          _call,
          'GET',
          apiPath(
            ['me', 'org-mail'],
            {'org': ?org, 'pageSize': '100', 'pageToken': ?token},
          ),
        );
        unread |=
            objects(body['orgs']).any(
              (one) =>
                  (org == null || one['org'] == org) && one['state'] != 'read',
            ) ||
            !const [null, 'read'].contains(body['outsideOrgs']);
        final mail = objects(body['mail']);
        found.addAll(mail);
        token = text(body['nextPageToken']);
        final older = mail.any(
          (one) => time(one['sentAt'])?.isBefore(since) ?? false,
        );
        if (token == null || older) break;
      }
      final marked = await marks.read();
      return (
        rows: [
          for (final one in found)
            // A garam that does not read `org` answers for every one.
            if (org == null || one['org'] == org)
              if (_mailOf(one, marked) case final row?
                  when !row.at.isBefore(since))
                row,
        ],
        unread: unread,
      );
    } on ApiRefused catch (refused) {
      return (rows: const <InboxRow>[], unread: refused.status != 404);
    } catch (error) {
      debugPrint('org mail unread: ${error.runtimeType}');
      return (rows: const <InboxRow>[], unread: true);
    }
  }

  static InboxRow? _mailOf(
    Map<String, Object?> one,
    Map<String, MailMark> marked,
  ) {
    final mail = text(one['id']);
    final org = text(one['org']);
    final at = time(one['sentAt']);
    if (mail == null || org == null || at == null) return null;
    final id = '$_mailRow$mail';
    final mark = marked[id] ?? const MailMark();
    final subject = text(one['subject']) ?? '';
    return InboxRow(
      id: id,
      link: id,
      at: at,
      what: InboxWhat.mail,
      title: subject,
      from: InboxSender('orgmail:$org', text(one['senderName']) ?? ''),
      org: org,
      orgName: text(one['orgName']) ?? org,
      read: mark.read,
      settled: mark.done,
      later: mark.later,
      mail: OrgMail(subject: subject, body: text(one['body']) ?? ''),
    );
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
    final mailing = _mail(org);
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
          return const InboxList(counted: false, gaps: Gaps(allMoving: true));
        }
        if (refused.status != 404) rethrow;
        return const InboxList(counted: false, gaps: Gaps(absent: true));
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
    final mail = await mailing;
    final listed = [for (final row in rows) ?_row(row, bots)];
    // Mail older than what is read so far waits for its page.
    final oldest = token == null || listed.isEmpty
        ? null
        : listed.map((row) => row.at).reduce((a, b) => a.isBefore(b) ? a : b);
    return InboxList(
      mailUnread: mail.unread,
      rows: [
        ...listed,
        for (final row in mail.rows)
          if (oldest == null || !row.at.isBefore(oldest)) row,
      ],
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
          deleted: from['deleted'] == true,
        ),
        _ => null,
      },
      org: text(row['org']),
      orgName: text(row['orgName']) ?? text(row['org']),
      turn: row['turn'] == 'yours' && !ended,
      read: row['read'] == true,
      // One that ended before it was seen stays until it is read.
      settled: row['done'] == true || (ended && row['read'] == true),
      ended: ended,
      asks: asked is Map && !ended,
      question: asked is Map && !ended ? text(asked['question']) : null,
      card: switch (row['of']) {
        {'type': 'card', 'id': final Object? id} => text(id),
        _ => null,
      },
      commentThread: switch (row['of']) {
        {'thread': final Object? thread} => text(thread),
        _ => null,
      },
      later: time(row['later']),
      company: switch (row['of']) {
        {'company': 'export_asked'} => CompanyChange.exportAsked,
        {'company': 'export_downloaded'} => CompanyChange.exportDownloaded,
        {'company': 'export_failed'} => CompanyChange.exportFailed,
        _ => CompanyChange.other,
      },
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
