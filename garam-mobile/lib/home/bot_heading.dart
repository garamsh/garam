import 'package:flutter/material.dart';

import '../chat/chat_row.dart';
import '../chat/space_mark.dart';
import '../design/bot_avatar.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';

/// Which bot a card is from: its face, name, time and space.
class BotHeading extends StatelessWidget {
  const BotHeading(
    this.bot, {
    super.key,
    required this.at,
    required this.now,
    this.onTap,
  });

  /// Null where the view did not name it.
  final Bot? bot;
  final DateTime at;
  final DateTime Function() now;

  /// Opens the bot's chat.
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final bot = this.bot;
    final time = chatTime(at, now(), words);
    final space = switch (bot?.space) {
      null => '',
      Personal() => words.personalSpace,
      Organization(:final name) => name,
      SpaceNotKnown() => '',
    };
    return Semantics(
      container: true,
      header: true,
      button: onTap != null,
      onTap: onTap,
      excludeSemantics: true,
      label: [?bot?.name, if (space.isNotEmpty) space, time].join(', '),
      child: InkWell(
        onTap: onTap,
        child: Row(
          children: [
            if (bot == null)
              const SizedBox.square(dimension: HomeMeasures.cardFace)
            else
              BotAvatar(
                look: bot.look,
                state: bot.state,
                size: HomeMeasures.cardFace,
              ),
            const SizedBox(width: HomeMeasures.cardFaceGap),
            Expanded(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  // The time goes under the name where large text leaves
                  // no room beside it.
                  SizedBox(
                    width: double.infinity,
                    child: Wrap(
                      alignment: WrapAlignment.spaceBetween,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      spacing: ChatRowMeasures.timeGap,
                      children: [
                        Text(
                          bot?.name ?? '',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: HomeMeasures.cardName.style(
                            palette.foreground,
                          ),
                        ),
                        Text(time, style: ChatRowMeasures.time.style(muted)),
                      ],
                    ),
                  ),
                  Row(
                    spacing: ChatRowMeasures.markGap,
                    children: [
                      if (bot != null && bot.space is! SpaceNotKnown)
                        SpaceMark(bot.space),
                      Expanded(
                        child: Text(
                          space,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: ChatRowMeasures.preview.style(muted),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
