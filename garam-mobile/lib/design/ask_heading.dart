/// The head of a screen that answers what somebody asked.
library;

import 'package:flutter/material.dart';

import '../chat/space_mark.dart';
import '../host/bot_look.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import '../tasks/task_list_screen.dart';
import 'back_arrow.dart';
import 'bot_avatar.dart';
import 'head_button.dart';
import 'initial_avatar.dart';
import 'measures.dart';
import 'theme.dart';

/// Who asked, when and where: a bot where it has a [look].
typedef Asked = ({
  String name,
  BotLook? look,
  BotState? state,
  Space space,
  DateTime at,
});

class AskHeading extends StatelessWidget {
  const AskHeading({
    super.key,
    required this.asked,
    required this.now,
    this.onOpen,
  });

  final VoidCallback? onOpen;

  /// Null until the question is read.
  final Asked? asked;
  final DateTime Function() now;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final asked = this.asked;
    final scaler = MediaQuery.textScalerOf(context)
        .clamp(maxScaleFactor: ChatHeaderMeasures.maxTextScale);
    return Container(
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
          if (asked != null) ...[
            switch (asked.look) {
              final look? => BotAvatar(
                look: look,
                state: asked.state,
                size: ChatHeaderMeasures.face,
              ),
              null => InitialAvatar(asked.name, size: ChatHeaderMeasures.face),
            },
            const SizedBox(width: ChatHeaderMeasures.faceGap),
            Expanded(
              child: MergeSemantics(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text.rich(
                      TextSpan(
                        text: asked.name,
                        children: [
                          const WidgetSpan(
                            child: SizedBox(width: QuestionMeasures.timeGap),
                          ),
                          TextSpan(
                            text: taskTime(asked.at, now(), words),
                            style: QuestionMeasures.time.style(muted),
                          ),
                        ],
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      textScaler: scaler,
                      style: ChatHeaderMeasures.name.style(palette.foreground),
                    ),
                    Row(
                      spacing: ChatRowMeasures.markGap,
                      children: [
                        SpaceMark(asked.space),
                        if (asked.space case Organization(:final name))
                          Expanded(
                            child: Text(
                              name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              textScaler: scaler,
                              style: ChatHeaderMeasures.second.style(muted),
                            ),
                          ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          ] else
            const Spacer(),
          if (onOpen case final open?) ...[
            const SizedBox(width: CommentMeasures.openGap),
            HeadButton(
              Words.of(context).openTaskButton,
              onPressed: open,
              scaler: scaler,
            ),
            const SizedBox(width: CommentMeasures.openEnd),
          ],
        ],
      ),
    );
  }
}
