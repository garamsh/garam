import 'package:flutter/material.dart';

import '../design/bot_avatar.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'space_mark.dart';

/// Back, the bot, and where it is: its space, or that its PC is off.
class ChatHeader extends StatelessWidget {
  const ChatHeader(this.chat, {super.key});

  /// Null until the port has answered; back works all the same.
  final Chat? chat;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final chat = this.chat;
    final back = Theme.of(context).platform == TargetPlatform.iOS
        ? LineIcon.chevronBack
        : LineIcon.arrowBack;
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
            Semantics(
              container: true,
              button: true,
              label: words.back,
              child: InkResponse(
                onTap: () => Navigator.of(context).maybePop(),
                child: SizedBox.square(
                  dimension: ChatHeaderMeasures.button,
                  child: Center(
                    child: Line(
                      back,
                      size: ChatHeaderMeasures.icon,
                      color: palette.foreground,
                    ),
                  ),
                ),
              ),
            ),
            if (chat != null) ...[
              BotAvatar(
                look: chat.look,
                state: chat.pcOn ? chat.state : BotState.off,
                size: ChatHeaderMeasures.face,
              ),
              const SizedBox(width: ChatHeaderMeasures.faceGap),
              Expanded(child: _Names(chat)),
            ],
          ],
        ),
      ),
    );
  }
}

class _Names extends StatelessWidget {
  const _Names(this.chat);

  final Chat chat;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = ChatHeaderMeasures.second.style(palette.mutedForeground);
    final (mark, second) = chat.pcOn
        ? (
            SpaceMark(chat.space),
            switch (chat.space) {
              Personal() => words.personalSpace,
              Organization(:final name) => name,
            },
          )
        : (
            Line(
              LineIcon.computer,
              size: ChatHeaderMeasures.pcIcon,
              color: palette.mutedForeground,
            ),
            words.pcOff(chat.pc),
          );
    final state = switch (chat.state) {
      _ when !chat.pcOn => null,
      BotState.idle => words.botIdle,
      BotState.working => words.botWorking,
      BotState.off => words.botOff,
    };
    return Semantics(
      header: true,
      excludeSemantics: true,
      label: [chat.botName, second, ?state].join(', '),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            chat.botName,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: ChatHeaderMeasures.name.style(palette.foreground),
          ),
          ConstrainedBox(
            constraints: const BoxConstraints(
              minHeight: ChatHeaderMeasures.secondLine,
            ),
            child: Row(
              children: [
                mark,
                const SizedBox(width: ChatHeaderMeasures.pcGap),
                Flexible(
                  child: Text(
                    second,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: muted,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
