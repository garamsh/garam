import 'package:flutter/material.dart';

import '../devices/list_differs.dart';
import '../design/notice.dart';
import '../design/screen_header.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'chat_row.dart';
import 'org_chats_port.dart';
import '../design/measures.dart';

class ChatListScreen extends StatelessWidget {
  const ChatListScreen({
    super.key,
    required this.chats,
    required this.now,
    required this.scroll,
    required this.onOpen,
    this.organizations,
    this.onOpenOrganization,
    this.differs = false,
    this.onRelink,
  });

  /// Null until the port has answered.
  final ChatList? chats;
  final DateTime Function() now;
  final ScrollController scroll;
  final void Function(String chatId) onOpen;

  /// The bots of the person's organizations, null where there are none
  /// to read or they have not come.
  final OrgChatList? organizations;
  final void Function(String chatId)? onOpenOrganization;

  /// The account's list is not this phone's.
  final bool differs;
  final VoidCallback? onRelink;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final theirs = organizations?.chats ?? const <ChatSummary>[];
    final mine = switch (chats) {
      HostChats(:final chats) => chats,
      _ => const <ChatSummary>[],
    };
    // Each list is in its own order already, and they are joined by
    // time.
    final rows = <(ChatSummary, bool)>[for (final chat in mine) (chat, false)];
    for (final chat in theirs) {
      final at = chat.at;
      final before = at == null
          ? -1
          : rows.indexWhere((row) => row.$1.at?.isBefore(at) ?? true);
      rows.insert(before < 0 ? rows.length : before, (chat, true));
    }
    final unread = organizations?.unread ?? const <String>[];
    final gap = switch (organizations) {
      OrgChatList(unreached: true) => words.orgChatsUnreadAll,
      _ when unread.isNotEmpty => words.orgChatsUnread(unread.join(', ')),
      _ => null,
    };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ScreenHeader(words.titleChats),
        if (differs) ListDiffers(onRelink: onRelink),
        Expanded(
          // What was not read scrolls with the rows, however long its
          // names are.
          child: rows.isNotEmpty
              ? ListView.builder(
                  controller: scroll,
                  padding: const EdgeInsets.only(
                    bottom: ChatRowMeasures.listBottom,
                  ),
                  itemCount: rows.length + (gap == null ? 0 : 1),
                  itemBuilder: (context, index) {
                    if (gap != null && index == 0) return Notice(gap);
                    final (chat, organization) =
                        rows[gap == null ? index : index - 1];
                    return ChatRow(
                      chat,
                      key: ValueKey((organization, chat.id)),
                      now: now,
                      onOpen: () => organization
                          ? onOpenOrganization?.call(chat.id)
                          : onOpen(chat.id),
                    );
                  },
                )
              : gap != null
              ? SingleChildScrollView(child: Notice(gap))
              : switch (chats) {
                  null => const SizedBox.shrink(),
                  // Not said to be empty while garam is still asked.
                  _ when onOpenOrganization != null && organizations == null =>
                    Notice(words.loading),
                  // Why there is no chat is said above.
                  NoHost() when differs => const SizedBox.shrink(),
                  NoHost() => Notice(words.noHost),
                  HostChats() => Notice(words.noChats),
                },
        ),
      ],
    );
  }
}
