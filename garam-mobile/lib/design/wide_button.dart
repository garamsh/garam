import 'package:flutter/material.dart';

import 'measures.dart';
import 'theme.dart';

/// A button as wide as what holds it. A [primary] one is filled; a [busy]
/// one is faded and takes no press.
class WideButton extends StatelessWidget {
  const WideButton({
    super.key,
    required this.label,
    required this.onPressed,
    this.primary = false,
    this.busy = false,
  });

  final String label;
  final VoidCallback onPressed;
  final bool primary;
  final bool busy;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final radius = BorderRadius.circular(ButtonMeasures.tallRadius);
    return Semantics(
      container: true,
      button: true,
      enabled: !busy,
      child: Opacity(
        opacity: busy ? ButtonMeasures.busy : 1,
        child: Material(
          type: MaterialType.transparency,
          child: InkWell(
            onTap: busy ? null : onPressed,
            borderRadius: radius,
            child: Ink(
              decoration: BoxDecoration(
                color: primary ? palette.primary : null,
                borderRadius: radius,
                border: primary
                    ? null
                    : Border.all(
                        color: palette.foreground.withValues(
                          alpha: ButtonMeasures.edge,
                        ),
                      ),
              ),
              child: ConstrainedBox(
                constraints: const BoxConstraints(
                  minHeight: ButtonMeasures.tallHeight,
                ),
                child: Center(
                  heightFactor: 1,
                  child: Text(
                    label,
                    textAlign: TextAlign.center,
                    style: ButtonMeasures.label.style(
                      primary ? palette.primaryForeground : palette.foreground,
                    ),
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
