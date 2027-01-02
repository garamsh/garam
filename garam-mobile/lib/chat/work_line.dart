import 'dart:async';

import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';

/// How long a work took, to the second.
String took(Duration time, Words words) => [
  if (time.inMinutes > 0) words.minutes(time.inMinutes),
  if (time.inSeconds % 60 > 0 || time.inMinutes == 0)
    words.seconds(time.inSeconds % 60),
].join(' ');

/// What the bot did for the words above it, on one line: a press shows
/// the steps.
class WorkLineView extends StatefulWidget {
  const WorkLineView(
    this.work, {
    super.key,
    required this.now,
    required this.onOpen,
    this.onStop,
  });

  final WorkLine work;
  final DateTime Function() now;

  /// Null where the steps cannot be read.
  final VoidCallback? onOpen;

  /// Set while the work is in hand and can be stopped from here.
  final VoidCallback? onStop;

  @override
  State<WorkLineView> createState() => _WorkLineViewState();
}

class _WorkLineViewState extends State<WorkLineView> {
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    _count();
  }

  @override
  void didUpdateWidget(WorkLineView old) {
    super.didUpdateWidget(old);
    _count();
  }

  /// The time of one in hand counts while it is shown.
  void _count() {
    if (!widget.work.state.inHand) {
      _tick?.cancel();
      _tick = null;
      return;
    }
    _tick ??= Timer.periodic(
      const Duration(seconds: 1),
      (_) => setState(() {}),
    );
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final muted = paletteOf(context).mutedForeground;
    final style = WorkMeasures.text.style(muted);
    final work = widget.work;
    final icon = switch (work.state) {
      WorkState.done => LineIcon.check,
      WorkState.failed || WorkState.stopped => LineIcon.close,
      WorkState.unknown => null,
      _ => LineIcon.clock,
    };
    final count = work.steps > 0 ? words.workSteps(work.steps) : null;
    final said = [
      ?count,
      ?switch (work.state) {
        WorkState.waiting => words.workWaiting,
        WorkState.stopping => words.workStopping,
        WorkState.failed => words.workFailed,
        WorkState.stopped => words.workStopped,
        WorkState.running when count == null => words.workWorking,
        _ => null,
      },
    ].join(' · ');
    final until = work.state.inHand ? widget.now() : work.endedAt;
    final time = switch ((work.startedAt, until)) {
      (final from?, final to?) when !to.isBefore(from) => took(
        to.difference(from),
        words,
      ),
      _ => null,
    };
    final line = Semantics(
      container: true,
      button: widget.onOpen != null,
      onTap: widget.onOpen,
      excludeSemantics: true,
      label: [said, ?time].join(', '),
      child: InkWell(
        onTap: widget.onOpen,
        // Taller to press than the line is to see: the room above it
        // is the gap the words before it leave.
        child: Padding(
          padding: const EdgeInsets.only(
            top: ConversationMeasures.gap,
            bottom: WorkMeasures.reachBelow,
          ),
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: WorkMeasures.height),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              spacing: WorkMeasures.gap,
              children: [
                if (icon != null)
                  Line(icon, size: WorkMeasures.icon, color: muted),
                Flexible(child: Text(said, style: style)),
                if (time != null) Text(time, style: style),
                if (widget.onOpen != null)
                  Line(
                    LineIcon.chevronForward,
                    size: WorkMeasures.chevron,
                    color: muted,
                  ),
              ],
            ),
          ),
        ),
      ),
    );
    final stop = widget.onStop;
    return Align(
      alignment: Alignment.centerLeft,
      child: stop == null
          ? line
          : Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Flexible(child: line),
                // As tall to press as the line beside it.
                Semantics(
                  container: true,
                  button: true,
                  label: words.stopBot,
                  onTap: stop,
                  excludeSemantics: true,
                  child: InkWell(
                    onTap: stop,
                    child: Padding(
                      padding: const EdgeInsets.only(
                        top: ConversationMeasures.gap,
                        bottom: WorkMeasures.reachBelow,
                      ),
                      child: Container(
                        constraints: const BoxConstraints(
                          minWidth: kMinInteractiveDimension,
                          minHeight: WorkMeasures.height,
                        ),
                        padding: const EdgeInsets.symmetric(
                          horizontal: WorkMeasures.gap,
                        ),
                        child: Text(
                          words.stopBot,
                          textAlign: TextAlign.center,
                          style: WorkMeasures.text.style(
                            paletteOf(context).foreground,
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ],
            ),
    );
  }
}
