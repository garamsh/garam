import 'package:flutter/material.dart';

import 'measures.dart';
import 'theme.dart';
import 'type.dart';

/// A person, by the first letter of their name. What is beside it says
/// the name, so it has no label of its own.
class InitialAvatar extends StatelessWidget {
  const InitialAvatar(this.name, {super.key, required this.size});

  final String name;
  final double size;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return ExcludeSemantics(
      child: Container(
        width: size,
        height: size,
        alignment: Alignment.center,
        decoration: BoxDecoration(color: palette.muted, shape: BoxShape.circle),
        child: Text(
          // A name that did not come draws the circle alone.
          name.characters.take(1).toString(),
          textScaler: TextScaler.noScaling,
          style: TextSpec(
            size: size * HomeMeasures.initialText,
            weight: 500,
          ).style(palette.mutedForeground),
        ),
      ),
    );
  }
}
