import 'package:flutter/material.dart';

import 'measures.dart';
import 'theme.dart';

/// Buttons sharing a line, one over another at large text. While one
/// press is being carried out none takes another.
class ChoiceButtons extends StatefulWidget {
  const ChoiceButtons(
    this.choices, {
    super.key,
    this.tall = false,
    this.gap = ButtonMeasures.gap,
    this.warned = const {},
    this.notes = const {},
    this.stack = false,
  });

  final List<Choice> choices;
  final bool tall;
  final double gap;

  /// The places of the choices whose words warn.
  final Set<int> warned;

  /// What is said small under a choice's words, by its place.
  final Map<int, String> notes;

  /// Whether they stand one over another at any text size.
  final bool stack;

  @override
  State<ChoiceButtons> createState() => _ChoiceButtonsState();
}

/// A button's words and what pressing it does, null where it cannot be
/// pressed. A [primary] one is filled.
typedef Choice = ({
  String label,
  bool primary,
  Future<void> Function()? onPressed,
});

class _ChoiceButtonsState extends State<ChoiceButtons> {
  var _busy = false;

  Future<void> _press(Future<void> Function() action) async {
    setState(() => _busy = true);
    try {
      await action();
    } catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack, library: 'garam'),
      );
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final stacked =
        widget.stack ||
        MediaQuery.textScalerOf(context).scale(1) >= ButtonMeasures.stackFrom;
    final buttons = [
      for (final (index, choice) in widget.choices.indexed)
        _button(
          context,
          choice,
          warned: widget.warned.contains(index),
          note: widget.notes[index],
        ),
    ];
    return stacked
        ? Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: widget.gap,
            children: buttons,
          )
        : IntrinsicHeight(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: widget.gap,
              children: [for (final button in buttons) Expanded(child: button)],
            ),
          );
  }

  Widget _button(
    BuildContext context,
    Choice choice, {
    bool warned = false,
    String? note,
  }) {
    final palette = paletteOf(context);
    final action = choice.onPressed;
    final press = action == null || _busy ? null : () => _press(action);
    final radius = BorderRadius.circular(
      widget.tall ? ButtonMeasures.tallRadius : ButtonMeasures.radius,
    );
    final color = press == null
        ? palette.mutedForeground
        : choice.primary
        ? palette.primaryForeground
        : warned
        ? palette.danger
        : palette.foreground;
    return Semantics(
      container: true,
      button: true,
      enabled: press != null,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          minHeight: widget.tall
              ? ButtonMeasures.tallHeight
              : ButtonMeasures.height,
        ),
        // Its own material, so the fill is drawn over a card's colour and
        // not under it.
        child: Material(
          type: MaterialType.transparency,
          child: InkWell(
            onTap: press,
            borderRadius: radius,
            child: Ink(
              decoration: BoxDecoration(
                color: !choice.primary
                    ? null
                    : press == null
                    ? palette.muted
                    : palette.primary,
                borderRadius: radius,
                border: choice.primary
                    ? null
                    : Border.all(
                        color: palette.foreground.withValues(
                          alpha: ButtonMeasures.edge,
                        ),
                      ),
              ),
              child: Center(
                heightFactor: 1,
                child: note == null
                    ? Text(
                        choice.label,
                        textAlign: TextAlign.center,
                        style: ButtonMeasures.label.style(color),
                      )
                    : Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: ButtonMeasures.gap,
                          vertical: ButtonMeasures.noteInset,
                        ),
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Text(
                              choice.label,
                              textAlign: TextAlign.center,
                              style: ButtonMeasures.label.style(color),
                            ),
                            Text(
                              note,
                              textAlign: TextAlign.center,
                              style: ButtonMeasures.note.style(color),
                            ),
                          ],
                        ),
                      ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
