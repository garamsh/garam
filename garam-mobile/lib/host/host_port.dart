/// What the app reads of the owner's PCs, the hosts of ADR-0447. Every
/// screen reaches their data through this one port.
library;

import 'bot_chat.dart';
import 'bot_look.dart';
import 'chat.dart';
import 'home.dart';

export 'chat.dart';
export 'home.dart';

abstract interface class HostPort {
  /// The chats of the owner's bots, the latest first, and again each time
  /// they change.
  Stream<ChatList> watchChats();

  /// The chat [chatId], and again each time it changes, a reply being
  /// written included.
  Stream<Chat> watchChat(String chatId);

  /// Reads what was said before the chat's entries. It works only while
  /// the PC is on; the chat's stream shows how it goes.
  Future<void> loadOlder(String chatId);

  /// Reads the rest of an entry whose text was cut, likewise.
  Future<void> loadRest(String chatId, String entryId);

  /// The steps of the work [workId] of a chat that is being read, and
  /// again as they change. Nothing comes before the PC has told them.
  Stream<List<WorkStep>> watchSteps(String chatId, String workId);

  /// Takes the owner's words for the chat. It completes once this phone
  /// holds them; the chat's stream shows how far they get.
  Future<void> send(String chatId, String text);

  /// Takes back words the PC has not received (ADR-0447 §5).
  Future<void> takeBack(String chatId, String wordsId);

  /// Sends again words that were not delivered.
  Future<void> sendAgain(String chatId, String wordsId);

  /// What waits and what is being done, and again each time it changes.
  Stream<Home> watchHome();

  /// Answers the card that showed [digest] with the button [pick]. It
  /// completes once this phone holds the answer.
  Future<void> answer(String cardId, String digest, String pick);

  /// Takes back an answer a PC that is off has not received.
  Future<void> takeBackAnswer(String cardId);

  /// Asks the PC for the whole of what a `send` card would send. It
  /// works only while the PC is on.
  Future<SendValue> openSend(String cardId);

  /// Approves or refuses what [value] showed. Nothing is held for later.
  ///
  /// Nothing is given where [stands] no longer holds once it is signed.
  /// [Refusal.unknown] says that the PC may have acted on it.
  Future<void> answerSend(
    SendValue value,
    SendButton button, {
    required bool Function() stands,
  });
}

sealed class ChatList {
  const ChatList();
}

/// No PC has been linked to this phone.
final class NoHost extends ChatList {
  const NoHost();
}

final class HostChats extends ChatList {
  const HostChats(this.chats);

  final List<ChatSummary> chats;
}

/// One row of the chat list (ADR-0447 §8).
final class ChatSummary {
  const ChatSummary({
    required this.id,
    required this.botName,
    required this.look,
    required this.state,
    required this.space,
    required this.latest,
    required this.at,
    this.chatName,
    this.several,
  });

  /// Set where the bot has two or more chats.
  final SeveralChats? several;
  final String id;
  final String botName;

  /// The chat's own name, where its bot has more than this one.
  final String? chatName;
  final BotLook look;
  final BotState state;
  final Space space;
  final Latest latest;
  final DateTime at;
}

enum BotState { idle, working, off }

/// The space a bot is shown under.
sealed class Space {
  const Space();
}

final class Personal extends Space {
  const Personal();
}

final class Organization extends Space {
  const Organization(this.name);

  final String name;
}

/// The PC does not say whose it is. Nothing marks it, so it is never shown
/// as the owner's own.
final class SpaceNotKnown extends Space {
  const SpaceNotKnown();
}

/// What a chat's row shows under the bot's name.
sealed class Latest {
  const Latest(this.text);

  final String text;
}

final class LatestMessage extends Latest {
  const LatestMessage(super.text);
}

/// A question of the bot that waits for the owner.
final class OpenQuestion extends Latest {
  const OpenQuestion(super.text);
}
