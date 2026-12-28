import 'dart:async';

import 'package:flutter/material.dart';

import '../auth/form_page.dart';
import '../design/choice_buttons.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'devices_port.dart';

/// The number to write on the browser, and how long it still holds. It
/// answers true where the person goes on, which allows nothing, the
/// exception that ended the approval, or null where they turned back.
class NumberShowScreen extends StatefulWidget {
  const NumberShowScreen({
    super.key,
    required this.numbers,
    required this.number,
  });

  final AddNumbers numbers;
  final String number;

  @override
  State<NumberShowScreen> createState() => _NumberShowScreenState();
}

class _NumberShowScreenState extends State<NumberShowScreen> {
  Timer? _tick;
  Duration? _left;
  var _looking = false;

  /// What ended the approval, kept while another screen is in front.
  Object? _ended;

  @override
  void initState() {
    super.initState();
    unawaited(_look());
    _tick = Timer.periodic(const Duration(seconds: 1), (_) => _look());
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  Future<void> _look() async {
    final left = await widget.numbers.left();
    if (mounted) setState(() => _left = left);
    if (_looking) return;
    _looking = true;
    try {
      await widget.numbers.check();
    } on Exception catch (error) {
      _ended = error;
    } finally {
      _looking = false;
    }
    if (_ended != null) _go(_ended);
  }

  void _go(Object? answer) {
    if (!mounted || !(ModalRoute.of(context)?.isCurrent ?? false)) return;
    _tick?.cancel();
    Navigator.of(context).pop(answer);
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final muted = NumberMeasures.line.style(palette.mutedForeground);
    final half = widget.number.length ~/ 2;
    return FormPage(
      title: words.numShowTitle,
      foot: ChoiceButtons(tall: true, gap: LinkMeasures.footGap, [
        (label: words.cancel, primary: false, onPressed: () async => _go(null)),
        (label: words.next, primary: true, onPressed: () async => _go(true)),
      ]),
      children: [
        Padding(
          padding: const EdgeInsets.only(top: LinkMeasures.lineTop),
          child: Text(words.numShowNext, style: muted),
        ),
        const SizedBox(height: NumberMeasures.shownTop),
        Semantics(
          label: widget.number.split('').join(' '),
          excludeSemantics: true,
          child: FittedBox(
            fit: BoxFit.scaleDown,
            child: Row(
              spacing: NumberMeasures.shownGap,
              children: [
                for (final group in [
                  widget.number.substring(0, half),
                  widget.number.substring(half),
                ])
                  Text(
                    group,
                    style: NumberMeasures.shown.style(palette.foreground),
                  ),
              ],
            ),
          ),
        ),
        if (_left case final left?)
          Padding(
            padding: const EdgeInsets.only(top: NumberMeasures.leftTop),
            child: Text(
              left.inMinutes > 0
                  ? words.leftMinutes(left.inMinutes, left.inSeconds % 60)
                  : words.leftSeconds(left.inSeconds),
              textAlign: TextAlign.center,
              style: muted,
            ),
          ),
      ],
    );
  }
}
