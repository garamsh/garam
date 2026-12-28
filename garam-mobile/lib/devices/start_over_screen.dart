import 'package:flutter/material.dart';

import '../auth/form_page.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'link_port.dart';

/// The question before a new list of devices takes the place of the old
/// one (ADR-0447 §13 of garam-server). It pops true once the new list is
/// begun.
class StartOverScreen extends StatefulWidget {
  const StartOverScreen({
    super.key,
    required this.link,
    required this.signInAgain,
  });

  final LinkPort link;

  /// Signs the person in once more, and answers false where they turn
  /// back.
  final Future<bool> Function(BuildContext context) signInAgain;

  @override
  State<StartOverScreen> createState() => _StartOverScreenState();
}

class _StartOverScreenState extends State<StartOverScreen> {
  var _busy = false;
  var _failed = false;

  /// Begins the list, signing in again once where garam asks for a newer
  /// sign-in.
  Future<bool> _fresh() async {
    try {
      await widget.link.startAnew();
    } on SignInTooOld {
      if (!mounted || !await widget.signInAgain(context)) return false;
      await widget.link.startAnew();
    }
    return true;
  }

  Future<void> _start() async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _failed = false;
    });
    try {
      final begun = await _fresh();
      if (!mounted) return;
      if (begun) {
        Navigator.of(context).pop(true);
        return;
      }
    } on Exception catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
      if (!mounted) return;
      _failed = true;
    }
    setState(() => _busy = false);
  }

  /// The new list cannot be taken back, so no way out is open while it is
  /// being begun.
  @override
  Widget build(BuildContext context) =>
      PopScope(canPop: !_busy, child: _page(context));

  Widget _page(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return FormPage(
      title: words.startOverTitle,
      // Both as tall as the one whose words wrap further.
      foot: IntrinsicHeight(
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: SheetMeasures.buttonGap,
          children: [
            Expanded(
              child: WideButton(
                label: words.cancel,
                onPressed: () => Navigator.of(context).maybePop(),
              ),
            ),
            Expanded(
              child: WideButton(
                label: words.startOverDo,
                primary: true,
                busy: _busy,
                onPressed: _start,
              ),
            ),
          ],
        ),
      ),
      children: [
        Padding(
          padding: const EdgeInsets.only(top: StartOverMeasures.textTop),
          child: Text(
            words.startOverEasier,
            style: CodeMeasures.sent.style(palette.mutedForeground),
          ),
        ),
        const SizedBox(height: StartOverMeasures.listTop),
        for (final (icon, line) in [
          (LineIcon.computer, words.startOverPcs),
          (LineIcon.chat, words.startOverChats),
          (LineIcon.clock, words.startOverWaiting),
        ])
          ConstrainedBox(
            constraints: const BoxConstraints(
              minHeight: StartOverMeasures.rowHeight,
            ),
            child: Row(
              spacing: StartOverMeasures.iconGap,
              children: [
                ExcludeSemantics(
                  child: Line(
                    icon,
                    size: StartOverMeasures.icon,
                    color: palette.mutedForeground,
                  ),
                ),
                Expanded(
                  child: Text(
                    line,
                    style: StartOverMeasures.line.style(palette.foreground),
                  ),
                ),
              ],
            ),
          ),
        if (_failed)
          FormRefusal(words.startOverFailed, top: FormMeasures.refusalTop),
      ],
    );
  }
}
