import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';

/// A box to check and the words it is checked for. A press anywhere on
/// the row checks it, except on a link within the words.
class TickRow extends StatelessWidget {
  const TickRow({
    super.key,
    required this.checked,
    required this.missed,
    required this.onChanged,
    required this.words,
    required this.label,
    this.linked = false,
    this.height = AgeMeasures.rowHeight,
  });

  final bool checked;

  /// Whether somebody went on without checking it.
  final bool missed;

  /// Null while what was ticked is being acted on.
  final ValueChanged<bool>? onChanged;
  final InlineSpan words;

  /// [words] as a screen reader names the box.
  final String label;

  /// Whether [words] hold a link, which a screen reader reaches by
  /// itself.
  final bool linked;
  final double height;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final box = Container(
      width: AgeMeasures.box,
      height: AgeMeasures.box,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: checked ? palette.primary : null,
        borderRadius: BorderRadius.circular(AgeMeasures.boxRadius),
        border: Border.all(
          width: AgeMeasures.boxEdge,
          color: checked
              ? palette.primary
              : missed
              ? palette.danger
              : palette.input,
        ),
      ),
      child: checked
          ? Line(
              LineIcon.check,
              size: AgeMeasures.tick,
              color: palette.primaryForeground,
            )
          : null,
    );
    final press = onChanged == null ? null : () => onChanged!(!checked);
    final row = InkWell(
      onTap: press,
      excludeFromSemantics: linked,
      child: ConstrainedBox(
        constraints: BoxConstraints(minHeight: height),
        child: Row(
          spacing: AgeMeasures.boxGap,
          children: [
            if (linked)
              Semantics(
                container: true,
                checked: checked,
                label: label,
                onTap: press,
                child: box,
              )
            else
              box,
            Expanded(
              child: Text.rich(
                words,
                style: AgeMeasures.age.style(palette.foreground),
              ),
            ),
          ],
        ),
      ),
    );
    if (linked) return row;
    return MergeSemantics(
      child: Semantics(checked: checked, child: row),
    );
  }
}
