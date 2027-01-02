/// One of the chats a bot with several has (ADR-0505 decision 24).
library;

/// What stands in front of a chat's name.
enum ChatMark {
  none,

  /// A turn of it runs.
  working,

  /// It waits for the owner's answer.
  yours,
}

final class BotChat {
  const BotChat({
    required this.id,
    required this.name,
    required this.line,
    required this.at,
    this.mark = ChatMark.none,
  });

  final String id;
  final String name;

  /// What it was last about.
  final String line;
  final DateTime at;
  final ChatMark mark;
}

/// What the chat list shows of a bot that has two or more chats: how many,
/// and the one to name.
final class SeveralChats {
  const SeveralChats({
    required this.count,
    required this.name,
    this.mark = ChatMark.none,
  });

  final int count;
  final String name;
  final ChatMark mark;
}
