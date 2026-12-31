import 'package:flutter/material.dart';

import 'measures.dart';
import 'theme.dart';

/// The sides of one screen, one of them chosen.
class Segments extends StatelessWidget {
  const Segments({
    super.key,
    required this.top,
    required this.bottom,
    required this.labels,
    required this.chosen,
    required this.onChoose,
  });

  /// The space over and under it.
  final double top, bottom;
  final List<String> labels;
  final int chosen;
  final ValueChanged<int> onChoose;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    final raised = Theme.of(context).brightness == Brightness.dark
        ? Color.alphaBlend(
            palette.foreground.withValues(alpha: TaskMeasures.raisedTint),
            palette.background,
          )
        : palette.background;
    return Container(
      margin: EdgeInsets.fromLTRB(
        TaskMeasures.side,
        top,
        TaskMeasures.side,
        bottom,
      ),
      padding: const EdgeInsets.symmetric(horizontal: TaskMeasures.segmentsPad),
      constraints: const BoxConstraints(minHeight: TaskMeasures.segments),
      decoration: BoxDecoration(
        color: palette.muted,
        borderRadius: BorderRadius.circular(TaskMeasures.segmentsRadius),
      ),
      child: Row(
        children: [
          for (final (index, label) in labels.indexed)
            Expanded(
              child: Semantics(
                container: true,
                button: true,
                selected: index == chosen,
                child: InkWell(
                  onTap: () => onChoose(index),
                  // As tall as the whole to press, drawn inside it.
                  child: Container(
                    constraints: const BoxConstraints(
                      minHeight:
                          TaskMeasures.segments - 2 * TaskMeasures.segmentsPad,
                    ),
                    margin: const EdgeInsets.symmetric(
                      vertical: TaskMeasures.segmentsPad,
                    ),
                    alignment: Alignment.center,
                    decoration: index == chosen
                        ? BoxDecoration(
                            color: raised,
                            borderRadius: BorderRadius.circular(
                              TaskMeasures.segmentRadius,
                            ),
                          )
                        : null,
                    child: Text(
                      label,
                      textAlign: TextAlign.center,
                      style: index == chosen
                          ? TaskMeasures.chosen.style(palette.foreground)
                          : TaskMeasures.other.style(palette.mutedForeground),
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}
