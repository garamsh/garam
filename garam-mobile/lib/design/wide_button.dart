import 'package:flutter/material.dart';

import 'measures.dart';
import 'theme.dart';
import 'type.dart';

/// A button as wide as what holds it. A [primary] one is filled; a [busy]
/// one is faded and takes no press.
class WideButton extends StatelessWidget {
  const WideButton({
    super.key,
    required this.label,
    required this.onPressed,
    this.primary = false,
    this.busy = false,
    this.height = ButtonMeasures.tallHeight,
    this.side = 0,
    this.text = ButtonMeasures.label,
    this.leading,
    this.fill,
    this.ink,
    this.edge,
  });

  final String label;
  final VoidCallback onPressed;
  final bool primary;
  final bool busy;
  final double height;

  /// The room beside the label, for a button as wide as its words.
  final double side;
  final TextSpec text;

  /// A mark before the label.
  final Widget? leading;

  /// Colours a provider sets for its own button.
  final Color? fill;
  final Color? ink;
  final Color? edge;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final radius = BorderRadius.circular(ButtonMeasures.tallRadius);
    // [height] is the whole button's, its edge included.
    final edges = primary ? 0 : 2 * ButtonMeasures.edgeWidth;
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
                color: fill ?? (primary ? palette.primary : null),
                borderRadius: radius,
                border: primary
                    ? null
                    : Border.all(
                        width: ButtonMeasures.edgeWidth,
                        color:
                            edge ??
                            palette.foreground.withValues(
                              alpha: ButtonMeasures.edge,
                            ),
                      ),
              ),
              child: ConstrainedBox(
                constraints: BoxConstraints(minHeight: height - edges),
                child: Center(
                  heightFactor: 1,
                  child: Padding(
                    padding: EdgeInsets.symmetric(horizontal: side),
                    child: Row(
                      mainAxisSize: MainAxisSize.min,
                      spacing: StartMeasures.providerGap,
                      children: [
                        ?leading,
                        Flexible(
                          child: Text(
                            label,
                            textAlign: TextAlign.center,
                            style: text.style(
                              ink ??
                                  (primary
                                      ? palette.primaryForeground
                                      : palette.foreground),
                            ),
                          ),
                        ),
                      ],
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
