/// The Inbox of the person signed in, as `listMyInbox` answers it
/// (ADR-0475 decision 9).
library;

import '../api/gaps.dart';
import '../host/bot_look.dart';

/// What came, in the words a line ends with. A row of a kind or a
/// subject this build does not know is [unknown]: its title is drawn
/// alone.
enum InboxWhat {
  assign,
  take,
  progress,
  wait,
  ask,
  answer,
  withdraw,
  sentBack,
  finish,
  reopen,
  unassign,
  comment,
  mention,
  reply,
  shared,
  gone,
  question,
  mail,
  permission,
  send,
  connector,
  company,
  notice,
  unknown,
}

class InboxSender {
  const InboxSender(this.id, this.name, {this.bot = false, this.look});

  final String id;
  final String name;
  final bool bot;
  final BotLook? look;
}

class InboxRow {
  const InboxRow({
    required this.id,
    required this.link,
    required this.at,
    required this.what,
    this.title = '',
    this.from,
    this.org,
    this.orgName,
    this.turn = false,
    this.read = false,
    this.settled = false,
    this.asks = false,
    this.question,
    this.commentThread,
    this.later,
  });

  final String id;

  /// What the row opens, with its place where it has one.
  final String link;
  final DateTime at;
  final InboxWhat what;

  /// Empty where what it links cannot be read.
  final String title;
  final InboxSender? from;

  /// The organization's slug and name; absent on a row of none.
  final String? org, orgName;

  /// Whether it waits for the person.
  final bool turn;
  final bool read;

  /// Put away, or ended.
  final bool settled;

  /// Whether a question or a request of it is open.
  final bool asks;

  /// The task's question that is open on it.
  final String? question;

  /// The page's conversation a comment's row is in, where garam names
  /// it.
  final String? commentThread;

  /// Until when the person put it off.
  final DateTime? later;

  /// [link] without its place, which the rows of one thing share.
  String get thing => link.split('#').first;
}

class InboxList {
  const InboxList({
    this.rows = const [],
    this.yours = 0,
    this.gaps = const Gaps(),
    this.more = false,
    this.pages = 1,
  });

  final List<InboxRow> rows;

  /// How many things wait for the person, over the whole Inbox.
  final int yours;
  final Gaps gaps;

  /// Whether there are pages not read yet, and how many were read.
  final bool more;
  final int pages;
}

/// Where the screens read the Inbox from.
abstract interface class InboxPort {
  /// The first page, and what [more] and [refresh] read after it. A
  /// read that fails is an error of the stream.
  Stream<InboxList> watch();

  Future<void> more();

  Future<void> refresh();

  /// Marks these rows read. One that cannot be marked stays unread.
  Future<void> markRead(List<String> ids);
}
