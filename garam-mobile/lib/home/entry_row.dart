import 'package:flutter/material.dart';

import '../chat/chat_row.dart';
import '../chat/space_mark.dart';
import '../design/bot_avatar.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';

/// What waits and is read on another screen: a message to be sent, a
/// task, a comment or a meeting. A send opens only while its PC is on.
class EntryRow extends StatelessWidget {
  const EntryRow(
    this.entry, {
    super.key,
    required this.pc,
    required this.now,
    required this.onOpen,
  });

  final Entry entry;
  final PcView pc;
  final DateTime Function() now;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final bot = pc.bots[entry.botId];
    final send = entry.kind == EntryKind.send;
    final note = !send
        ? null
        : !entry.here
        ? words.answerOnPc
        : !pc.on
        ? words.answerWhenOn
        : null;
    final title = entry.title ?? (send ? words.sendQuestion : entry.text);
    final time = chatTime(entry.at, now(), words);
    final from = note ?? bot?.name ?? '';
    final shown = note == null ? bot?.space : null;
    final space = shown is SpaceNotKnown ? null : shown;
    final spaceName = switch (space) {
      null => null,
      Personal() => words.personalSpace,
      Organization(:final name) => name,
      SpaceNotKnown() => null,
    };
    return Semantics(
      container: true,
      button: onOpen != null,
      onTap: onOpen,
      excludeSemantics: true,
      label: [title, from, ?spaceName, time].join(', '),
      child: InkWell(
        onTap: onOpen,
        child: ConstrainedBox(
          constraints: BoxConstraints(
            minHeight: Theme.of(context).platform == TargetPlatform.iOS
                ? HomeMeasures.rowMinIos
                : HomeMeasures.rowMinAndroid,
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: HomeMeasures.side),
            child: Row(
              children: [
                if (bot == null)
                  const SizedBox.square(dimension: HomeMeasures.rowFace)
                else
                  BotAvatar(
                    look: bot.look,
                    state: bot.state,
                    size: HomeMeasures.rowFace,
                  ),
                const SizedBox(width: ChatRowMeasures.faceGap),
                Expanded(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        spacing: ChatRowMeasures.timeGap,
                        children: [
                          Expanded(
                            child: Text(
                              title,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: ChatRowMeasures.name.style(
                                palette.foreground,
                              ),
                            ),
                          ),
                          Text(time, style: ChatRowMeasures.time.style(muted)),
                        ],
                      ),
                      Row(
                        children: [
                          Flexible(
                            child: Text(
                              from,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: ChatRowMeasures.preview.style(muted),
                            ),
                          ),
                          if (space != null) ...[
                            const SizedBox(width: ChatRowMeasures.markGap),
                            SpaceMark(space),
                            if (space is Organization) ...[
                              const SizedBox(width: ChatRowMeasures.markGap),
                              Flexible(
                                child: Text(
                                  space.name,
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: ChatRowMeasures.preview.style(muted),
                                ),
                              ),
                            ],
                          ],
                        ],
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
