import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../devices/sheet.dart';
import '../l10n/app_localizations.dart';
import 'tasks_port.dart';

/// Asks whether to share too the linked documents the assignee cannot
/// read. The task is theirs either way, and closing the sheet shares
/// nothing.
Future<void> askShare(BuildContext context, TasksPort tasks, TaskShare share) =>
    showSheet<void>(context, (context) => _Share(tasks, share));

class _Share extends StatefulWidget {
  const _Share(this.tasks, this.share);

  final TasksPort tasks;
  final TaskShare share;

  @override
  State<_Share> createState() => _ShareState();
}

class _ShareState extends State<_Share> {
  late var _left = widget.share.documents;
  String? _problem;
  var _sending = false;

  Future<void> _share() async {
    if (_sending) return;
    final words = Words.of(context);
    setState(() {
      _sending = true;
      _problem = null;
    });
    String? problem;
    try {
      for (final document in [..._left]) {
        await widget.tasks.share(widget.share, document.link);
        // Those shared are not asked about again.
        if (!mounted) return;
        setState(() => _left = [..._left]..remove(document));
      }
    } on TaskUnsure {
      problem = words.shareUnsure;
    } on TaskRefused catch (refused) {
      problem = refused.reassigned ? words.shareReassigned : words.shareFailed;
    } catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
      problem = words.shareFailed;
    }
    if (!mounted) return;
    if (problem == null) return Navigator.of(context).pop();
    setState(() {
      _sending = false;
      _problem = problem;
    });
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final stacked =
        MediaQuery.textScalerOf(context).scale(1) >= ButtonMeasures.stackFrom;
    final buttons = [
      WideButton(
        label: words.shareNo,
        onPressed: () => Navigator.of(context).pop(),
      ),
      WideButton(
        label: words.shareYes,
        primary: true,
        busy: _sending,
        onPressed: _share,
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
                words.shareAsk(widget.share.name),
                style: ShareMeasures.title.style(palette.foreground),
              ),
            ),
            const SizedBox(height: ShareMeasures.listTop),
            for (final document in _left)
              MergeSemantics(
                child: Container(
                  constraints: const BoxConstraints(
                    minHeight: ShareMeasures.row,
                  ),
                  decoration: BoxDecoration(
                    border: Border(top: BorderSide(color: palette.border)),
                  ),
                  child: Row(
                    spacing: QuestionMeasures.documentGap,
                    children: [
                      Line(
                        LineIcon.document,
                        size: QuestionMeasures.documentIcon,
                        color: palette.mutedForeground,
                      ),
                      Expanded(
                        child: Text(
                          document.title,
                          style: QuestionMeasures.documentTitle.style(
                            palette.foreground,
                          ),
                        ),
                      ),
                      Text(
                        words.shareRole,
                        style: ShareMeasures.role.style(
                          palette.mutedForeground,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            Divider(height: 1, thickness: 1, color: palette.border),
            if (_problem case final problem?)
              Padding(
                padding: const EdgeInsets.only(top: ShareMeasures.listTop),
                child: Semantics(
                  liveRegion: true,
                  child: Text(
                    problem,
                    style: CommentMeasures.note.style(palette.danger),
                  ),
                ),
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
  }
}
