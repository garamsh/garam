import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../design/bot_avatar.dart';
import '../design/icons.dart';
import '../design/theme.dart';
import '../design/measures.dart';
import '../host/bot_chat.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'chat_mark_view.dart';
import 'reply.dart';
import 'space_mark.dart';

/// When a chat last changed: the time today, "Yesterday", else the date.
String chatTime(DateTime at, DateTime now, Words words) {
  final day = DateTime(at.year, at.month, at.day);
  if (day == DateTime(now.year, now.month, now.day)) {
    return DateFormat.Hm(words.localeName).format(at);
  }
  if (day == DateTime(now.year, now.month, now.day - 1)) return words.yesterday;
  return DateFormat.Md(words.localeName).format(at);
}

class ChatRow extends StatelessWidget {
  const ChatRow(
    this.chat, {
    super.key,
    required this.now,
    required this.onOpen,
  });

  final ChatSummary chat;
  final DateTime Function() now;
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final time = switch (chat.at) {
      final at? => chatTime(at, now(), words),
      null => null,
    };
    final several = chat.several;
    final question = several == null && chat.latest is OpenQuestion;
    final yours = question || several?.mark == ChatMark.yours;
    final line =
        several?.name ??
        switch (chat.latest) {
          LatestFailure(:final reason, :final text) =>
            botFailure(reason, words) ?? text,
          final latest => latest.text,
        };
    final count = several == null ? null : words.chatsCount(several.count);
    final space = switch (chat.space) {
      Personal() => words.personalSpace,
      Organization(:final name) => name,
      SpaceNotKnown() => null,
    };
    final state = switch (chat.state) {
      BotState.idle => words.botIdle,
      BotState.working => words.botWorking,
      BotState.off => words.botOff,
    };
    final name = switch (chat.chatName) {
      null => chat.botName,
      final own => '${chat.botName} · $own',
    };
    return Semantics(
      container: true,
      button: true,
      onTap: onOpen,
      excludeSemantics: true,
      label: [
        name,
        ?space,
        state,
        ?time,
        if (question) words.questionWaiting,
        if (several?.mark == ChatMark.yours) words.chatYours,
        line,
        ?count,
      ].join(', '),
      child: InkWell(
        onTap: onOpen,
        child: ConstrainedBox(
          constraints: const BoxConstraints(
            minHeight: ChatRowMeasures.minHeight,
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: ChatRowMeasures.side,
            ),
            child: Row(
              children: [
                BotAvatar(
                  look: chat.look,
                  state: chat.state,
                  size: ChatRowMeasures.face,
                ),
                const SizedBox(width: ChatRowMeasures.faceGap),
                Expanded(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      ConstrainedBox(
                        constraints: const BoxConstraints(
                          minHeight: ChatRowMeasures.nameLine,
                        ),
                        child: Row(
                          children: [
                            Expanded(
                              child: Text(
                                name,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: ChatRowMeasures.name.style(
                                  palette.foreground,
                                ),
                              ),
                            ),
                            if (time != null) ...[
                              const SizedBox(width: ChatRowMeasures.timeGap),
                              Text(
                                time,
                                style: ChatRowMeasures.time.style(muted),
                              ),
                            ],
                          ],
                        ),
                      ),
                      ConstrainedBox(
                        constraints: const BoxConstraints(
                          minHeight: ChatRowMeasures.previewLine,
                        ),
                        child: Row(
                          children: [
                            if (chat.space is! SpaceNotKnown) ...[
                              SpaceMark(chat.space),
                              const SizedBox(width: ChatRowMeasures.markGap),
                            ],
                            if (question) ...[
                              Line(
                                LineIcon.question,
                                size: ChatRowMeasures.questionIcon,
                                color: palette.warn,
                              ),
                              const SizedBox(
                                width: ChatRowMeasures.questionGap,
                              ),
                            ],
                            if (several != null &&
                                several.mark != ChatMark.none) ...[
                              ChatMarkView(
                                several.mark,
                                size: SeveralChatsMeasures.mark,
                              ),
                              const SizedBox(width: SeveralChatsMeasures.gap),
                            ],
                            Expanded(
                              child: Text(
                                line,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: ChatRowMeasures.preview.style(
                                  yours ? palette.foreground : muted,
                                ),
                              ),
                            ),
                            if (count != null) ...[
                              const SizedBox(width: ChatRowMeasures.timeGap),
                              Text(
                                count,
                                style: SeveralChatsMeasures.count.style(muted),
                              ),
                              Line(
                                LineIcon.chevronForward,
                                size: SeveralChatsMeasures.chevron,
                                color: muted,
                              ),
                            ],
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
