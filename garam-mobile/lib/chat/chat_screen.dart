import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../auth/lock_gate.dart';
import '../devices/list_differs.dart';
import '../design/notice.dart';
import '../devices/sheet.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'chat_header.dart';
import 'composer.dart';
import 'conversation.dart';
import 'steps_sheet.dart';
import 'stop_sheet.dart';

/// One chat: whom it is with, what was said, and where to write.
class ChatScreen extends StatefulWidget {
  const ChatScreen({
    super.key,
    required this.host,
    required this.chatId,
    required this.now,
    required this.onOpenSend,
    required this.onHome,
    this.onOpenCard,
    this.drafts,
    this.onRelink,
  });

  /// The PC the chat is on, or what reads an organization's chat.
  final ChatPort host;
  final String chatId;
  final DateTime Function() now;

  /// Opens the screen that allows the send of the card.
  final void Function(String cardId) onOpenSend;

  /// Goes back to Home, where what waits is listed.
  final VoidCallback onHome;

  /// Words written and not sent, by chat, so that they are there again
  /// on coming back. Held by the caller no longer than the session.
  final Map<String, String>? drafts;

  /// Opens a card of the chat shown, null where this build reads none.
  final void Function(Chat chat, CardLine card)? onOpenCard;

  /// Joins the account's list, where this phone is in another.
  final VoidCallback? onRelink;

  @override
  State<ChatScreen> createState() => _ChatScreenState();
}

class _ChatScreenState extends State<ChatScreen> {
  late final _chat = widget.host.watchChat(widget.chatId);
  final _composer = GlobalKey<ComposerState>();
  late final _home = switch (widget.host) {
    final HostPort host => host.watchHome(),
    _ => null,
  };

  @override
  Widget build(BuildContext context) => AnnotatedRegion<SystemUiOverlayStyle>(
    value: Theme.of(context).brightness == Brightness.dark
        ? SystemUiOverlayStyle.light
        : SystemUiOverlayStyle.dark,
    child: Scaffold(
      body: SafeArea(
        child: StreamBuilder<Home>(
          stream: _home,
          builder: (context, home) => StreamBuilder<Chat>(
            // What garam holds is not kept, nor read, behind the lock.
            stream: widget.host is! HostPort && LockShut.of(context)
                ? null
                : _chat,
            builder: (context, snapshot) {
              // Nothing stays of a chat the phone holds no more.
              final chat = switch (snapshot.connectionState) {
                ConnectionState.done || ConnectionState.none => null,
                _ => snapshot.data,
              };
              return Column(
                children: [
                  ChatHeader(chat),
                  Expanded(
                    child: chat == null
                        // A PC's chat is held by the phone; garam's is
                        // waited for.
                        ? widget.host is HostPort || LockShut.of(context)
                              ? const SizedBox.shrink()
                              : Notice(Words.of(context).loading)
                        : Conversation(
                            chat: chat,
                            now: widget.now,
                            onTakeBack: (id) =>
                                widget.host.takeBack(widget.chatId, id),
                            onSendAgain: (id) =>
                                widget.host.sendAgain(widget.chatId, id),
                            onEdit: (words) {
                              _composer.currentState?.put(words.text);
                              widget.host.takeBack(widget.chatId, words.id);
                            },
                            onStop: switch (widget.host) {
                              final StopsTurn host => (work) => unawaited(
                                stopTurn(
                                  context,
                                  botName: chat.botName,
                                  // A bot on a cluster has no workers of a
                                  // chat.
                                  hasWorkers: false,
                                  stop: () => host.stop(widget.chatId, work),
                                ),
                              ),
                              _ => null,
                            },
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
                            onAllow: _allowing(chat, home.data),
                            onCard: switch (widget.onOpenCard) {
                              final open? => (card) => open(chat, card),
                              null => null,
                            },
                          ),
                  ),
                  home.data is OtherListHome
                      ? ListDiffers(onRelink: widget.onRelink, docked: true)
                      : _foot(chat),
                ],
              );
            },
          ),
        ),
      ),
    ),
  );

  /// The way to allow a send of this chat: its own screen where one
  /// send can be told, else Home. Null where this phone cannot allow
  /// it: the PC cannot be reached, or takes the answer on itself alone.
  VoidCallback? _allowing(Chat chat, Home? home) {
    if (!chat.pcOn) return null;
    final sends = [
      if (home is HostHome)
        for (final pc in home.pcs)
          for (final entry in pc.entries)
            if (entry.kind == EntryKind.send &&
                entry.chatId == widget.chatId &&
                entry.answered == null)
              entry,
    ];
    final here = sends.where((entry) => entry.here).toList();
    // None held says nothing: the list may not have come yet.
    if (sends.isNotEmpty && here.isEmpty) return null;
    return here.length == 1
        ? () => widget.onOpenSend(here.single.id)
        : widget.onHome;
  }

  /// One shape with a notice and without, so that the composer stays.
  static Widget _column(List<Widget> children) =>
      Column(mainAxisSize: MainAxisSize.min, children: children);

  Widget _foot(Chat? chat) {
    if (chat == null) return const SizedBox.shrink();
    if (chat.pcLost) return Notice(Words.of(context).pcLostHow);
    final composer = Composer(
      key: _composer,
      botName: chat.botName,
      draft: widget.drafts?[widget.chatId],
      onDraft: (words) => words.isEmpty
          ? widget.drafts?.remove(widget.chatId)
          : widget.drafts?[widget.chatId] = words,
      onSend: (text) => widget.host.send(widget.chatId, text),
    );
    final note = chat.note;
    if (note == null) return _column([composer]);
    final words = Words.of(context);
    final said = Notice(switch (note) {
      ChatNote.unreached => words.orgChatUnreached,
      ChatNote.refused => words.orgChatRefused,
      ChatNote.gone => words.orgChatGone,
      ChatNote.notAllowed => words.orgChatNotAllowed,
      ChatNote.stopFailed => words.orgStopFailed,
      ChatNote.botStopped => words.orgBotStopped,
      ChatNote.botStarting => words.orgBotStarting,
      ChatNote.botSetupFailed => words.orgBotSetupFailed,
      ChatNote.botNotResponding => words.orgBotNotResponding,
      ChatNote.placeOffline => words.orgBotPlaceOffline,
      ChatNote.noReport => words.orgBotNoReport,
    });
    return note.closes ? said : _column([said, composer]);
  }
}
