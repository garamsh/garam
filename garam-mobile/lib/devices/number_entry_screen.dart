import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../auth/form_page.dart';
import '../design/measures.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';
import 'devices_port.dart';

/// Where the number a browser shows is typed. It answers what
/// [AddNumbers.type] does, the exception that ended the approval, or null
/// where the person turned back.
class NumberEntryScreen extends StatefulWidget {
  const NumberEntryScreen({super.key, required this.numbers});

  final AddNumbers numbers;

  @override
  State<NumberEntryScreen> createState() => _NumberEntryScreenState();
}

class _NumberEntryScreenState extends State<NumberEntryScreen> {
  final _typed = TextEditingController();
  Timer? _tick;
  var _sent = false;
  var _checking = false;

  /// What came of it, kept while another screen is in front.
  Object? _answer;

  @override
  void initState() {
    super.initState();
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      unawaited(_check());
      _hand();
    });
  }

  @override
  void dispose() {
    _tick?.cancel();
    _typed.dispose();
    super.dispose();
  }

  Future<void> _check() async {
    // What the typed number comes to says the rest.
    if (_sent || _checking) return;
    _checking = true;
    try {
      await widget.numbers.check();
    } on Exception catch (error) {
      if (_sent) return;
      _answer = error;
      _hand();
    } finally {
      _checking = false;
    }
  }

  Future<void> _type(String number) async {
    setState(() {});
    if (number.length < NumberMeasures.digits || _sent || _answer != null) {
      return;
    }
    _sent = true;
    try {
      _answer = await widget.numbers.type(number);
    } on Exception catch (error) {
      _answer = error;
    }
    _hand();
  }

  void _hand() {
    final answer = _answer;
    if (answer == null || !mounted) return;
    if (!(ModalRoute.of(context)?.isCurrent ?? false)) return;
    _tick?.cancel();
    Navigator.of(context).pop(answer);
  }

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    return FormPage(
      title: words.numTitle,
      children: [
        Padding(
          padding: const EdgeInsets.only(top: LinkMeasures.lineTop),
          child: Text(
            words.numLine,
            style: NumberMeasures.line.style(palette.mutedForeground),
          ),
        ),
        const SizedBox(height: NumberMeasures.cellsTop),
        Stack(
          children: [
            ExcludeSemantics(child: _Cells(_typed.text)),
            // The field takes the keys and the screen reader; the cells
            // draw what it holds.
            Positioned.fill(
              child: Semantics(
                label: words.numTitle,
                child: TextField(
                  controller: _typed,
                  autofocus: true,
                  readOnly: _sent,
                  keyboardType: TextInputType.number,
                  inputFormatters: [
                    FilteringTextInputFormatter.digitsOnly,
                    LengthLimitingTextInputFormatter(NumberMeasures.digits),
                  ],
                  onChanged: _type,
                  showCursor: false,
                  enableInteractiveSelection: false,
                  expands: true,
                  maxLines: null,
                  style: const TextStyle(color: Colors.transparent),
                  decoration: null,
                ),
              ),
            ),
          ],
        ),
      ],
    );
  }
}

class _Cells extends StatelessWidget {
  const _Cells(this.typed);

  final String typed;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Row(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        for (var i = 0; i < NumberMeasures.digits; i++) ...[
          if (i > 0)
            SizedBox(
              width:
                  NumberMeasures.cellGap +
                  (i == NumberMeasures.digits ~/ 2
                      ? NumberMeasures.groupGap
                      : 0),
            ),
          Flexible(
            child: Container(
              constraints: const BoxConstraints(
                maxWidth: NumberMeasures.cellWidth,
              ),
              height: NumberMeasures.cellHeight,
              alignment: Alignment.center,
              decoration: BoxDecoration(
                // Filled, so that the glow shows around it alone.
                color: palette.background,
                borderRadius: BorderRadius.circular(NumberMeasures.cellRadius),
                border: Border.all(
                  color: i == typed.length ? palette.ring : palette.input,
                ),
                boxShadow: [
                  if (i == typed.length)
                    BoxShadow(
                      color: palette.ring.withValues(
                        alpha: NumberMeasures.glow,
                      ),
                      spreadRadius: NumberMeasures.glowWidth,
                    ),
                ],
              ),
              child: i == typed.length
                  ? SizedBox(
                      width: NumberMeasures.caretWidth,
                      height: NumberMeasures.caretHeight,
                      child: ColoredBox(color: palette.brand),
                    )
                  : FittedBox(
                      fit: BoxFit.scaleDown,
                      child: Text(
                        i < typed.length ? typed[i] : '',
                        style: NumberMeasures.digit.style(palette.foreground),
                      ),
                    ),
            ),
          ),
        ],
      ],
    );
  }
}
