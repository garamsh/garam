/// Comments read from and written to garam's API.
library;

import '../api/garam_api.dart';
import '../cowork/cowork_port.dart' show CoworkRefused, CoworkWhy;
import 'comments_port.dart';
import 'mentions.dart';

/// How many of a page's latest comments its list answers.
const pageLatest = 200;

/// How many pages of a task's comments are read at most.
const taskCommentPages = 10;

class GaramComments implements CommentsPort {
  const GaramComments(this._call);

  final ApiCall _call;

  @override
  Future<CommentTalk> read(CommentPlace place) async {
    try {
      return place.task ? await _task(place) : await _page(place);
    } on ApiUnanswered {
      throw const CoworkRefused(CoworkWhy.offline);
    } on ApiRefused catch (refused) {
      throw CoworkRefused(switch (refused) {
        ApiRefused(status: 403, reason: 'service.off') => CoworkWhy.off,
        ApiRefused(status: 403 || 404) => CoworkWhy.gone,
        _ => CoworkWhy.failed,
      });
    }
  }

  @override
  Future<List<String>> reply(
    CommentPlace place,
    CommentTalk talk,
    String body, {
    required String id,
  }) async {
    final made = await _write(
      'POST',
      _comments(place),
      place.task
          ? {'id': id, 'body': body}
          : {'body': body, 'thread': ?talk.thread},
    );
    final unreached = made['unreached'];
    if (unreached is! List) return const [];
    final names = mentionNames(body);
    return [for (final ref in unreached) ?names[ref]];
  }

  @override
  Future<void> change(CommentPlace place, String comment, String body) =>
      _write('PATCH', _comment(place, comment), {'body': body});

  @override
  Future<void> delete(CommentPlace place, String comment) =>
      _write('DELETE', _comment(place, comment));

  Future<Map<String, Object?>> _write(
    String method,
    Uri path, [
    Map<String, Object?>? body,
  ]) async {
    try {
      return await ask(_call, method, path, body);
    } on ApiUnanswered {
      throw const ReplyUnsure();
    } on ApiRefused {
      throw const ReplyRefused();
    }
  }

  @override
  Future<List<Mentionable>> mentionable(CommentPlace place) async {
    try {
      final me = text((await ask(_call, 'GET', apiPath(['me'])))['grn']);
      if (me == null) return const [];
      final [members, bots] = await Future.wait([
        ask(_call, 'GET', apiPath(['orgs', place.org, 'members'])),
        ask(_call, 'GET', apiPath(['orgs', place.org, 'registered-bots'])),
      ]);
      final active = [
        for (final bot in objects(bots['bots']))
          if (bot['state'] == 'active') bot,
      ];
      final placed = await clusterBots(
        _call,
        place.org,
        active.map((b) => b['grn']),
      );
      return [
        for (final member in objects(members['items']))
          if (member['suspendedAt'] == null && member['userGrn'] != me)
            if ((text(member['userGrn']), text(member['nickname'])) case (
              final ref?,
              final name?,
            ))
              Mentionable(ref, name),
        for (final bot in [...active, ...placed])
          if ((text(bot['grn']), text(bot['name'])) case (
            final ref?,
            final name?,
          ))
            Mentionable(ref, name, bot: true, look: lookOf(bot['look'])),
      ];
    } on ApiUnanswered {
      return const [];
    } on ApiRefused {
      return const [];
    }
  }

  Uri _comment(CommentPlace place, String comment) =>
      _under(place, ['comments', comment]);

  Uri _comments(CommentPlace place, [Map<String, String>? query]) =>
      _under(place, ['comments'], query);

  Uri _under(
    CommentPlace place,
    List<String> rest, [
    Map<String, String>? query,
  ]) => apiPath([
    'orgs',
    place.org,
    if (place.task) ...[
      'tasks',
      place.id,
    ] else ...[
      'cowork',
      'nodes',
      place.id,
    ],
    ...rest,
  ], query);

  Future<CommentTalk> _page(CommentPlace place) async {
    final page = await ask(
      _call,
      'GET',
      apiPath(['orgs', place.org, 'cowork', 'pages', place.id]),
    );
    if (page['trashedAt'] != null) {
      throw const CoworkRefused(CoworkWhy.gone);
    }
    final title = text(page['title']) ?? '';
    final mayReply = switch (page['access']) {
      {'role': 'comment' || 'edit' || 'manage'} => true,
      _ => false,
    };
    var thread = place.thread;
    if (thread == null) {
      final latest = objects(
        (await ask(_call, 'GET', _comments(place)))['comments'],
      ).toList();
      final linked = latest
          .where((each) => each['id'] == place.comment)
          .firstOrNull;
      if (linked == null) {
        return CommentTalk(
          title: title,
          none: latest.length < pageLatest ? NoComment.gone : NoComment.older,
        );
      }
      thread = text(linked['thread']) ?? text(linked['id']);
    }
    final all = objects(
      (await ask(
        _call,
        'GET',
        _comments(place, {'thread': ?thread}),
      ))['comments'],
    ).toList();
    final said = [
      for (final each in all)
        if (each['deleted'] != true) ?_said(each, each),
    ];
    if (!said.any((each) => each.id == place.comment)) {
      return CommentTalk(title: title, none: NoComment.gone);
    }
    final resolved = all.any((each) => each['resolved'] != null);
    return CommentTalk(
      title: title,
      said: said,
      mayReply: mayReply && !resolved,
      resolved: resolved,
      thread: thread,
    );
  }

  /// Whoever reads a task is in it and may comment.
  Future<CommentTalk> _task(CommentPlace place) async {
    final said = <Said>[];
    final me = text((await ask(_call, 'GET', apiPath(['me'])))['grn']);
    String? token;
    var pages = 0;
    do {
      final body = await ask(
        _call,
        'GET',
        _comments(place, {'pageSize': '100', 'pageToken': ?token}),
      );
      for (final each in objects(body['comments'])) {
        if (each['by'] case final Map<String, Object?> by) {
          final mine = me != null && by['id'] == me;
          if (_said(each, by, mine: mine) case final one?) said.add(one);
        }
      }
      token = text(body['nextPageToken']);
    } while (token != null && ++pages < taskCommentPages);
    if (place.comment != null &&
        !said.any((each) => each.id == place.comment)) {
      return CommentTalk(
        none: token == null ? NoComment.gone : NoComment.older,
      );
    }
    return CommentTalk(said: said, mayReply: true);
  }

  static Said? _said(
    Map<String, Object?> comment,
    Map<String, Object?> writer, {
    bool mine = false,
  }) {
    final id = text(comment['id']);
    final at = time(comment['at']);
    if (id == null || at == null) return null;
    return Said(
      id: id,
      name: text(writer['name']) ?? '',
      at: at,
      body: text(comment['body']) ?? '',
      bot: writer['bot'] == true,
      look: lookOf(writer['look']),
      // Absent, from a garam of before, reads as true.
      outside: comment['outside'] != false,
      unreadable: comment['unreadable'] == true,
      mine: mine,
    );
  }
}
