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
    required this.entries,
  });

  final String botName;
  final BotLook look;
  final BotState state;
  final Space space;

  /// The name of the PC the bot runs on.
  final String pc;
  final bool pcOn;

  /// The oldest first.
  final List<ChatEntry> entries;
}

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
  const OwnerWords(super.id, this.text, {this.delivery = Delivery.received});

  final String text;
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
  const BotReply(super.id, this.text, {required this.at, this.writing = false});

  final String text;
  final DateTime at;

  /// More of it is still to come.
  final bool writing;
}
