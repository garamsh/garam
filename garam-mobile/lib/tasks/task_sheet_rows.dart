/// The sheets of the screen of one task.
library;

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../design/choice_buttons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../devices/sheet.dart';
import '../l10n/app_localizations.dart';

/// The longest reason a task is handed back with, as garam bounds it.
const handBackLimit = 2000;

typedef SheetRow<T> = ({T value, Widget leading, String label});

/// How a change asked of a task ended.
sealed class ChangeEnd {
  const ChangeEnd();
}

/// The task took it.
final class ChangeDone extends ChangeEnd {
  const ChangeDone();
}

/// It was not sent, another change still being on its way.
final class ChangeSkipped extends ChangeEnd {
  const ChangeSkipped();
}

/// It was sent and did not go, or nobody can tell.
final class ChangeFailed extends ChangeEnd {
  const ChangeFailed(this.problem);

  final String problem;
}

/// A list of things to do, picked from the foot.
Future<T?> chooseRow<T>(
  BuildContext context,
  List<SheetRow<T>> rows, {
  Widget? head,
  Set<T> danger = const {},
}) => showSheet<T>(
  context,
  radius: NewTaskMeasures.sheetRadius,
  scrim: TaskScreenMeasures.sheetScrim,
  (context) => SafeArea(
    top: false,
    child: SingleChildScrollView(
      padding: EdgeInsets.only(
        top: head == null
            ? TaskScreenMeasures.sheetTop + TaskScreenMeasures.documentsTop
            : TaskScreenMeasures.sheetTop,
        bottom: TaskScreenMeasures.sheetBottom,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          // What is acted on, as its own row shows it.
          if (head != null)
            Container(
              margin: const EdgeInsets.only(
                bottom: TaskScreenMeasures.documentsTop,
              ),
              padding: const EdgeInsets.fromLTRB(
                TaskScreenMeasures.headSide,
                TaskScreenMeasures.headSide,
                TaskScreenMeasures.headSide,
                TaskScreenMeasures.documentsTop,
              ),
              decoration: BoxDecoration(
                border: Border(
                  bottom: BorderSide(color: paletteOf(context).border),
                ),
              ),
              child: head,
            ),
          for (final row in rows)
            MergeSemantics(
              child: Semantics(
                button: true,
                child: InkWell(
                  onTap: () => Navigator.of(context).pop(row.value),
                  child: Container(
                    constraints: const BoxConstraints(
                      minHeight: TaskScreenMeasures.sheetRow,
                    ),
                    padding: const EdgeInsets.symmetric(
                      horizontal: TaskScreenMeasures.sheetSide,
                    ),
                    child: Row(
                      spacing: TaskScreenMeasures.sheetGap,
                      children: [
                        row.leading,
                        Expanded(
                          child: Text(
                            row.label,
                            style: TaskScreenMeasures.sheetName.style(
                              danger.contains(row.value)
                                  ? paletteOf(context).danger
                                  : paletteOf(context).foreground,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    ),
  ),
);

/// Asks once before something that cannot be taken back: [yes] does it.
Future<bool> askSure(
  BuildContext context, {
  required String title,
  required String about,
  required String yes,
  String? no,
}) async =>
    await showSheet<bool>(context, (context) {
      final words = Words.of(context);
      final palette = paletteOf(context);
      final stacked =
          MediaQuery.textScalerOf(context).scale(1) >= ButtonMeasures.stackFrom;
      final buttons = [
        WideButton(
          label: no ?? words.cancel,
          onPressed: () => Navigator.of(context).pop(false),
        ),
        WideButton(
          label: yes,
          fill: palette.danger,
          edge: palette.danger,
          ink: palette.background,
          onPressed: () => Navigator.of(context).pop(true),
        ),
      ];
      return SafeArea(
        top: false,
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(
            SheetMeasures.side,
            SheetMeasures.top,
            SheetMeasures.side,
            SheetMeasures.bottom,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const SheetGrab(),
              Semantics(
                header: true,
                child: Text(
                  title,
                  textAlign: TextAlign.center,
                  style: LinkMeasures.title.style(palette.foreground),
                ),
              ),
              const SizedBox(height: LinkMeasures.lineTop),
              Text(
                about,
                textAlign: TextAlign.center,
                style: LinkMeasures.line.style(palette.mutedForeground),
              ),
              const SizedBox(height: SheetMeasures.buttonsTop),
              if (stacked)
                Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  spacing: SheetMeasures.buttonGap,
                  children: buttons,
                )
              else
                Row(
                  spacing: SheetMeasures.buttonGap,
                  children: [
                    for (final button in buttons) Expanded(child: button),
                  ],
                ),
            ],
          ),
        ),
      );
    }) ??
    false;

/// Why a task is handed back. [send] answers what to say where it did
/// not go, and then the words stay.
Future<void> writeHandBack(
  BuildContext context,
  Future<ChangeEnd> Function(String reason) send,
) => showSheet<void>(
  context,
  radius: NewTaskMeasures.sheetRadius,
  (context) => _HandBack(send),
);

class _HandBack extends StatefulWidget {
  const _HandBack(this.send);

  final Future<ChangeEnd> Function(String) send;

  @override
  State<_HandBack> createState() => _HandBackState();
}

class _HandBackState extends State<_HandBack> {
  var _reason = '';
  String? _problem;

  Future<void> _send() async {
    setState(() => _problem = null);
    final end = await widget.send(_reason.trim());
    if (!mounted) return;
    switch (end) {
      case ChangeDone():
        Navigator.of(context).pop();
      case ChangeSkipped():
        break;
      case ChangeFailed(:final problem):
        setState(() => _problem = problem);
    }
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return Padding(
      padding: EdgeInsets.fromLTRB(
        NewTaskMeasures.optionSide,
        NewTaskMeasures.optionSide,
        NewTaskMeasures.optionSide,
        NewTaskMeasures.searchTop +
            MediaQuery.viewInsetsOf(context).bottom +
            MediaQuery.paddingOf(context).bottom,
      ),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: NewTaskMeasures.chipGap,
          children: [
            TextField(
              autofocus: true,
              minLines: 1,
              maxLines: 6,
              onChanged: (reason) => setState(() => _reason = reason),
              inputFormatters: [
                LengthLimitingTextInputFormatter(handBackLimit),
              ],
              style: NewTaskMeasures.name.style(palette.foreground),
              decoration: InputDecoration(
                hintText: words.openHandBackWhy,
                hintStyle: NewTaskMeasures.name.style(palette.mutedForeground),
              ),
            ),
            if (_problem case final problem?)
              Semantics(
                liveRegion: true,
                child: Text(
                  problem,
                  style: CommentMeasures.note.style(palette.danger),
                ),
              ),
            ChoiceButtons([
              (
                label: words.openHandBack,
                primary: true,
                onPressed: _reason.trim().isEmpty ? null : _send,
              ),
            ]),
          ],
        ),
      ),
    );
  }
}
