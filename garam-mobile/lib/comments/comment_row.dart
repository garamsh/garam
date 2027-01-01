import 'package:flutter/material.dart';

import '../cowork/page_blocks.dart';
import '../design/bot_avatar.dart';
import '../design/initial_avatar.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/bot_look.dart';
import '../l10n/app_localizations.dart';
import '../tasks/task_list_screen.dart' show taskTime;
import 'comments_port.dart';

/// One comment: who wrote it, when and what.
class CommentRow extends StatelessWidget {
  const CommentRow(
    this.said, {
    super.key,
    required this.now,
    required this.onLink,
    this.top = CommentMeasures.gap,
  });

  /// The room over it.
  final double top;

  final Said said;
  final DateTime Function() now;
  final OnLink onLink;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    return Padding(
      padding: EdgeInsets.only(top: top),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (said.bot)
            BotAvatar(
              look: said.look ?? const BotLook(BotColor.indigo),
              state: null,
              size: CommentMeasures.face,
            )
          else
            InitialAvatar(said.name, size: CommentMeasures.face),
          const SizedBox(width: CommentMeasures.faceGap),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                // As tall as the face beside it, the name at its top.
                ConstrainedBox(
                  constraints: const BoxConstraints(
                    minHeight: CommentMeasures.face,
                  ),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      ConstrainedBox(
                        constraints: const BoxConstraints(
                          minHeight: CommentMeasures.nameLine,
                        ),
                        child: Row(
                          spacing: CommentMeasures.timeGap,
                          children: [
                            Expanded(
                              child: Text(
                                said.name,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: CommentMeasures.name.style(
                                  palette.foreground,
                                ),
                              ),
                            ),
                            Text(
                              taskTime(said.at, now(), words),
                              style: CommentMeasures.time.style(muted),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(height: CommentMeasures.textTop),
                if (said.unreadable)
                  Text(
                    words.commentUnreadable,
                    style: CommentMeasures.note.style(muted),
                  )
                else
                  MarkedWords(
                    said.body,
                    markMentions: true,
                    style: CommentMeasures.text.style(palette.foreground),
                    onLink: onLink,
                  ),
                if (said.outside)
                  Text(
                    words.questionOutside,
                    style: CommentMeasures.note.style(muted),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
