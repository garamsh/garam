/// The chats with the bots an organization placed on a cluster, read
/// from garam as the person signed in (ADR-0303, ADR-0447 §8). garam
/// holds them; they are no part of what a PC and this phone tell each
/// other, and nothing of them is kept on the phone.
library;

import '../host/host_port.dart';

/// The rows of organizations' bots in the chat list.
final class OrgChatList {
  const OrgChatList(
    this.chats, {
    this.unread = const [],
    this.unreached = false,
  });

  /// The latest first, those never written to last.
  final List<ChatSummary> chats;

  /// The names of the organizations whose bots could not be read.
  final List<String> unread;

  /// Whether the person's organizations themselves could not be read.
  final bool unreached;
}

abstract interface class OrgChatsPort implements ChatPort, StopsTurn {
  /// The rows of every organization's bots, and again each time they
  /// change. Each organization is asked by itself.
  Stream<OrgChatList> watchChats();

  /// Reads the watched lists again.
  Future<void> refresh();
}
