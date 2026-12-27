import 'package:flutter/material.dart';

import '../design/icons.dart';
import '../design/measures.dart';
import '../design/theme.dart';

/// The mark over a title: what the screen is about, in a filled square.
class PageTile extends StatelessWidget {
  const PageTile(this.icon, {super.key, this.iconSize = LinkMeasures.tileIcon});

  final LineIcon icon;
  final double iconSize;

  @override
  Widget build(BuildContext context) {
    final palette = paletteOf(context);
    return Container(
      width: LinkMeasures.tile,
      height: LinkMeasures.tile,
      margin: const EdgeInsets.only(bottom: LinkMeasures.tileBottom),
      decoration: BoxDecoration(
        color: palette.muted,
        borderRadius: BorderRadius.circular(LinkMeasures.tileRadius),
      ),
      child: Center(
        child: Line(icon, size: iconSize, color: palette.foreground),
      ),
    );
  }
}
