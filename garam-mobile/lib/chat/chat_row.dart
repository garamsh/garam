import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../design/bot_avatar.dart';
import '../design/icons.dart';
import '../design/theme.dart';
import '../design/type.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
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
  const ChatRow(this.chat, {super.key, required this.now});

  final ChatSummary chat;
  final DateTime Function() now;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final time = chatTime(chat.at, now(), words);
    final question = chat.latest is OpenQuestion;
    final space = switch (chat.space) {
      Personal() => words.personalSpace,
      Organization(:final name) => name,
    };
    final state = switch (chat.state) {
      BotState.idle => words.botIdle,
      BotState.working => words.botWorking,
      BotState.off => words.botOff,
    };
    return Semantics(
      container: true,
      excludeSemantics: true,
      label: [
        chat.botName,
        space,
        state,
        time,
        if (question) words.questionWaiting,
        chat.latest.text,
      ].join(', '),
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 70),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: Row(
            children: [
              BotAvatar(look: chat.look, state: chat.state, size: 48),
              const SizedBox(width: 14),
              Expanded(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    ConstrainedBox(
                      constraints: const BoxConstraints(minHeight: 24),
                      child: Row(
                        children: [
                          Expanded(
                            child: Text(
                              chat.botName,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: textStyle(
                                size: 16.5,
                                weight: 600,
                                color: palette.foreground,
                              ),
                            ),
                          ),
                          const SizedBox(width: 10),
                          Text(time, style: textStyle(size: 13, color: muted)),
                        ],
                      ),
                    ),
                    ConstrainedBox(
                      constraints: const BoxConstraints(minHeight: 23),
                      child: Row(
                        children: [
                          SpaceMark(chat.space),
                          const SizedBox(width: 7),
                          if (question) ...[
                            Line(
                              LineIcon.question,
                              size: 17,
                              color: palette.warn,
                            ),
                            const SizedBox(width: 5),
                          ],
                          Expanded(
                            child: Text(
                              chat.latest.text,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: textStyle(
                                size: 14.5,
                                color: question ? palette.foreground : muted,
                              ),
                            ),
                          ),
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
    );
  }
}
