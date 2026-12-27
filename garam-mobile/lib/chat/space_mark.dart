import 'package:flutter/material.dart';

import '../design/theme.dart';
import '../design/type.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';

/// The one-letter tile of the space a bot is shown under.
class SpaceMark extends StatelessWidget {
  const SpaceMark(this.space, {super.key});

  final Space space;

  @override
  Widget build(BuildContext context) {
    final foreground = paletteOf(context).foreground;
    final (letter, tint) = switch (space) {
      Personal() => (Words.of(context).personalMark, 0.24),
      Organization(:final name) => (name.characters.first, 0.13),
    };
    return Container(
      width: 18,
      height: 18,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: foreground.withValues(alpha: tint),
        borderRadius: BorderRadius.circular(5),
      ),
      child: Text(
        letter,
        textScaler: TextScaler.noScaling,
        style: textStyle(size: 11, weight: 600, height: 1, color: foreground),
      ),
    );
  }
}
