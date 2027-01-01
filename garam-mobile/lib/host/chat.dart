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

/// What the owner wrote.
final class OwnerWords extends ChatEntry {
  const OwnerWords(
    super.id,
    this.text, {
    this.delivery = Delivery.received,
    this.rest = More.none,
  });

  final String text;

  /// Whether [text] was cut and goes on.
  final More rest;
  final Delivery delivery;
}

/// How far the owner's words got (ADR-0447 §5).
enum Delivery {
  /// This phone alone has them.
  sending,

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
  });

  final String text;

  /// Whether [text] was cut and goes on.
  final More rest;
  final DateTime at;

  /// More of it is still to come.
  final bool writing;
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
