import 'package:flutter/material.dart';

import '../devices/list_differs.dart';
import '../design/notice.dart';
import '../design/screen_header.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'chat_row.dart';
import '../design/measures.dart';

class ChatListScreen extends StatelessWidget {
  const ChatListScreen({
    super.key,
    required this.chats,
    required this.now,
    required this.scroll,
    required this.onOpen,
    this.differs = false,
    this.onRelink,
    this.linkPrompt,
  });

  /// Null until the port has answered.
  final ChatList? chats;
  final DateTime Function() now;
  final ScrollController scroll;
  final void Function(String chatId) onOpen;

  /// The account's list is not this phone's.
  final bool differs;
  final VoidCallback? onRelink;

  /// The way to link a PC, shown where there is none.
  final Widget? linkPrompt;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ScreenHeader(words.titleChats),
        if (differs) ListDiffers(onRelink: onRelink),
        Expanded(
          child: switch (chats) {
            null => const SizedBox.shrink(),
            // Why there is no chat is said above.
            NoHost() when differs => const SizedBox.shrink(),
            NoHost() => switch (linkPrompt) {
              final prompt? => Center(
                child: SingleChildScrollView(child: prompt),
              ),
              null => Notice(words.noHost),
            },
            HostChats(chats: []) => Notice(words.noChats),
            HostChats(:final chats) => ListView.builder(
              controller: scroll,
              padding: EdgeInsets.only(
                bottom:
                    ChatRowMeasures.listBottom +
                    MediaQuery.paddingOf(context).bottom,
              ),
              itemCount: chats.length,
              itemBuilder: (context, index) => ChatRow(
                chats[index],
                key: ValueKey(chats[index].id),
                now: now,
                onOpen: () => onOpen(chats[index].id),
              ),
            ),
          },
        ),
      ],
    );
  }
}
