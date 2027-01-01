/// The comments a row of the Inbox points to, read and answered as they
/// are when the row is opened (ADR-0475 decision 9).
library;

import '../host/bot_look.dart';

/// Where the comment of a row is: on an organization's page, or on a
/// task.
class CommentPlace {
  const CommentPlace({
    required this.org,
    required this.orgName,
    required this.id,
    required this.comment,
    this.thread,
    this.task = false,
  });

  /// The organization's slug and name.
  final String org, orgName;

  /// The page's ID, or the task's.
  final String id;

  /// The comment the row is of.
  final String comment;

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
  });

  final String id;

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

/// Why no words are drawn where the place itself was read.
enum NoComment {
  /// Deleted, or no longer the person's to read.
  gone,

  /// Older than what a page answers at once.
  older,
}

class Conversation {
  const Conversation({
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
  Future<Conversation> read(CommentPlace place);

  /// Sends once. A task takes [id], and answers the same comment to the
  /// same ID again; a page takes none.
  Future<void> reply(
    CommentPlace place,
    Conversation talk,
    String body, {
    required String id,
  });
}
