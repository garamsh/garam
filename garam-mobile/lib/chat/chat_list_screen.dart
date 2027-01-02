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
    this.linkPrompt,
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

  /// The way to link a PC, shown where there is none.
  final Widget? linkPrompt;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final theirs = organizations?.chats ?? const <ChatSummary>[];
    final mine = switch (chats) {
      HostChats(:final chats) => chats,
      _ => const <ChatSummary>[],
    };
    // The PC's rows keep their places: garam's come under them, however
    // late, and only once the PC's are there.
    final rows = <(ChatSummary, bool)>[
      for (final chat in mine) (chat, false),
      if (chats != null)
        for (final chat in theirs) (chat, true),
    ];
    final unread = organizations?.unread ?? const <String>[];
    final gap = switch (organizations) {
      OrgChatList(unreached: true) => words.orgChatsUnreadAll,
      _ when unread.isNotEmpty => words.orgChatsUnread(unread.join(', ')),
      _ => null,
    };
    // What follows the rows: the way to link a PC where there is none,
    // and what was not read.
    final after = <Widget>[
      if (chats is NoHost && !differs) ?linkPrompt,
      if (gap != null) Notice(gap),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ScreenHeader(words.titleChats),
        if (differs) ListDiffers(onRelink: onRelink),
        Expanded(
          // What was not read ends the rows, and scrolls with them
          // however long its names are.
          child: rows.isNotEmpty
              ? ListView.builder(
                  controller: scroll,
                  padding: const EdgeInsets.only(
                    bottom: ChatRowMeasures.listBottom,
                  ),
                  itemCount: rows.length + after.length,
                  itemBuilder: (context, index) {
                    if (index >= rows.length) return after[index - rows.length];
                    final (chat, organization) = rows[index];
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
              : after.isNotEmpty
              ? Center(
                  child: SingleChildScrollView(child: Column(children: after)),
                )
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
