/// Comments read from and written to garam's API.
library;

import '../api/garam_api.dart';
import '../cowork/cowork_port.dart' show CoworkRefused, CoworkWhy;
import 'comments_port.dart';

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
  Future<void> reply(
    CommentPlace place,
    CommentTalk talk,
    String body, {
    required String id,
  }) async {
    try {
      await ask(
        _call,
        'POST',
        _comments(place),
        place.task
            ? {'id': id, 'body': body}
            : {'body': body, 'thread': ?talk.thread},
      );
    } on ApiUnanswered {
      throw const ReplyUnsure();
    } on ApiRefused {
      throw const ReplyRefused();
    }
  }

  Uri _comments(CommentPlace place, [Map<String, String>? query]) => apiPath([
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
    'comments',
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
          if (_said(each, by) case final one?) said.add(one);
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
    Map<String, Object?> writer,
  ) {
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
    );
  }
}
