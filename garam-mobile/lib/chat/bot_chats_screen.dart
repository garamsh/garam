/// The chats of one bot that has several (ADR-0505 decision 24). A press
/// opens one; holding one opens its menu.
library;

import 'package:flutter/material.dart';

import '../design/back_arrow.dart';
import '../design/bot_avatar.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/bot_chat.dart';
import '../host/bot_look.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'chat_mark_view.dart';
import 'chat_menu.dart';
import 'chat_row.dart';
import 'space_mark.dart';

class BotChatsScreen extends StatelessWidget {
  const BotChatsScreen({
    super.key,
    required this.botName,
    required this.look,
    required this.state,
    required this.space,
    required this.chats,
    required this.now,
    required this.onOpen,
    required this.onMenu,
    this.onNew,
    this.archived = false,
    this.archivedCount = 0,
    this.onArchived,
  });

  final String botName;
  final BotLook look;
  final BotState state;
  final Space space;

  /// The newest first: the live ones, or the archived where [archived].
  final List<BotChat> chats;
  final DateTime Function() now;
  final void Function(String chatId) onOpen;
  final void Function(BotChat chat, ChatAction action) onMenu;

  /// Null where a chat cannot be begun here.
  final VoidCallback? onNew;
  final bool archived;

  /// How many are archived; the row that opens them stands where any are.
  final int archivedCount;
  final VoidCallback? onArchived;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    return Scaffold(
      body: SafeArea(
        child: Column(
          children: [
            _header(context, words),
            Expanded(
              child: ListView(
                padding: const EdgeInsets.only(
                  top: BotChatsMeasures.listTop,
                  bottom: ChatRowMeasures.listBottom,
                ),
                children: [
                  for (final chat in chats)
                    _Row(
                      chat,
                      key: ValueKey(chat.id),
                      time: chatTime(chat.at, now(), words),
                      onOpen: () => onOpen(chat.id),
                      onHold: () async {
                        final action = await chooseChatAction(
                          context,
                          chat,
                          archived: archived,
                        );
                        if (action != null) onMenu(chat, action);
                      },
                    ),
                  if (!archived && archivedCount > 0) _archivedRow(context),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _header(BuildContext context, Words words) {
    final palette = paletteOf(context);
    final second = switch (space) {
      Personal() => words.personalSpace,
      Organization(:final name) => name,
      SpaceNotKnown() => null,
    };
    return MediaQuery.withClampedTextScaling(
      maxScaleFactor: ChatHeaderMeasures.maxTextScale,
      child: Container(
        constraints: const BoxConstraints(
          minHeight: ChatHeaderMeasures.minHeight,
        ),
        padding: const EdgeInsets.only(
          left: ChatHeaderMeasures.start,
          right: ChatHeaderMeasures.end,
        ),
        decoration: BoxDecoration(
          border: Border(bottom: BorderSide(color: palette.border)),
        ),
        child: Row(
          children: [
            const BackArrow(),
            BotAvatar(look: look, state: state, size: ChatHeaderMeasures.face),
            const SizedBox(width: ChatHeaderMeasures.faceGap),
            Expanded(
              child: Semantics(
                header: true,
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      archived ? words.archivedChats : botName,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: ChatHeaderMeasures.name.style(palette.foreground),
                    ),
                    if (second != null)
                      Row(
                        spacing: ChatHeaderMeasures.pcGap,
                        children: [
                          SpaceMark(space),
                          Flexible(
                            child: Text(
                              second,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: ChatHeaderMeasures.second.style(
                                palette.mutedForeground,
                              ),
                            ),
                          ),
                        ],
                      ),
                  ],
                ),
              ),
            ),
            if (onNew != null && !archived)
              Semantics(
                container: true,
                button: true,
                label: words.newChat,
                child: InkResponse(
                  onTap: onNew,
                  child: SizedBox.square(
                    dimension: ChatHeaderMeasures.button,
                    child: Center(
                      child: Line(
                        LineIcon.plus,
                        size: ChatHeaderMeasures.icon,
                        color: palette.mutedForeground,
                      ),
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  Widget _archivedRow(BuildContext context) {
    final words = Words.of(context);
    final muted = paletteOf(context).mutedForeground;
    return Semantics(
      button: true,
      child: InkWell(
        onTap: onArchived,
        child: Container(
          constraints: const BoxConstraints(
            minHeight: BotChatsMeasures.archivedRow,
          ),
          padding: const EdgeInsets.only(
            left: BotChatsMeasures.start,
            right: ChatRowMeasures.side,
          ),
          child: Row(
            spacing: BotChatsMeasures.gap,
            children: [
              SizedBox(
                width: BotChatsMeasures.mark,
                child: Center(
                  child: Line(
                    LineIcon.archive,
                    size: BotChatsMeasures.icon,
                    color: muted,
                  ),
                ),
              ),
              Expanded(
                child: Text(
                  words.archivedCount(archivedCount),
                  style: BotChatsMeasures.archivedText.style(muted),
                ),
              ),
              Line(
                LineIcon.chevronForward,
                size: BotChatsMeasures.chevron,
                color: muted,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Row extends StatelessWidget {
  const _Row(
    this.chat, {
    super.key,
    required this.time,
    required this.onOpen,
    required this.onHold,
  });

  final BotChat chat;
  final String time;
  final VoidCallback onOpen;
  final VoidCallback onHold;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final mark = switch (chat.mark) {
      ChatMark.none => null,
      ChatMark.working => words.chatWorking,
      ChatMark.yours => words.chatYours,
    };
    return Semantics(
      container: true,
      button: true,
      onTap: onOpen,
      onLongPress: onHold,
      excludeSemantics: true,
      label: [chat.name, ?mark, time, chat.line].join(', '),
      child: InkWell(
        onTap: onOpen,
        onLongPress: onHold,
        child: Container(
          constraints: const BoxConstraints(minHeight: BotChatsMeasures.row),
          padding: const EdgeInsets.only(
            left: BotChatsMeasures.start,
            right: ChatRowMeasures.side,
          ),
          child: Row(
            spacing: BotChatsMeasures.gap,
            children: [
              SizedBox(
                width: BotChatsMeasures.mark,
                child: Center(child: ChatMarkView(chat.mark)),
              ),
              Expanded(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Row(
                      spacing: ChatRowMeasures.timeGap,
                      children: [
                        Expanded(
                          child: Text(
                            chat.name,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: ChatRowMeasures.name.style(
                              palette.foreground,
                            ),
                          ),
                        ),
                        Text(
                          time,
                          style: ChatRowMeasures.time.style(
                            palette.mutedForeground,
                          ),
                        ),
                      ],
                    ),
                    Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: Text(
                        chat.line,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: ChatRowMeasures.preview.style(
                          palette.mutedForeground,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
