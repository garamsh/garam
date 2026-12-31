import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../devices/list_differs.dart';
import '../design/notice.dart';
import '../devices/sheet.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'chat_header.dart';
import 'composer.dart';
import 'conversation.dart';
import 'steps_sheet.dart';

/// One chat: whom it is with, what was said, and where to write.
class ChatScreen extends StatefulWidget {
  const ChatScreen({
    super.key,
    required this.host,
    required this.chatId,
    required this.now,
    this.onRelink,
  });

  final HostPort host;
  final String chatId;
  final DateTime Function() now;

  /// Joins the account's list, where this phone is in another.
  final VoidCallback? onRelink;

  @override
  State<ChatScreen> createState() => _ChatScreenState();
}

class _ChatScreenState extends State<ChatScreen> {
  late final _chat = widget.host.watchChat(widget.chatId);
  late final _home = widget.host.watchHome();

  @override
  Widget build(BuildContext context) => AnnotatedRegion<SystemUiOverlayStyle>(
    value: Theme.of(context).brightness == Brightness.dark
        ? SystemUiOverlayStyle.light
        : SystemUiOverlayStyle.dark,
    child: Scaffold(
      body: SafeArea(
        child: StreamBuilder<Chat>(
          stream: _chat,
          builder: (context, snapshot) {
            // Nothing stays of a chat the phone holds no more.
            final chat = snapshot.connectionState == ConnectionState.done
                ? null
                : snapshot.data;
            return Column(
              children: [
                ChatHeader(chat),
                Expanded(
                  child: chat == null
                      ? const SizedBox.shrink()
                      : Conversation(
                          chat: chat,
                          now: widget.now,
                          onTakeBack: (id) =>
                              widget.host.takeBack(widget.chatId, id),
                          onSendAgain: (id) =>
                              widget.host.sendAgain(widget.chatId, id),
                          onOlder: () => widget.host.loadOlder(widget.chatId),
                          onRest: (id) =>
                              widget.host.loadRest(widget.chatId, id),
                          onSteps: (work) => showSheet<void>(
                            context,
                            (_) => StepsSheet(
                              host: widget.host,
                              chatId: widget.chatId,
                              workId: work,
                            ),
                          ),
                        ),
                ),
                StreamBuilder<Home>(
                  stream: _home,
                  builder: (context, home) => home.data is OtherListHome
                      ? ListDiffers(onRelink: widget.onRelink, docked: true)
                      : _foot(chat),
                ),
              ],
            );
          },
        ),
      ),
    ),
  );

  Widget _foot(Chat? chat) {
    if (chat == null) return const SizedBox.shrink();
    if (chat.pcLost) return Notice(Words.of(context).pcLostHow);
    return Composer(
      botName: chat.botName,
      onSend: (text) => widget.host.send(widget.chatId, text),
    );
  }
}
