import 'package:flutter/material.dart';

import 'measures.dart';
import 'theme.dart';

/// A bordered button in the head of an opened screen.
class HeadButton extends StatelessWidget {
  const HeadButton(
    this.label, {
    super.key,
    required this.onPressed,
    required this.scaler,
    this.leading,
    this.side = CommentMeasures.openSide,
  });

  final String label;
  final VoidCallback? onPressed;
  final TextScaler scaler;

  /// A mark before the label.
  final Widget? leading;

  /// The room beside the label.
  final double side;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final radius = BorderRadius.circular(CommentMeasures.openRadius);
    return Semantics(
      container: true,
      button: true,
      enabled: onPressed != null,
      label: label,
      excludeSemantics: true,
      onTap: onPressed,
      child: InkWell(
        onTap: onPressed,
        borderRadius: radius,
        child: Container(
          constraints: const BoxConstraints(
            minHeight: CommentMeasures.openHeight,
          ),
          padding: EdgeInsets.symmetric(horizontal: side),
          decoration: BoxDecoration(
            borderRadius: radius,
            border: Border.all(color: palette.border),
          ),
          child: Center(
            widthFactor: 1,
            heightFactor: 1,
            child: Row(
              mainAxisSize: MainAxisSize.min,
              spacing: TaskScreenMeasures.markGap,
              children: [
                ?leading,
                Text(
                  label,
                  textScaler: scaler,
                  style: CommentMeasures.open.style(palette.foreground),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
