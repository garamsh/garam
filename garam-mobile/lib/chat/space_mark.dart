import 'package:flutter/material.dart';

import '../design/theme.dart';
import '../design/measures.dart';
import '../host/host_port.dart';
import '../l10n/app_localizations.dart';

/// The one-letter tile of the space a bot is shown under.
class SpaceMark extends StatelessWidget {
  const SpaceMark(this.space, {super.key});

  final Space space;

  @override
  Widget build(BuildContext context) {
    if (space is SpaceNotKnown) return const SizedBox.shrink();
    final foreground = paletteOf(context).foreground;
    final (letter, tint) = switch (space) {
      Personal() => (
        Words.of(context).personalMark,
        SpaceMarkMeasures.personalTint,
      ),
      Organization(:final name) => (
        name.characters.first,
        SpaceMarkMeasures.organizationTint,
      ),
      SpaceNotKnown() => throw StateError('drawn above'),
    };
    return Container(
      width: SpaceMarkMeasures.side,
      height: SpaceMarkMeasures.side,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: foreground.withValues(alpha: tint),
        borderRadius: BorderRadius.circular(SpaceMarkMeasures.radius),
      ),
      child: Text(
        letter,
        textScaler: TextScaler.noScaling,
        style: SpaceMarkMeasures.letter.style(foreground),
      ),
    );
  }
}
