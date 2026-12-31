/// What waits for the owner and what the bots are doing, shaped as the
/// `view` word and its waiting entries of specs/remote-devices
/// (ADR-0447 §9).
library;

import 'bot_look.dart';
import 'host_port.dart';

sealed class Home {
  const Home();
}

/// No PC has been linked to this phone.
final class NoHomeHost extends Home {
  const NoHomeHost();
}

/// The account's list of devices is not the one this phone is in.
final class OtherListHome extends Home {
  const OtherListHome();
}

final class HostHome extends Home {
  const HostHome({
    this.pcs = const [],
    this.missing = const [],
    this.lost = const [],
  });

  final List<PcView> pcs;

  /// Sources that did not answer. While any is named, how many entries
  /// wait is not known.
  final List<String> missing;

  /// PCs that the phone has to be added to again.
  final List<String> lost;

  /// Null where [missing] or [lost] names one.
  int? get waiting => missing.isEmpty && lost.isEmpty
      ? pcs.fold<int>(0, (sum, pc) => sum + pc.entriesTotal)
      : null;
}

/// The latest view of one PC, with what this phone has said to it and
/// not yet had a receipt for.
final class PcView {
  const PcView(
    this.name, {
    required this.at,
    this.on = true,
    this.bots = const {},
    this.entries = const [],
    this.entriesTotal = 0,
    this.works = const [],
    this.worksTotal = 0,
    this.pending = const {},
  });

  final String name;
  final bool on;

  /// When the view was made; what a PC that is off shows is as of then.
  final DateTime at;

  /// By their ids.
  final Map<String, Bot> bots;

  /// The latest first. A view gives at most 50 of [entriesTotal].
  final List<Entry> entries;
  final int entriesTotal;

  /// The works in hand. A view gives at most 50 of [worksTotal].
  final List<Work> works;
  final int worksTotal;

  /// By the ids of the cards.
  final Map<String, PendingAnswer> pending;
}

final class Bot {
  const Bot(this.name, this.look, this.space, {this.state = BotState.idle});

  final String name;
  final BotLook look;
  final Space space;
  final BotState state;
}

enum EntryKind {
  choose,
  contact,
  send,
  task,
  comment,
  meeting,

  /// A kind with no button here: skill, connector, held, grant, or one
  /// not known.
  other,
}

/// One thing that waits for the owner.
final class Entry {
  const Entry(
    this.id, {
    required this.kind,
    required this.botId,
    required this.text,
    required this.at,
    this.chatId,
    this.title,
    this.buttons = const [],
    this.facts = const [],
    this.digest,
    this.here = true,
    this.answered,
  });

  final String id;
  final EntryKind kind;
  final String botId;
  final String? chatId;

  /// Where the bot gave one.
  final String? title;
  final String text;
  final List<CardButton> buttons;

  /// What the host says of it, and never the bot.
  final List<Fact> facts;

  /// Of what is shown, sent back with an answer so a card that changed
  /// meanwhile is not answered.
  final String? digest;
  final DateTime at;

  /// Whether this phone may answer it. False where the text is cut.
  final bool here;

  /// Set where it was answered on another device.
  final Answered? answered;
}

final class CardButton {
  const CardButton(this.pick, {this.title, this.note});

  /// Its place in the card, sent back as the answer.
  final String pick;
  final String? title;
  final String? note;

  String get label => title ?? pick;
}

final class Fact {
  const Fact(this.name, this.value, {this.of});

  final String name;
  final String value;

  /// The [CardButton.pick] it is of; null for the card as a whole.
  final String? of;
}

final class Answered {
  const Answered(this.said, {this.device});

  /// The button's words, or the words written.
  final String said;

  /// The name of the device that answered.
  final String? device;
}

/// An answer this phone holds and has no receipt for.
final class PendingAnswer {
  const PendingAnswer(this.pick, {required this.waiting});

  final String pick;

  /// Held for a PC that is off, and can still be taken back.
  final bool waiting;
}

/// What a bot is doing now.
final class Work {
  const Work(
    this.id, {
    required this.botId,
    this.chatId,
    this.name,
    this.done,
    this.total,
    this.startedAt,
  });

  final String id;
  final String botId;
  final String? chatId;

  /// As the bot named it.
  final String? name;

  /// The parts done and in all, where the work counts them.
  final int? done;
  final int? total;
  final DateTime? startedAt;
}

/// What a `send` card would send, whole, read for this one approval.
final class SendValue {
  const SendValue({
    required this.cardId,
    required this.digest,
    required this.value,
    required this.recipient,
    required this.recipientSpace,
    required this.text,
    required this.buttons,
    this.facts = const [],
  });

  final String cardId;
  final String digest;

  /// Spent by one answer, and good for two minutes.
  final String value;
  final String recipient;

  /// Where the message goes.
  final Space recipientSpace;
  final String text;
  final List<Fact> facts;

  /// The answers the host takes.
  final List<SendButton> buttons;
}

/// A viewer cannot allow a send for good (specs/remote-devices §10.6).
enum SendButton { allowOnce, rejectOnce }

/// The host did not do what was asked, for a reason the screens act on.
final class HostRefusal implements Exception {
  const HostRefusal(this.reason);

  final Refusal reason;

  @override
  String toString() => 'the host refused: ${reason.name}';
}

enum Refusal {
  /// Only the PC's own screen does this.
  answerOnHost,

  /// What was answered may have been done all the same.
  unknown,

  /// Every other reason of the spec.
  unavailable,
}
