import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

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
  });

  final HostPort host;
  final String chatId;
  final DateTime Function() now;

  @override
  State<ChatScreen> createState() => _ChatScreenState();
}

class _ChatScreenState extends State<ChatScreen> {
  late final _chat = widget.host.watchChat(widget.chatId);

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
                if (chat != null && chat.pcLost)
                  Notice(Words.of(context).pcLostHow)
                else if (chat != null)
                  Composer(
                    botName: chat.botName,
                    onSend: (text) => widget.host.send(widget.chatId, text),
                  ),
              ],
            );
          },
        ),
      ),
    ),
  );
}
