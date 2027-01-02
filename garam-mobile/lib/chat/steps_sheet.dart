import 'package:flutter/material.dart';

import '../auth/lock_gate.dart';
import '../design/bot_avatar.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../devices/sheet.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';
import 'work_line.dart';

/// The steps of one work, as they come from the PC.
class StepsSheet extends StatefulWidget {
  const StepsSheet({
    super.key,
    required this.host,
    required this.chatId,
    required this.workId,
  });

  final ChatPort host;
  final String chatId;
  final String workId;

  @override
  State<StepsSheet> createState() => _StepsSheetState();
}

class _StepsSheetState extends State<StepsSheet> {
  late final _steps = widget.host.watchSteps(widget.chatId, widget.workId);

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return SafeArea(
      top: false,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: MediaQuery.sizeOf(context).height * WorkMeasures.sheet,
        ),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(
            SheetMeasures.side,
            SheetMeasures.top,
            SheetMeasures.side,
            SheetMeasures.bottom,
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const SheetGrab(),
              Semantics(
                header: true,
                child: Text(
                  words.workLog,
                  style: WorkMeasures.title.style(palette.foreground),
                ),
              ),
              Flexible(
                child: StreamBuilder<List<WorkStep>>(
                  // What garam holds is not shown behind the lock.
                  stream: widget.host is! HostPort && LockShut.of(context)
                      ? null
                      : _steps,
                  builder: (context, snapshot) =>
                      switch (snapshot.connectionState == ConnectionState.none
                      ? null
                      : snapshot.data) {
                        null => Padding(
                          padding: const EdgeInsets.only(
                            top: WorkMeasures.stepTop,
                          ),
                          child: Text(
                            words.loading,
                            style: WorkMeasures.step.style(
                              palette.mutedForeground,
                            ),
                          ),
                        ),
                        final steps => ListView.builder(
                          shrinkWrap: true,
                          itemCount: steps.length,
                          itemBuilder: (_, i) =>
                              _StepRow(steps[i], key: ValueKey(steps[i].id)),
                        ),
                      },
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// One step. A press shows what it put out.
class _StepRow extends StatefulWidget {
  const _StepRow(this.step, {super.key});

  final WorkStep step;

  @override
  State<_StepRow> createState() => _StepRowState();
}

class _StepRowState extends State<_StepRow> {
  var _open = false;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = palette.mutedForeground;
    final step = widget.step;
    final code = WorkMeasures.code.style(muted);
    final (icon, color, state) = switch (step.state) {
      StepStatus.running => (null, palette.info, words.stepRunning),
      StepStatus.done => (LineIcon.check, muted, words.stepDone),
      StepStatus.failed => (LineIcon.close, palette.danger, words.workFailed),
      StepStatus.cancelled => (LineIcon.close, muted, words.stepCancelled),
    };
    // The mark grows with the text and stands in the middle of the
    // first line of the name.
    final scaler = MediaQuery.textScalerOf(context);
    final side = scaler.scale(WorkMeasures.icon);
    final line =
        scaler.scale(WorkMeasures.step.size) * WorkMeasures.step.height;
    final below = scaler.scale(1) >= WorkMeasures.timeBelowFrom;
    final title = Text(
      step.title,
      style: WorkMeasures.step.style(palette.foreground),
    );
    final lasted = step.lasted;
    final time = lasted == null ? null : took(lasted, words);
    final timeText = time == null
        ? null
        : Text(time, style: WorkMeasures.time.style(muted));
    final exit = step.exitCode ?? 0;
    final has = step.output != null || step.outputCut || exit != 0;
    final shown = has && _open;
    void press() => setState(() => _open = !_open);
    return Padding(
      padding: EdgeInsets.only(left: step.nested ? WorkMeasures.nest : 0),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Semantics(
            container: true,
            button: has,
            expanded: has ? _open : null,
            onTap: has ? press : null,
            excludeSemantics: true,
            label: [step.title, ?step.command, state, ?time].join(', '),
            child: InkWell(
              onTap: has ? press : null,
              child: Padding(
                padding: EdgeInsets.only(
                  top: WorkMeasures.stepTop,
                  bottom: shown ? 0 : WorkMeasures.stepTop,
                ),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: WorkMeasures.gap,
                  children: [
                    SizedBox(
                      width: side,
                      height: line,
                      child: Center(
                        child: icon == null
                            ? SizedBox.square(
                                dimension: scaler.scale(StateDotMeasures.ring),
                                child: FittedBox(child: WorkingRing(color)),
                              )
                            : Line(icon, size: side, color: color),
                      ),
                    ),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        spacing: WorkMeasures.lineGap,
                        children: [
                          if (timeText == null)
                            title
                          else if (below) ...[
                            title,
                            timeText,
                          ] else
                            Row(
                              crossAxisAlignment: CrossAxisAlignment.baseline,
                              textBaseline: TextBaseline.alphabetic,
                              spacing: WorkMeasures.gap,
                              children: [
                                Expanded(child: title),
                                timeText,
                              ],
                            ),
                          if (step.command case final command?)
                            Text(
                              command,
                              maxLines: _open ? null : 2,
                              overflow: _open ? null : TextOverflow.ellipsis,
                              style: code,
                            ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
          if (shown)
            // What a step put out starts where its title does.
            Padding(
              padding: EdgeInsets.only(
                left: side + WorkMeasures.gap,
                top: WorkMeasures.lineGap,
                bottom: WorkMeasures.stepTop,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                spacing: WorkMeasures.lineGap,
                children: [
                  if (step.output case final output?)
                    SelectableText(output, style: code),
                  if (step.outputCut) Text(words.stepOutputCut, style: code),
                  if (exit != 0) Text(words.stepExit(exit), style: code),
                ],
              ),
            ),
        ],
      ),
    );
  }
}
