import 'package:flutter/material.dart';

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
  });

  /// Null until the port has answered.
  final ChatList? chats;
  final DateTime Function() now;
  final ScrollController scroll;
  final void Function(String chatId) onOpen;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ScreenHeader(words.titleChats),
        Expanded(
          child: switch (chats) {
            null => const SizedBox.shrink(),
            NoHost() => Notice(words.noHost),
            HostChats(chats: []) => Notice(words.noChats),
            HostChats(:final chats) => ListView.builder(
              controller: scroll,
              padding: const EdgeInsets.only(
                bottom: ChatRowMeasures.listBottom,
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
