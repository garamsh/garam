import 'dart:async';

import 'package:flutter/material.dart';

import '../design/bot_avatar.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';

/// How long since [since]: seconds, then minutes, then hours.
String elapsed(DateTime since, DateTime now, Words words) {
  final time = now.difference(since);
  if (time.inMinutes < 1) return words.seconds(time.inSeconds);
  if (time.inHours < 1) return words.minutes(time.inMinutes);
  return words.hours(time.inHours);
}

/// One work a bot is doing, its time counting while it is shown.
class WorkRow extends StatefulWidget {
  const WorkRow(
    this.work, {
    super.key,
    required this.bot,
    required this.now,
    required this.onOpen,
  });

  final Work work;

  /// Null where the view did not name it.
  final Bot? bot;
  final DateTime Function() now;
  final VoidCallback? onOpen;

  @override
  State<WorkRow> createState() => _WorkRowState();
}

class _WorkRowState extends State<WorkRow> {
  late final Timer _tick;

  @override
  void initState() {
    super.initState();
    _tick = Timer.periodic(const Duration(seconds: 1), (_) => setState(() {}));
  }

  @override
  void dispose() {
    _tick.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final work = widget.work;
    final name = work.name ?? words.botWorking;
    final bot = widget.bot;
    final botName = bot?.name ?? '';
    final time = switch (work.startedAt) {
      final since? => elapsed(since, widget.now(), words),
      null => '',
    };
    final parts = switch ((work.done, work.total)) {
      (final done?, final total?) when total > 0 => (
        done / total,
        words.partsDone(total, done),
      ),
      _ => null,
    };
    return Semantics(
      container: true,
      button: widget.onOpen != null,
      onTap: widget.onOpen,
      excludeSemantics: true,
      label: [name, botName, ?parts?.$2, time].join(', '),
      child: InkWell(
        onTap: widget.onOpen,
        child: ConstrainedBox(
          constraints: BoxConstraints(
            minHeight: Theme.of(context).platform == TargetPlatform.iOS
                ? HomeMeasures.workMinIos
                : HomeMeasures.workMinAndroid,
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: HomeMeasures.side),
            child: Row(
              children: [
                Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: HomeMeasures.workFaceMargin,
                  ),
                  child: bot == null
                      ? const SizedBox.square(dimension: HomeMeasures.workFace)
                      : BotAvatar(
                          look: bot.look,
                          state: BotState.working,
                          size: HomeMeasures.workFace,
                        ),
                ),
                const SizedBox(width: ChatRowMeasures.faceGap),
                Expanded(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Row(
                        spacing: ChatRowMeasures.timeGap,
                        children: [
                          Expanded(
                            child: Text(
                              name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: HomeMeasures.workName.style(
                                palette.foreground,
                              ),
                            ),
                          ),
                          Text(time, style: ChatRowMeasures.time.style(muted)),
                        ],
                      ),
                      Align(
                        alignment: Alignment.centerLeft,
                        child: Wrap(
                          crossAxisAlignment: WrapCrossAlignment.center,
                          spacing: ChatRowMeasures.markGap,
                          children: [
                            Text(
                              botName,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: ChatRowMeasures.preview.style(muted),
                            ),
                            if (parts case (final share, final said)) ...[
                              _Bar(share),
                              Text(
                                said,
                                style: ChatRowMeasures.preview.style(muted),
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

class _Bar extends StatelessWidget {
  const _Bar(this.share);

  final double share;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Padding(
      padding: const EdgeInsets.only(left: HomeMeasures.barStart),
      child: SizedBox(
        width: HomeMeasures.barWidth,
        child: LinearProgressIndicator(
          value: share,
          minHeight: HomeMeasures.barHeight,
          color: palette.info,
          backgroundColor: palette.muted,
          borderRadius: BorderRadius.circular(HomeMeasures.barHeight),
        ),
      ),
    );
  }
}
