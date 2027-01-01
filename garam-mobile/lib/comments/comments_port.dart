/// The comments a row of the Inbox points to, read and answered as they
/// are when the row is opened (ADR-0475 decision 9).
library;

import '../host/bot_look.dart';

/// Where comments are: on an organization's page, or on a task.
class CommentPlace {
  const CommentPlace({
    required this.org,
    required this.orgName,
    required this.id,
    this.comment,
    this.thread,
    this.task = false,
  });

  /// The organization's slug and name.
  final String org, orgName;

  /// The page's ID, or the task's.
  final String id;

  /// The comment the row is of; null where all of a task's are read.
  final String? comment;

  /// The page's conversation it is in, where the row names it.
  final String? thread;
  final bool task;
}

class Said {
  const Said({
    required this.id,
    required this.name,
    required this.at,
    required this.body,
    this.bot = false,
    this.look,
    this.outside = false,
    this.unreadable = false,
    this.mine = false,
  });

  final String id;

  /// Whether the person wrote it.
  final bool mine;

  /// Empty where neither a nickname nor a name is kept.
  final String name;
  final DateTime at;

  /// Markdown, as its writer wrote it.
  final String body;
  final bool bot;
  final BotLook? look;

  /// Whether words of outside the organization are in it.
  final bool outside;

  /// Whether it does not open.
  final bool unreadable;
}

/// A person or a bot a comment can call.
class Mentionable {
  const Mentionable(this.ref, this.name, {this.bot = false, this.look});

  /// What names them in a mention.
  final String ref;
  final String name;
  final bool bot;
  final BotLook? look;
}

/// Why no words are drawn where the place itself was read.
enum NoComment {
  /// Deleted, or no longer the person's to read.
  gone,

  /// Older than what a page answers at once.
  older,
}

class CommentTalk {
  const CommentTalk({
    this.title = '',
    this.said = const [],
    this.mayReply = false,
    this.resolved = false,
    this.thread,
    this.none,
  });

  /// The page's title; empty for a task, which the row names.
  final String title;

  /// The first first.
  final List<Said> said;

  /// Whether the person's rights reach a comment here.
  final bool mayReply;

  /// A resolved conversation takes no reply.
  final bool resolved;

  /// The page's conversation a reply goes to.
  final String? thread;
  final NoComment? none;
}

/// No answer came, so the reply may have been written.
class ReplyUnsure implements Exception {
  const ReplyUnsure();
}

/// The reply was not written.
class ReplyRefused implements Exception {
  const ReplyRefused();

  @override
  String toString() => 'ReplyRefused';
}

abstract interface class CommentsPort {
  /// Throws `CoworkRefused` where the place cannot be read.
  Future<CommentTalk> read(CommentPlace place);

  /// Sends once. A task takes [id], and answers the same comment to the
  /// same ID again; a page takes none. It answers the names of those
  /// it calls who may not read the page, and so were not told.
  Future<List<String>> reply(
    CommentPlace place,
    CommentTalk talk,
    String body, {
    required String id,
  });

  /// Changes the words of a comment on a task. Throws as [reply] does.
  Future<void> change(CommentPlace place, String comment, String body);

  /// Deletes a comment on a task. Throws as [reply] does.
  Future<void> delete(CommentPlace place, String comment);

  /// Whom a reply on a page can call, the person themself not among
  /// them. None where that cannot be read. A task names its own.
  Future<List<Mentionable>> mentionable(CommentPlace place);
}
