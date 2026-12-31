import 'package:flutter/material.dart';

import '../design/measures.dart';
import '../design/mix.dart';
import '../design/small_button.dart';
import '../design/theme.dart';
import '../l10n/app_localizations.dart';

/// Said where the account's list of devices is not the one this phone is
/// in, with the way to join it. Nothing opens by itself on garam's word
/// that there is another (specs/remote-devices §5.8).
class ListDiffers extends StatelessWidget {
  const ListDiffers({super.key, required this.onRelink, this.docked = false});

  /// Null where the app has no linking screen.
  final VoidCallback? onRelink;

  /// At the foot of a chat, in the composer's place.
  final bool docked;

  @override
  Widget build(BuildContext context) {
    final words = Words.of(context);
    final palette = paletteOf(context);
    final said = Text(
      words.otherList,
      style: DifferMeasures.words.style(palette.foreground),
    );
    final button = switch (onRelink) {
      null => null,
      final relink => SmallButton(
        label: words.relink,
        fill: palette.background,
        onPressed: relink,
      ),
    };
    // Beside large letters the button leaves the words no room.
    final stacked =
        MediaQuery.textScalerOf(context).scale(1) > DifferMeasures.stackAt;
    return Container(
      margin: docked ? DifferMeasures.dockedMargin : DifferMeasures.margin,
      padding: DifferMeasures.padding,
      decoration: BoxDecoration(
        color: mixOklab(palette.warn, palette.background, DifferMeasures.tint),
        borderRadius: BorderRadius.circular(DifferMeasures.radius),
      ),
      child: stacked
          ? Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              spacing: DifferMeasures.gap,
              children: [said, ?button],
            )
          : Row(
              spacing: DifferMeasures.gap,
              children: [
                Expanded(child: said),
                ?button,
              ],
            ),
    );
  }
}
