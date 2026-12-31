import 'package:flutter/material.dart';

import '../auth/form_page.dart';
import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../design/wide_button.dart';
import '../l10n/app_localizations.dart';
import 'link_port.dart';
import 'phone_keys.dart';

/// What the last press to begin the list came to.
enum _Came { nothing, failed, noLock, unknown, moved }

/// The question before a new list of devices takes the place of the old
/// one (ADR-0447 §1 item 13). It pops true once the new list is begun.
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
  var _came = _Came.nothing;
  StartAsk? _ask;

  /// Whether the person signed in again on this screen.
  var _signed = false;

  @override
  void initState() {
    super.initState();
    _look();
  }

  /// A look that fails leaves the question to be asked at the press.
  Future<void> _look() async {
    try {
      final ask = await widget.link.startAsk();
      if (!mounted) return;
      setState(() {
        _ask = ask;
        if (ask.unknown) _came = _Came.unknown;
      });
    } on Exception catch (error) {
      debugPrint('not looked: ${error.runtimeType}');
    }
  }

  /// Begins the list, or asks what became of it where [check] or a look
  /// says one is waiting. Where a list is replaced, the person signs in
  /// once more before anything else, so the system asks for them once.
  /// False where they turn back.
  Future<bool> _fresh({required bool check}) async {
    final ask = _ask ??= await widget.link.startAsk();
    final asks = check || ask.unknown;
    if (!asks && ask.hasList && !_signed && !await _signIn()) return false;
    Future<void> send() => asks
        ? widget.link.checkAnew(ask.list)
        : widget.link.startAnew(ask.list);
    try {
      await send();
    } on SignInTooOld {
      if (!await _signIn()) return false;
      await send();
    }
    return true;
  }

  Future<bool> _signIn() async {
    if (!mounted || !await widget.signInAgain(context)) return false;
    return _signed = true;
  }

  Future<void> _start() async {
    if (_busy) return;
    final before = _came;
    setState(() {
      _busy = true;
      _came = _Came.nothing;
    });
    var came = _Came.nothing;
    try {
      if (await _fresh(check: before == _Came.unknown)) {
        if (mounted) Navigator.of(context).pop(true);
        return;
      }
      came = before;
    } on KeyRefused catch (refused, stack) {
      came = switch (refused.why) {
        KeyRefusal.cancelled => before,
        KeyRefusal.noLock => _Came.noLock,
        _ => _report(refused, stack),
      };
    } on ListUnknown {
      came = _Came.unknown;
      await _again();
    } on ListNotMade {
      came = _Came.failed;
      await _again();
    } on ListMoved {
      came = _Came.moved;
    } on Exception catch (error, stack) {
      came = _report(error, stack);
    } finally {
      if (mounted) {
        setState(() {
          _busy = false;
          _came = came;
        });
      }
    }
  }

  /// Looks anew at what a try may have changed.
  Future<void> _again() async {
    _ask = null;
    await _look();
  }

  _Came _report(Exception error, StackTrace stack) {
    FlutterError.reportError(
      FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
    );
    return _Came.failed;
  }

  /// No way out is open while the list is being begun.
  @override
  Widget build(BuildContext context) =>
      PopScope(canPop: !_busy, child: _page(context));

  Widget _page(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final said = switch (_came) {
      _Came.nothing => null,
      _Came.failed => words.startOverFailed,
      _Came.noLock => words.startOverNoLock,
      _Came.unknown => words.startOverUnknown,
      _Came.moved => words.startOverMoved,
    };
    return FormPage(
      title: words.startOverTitle,
      foot: _came == _Came.moved
          // The other device allows this phone by the screen before.
          ? WideButton(
              label: words.startOverAllow,
              primary: true,
              onPressed: () => Navigator.of(context).pop(false),
            )
          // Both as tall as the one whose words wrap further.
          : IntrinsicHeight(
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
                      label: _came == _Came.unknown
                          ? words.startOverCheck
                          : words.startOverDo,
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
        Padding(
          padding: const EdgeInsets.only(top: StartOverMeasures.textTop),
          child: Text(
            words.startOverFinal,
            style: CodeMeasures.sent.style(palette.mutedForeground),
          ),
        ),
        if (_ask?.lostApproval ?? false)
          FormRefusal(words.approvalLost, top: FormMeasures.refusalTop),
        if (_ask?.erasesOther ?? false)
          FormRefusal(words.linkErasesOther, top: FormMeasures.refusalTop),
        if (said != null) FormRefusal(said, top: FormMeasures.refusalTop),
      ],
    );
  }
}
