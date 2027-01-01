/// Messages between the people and bots of an organization, as
/// `sendDirectMessage` and the routes beside it answer them (ADR-0498).
library;

import '../api/gaps.dart';
import '../host/bot_look.dart';

/// The most bytes of UTF-8 one message takes.
const messageByteLimit = 32768;

/// A person or a bot a message can be written to, in one organization.
class Recipient {
  const Recipient({
    required this.org,
    required this.orgName,
    required this.id,
    required this.bot,
    this.name = '',
    this.look,
    this.teams = const [],
    this.mine = false,
  });

  final String org, orgName;

  /// Its address.
  final String id;
  final bool bot;
  final String name;
  final BotLook? look;

  /// The teams it is in, given only where another entry of the
  /// organization looks the same.
  final List<String> teams;

  /// Whether it is the person's own bot.
  final bool mine;
}

class RecipientPage {
  const RecipientPage({
    this.recipients = const [],
    this.organizations = 0,
    this.gaps = const Gaps(),
    this.next,
  });

  final List<Recipient> recipients;

  /// How many organizations the person is a member of.
  final int organizations;
  final Gaps gaps;

  /// Reads the next page; null at the end.
  final String? next;
}

class DirectMessage {
  const DirectMessage({
    required this.id,
    required this.from,
    required this.body,
    required this.at,
  });

  final String id;

  /// The sender's address.
  final String from;
  final String body;
  final DateTime at;
}

/// Whom a conversation is with.
class Counterpart {
  const Counterpart({
    required this.id,
    required this.bot,
    this.name = '',
    this.look,
    this.deleted = false,
  });

  final String id;
  final bool bot;

  /// Empty where there is none to show, as of a deleted account.
  final String name;
  final BotLook? look;
  final bool deleted;
}

/// A page of a conversation, the oldest of it first.
class Talk {
  const Talk({
    required this.messages,
    required this.other,
    required this.canSend,
    this.older,
  });

  final List<DirectMessage> messages;
  final Counterpart other;
  final bool canSend;

  /// Reads the page of older messages; null at the beginning.
  final String? older;
}

/// A conversation, or a page of it, was not read.
class MessagesUnread implements Exception {
  const MessagesUnread({this.gone = false});

  /// Whether there is no such conversation to read.
  final bool gone;
}

/// Why a message was not sent.
enum SendWhy {
  /// No answer came, so it may have been sent.
  unsure,

  /// The recipient cannot be written to now.
  unavailable,

  /// As many as an hour takes have been sent.
  limit,

  /// The ID was used for other words.
  reused,
  other,
}

class NotSent implements Exception {
  const NotSent(this.why);

  final SendWhy why;
}

/// Where the screens read and write messages.
abstract interface class MessagesPort {
  /// Whether this garam has messages; null where it could not be told.
  Future<bool?> reachable();

  /// Whom the person can write to whose name holds [query]. Throws
  /// [MessagesUnread].
  Future<RecipientPage> recipients(String query, {String? pageToken});

  /// The newest page of the conversation with [other], or the [older]
  /// one a page named. Throws [MessagesUnread].
  Future<Talk> talk(String org, String other, {String? older});

  /// Sends [body] to [to]. The same [requestId] sends it once. Throws
  /// [NotSent].
  Future<DirectMessage> send(
    String org, {
    required String to,
    required String requestId,
    required String body,
  });

  /// The person's own name, or null where it was not read.
  Future<String?> myName();
}
