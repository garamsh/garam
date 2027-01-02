/// One chat as the phone reads it (ADR-0447 §5, §8).
library;

import 'bot_look.dart';
import 'host_port.dart';

final class Chat {
  const Chat({
    required this.botName,
    required this.look,
    required this.state,
    required this.space,
    required this.pc,
    required this.pcOn,
    this.pcLost = false,
    required this.entries,
    this.older = More.none,
    this.note,
  });

  final String botName;
  final BotLook look;
  final BotState state;
  final Space space;

  /// The name of the PC the bot runs on.
  final String pc;
  final bool pcOn;

  /// Whether the phone has to be added to that PC again.
  final bool pcLost;

  /// The oldest first.
  final List<ChatEntry> entries;

  /// Whether the PC has what was said before [entries].
  final More older;

  /// What stands in the way of the chat, null where nothing does. Only
  /// an organization's chat has one.
  final ChatNote? note;
}

/// Why an organization's chat cannot be read or written, or its bot
/// does not answer.
enum ChatNote {
  /// The last read had no answer.
  unreached,

  /// The person may not read this chat any more, as one suspended in
  /// the organization.
  refused(closes: true),

  /// The bot is no longer there to be written to.
  gone(closes: true),

  /// The person may not chat with this bot.
  notAllowed(closes: true),

  /// The last press to stop the bot did not reach it.
  stopFailed,
  botStopped,
  botStarting,
  botSetupFailed,
  botNotResponding,
  placeOffline,
  noReport;

  const ChatNote({this.closes = false});

  /// Whether nothing can be written.
  final bool closes;

  /// Whether the bot cannot take a turn now.
  bool get botAway => index >= botStopped.index;
}

/// Whether there is more to read from the PC, and how reading it goes.
enum More { none, there, loading, failed }

sealed class ChatEntry {
  const ChatEntry(this.id);

  final String id;
}

/// Something was said here that is read on the PC alone.
final class StaysOnHost extends ChatEntry {
  const StaysOnHost(super.id);
}

/// An automation came due here and began the turn below it.
final class AutomationBegan extends ChatEntry {
  const AutomationBegan(super.id);
}

/// A question the bot put to the owner while it worked on the message
/// above (ADR-0432). Its words are the bot's, drawn as plain words.
final class CardLine extends ChatEntry {
  const CardLine(
    super.id, {
    required this.org,
    required this.bot,
    required this.card,
    required this.text,
    required this.waits,
  });

  /// The organization's slug, the bot's GRN and the card's ID.
  final String org, bot, card;
  final String text;

  /// Whether nobody answered it yet.
  final bool waits;
}

/// What the owner wrote.
final class OwnerWords extends ChatEntry {
  const OwnerWords(
    super.id,
    this.text, {
    this.delivery = Delivery.received,
    this.refusal,
    this.rest = More.none,
  });

  final String text;

  /// Whether [text] was cut and goes on.
  final More rest;
  final Delivery delivery;

  /// Set for [Delivery.refused].
  final WordsRefusal? refusal;
}

/// Why words will never be taken as they are.
enum WordsRefusal { tooLong, control, other }

/// How far the owner's words got (ADR-0447 §5).
enum Delivery {
  /// They were refused for what they hold.
  refused,

  /// This phone alone has them.
  sending,

  /// They are on their way to garam and cannot be taken back.
  posting,

  /// garam holds them for a PC that is off.
  held,

  /// The PC's receipt says it has them.
  received,

  /// Their time ran out.
  notDelivered,

  /// The PC's receipt says they were taken back.
  takenBack,
}

/// What the bot wrote, in Markdown.
final class BotReply extends ChatEntry {
  const BotReply(
    super.id,
    this.text, {
    required this.at,
    this.writing = false,
    this.rest = More.none,
    this.from = const [],
    this.failure,
  });

  final String text;

  /// Whether [text] was cut and goes on.
  final More rest;
  final DateTime at;

  /// More of it is still to come.
  final bool writing;

  /// The names of the services whose content the bot read, which their
  /// providers ask to have named wherever it is shown.
  final List<String> from;

  /// Why the bot's task failed, where [text] says nothing but that.
  final String? failure;
}

/// What the bot did for the words above it.
final class WorkLine extends ChatEntry {
  const WorkLine(
    super.id, {
    required this.work,
    required this.state,
    required this.steps,
    this.startedAt,
    this.endedAt,
  });

  /// Its ID at the PC.
  final String work;
  final WorkState state;

  /// How many steps it took so far.
  final int steps;
  final DateTime? startedAt;
  final DateTime? endedAt;
}

/// A send asked under the words above it waits to be allowed. It says
/// nothing of the send: not whom it is to or what it says.
final class SendLine extends ChatEntry {
  const SendLine(super.id);
}

enum WorkState {
  waiting,
  running,
  stopping,
  done,
  failed,
  stopped,

  /// A state this app does not know, of which it claims nothing.
  unknown;

  bool get inHand => this == waiting || this == running || this == stopping;
}

/// One step of a work, as the PC's own screen shows it.
final class WorkStep {
  const WorkStep({
    required this.id,
    required this.title,
    required this.state,
    this.nested = false,
    this.command,
    this.output,
    this.outputCut = false,
    this.exitCode,
    this.lasted,
  });

  final String id;
  final String title;
  final StepStatus state;

  /// Whether it was taken as a part of another step.
  final bool nested;
  final String? command;
  final String? output;

  /// Whether the PC has more of [output].
  final bool outputCut;
  final int? exitCode;

  /// How long it took, null until it ended.
  final Duration? lasted;
}

/// How a step stands. A state this app does not know is read as
/// [running].
enum StepStatus { running, done, failed, cancelled }
