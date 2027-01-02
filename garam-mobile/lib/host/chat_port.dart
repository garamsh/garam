/// What one open chat reads and does, whoever the bot is with: a bot of
/// the owner's PC, or one an organization placed on a cluster.
library;

import 'chat.dart';

abstract interface class ChatPort {
  /// The chat [chatId], and again each time it changes, a reply being
  /// written included.
  Stream<Chat> watchChat(String chatId);

  /// Reads what was said before the chat's entries; the chat's stream
  /// shows how it goes.
  Future<void> loadOlder(String chatId);

  /// Reads the rest of an entry whose text was cut, likewise.
  Future<void> loadRest(String chatId, String entryId);

  /// The steps of the work [workId] of a chat that is being read, and
  /// again as they change.
  Stream<List<WorkStep>> watchSteps(String chatId, String workId);

  /// Takes the person's words for the chat. It completes once this
  /// phone holds them; the chat's stream shows how far they get.
  Future<void> send(String chatId, String text);

  /// Takes back words that were not received (ADR-0447 §5).
  Future<void> takeBack(String chatId, String wordsId);

  /// Sends again words that were not delivered.
  Future<void> sendAgain(String chatId, String wordsId);
}

/// A chat whose turn in hand can be stopped from here.
abstract interface class StopsTurn {
  /// Stops what the bot is doing for the chat; what waits behind it
  /// goes on. Where it could not be stopped the chat says so.
  Future<void> stop(String chatId);
}
