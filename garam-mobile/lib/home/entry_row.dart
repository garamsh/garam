import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';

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
    return HomeRow(
      face: bot == null
          ? null
          : BotAvatar(
              look: bot.look,
              state: bot.state,
              size: HomeMeasures.rowFace,
            ),
      title: title,
      from: from,
      space: space,
      time: time,
      onOpen: onOpen,
    );
  }
}

/// One line of the home list: who, what, whose space and when.
class HomeRow extends StatelessWidget {
  const HomeRow({
    super.key,
    required this.face,
    required this.title,
    required this.from,
    required this.space,
    required this.time,
    this.kind,
    required this.onOpen,
    this.onHold,
    this.actions,
  });

  final VoidCallback? onHold;

  /// What holding it offers, for a screen reader to call.
  final Map<CustomSemanticsAction, VoidCallback>? actions;

  /// Null where who is not known.
  final Widget? face;
  final String title;
  final String from;
  final Space? space;
  final String time;

  /// What the line is, under its time.
  final String? kind;
  final VoidCallback? onOpen;

  /// Who, whose space and what the line is. In large text who has a
  /// line of their own, so that the others do not crowd the name out.
  List<Widget> _under(BuildContext context, Color muted) {
    final large =
        MediaQuery.textScalerOf(context).scale(1) >=
        HomeMeasures.largeTextScale;
    final name = Text(
      from,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: ChatRowMeasures.preview.style(muted),
    );
    final space = this.space;
    final where = [
      if (space != null) ...[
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
    ];
    final what = switch (kind) {
      final kind? => Text(
        kind,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: HomeMeasures.kind.style(muted),
      ),
      null => null,
    };
    if (large) {
      return [
        if (from.isNotEmpty) name,
        // What the line is goes under whose space it is where the two
        // do not fit side by side.
        if (where.isNotEmpty || what != null)
          SizedBox(
            width: double.infinity,
            child: Wrap(
              alignment: WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: ChatRowMeasures.timeGap,
              children: [
                Row(mainAxisSize: MainAxisSize.min, children: where),
                ?what,
              ],
            ),
          ),
      ];
    }
    return [
      Row(
        children: [
          Expanded(
            child: Row(
              children: [
                Flexible(flex: 2, child: name),
                if (where.isNotEmpty) ...[
                  const SizedBox(width: ChatRowMeasures.markGap),
                  ...where,
                ],
              ],
            ),
          ),
          if (what != null) ...[
            const SizedBox(width: ChatRowMeasures.timeGap),
            what,
          ],
        ],
      ),
    ];
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final space = this.space;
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
      customSemanticsActions: actions,
      excludeSemantics: true,
      label: [
        title,
        from,
        ?spaceName,
        ?kind,
        time,
      ].where((part) => part.isNotEmpty).join(', '),
      child: InkWell(
        onTap: onOpen,
        onLongPress: onHold,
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
                face ?? const SizedBox.square(dimension: HomeMeasures.rowFace),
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
                      ..._under(context, muted),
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
