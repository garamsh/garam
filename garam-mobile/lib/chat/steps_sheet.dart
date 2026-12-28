import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../devices/sheet.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';

/// The steps of one work, as they come from the PC.
class StepsSheet extends StatefulWidget {
  const StepsSheet({
    super.key,
    required this.host,
    required this.chatId,
    required this.workId,
  });

  final HostPort host;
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
                  stream: _steps,
                  builder: (context, snapshot) => switch (snapshot.data) {
                    null => Padding(
                      padding: const EdgeInsets.only(top: WorkMeasures.stepTop),
                      child: Text(
                        words.loading,
                        style: WorkMeasures.step.style(palette.mutedForeground),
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
    final (icon, state) = switch (step.state) {
      StepStatus.running => (LineIcon.clock, words.stepRunning),
      StepStatus.done => (LineIcon.check, words.stepDone),
      StepStatus.failed => (LineIcon.close, words.workFailed),
      StepStatus.cancelled => (LineIcon.close, words.stepCancelled),
      StepStatus.unknown => (null, null),
    };
    final exit = step.exitCode ?? 0;
    final has = step.output != null || step.outputCut || exit != 0;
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
            label: [step.title, ?step.command, ?state].join(', '),
            child: InkWell(
              onTap: has ? press : null,
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  vertical: WorkMeasures.stepTop,
                ),
                child: Row(
                  spacing: WorkMeasures.gap,
                  children: [
                    SizedBox.square(
                      dimension: WorkMeasures.icon,
                      child: icon == null
                          ? null
                          : Line(icon, size: WorkMeasures.icon, color: muted),
                    ),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            step.title,
                            style: WorkMeasures.step.style(palette.foreground),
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
          if (_open)
            // What a step put out starts where its title does.
            Padding(
              padding: const EdgeInsets.only(
                left: WorkMeasures.icon + WorkMeasures.gap,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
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
