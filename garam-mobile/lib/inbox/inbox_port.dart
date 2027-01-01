/// The Inbox of the person signed in, as `listMyInbox` answers it
/// (ADR-0475 decision 9).
library;

import '../api/gaps.dart';
import '../host/bot_look.dart';
import '../seats/seats_port.dart';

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
  seat,
  unknown,
}

/// What was done with an organization's data. garam may name more than
/// this build knows, which are [other].
enum CompanyChange { exportAsked, exportDownloaded, exportFailed, other }

class InboxSender {
  const InboxSender(
    this.id,
    this.name, {
    this.bot = false,
    this.look,
    this.deleted = false,
  });

  final String id;
  final String name;
  final bool bot;
  final BotLook? look;

  /// Whether it is a person who deleted their account.
  final bool deleted;
}

/// The words of a mail an organization sent to every member (ADR-0282).
class OrgMail {
  const OrgMail({required this.subject, required this.body});

  final String subject, body;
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
    this.ended = false,
    this.asks = false,
    this.question,
    this.commentThread,
    this.later,
    this.seat,
    this.mail,
    this.card,
    this.company = CompanyChange.other,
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

  /// Put away, or ended and since read.
  final bool settled;

  /// Whether a question or a request of it ended. Unread, it is news.
  final bool ended;

  /// Whether a question or a request of it is open.
  final bool asks;

  /// The task's question that is open on it.
  final String? question;

  /// The page's conversation a comment's row is in, where garam names
  /// it.
  final String? commentThread;

  /// Until when the person put it off.
  final DateTime? later;

  /// Of a row the phone made for an organization's mail. Its [id] and
  /// [link] mean something to this phone alone.
  final OrgMail? mail;

  /// The bot's chat card a row asks with.
  final String? card;

  /// Of a row of [InboxWhat.company].
  final CompanyChange company;

  /// Of a line the phone made for a seat.
  final SeatWait? seat;

  /// [link] without its place, which the rows of one thing share.
  String get thing => link.split('#').first;
}

class InboxList {
  const InboxList({
    this.rows = const [],
    this.yours = 0,
    this.counted = true,
    this.gaps = const Gaps(),
    this.more = false,
    this.pages = 1,
    this.mailUnread = false,
  });

  final List<InboxRow> rows;

  /// How many things wait for the person, over the whole Inbox.
  final int yours;

  /// Whether garam's own count is in [yours]: false where its list was
  /// not read.
  final bool counted;
  final Gaps gaps;

  /// Whether there are pages not read yet, and how many were read.
  final bool more;
  final int pages;

  /// Whether the organizations' mail could not be read.
  final bool mailUnread;
}

/// Rows were not put off or away, or nobody can tell whether they were.
class InboxUnchanged implements Exception {
  const InboxUnchanged({this.moving = false});

  /// Whether the organization's tasks are being moved.
  final bool moving;
}

/// Where the screens read the Inbox from.
abstract interface class InboxPort {
  /// The first page, and what [more] and [refresh] read after it. A
  /// read that fails is an error of the stream. With [org], an
  /// organization's slug, only its rows and its numbers.
  Stream<InboxList> watch({String? org});

  Future<void> more();

  Future<void> refresh();

  /// Marks these rows read. One that cannot be marked stays unread.
  Future<void> markRead(List<String> ids);

  /// Puts these rows off until [until], or takes that back where null.
  /// This and the next two throw [InboxUnchanged].
  Future<void> putOff(List<String> ids, DateTime? until);

  /// Puts these rows away.
  Future<void> finish(List<String> ids);

  Future<void> markUnread(List<String> ids);

  /// Whether the person owns the organization [org], a slug. No where it
  /// cannot be read.
  Future<bool> owns(String org);
}
