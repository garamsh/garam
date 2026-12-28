import 'package:flutter/material.dart';

import 'measures.dart';
import 'theme.dart';

/// The outlined button at the end of a row.
class SmallButton extends StatelessWidget {
  const SmallButton({
    super.key,
    required this.label,
    required this.onPressed,
    this.semanticsLabel,
  });

  final String label;

  /// Where the label alone does not say what it is about.
  final String? semanticsLabel;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final radius = BorderRadius.circular(DeviceMeasures.buttonRadius);
    return Semantics(
      container: true,
      button: true,
      label: semanticsLabel ?? label,
      excludeSemantics: true,
      onTap: onPressed,
      child: InkWell(
        onTap: onPressed,
        borderRadius: radius,
        child: Container(
          constraints: const BoxConstraints(
            minWidth: DeviceMeasures.buttonWidth,
            minHeight: DeviceMeasures.buttonHeight,
          ),
          padding: const EdgeInsets.symmetric(
            horizontal: DeviceMeasures.buttonSide,
          ),
          decoration: BoxDecoration(
            borderRadius: radius,
            border: Border.all(
              color: palette.foreground.withValues(alpha: ButtonMeasures.edge),
            ),
          ),
          child: Center(
            widthFactor: 1,
            heightFactor: 1,
            child: Text(
              label,
              style: DeviceMeasures.button.style(palette.foreground),
            ),
          ),
        ),
      ),
    );
  }
}
